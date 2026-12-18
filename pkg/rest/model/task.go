package model

import "github.com/GopeedLab/gopeed/pkg/base"

type ResolveTask = base.ResolveTask

type PatchTask struct {
	Req  *base.Request `json:"req"`
	Opts *base.Options `json:"opts"`
}

type RenameTask struct {
	Name string `json:"name"`
}

type CreateTask struct {
	Rid string `json:"rid"`

	Req  *base.Request `json:"req"`
	Opts *base.Options `json:"opts"`
}
