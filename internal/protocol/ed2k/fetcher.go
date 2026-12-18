package ed2k

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/GopeedLab/gopeed/internal/controller"
	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/pkg/base"
	ped2k "github.com/GopeedLab/gopeed/pkg/protocol/ed2k"
	"github.com/monkeyWie/goed2k"
	gprotocol "github.com/monkeyWie/goed2k/protocol"
)

type clientStateStore struct {
	store fetcher.ProtocolStateStore
}

func (s *clientStateStore) Load() (*goed2k.ClientState, error) {
	if s == nil || s.store == nil {
		return nil, nil
	}
	var state goed2k.ClientState
	exist, err := s.store.Load(&state)
	if err != nil {
		return nil, err
	}
	if !exist {
		return nil, nil
	}
	return &state, nil
}

func (s *clientStateStore) Save(state *goed2k.ClientState) error {
	if s == nil || s.store == nil {
		return nil
	}
	if state == nil {
		return s.store.Delete()
	}
	return s.store.Save(state)
}

type Fetcher struct {
	ctl    *controller.Controller
	config *config

	manager *FetcherManager
	meta    *fetcher.FetcherMeta
	handle  goed2k.TransferHandle

	waitCtx    context.Context
	waitCancel context.CancelFunc
}

func (f *Fetcher) Setup(ctl *controller.Controller) {
	f.ctl = ctl
	if f.meta == nil {
		f.meta = &fetcher.FetcherMeta{}
	}
	f.waitCtx, f.waitCancel = context.WithCancel(context.Background())
	f.ctl.GetConfig(&f.config)
}

func (f *Fetcher) Resolve(req *base.Request) error {
	link, err := parseLink(req.URL)
	if err != nil {
		return err
	}

	f.meta.Req = req

	f.meta.Res = buildResource(link)
	return nil
}

func (f *Fetcher) Start() (err error) {
	defer func() { err = fetcher.WithCommonErrorCode(err) }()
	link, err := parseLink(f.meta.Req.URL)
	if err != nil {
		return err
	}
	if f.meta.Res == nil {
		f.meta.Res = buildResource(link)
	}

	client, err := f.getClient()
	if err != nil {
		return err
	}

	targetPath := f.meta.WriteSingleFilepath()
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return err
	}

	handle := client.FindTransfer(link.Hash)
	if handle.IsValid() {
		f.handle = handle
		if handle.IsPaused() {
			if err := client.ResumeTransfer(handle.GetHash()); err != nil {
				return err
			}
		}
		return nil
	}

	atp := goed2k.AddTransferParams{
		Hash:       link.Hash,
		CreateTime: time.Now().UnixMilli(),
		Size:       link.NumberValue,
		FilePath:   targetPath,
	}
	handle, err = client.AddTransfer(atp)
	if err != nil {
		return err
	}
	f.handle = handle
	if handle.IsValid() && handle.IsPaused() {
		if err := client.ResumeTransfer(handle.GetHash()); err != nil {
			return err
		}
	}
	return nil
}

func (f *Fetcher) Patch(req *base.Request, opts *base.Options) error {
	handle := f.currentHandle()

	if opts != nil && (opts.Name != "" || opts.Path != "") && handle.IsValid() {
		return errors.New("cannot change ed2k target path after transfer started")
	}
	if req != nil && req.URL != "" && handle.IsValid() {
		return errors.New("cannot change ed2k link after transfer started")
	}

	if req != nil {
		if req.URL != "" {
			link, err := parseLink(req.URL)
			if err != nil {
				return err
			}
			f.meta.Req.URL = req.URL
			f.meta.Res = buildResource(link)
		}
		if req.Labels != nil {
			if f.meta.Req.Labels == nil {
				f.meta.Req.Labels = make(map[string]string)
			}
			for k, v := range req.Labels {
				f.meta.Req.Labels[k] = v
			}
		}
		if req.Proxy != nil {
			f.meta.Req.Proxy = req.Proxy
		}
	}

	if opts != nil {
		oldName := ""
		oldStagedPath := ""
		if f.meta.Staged() && opts.Name != "" && f.meta.Opts != nil && f.meta.Res != nil && len(f.meta.Res.Files) > 0 {
			oldName = f.meta.Opts.Name
			oldStagedPath = f.meta.WriteSingleFilepath()
		}
		if opts.Name != "" {
			f.meta.Opts.Name = opts.Name
		}
		if opts.Path != "" {
			f.meta.Opts.Path = opts.Path
		}
		if oldStagedPath != "" {
			newStagedPath := f.meta.WriteSingleFilepath()
			if newStagedPath != oldStagedPath {
				if err := os.Rename(oldStagedPath, newStagedPath); err != nil && !errors.Is(err, os.ErrNotExist) {
					f.meta.Opts.Name = oldName
					return err
				}
			}
		}
	}
	return nil
}

func (f *Fetcher) Pause() error {
	client := f.liveClient()
	if client == nil {
		return nil
	}
	handle := f.findTransfer(client)
	if !handle.IsValid() {
		// A concurrent delete may have removed the transfer already, which is
		// the state Pause wants; report no error so delete rollback stays clean.
		f.handle = goed2k.TransferHandle{}
		return nil
	}
	if err := client.PauseTransfer(handle.GetHash()); err != nil {
		if !client.FindTransfer(handle.GetHash()).IsValid() {
			f.handle = goed2k.TransferHandle{}
			return nil
		}
		return err
	}
	f.handle = handle
	return nil
}

func (f *Fetcher) Close() error {
	if f.waitCancel != nil {
		f.waitCancel()
	}
	client := f.liveClient()
	if client == nil {
		f.handle = goed2k.TransferHandle{}
		return nil
	}
	// Drop the cached handle first so repeated Close calls and late Pause
	// calls resolve the live transfer instead of a removed one.
	f.handle = goed2k.TransferHandle{}
	handle := f.findTransfer(client)
	if !handle.IsValid() {
		return nil
	}
	if err := client.RemoveTransfer(handle.GetHash(), false); err != nil {
		return err
	}
	// goed2k releases the transfer file handle from an asynchronous disk task,
	// so returning here would let the caller delete the download path while the
	// core still holds the file open (Windows sharing violation).
	waitTransferReleased(client)
	return nil
}

// liveClient returns the shared client only when it is already running. Fetchers
// never start a client for Pause/Close, which may run for a task that was only
// restored from persisted state.
func (f *Fetcher) liveClient() *goed2k.Client {
	if f.manager == nil {
		return nil
	}
	return f.manager.currentClient()
}

// findTransfer looks the transfer up in the running core; the cached handle can
// outlive the transfer once deletion removed it.
func (f *Fetcher) findTransfer(client *goed2k.Client) goed2k.TransferHandle {
	hash, err := f.hash()
	if err != nil {
		return goed2k.TransferHandle{}
	}
	return client.FindTransfer(hash)
}

// transferReleaseTimeout bounds the wait for goed2k to drain its disk queue. The
// client processes disk tasks on its tick loop, so a stopped client cannot
// release anything and must not block deletion forever.
const transferReleaseTimeout = 5 * time.Second

// diskBarrier is a goed2k disk task that runs once every task queued before it
// (including the transfer file release) has been processed.
type diskBarrier struct {
	released chan struct{}
}

func (b *diskBarrier) Transfer() *goed2k.Transfer {
	return nil
}

func (b *diskBarrier) Call() goed2k.AsyncOperationResult {
	close(b.released)
	return nil
}

// waitTransferReleased waits until the core's disk worker has passed a barrier
// queued after the transfer removal, i.e. the transfer file handle is closed.
func waitTransferReleased(client *goed2k.Client) {
	barrier := &diskBarrier{released: make(chan struct{})}
	client.Session().SubmitDiskTask(barrier)
	select {
	case <-barrier.released:
	case <-time.After(transferReleaseTimeout):
	}
}

func (f *Fetcher) Meta() *fetcher.FetcherMeta {
	return f.meta
}

func (f *Fetcher) Stats() *fetcher.Stats {
	handle := f.currentHandle()
	if !handle.IsValid() {
		return &fetcher.Stats{
			Runtime: &ped2k.StatsRuntime{
				Peers: make([]*base.PeerStats, 0),
			},
		}
	}
	status := handle.GetStatus()
	pieceMap := buildED2KPieceMap(handle.PieceSnapshots())
	mapReady := pieceMap != nil && status.State != goed2k.LoadingResumeData && status.State != goed2k.Verifying
	var snapshot any
	if mapReady {
		snapshot = &ped2k.StatsSnapshot{
			Upload:        status.Upload,
			TotalDone:     status.TotalDone,
			TotalReceived: status.TotalReceived,
			TotalWanted:   status.TotalWanted,
			PieceMap:      pieceMap.Clone(),
		}
	}
	// Resume loading and verification are transitional. A nil Snapshot retains
	// the last trusted completion bitset until goed2k publishes a stable map.
	return &fetcher.Stats{
		Snapshot: snapshot,
		Runtime: &ped2k.StatsRuntime{
			State:        string(status.State),
			Paused:       status.Paused,
			ActivePeers:  handle.ActiveConnections(),
			TotalPeers:   status.NumPeers,
			DownloadRate: status.DownloadRate,
			UploadRate:   status.UploadRate,
			Peers:        buildED2KPeers(handle.GetPeersInfo()),
		},
	}
}

func buildED2KPieceMap(snapshots []goed2k.PieceSnapshot) *base.PieceMap {
	if len(snapshots) == 0 {
		return nil
	}
	pieceMap := base.NewPieceMap(len(snapshots), goed2k.PieceSize)
	for _, snapshot := range snapshots {
		if snapshot.Index < 0 || snapshot.Index >= pieceMap.PieceCount() {
			continue
		}
		_ = pieceMap.Update(snapshot.Index, snapshot.State == goed2k.PieceSnapshotFinished)
	}
	return pieceMap
}

func buildED2KPeers(peerInfos []goed2k.PeerInfo) []*base.PeerStats {
	peers := make([]*base.PeerStats, 0, len(peerInfos))
	for _, peerInfo := range peerInfos {
		peers = append(peers, &base.PeerStats{
			Address:       peerInfo.Endpoint.String(),
			Client:        ed2kPeerClient(peerInfo),
			DownloadSpeed: int64(peerInfo.PayloadDownloadSpeed),
			UploadSpeed:   int64(peerInfo.PayloadUploadSpeed),
			PieceCount:    peerInfo.RemotePieces.Count(),
			Source:        peerInfo.SourceString(),
			Transport:     "tcp",
		})
	}
	return peers
}

func ed2kPeerClient(peerInfo goed2k.PeerInfo) string {
	return strings.TrimSpace(peerInfo.ModName + " " + peerInfo.StrModVersion)
}

func (f *Fetcher) Progress() fetcher.Progress {
	handle := f.currentHandle()
	if !handle.IsValid() {
		return fetcher.Progress{0}
	}
	return fetcher.Progress{handle.GetStatus().TotalReceived}
}

func (f *Fetcher) Wait() (err error) {
	defer func() { err = fetcher.WithCommonErrorCode(err) }()
	client, err := f.getClient()
	if err != nil {
		return err
	}

	hash, err := f.hash()
	if err != nil {
		return err
	}

	handle := f.currentHandle()
	if handle.IsValid() && handle.IsFinished() {
		return nil
	}

	progressCh, cancel := client.SubscribeTransferProgress()
	defer cancel()

	for {
		select {
		case <-f.waitCtx.Done():
			return nil
		case event, ok := <-progressCh:
			if !ok {
				return nil
			}
			for _, transfer := range event.Transfers {
				if transfer.Hash.Compare(hash) != 0 {
					continue
				}
				// Removal can happen during task deletion or client shutdown, both of
				// which should unblock Wait without treating it as a download failure.
				if transfer.Removed || transfer.State == goed2k.Finished {
					return nil
				}
			}
		}
	}
}

func (f *Fetcher) getClient() (*goed2k.Client, error) {
	if f.manager == nil {
		f.manager = &FetcherManager{}
	}
	return f.manager.initClient(f.config)
}

func (f *Fetcher) currentHandle() goed2k.TransferHandle {
	if f.handle.IsValid() {
		return f.handle
	}
	if f.manager == nil {
		return f.handle
	}
	client := f.manager.currentClient()
	if client == nil {
		return f.handle
	}
	hash, err := f.hash()
	if err != nil {
		return f.handle
	}
	handle := client.FindTransfer(hash)
	if handle.IsValid() {
		f.handle = handle
	}
	return f.handle
}

func (f *Fetcher) hash() (gprotocol.Hash, error) {
	if f.meta == nil || f.meta.Req == nil {
		return gprotocol.Invalid, errors.New("ed2k link is empty")
	}
	link, err := parseLink(f.meta.Req.URL)
	if err != nil {
		return gprotocol.Invalid, err
	}
	return link.Hash, nil
}

type FetcherManager struct {
	mu         sync.Mutex
	client     *goed2k.Client
	stateStore *clientStateStore
}

func (fm *FetcherManager) SetStateStore(store fetcher.ProtocolStateStore) {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	if fm.stateStore == nil {
		fm.stateStore = &clientStateStore{}
	}
	fm.stateStore.store = store
	if fm.client != nil {
		fm.client.SetStateStore(fm.stateStore)
	}
}

func (fm *FetcherManager) Name() string {
	return "ed2k"
}

func (fm *FetcherManager) Filters() []*fetcher.SchemeFilter {
	return []*fetcher.SchemeFilter{
		{
			Type:    fetcher.FilterTypeUrl,
			Pattern: "ED2K",
		},
	}
}

func (fm *FetcherManager) Build() fetcher.Fetcher {
	return &Fetcher{manager: fm}
}

func (fm *FetcherManager) ParseName(u string) string {
	link, err := parseLink(u)
	if err != nil {
		return ""
	}
	return link.StringValue
}

func (fm *FetcherManager) AutoRename() bool {
	return true
}

func (fm *FetcherManager) DefaultConfig() any {
	return &config{
		ListenPort: 0,
		UDPPort:    0,
		ServerAddr: defaultServerList,
		ServerMet:  defaultServerMet,
		NodesDat:   defaultNodesDat,
	}
}

func (fm *FetcherManager) Store(f fetcher.Fetcher) (any, error) {
	return nil, nil
}

func (fm *FetcherManager) Restore() (v any, f func(meta *fetcher.FetcherMeta, v any) fetcher.Fetcher) {
	return nil, func(meta *fetcher.FetcherMeta, v any) fetcher.Fetcher {
		return &Fetcher{
			manager: fm,
			meta:    meta,
		}
	}
}

func (fm *FetcherManager) Close() error {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	if fm.client != nil {
		fm.client.Close()
		fm.client = nil
	}
	return nil
}

func parseLink(raw string) (goed2k.EMuleLink, error) {
	link, err := goed2k.ParseEMuleLink(raw)
	if err != nil {
		return goed2k.EMuleLink{}, err
	}
	if link.Type != goed2k.LinkFile {
		return goed2k.EMuleLink{}, errors.New("unsupported ed2k link type")
	}
	return link, nil
}

func buildResource(link goed2k.EMuleLink) *base.Resource {
	return &base.Resource{
		Size:  link.NumberValue,
		Range: false,
		Hash:  link.Hash.String(),
		Files: []*base.FileInfo{
			{
				Name: link.StringValue,
				Size: link.NumberValue,
			},
		},
	}
}

func splitCommaList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func (fm *FetcherManager) getStateStoreLocked() *clientStateStore {
	if fm.stateStore == nil {
		fm.stateStore = &clientStateStore{}
	}
	return fm.stateStore
}

func (fm *FetcherManager) currentClient() *goed2k.Client {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	return fm.client
}

func (fm *FetcherManager) initClient(cfg *config) (*goed2k.Client, error) {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	if fm.client != nil {
		return fm.client, nil
	}
	if cfg == nil {
		cfg = fm.DefaultConfig().(*config)
	}

	settings := goed2k.NewSettings()
	settings.ListenPort = cfg.ListenPort
	settings.UDPPort = cfg.UDPPort
	settings.EnableDHT = true
	settings.EnableUPnP = true
	settings.ReconnectToServer = true

	client := goed2k.NewClient(settings)
	client.SetStateStore(fm.getStateStoreLocked())
	if err := client.LoadState(""); err != nil {
		return nil, err
	}
	if err := client.Start(); err != nil {
		return nil, err
	}
	fm.client = client
	// Bootstrap is best-effort: downloads can still proceed later even if
	// server list or DHT initialization fails during startup.
	bootstrapClient(client, cfg)
	return fm.client, nil
}

func bootstrapClient(client *goed2k.Client, cfg *config) {
	for _, serverAddr := range splitCommaList(cfg.ServerAddr) {
		go func(serverAddr string) {
			_ = client.Connect(serverAddr)
		}(serverAddr)
	}
	for _, source := range splitCommaList(cfg.ServerMet) {
		go func(source string) {
			_ = client.ConnectServerMet(source)
		}(source)
	}
	if cfg.NodesDat != "" {
		go func() {
			_ = client.LoadDHTNodesDat(cfg.NodesDat)
		}()
	}
}
