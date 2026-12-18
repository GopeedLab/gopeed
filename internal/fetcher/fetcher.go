package fetcher

import (
	"context"
	"path"
	"strings"

	"github.com/GopeedLab/gopeed/internal/controller"
	"github.com/GopeedLab/gopeed/pkg/base"
)

// MetadataLoader is implemented by fetchers that may have to wait without limit
// for remote metadata before an already resolved task can start. Cancelling ctx
// ends the wait and leaves the fetcher usable.
type MetadataLoader interface {
	LoadMetadata(ctx context.Context) error
}

// Fetcher defines the interface for a download protocol.
// Each download task will have a corresponding Fetcher instance for the management of the download task
type Fetcher interface {
	Setup(ctl *controller.Controller)
	Resolve(req *base.Request) error
	Start() error
	// Patch modifies task-specific data based on the protocol.
	// For HTTP: can modify Request info (URL, headers, etc.)
	// For BT: can modify SelectFiles (via opts.SelectFiles)
	Patch(req *base.Request, opts *base.Options) error
	Pause() error
	Close() error

	// Stats returns both the durable protocol snapshot and transient runtime
	// telemetry. Downloader persists Snapshot and keeps Runtime in memory only.
	Stats() *Stats
	// Meta returns the meta information of the download.
	Meta() *FetcherMeta
	// Progress returns the progress of the download.
	Progress() Progress
	// Wait for the download to complete, this method will block until the download is done.
	Wait() error
}

// Stats separates protocol information that remains meaningful after a task
// stops from telemetry that is valid only while the fetcher is active.
// Protocols own both payload schemas; Downloader treats them as opaque values.
type Stats struct {
	Snapshot any `json:"snapshot"`
	Runtime  any `json:"runtime"`
}

type Uploader interface {
	Upload() error
	UploadedBytes() int64
	WaitUpload() error
}

type DownloadCounter interface {
	ReceivedBytes() int64
}

// PathValidator is an optional interface for fetchers that can validate target
// file and directory paths against the download directory before task creation.
type PathValidator interface {
	ValidatePath(downloadDir string) error
}

// FetcherMeta defines the meta information of a fetcher.
type FetcherMeta struct {
	Req  *base.Request  `json:"req"`
	Res  *base.Resource `json:"res"`
	Opts *base.Options  `json:"opts"`
	// StageDir is the per-task directory that holds incomplete download files.
	// It is empty when the task writes directly into Opts.Path.
	StageDir string `json:"stageDir,omitempty"`
	// StageSuffix is appended to every staged file name until completion.
	StageSuffix string `json:"stageSuffix,omitempty"`
}

// Staged reports whether the task writes into an incomplete staging directory.
func (m *FetcherMeta) Staged() bool {
	return m != nil && m.StageDir != ""
}

// WriteRoot returns the directory the task tree is written into while the
// download is incomplete. Staged tasks use StageDir instead of Opts.Path.
func (m *FetcherMeta) WriteRoot() string {
	if m == nil {
		return ""
	}
	if m.Staged() {
		return m.StageDir
	}
	if m.Opts == nil {
		return ""
	}
	return m.Opts.Path
}

// WriteSingleFilepath returns the path a single file resource is written to
// while the download is incomplete. Completed tasks and tasks without staging
// write to SingleFilepath.
func (m *FetcherMeta) WriteSingleFilepath() string {
	if !m.Staged() {
		return m.SingleFilepath()
	}
	file := m.Res.Files[0]
	fileName := file.Name
	if m.Opts.Name != "" {
		fileName = m.Opts.Name
	}
	return path.Join(m.StageDir, file.Path, fileName+m.StageSuffix)
}

// WriteFolderFilepath returns the path a file inside a folder resource is
// written to while the download is incomplete.
func (m *FetcherMeta) WriteFolderFilepath(filePath, name string) string {
	folder := ""
	if m.Opts != nil && m.Opts.Name != "" {
		folder = m.Opts.Name
	} else if m.Res != nil {
		folder = m.Res.Name
	}
	if m.Staged() {
		return path.Join(m.StageDir, folder, filePath, name+m.StageSuffix)
	}
	return path.Join(m.Opts.Path, folder, filePath, name)
}

// FolderPath return the folder path of the meta info.
func (m *FetcherMeta) FolderPath() string {
	// check if rename folder
	folder := m.Res.Name
	if m.Opts.Name != "" {
		folder = m.Opts.Name
	}
	return path.Join(m.Opts.Path, folder)
}

// SingleFilepath return the single file path of the meta info.
func (m *FetcherMeta) SingleFilepath() string {
	// check if rename file
	file := m.Res.Files[0]
	fileName := file.Name
	if m.Opts.Name != "" {
		fileName = m.Opts.Name
	}
	return path.Join(m.Opts.Path, file.Path, fileName)
}

// RootDirPath return the root dir path of the task file.
func (m *FetcherMeta) RootDirPath() string {
	if m.Res.Name != "" {
		return m.FolderPath()
	} else {
		return m.Opts.Path
	}
}

type FilterType int

const (
	// FilterTypeUrl url type, pattern is the scheme, e.g. http://github.com -> http
	FilterTypeUrl FilterType = iota
	// FilterTypeFile file type, pattern is the file extension name, e.g. test.torrent -> torrent
	FilterTypeFile
	// FilterTypeBase64 base64 data type, pattern is the data mime type, e.g. data:application/x-bittorrent;base64 -> application/x-bittorrent
	FilterTypeBase64
)

type SchemeFilter struct {
	Type    FilterType
	Pattern string
}

func (s *SchemeFilter) Match(uri string) bool {
	uriUpper := strings.ToUpper(uri)
	patternUpper := strings.ToUpper(s.Pattern)
	switch s.Type {
	case FilterTypeUrl:
		return strings.HasPrefix(uriUpper, patternUpper+":")
	case FilterTypeFile:
		// Strip query and fragment before matching so URLs like
		// https://example.com/video.m3u8?sign=abc still route by extension.
		clean := uri
		if idx := strings.IndexAny(clean, "?#"); idx >= 0 {
			clean = clean[:idx]
		}
		return strings.HasSuffix(strings.ToUpper(clean), "."+patternUpper)
	case FilterTypeBase64:
		return strings.HasPrefix(uriUpper, "DATA:"+patternUpper+";BASE64,")
	}
	return false
}

// FetcherManager manage and control the fetcher
type FetcherManager interface {
	// Name return the name of the protocol.
	Name() string
	// Filters registers the supported schemes.
	Filters() []*SchemeFilter
	// Build returns a new fetcher.
	Build() Fetcher
	// ParseName name displayed when the task is not yet resolved, parsed from the request URL
	ParseName(u string) string
	// AutoRename returns whether the fetcher need renaming the download file when has the same name file.
	AutoRename() bool

	// DefaultConfig returns the default configuration of the protocol.
	DefaultConfig() any
	// Store fetcher
	Store(fetcher Fetcher) (any, error)
	// Restore fetcher
	Restore() (v any, f func(meta *FetcherMeta, v any) Fetcher)
	// Close the fetcher manager, release resources.
	Close() error
}

// StatefulFetcherManager is an optional extension for protocols that keep
// shared client state outside individual task fetchers.
type StatefulFetcherManager interface {
	SetStateStore(store ProtocolStateStore)
}

// ProtocolStateStore persists shared protocol state for a fetcher manager.
// Downloader provides the concrete storage backend, while the protocol decides
// when state should be loaded or flushed.
type ProtocolStateStore interface {
	Load(v any) (bool, error)
	Save(v any) error
	Delete() error
}

type DefaultFetcher struct {
	Ctl    *controller.Controller
	Meta   *FetcherMeta
	DoneCh chan error
}

func (f *DefaultFetcher) Setup(ctl *controller.Controller) (err error) {
	f.Ctl = ctl
	f.DoneCh = make(chan error, 1)
	return
}

func (f *DefaultFetcher) Wait() (err error) {
	return <-f.DoneCh
}

// Progress is a map of the progress of each file in the torrent.
type Progress []int64

// TotalDownloaded returns the total downloaded bytes.
func (p Progress) TotalDownloaded() int64 {
	total := int64(0)
	for _, d := range p {
		total += d
	}
	return total
}
