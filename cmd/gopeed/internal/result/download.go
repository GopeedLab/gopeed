package result

type Download struct {
	Directory string `json:"-"`
	Status    string `json:"status"`
	Files     []File `json:"files"`
}

type File struct {
	// RelativePath uses slash separators for files under the requested output directory.
	RelativePath string `json:"relativePath,omitempty"`
	Path         string `json:"path"`
	Size         int64  `json:"size"`
}

// Progress describes one task in a download invocation. Only the printer
// decides how to present these snapshots.
type Progress struct {
	TaskID, Name             string
	TaskCount                int
	State                    ProgressState
	Downloaded, Total, Speed int64
}

type ProgressState string

const (
	Running   ProgressState = "running"
	Completed ProgressState = "completed"
	Failed    ProgressState = "failed"
)
