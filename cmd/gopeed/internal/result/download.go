// Package result defines the download receipt shared by the CLI and its renderers.
package result

type Download struct {
	Status string `json:"status"`
	Files  []File `json:"files"`
}

type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}
