package download

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/GopeedLab/gopeed/internal/controller"
	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/internal/production"
	"github.com/GopeedLab/gopeed/internal/protocol/bt"
	"github.com/GopeedLab/gopeed/internal/protocol/ed2k"
	"github.com/GopeedLab/gopeed/internal/protocol/ftp"
	"github.com/GopeedLab/gopeed/internal/protocol/hls"
	"github.com/GopeedLab/gopeed/internal/protocol/http"
	"github.com/GopeedLab/gopeed/pkg/base"
	enginewebview "github.com/GopeedLab/gopeed/pkg/download/engine/webview"
	"github.com/GopeedLab/gopeed/pkg/util"
	gonanoid "github.com/matoous/go-nanoid/v2"
)

type ResolveResult struct {
	ID  string         `json:"id"`
	Res *base.Resource `json:"res"`
	// SuggestedDownloadDir is the category directory the created task would be
	// routed to. It is only set when auto categorize is enabled, the resource is
	// a single file, a category matches and its directory passes the white list
	// check. It is a hint for the ui, the create call decides the final path.
	SuggestedDownloadDir string `json:"suggestedDownloadDir,omitempty"`
}

// TaskGroup stores the directory shared by independently scheduled tasks.
type TaskGroup struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Path      string    `json:"path"`
	CreatedAt time.Time `json:"createdAt"`
}

// CreateTaskBatchResult is shared by ordinary and grouped batches.
type CreateTaskBatchResult struct {
	TaskIDs  []string `json:"taskIds"`
	ParentID string   `json:"parentId,omitempty"`
}

// taskLifetime is shared with preparation candidates. Its mutex serializes
// physical starts and persistence with deletion; the tombstone also invalidates
// work that is currently outside that mutex (for example Resolve).
type taskLifetime struct {
	mu      sync.Mutex
	deleted atomic.Bool
	// Close can make a fetcher unusable even when a later deletion step fails.
	restoreFetcher atomic.Bool
}

// Task represents a download unit.
// Options flow path:
// REST Request (model.CreateTask/ResolveTask) -> pkg/download Downloader -> Task.Meta.Opts (base.Options) -> Fetcher.Resolve/Start (e.g. internal/protocol/http/fetcher.go)
type Task struct {
	ID       string               `json:"id"`
	Protocol string               `json:"protocol"`
	Meta     *fetcher.FetcherMeta `json:"meta"`
	// ParentID identifies the independently stored group.
	ParentID string      `json:"parentId,omitempty"`
	Status   base.Status `json:"status"`
	// Error records the most recent failed download attempt.
	Error     *TaskError `json:"error,omitempty"`
	Uploading bool       `json:"uploading"`
	Progress  *Progress  `json:"progress"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
	// DoneAt is the time when the task completed; nil if it has never
	// finished. A done task never leaves the done state, so the value is
	// written once and kept.
	DoneAt *time.Time `json:"doneAt"`
	// NeedsPreparation marks a task that has not run its first preparation
	// yet. The preparation decides the download directory of the task and
	// resolves the duplicate name in it. It runs once, after the resource is
	// resolved, and the flag is cleared afterwards, so a queued, paused or
	// retried task is still prepared while a prepared task is never
	// classified or renamed again. A task stored before this flag existed
	// does not have it and keeps its directory and name.
	NeedsPreparation bool `json:"needsPreparation,omitempty"`

	group      *TaskGroup
	knownEmpty bool // HTTP length confirmed as zero before the fetcher is restored.

	producer         production.Source
	producerReceived int64

	fetcherManager    fetcher.FetcherManager
	fetcher           fetcher.Fetcher
	timer             *util.Timer
	statusLock        *sync.Mutex
	lock              *sync.Mutex
	statsLock         *sync.Mutex
	statsLoaded       bool
	stats             *fetcher.Stats
	statsSnapshot     json.RawMessage
	blobRefLock       *sync.Mutex
	blobURL           string
	runGeneration     uint64
	lifetime          *taskLifetime
	speedArr          []speedSample
	uploadSpeedArr    []speedSample
	downloadSampledAt time.Time
	uploadSampledAt   time.Time
	receivedBytes     int64

	// resolving is the fetcher whose Resolve is running under lock. Guarded by
	// statusLock, so a pause can abort the Resolve without taking lock first.
	resolving fetcher.Fetcher
	// cancelLoad ends the metadata wait of a start. Guarded by statusLock.
	cancelLoad context.CancelFunc
}

// TaskRuntimeStatus is the lightweight, frequently refreshed view of a task.
// It intentionally excludes request, resource and option metadata returned by
// Task so detail pages can poll progress without repeatedly transferring the
// full task object.
type TaskRuntimeStatus struct {
	// Also used by MCP task summaries while the task is running.
	Uploading       bool                `json:"-"`
	UpdatedAt       time.Time           `json:"-"`
	Status          base.Status         `json:"status"`
	Used            int64               `json:"used"`
	Speed           int64               `json:"speed"`
	Downloaded      int64               `json:"downloaded"`
	Total           int64               `json:"total"`
	UploadSpeed     int64               `json:"uploadSpeed"`
	Uploaded        int64               `json:"uploaded"`
	ExtractStatus   ExtractStatus       `json:"extractStatus"`
	ExtractProgress int                 `json:"extractProgress"`
	Files           []FileRuntimeStatus `json:"files"`
}

// FileRuntimeStatus maps one value returned by fetcher.Progress to its
// original resource index. Fetchers return progress in SelectFiles order.
type FileRuntimeStatus struct {
	Index      int   `json:"index"`
	Size       int64 `json:"size"`
	Downloaded int64 `json:"downloaded"`
}

func NewTask() *Task {
	id, err := gonanoid.New()
	if err != nil {
		panic(err)
	}
	return &Task{
		ID:        id,
		lifetime:  &taskLifetime{},
		Status:    base.DownloadStatusReady,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

// Name returns the display name of the task.
func (t *Task) Name() string {
	// Custom name first
	if t.Meta.Opts.Name != "" {
		return t.Meta.Opts.Name
	}

	// Task is not resolved, parse the name from the URL
	if t.Meta.Res == nil {
		fallbackName := "unknown"
		if t.fetcherManager == nil {
			return fallbackName
		}
		parseName := t.fetcherManager.ParseName(t.Meta.Req.URL)
		if parseName == "" {
			return fallbackName
		}
		return parseName
	}

	// Task is a folder
	if t.Meta.Res.Name != "" {
		return t.Meta.Res.Name
	}

	// Get the name of the first file
	return t.Meta.Res.Files[0].Name
}

func (t *Task) hasSizeHint() bool {
	return t.Protocol == "http" && t.Status != base.DownloadStatusDone &&
		t.Meta != nil && t.Meta.Opts != nil && t.Meta.Opts.Size > 0
}

func (t *Task) hasConfirmedEmptyResponse() bool {
	f, ok := t.fetcher.(*http.Fetcher)
	if !ok {
		return false
	}
	res, known := f.ResourceSnapshot()
	return known && res.Size == 0
}

// displayMeta returns a view for both task JSON and runtime polling. Never
// synthesize a resource for an unresolved task or change the stored option.
func (t *Task) displayMeta() (*fetcher.FetcherMeta, int64) {
	if t.Meta == nil {
		return nil, 0
	}
	if !t.hasSizeHint() {
		if t.Meta.Res == nil {
			return t.Meta, 0
		}
		return t.Meta, t.Meta.Res.Size
	}
	total := t.Meta.Opts.Size
	if t.Progress != nil {
		total = max(total, t.Progress.Downloaded)
	}
	if t.Meta.Res == nil {
		return t.Meta, total
	}
	meta := *t.Meta
	if f, ok := t.fetcher.(*http.Fetcher); ok {
		res, known := f.ResourceSnapshot()
		if res == nil {
			return t.Meta, total
		}
		meta.Res = res
		if known {
			return &meta, res.Size
		}
	} else {
		if meta.Res.Size > 0 || t.knownEmpty {
			return t.Meta, meta.Res.Size
		}
		res := *meta.Res
		if len(res.Files) == 1 && res.Files[0] != nil {
			file := *res.Files[0]
			res.Files = []*base.FileInfo{&file}
		}
		meta.Res = &res
	}
	meta.Res.Size = total
	if len(meta.Res.Files) == 1 && meta.Res.Files[0] != nil {
		meta.Res.Files[0].Size = total
	}
	return &meta, total
}

// taskJSON bypasses the API projection when cloning and persisting a task.
type taskJSON Task

func (t *Task) MarshalJSON() ([]byte, error) {
	if t.statusLock != nil {
		t.statusLock.Lock()
		defer t.statusLock.Unlock()
	}
	meta, _ := t.displayMeta()
	jsonTask := struct {
		*taskJSON
		Meta  *fetcher.FetcherMeta `json:"meta"`
		Name  string               `json:"name"`
		Group *TaskGroup           `json:"group,omitempty"`
	}{
		(*taskJSON)(t),
		meta,
		t.Name(),
		t.group,
	}
	return json.Marshal(jsonTask)
}

func (t *Task) updateStatus(status base.Status) {
	t.UpdatedAt = time.Now()
	t.Status = status
	// A done task never leaves the done state, so there is no branch to clear
	// DoneAt on other transitions.
	if status == base.DownloadStatusDone {
		doneAt := time.Now()
		t.DoneAt = &doneAt
	}
}

func (t *Task) fail(err error) {
	t.updateStatus(base.DownloadStatusError)
	t.Error = newTaskError(err)
}

// TaskError stores a stable code and the original error text.
type TaskError struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

func newTaskError(err error) *TaskError {
	if err == nil {
		return nil
	}

	failure := &TaskError{Code: fetcher.ErrorCodeUnknown, Detail: err.Error()}
	var coded fetcher.CodedError
	if errors.As(err, &coded) {
		if code := coded.TaskErrorCode(); code != "" {
			failure.Code = code
		}
	}
	return failure
}

func (t *Task) clone() *Task {
	if t.statusLock != nil {
		t.statusLock.Lock()
		defer t.statusLock.Unlock()
	}
	return t.cloneLocked()
}

// cloneLocked copies the persisted fields when the caller holds statusLock.
func (t *Task) cloneLocked() *Task {
	return (*Task)(util.DeepClone((*taskJSON)(t)))
}

func (t *Task) updateSpeed(downloaded int64, usedTime float64) int64 {
	return calcSpeed(&t.speedArr, downloaded, usedTime)
}

func (t *Task) updateUploadSpeed(downloaded int64, usedTime float64) int64 {
	return calcSpeed(&t.uploadSpeedArr, downloaded, usedTime)
}

type speedSample struct {
	bytes   int64
	seconds float64
}

func sampleSeconds(lastSample *time.Time, now time.Time) float64 {
	previous := *lastSample
	*lastSample = now
	if previous.IsZero() {
		return 0
	}
	return now.Sub(previous).Seconds()
}

func calcSpeed(speedArr *[]speedSample, downloaded int64, usedTime float64) int64 {
	if usedTime <= 0 {
		return 0
	}
	if downloaded < 0 {
		*speedArr = (*speedArr)[:0]
		return 0
	}

	*speedArr = append(*speedArr, speedSample{bytes: downloaded, seconds: usedTime})
	var total int64
	var elapsed float64
	first := len(*speedArr)
	for first > 0 && elapsed < 5 {
		first--
		sample := (*speedArr)[first]
		total += sample.bytes
		elapsed += sample.seconds
	}
	*speedArr = (*speedArr)[first:]
	return int64(float64(total) / elapsed)
}

type TaskFilter struct {
	IDs         []string
	Statuses    []base.Status
	NotStatuses []base.Status
}

func (f *TaskFilter) IsEmpty() bool {
	return len(f.IDs) == 0 && len(f.Statuses) == 0 && len(f.NotStatuses) == 0
}

type DownloaderConfig struct {
	Controller    *controller.Controller
	FetchManagers []fetcher.FetcherManager

	// ExtensionEventTimeout bounds one script load and its awaited event handler.
	// Zero uses one minute. Embedders may increase it for long-running handlers.
	ExtensionEventTimeout time.Duration
	RefreshInterval       int // RefreshInterval time duration to refresh task progress(ms)
	Storage               Storage
	StorageDir            string
	TempDir               string
	WhiteDownloadDirs     []string
	WebViewProvider       enginewebview.Provider

	ProductionMode bool

	*base.DownloaderStoreConfig
}

func (cfg *DownloaderConfig) Init() *DownloaderConfig {
	if cfg.Controller == nil {
		cfg.Controller = controller.NewController()
	}
	if len(cfg.FetchManagers) == 0 {
		cfg.FetchManagers = []fetcher.FetcherManager{
			// FTP matches by URL scheme only. It comes before the managers that
			// match by file extension, so ftp://host/x.torrent or x.m3u8 is
			// downloaded as a file over FTP.
			new(ftp.FetcherManager),
			new(hls.FetcherManager),
			new(http.FetcherManager),
			new(bt.FetcherManager),
			new(ed2k.FetcherManager),
		}
	}
	if cfg.ExtensionEventTimeout <= 0 {
		cfg.ExtensionEventTimeout = time.Minute
	}
	if cfg.RefreshInterval == 0 {
		cfg.RefreshInterval = 350
	}
	if cfg.Storage == nil {
		cfg.Storage = NewMemStorage()
	}
	return cfg
}
