package download

import (
	"testing"

	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/pkg/base"
)

func TestTaskNameEdgeCasesDoNotPanic(t *testing.T) {
	tests := []struct {
		name string
		task *Task
		want string
	}{
		{
			name: "nil meta",
			task: &Task{},
			want: "unknown",
		},
		{
			name: "nil opts and nil resource",
			task: &Task{Meta: &fetcher.FetcherMeta{}},
			want: "unknown",
		},
		{
			name: "custom opts name without resolved files",
			task: &Task{Meta: &fetcher.FetcherMeta{Opts: &base.Options{Name: "custom.zip"}, Res: &base.Resource{}}},
			want: "custom.zip",
		},
		{
			name: "empty resource without files or folder name",
			task: &Task{Meta: &fetcher.FetcherMeta{Opts: &base.Options{}, Res: &base.Resource{}}},
			want: "unknown",
		},
		{
			name: "nil and empty entries before first file name",
			task: &Task{Meta: &fetcher.FetcherMeta{
				Opts: &base.Options{},
				Res:  &base.Resource{Files: []*base.FileInfo{nil, {Name: ""}, {Name: "first.txt"}}},
			}},
			want: "first.txt",
		},
		{
			name: "folder name with no files",
			task: &Task{Meta: &fetcher.FetcherMeta{Opts: &base.Options{}, Res: &base.Resource{Name: "my-folder"}}},
			want: "my-folder",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("Task.Name() panicked: %v", r)
				}
			}()
			if got := tt.task.Name(); got != tt.want {
				t.Fatalf("Task.Name() = %q, want %q", got, tt.want)
			}
		})
	}
}
