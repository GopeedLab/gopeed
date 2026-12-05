// Package result defines the download receipt shared by the CLI and its renderers.
package result

type Download struct {
	Directory string `json:"-"`
	Status    string `json:"status"`
	Files     []File `json:"files"`
}

type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// Progress describes one task in a download invocation. Only the CLI renderer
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
