package rest

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/pkg/download"
	"github.com/GopeedLab/gopeed/pkg/rest/model"
)

func TestRenameTaskRenamesFileAndMetadata(t *testing.T) {
	doTest(func() {
		opts := createOpts.Clone()
		opts.Name = "rename-source.bin"
		done := make(chan struct{}, 1)
		Downloader.Listener(func(event *download.Event) {
			if event.Key == download.EventKeyDone && event.Task != nil {
				select {
				case done <- struct{}{}:
				default:
				}
			}
		})
		id := httpRequestCheckOk[string](http.MethodPost, "/api/v1/tasks", &model.CreateTask{Req: taskReq, Opts: opts})
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("task did not finish")
		}
		newName := "rename-target.bin"
		httpRequestCheckOk[any](http.MethodPost, "/api/v1/tasks/"+id+"/rename", &model.RenameTask{Name: newName})
		task := httpRequestCheckOk[*download.Task](http.MethodGet, "/api/v1/tasks/"+id, nil)
		if task.Name() != newName || task.Meta.Opts.Name != newName || task.Meta.Res.Files[0].Name != newName {
			t.Fatalf("task metadata not renamed: %+v", task.Meta)
		}
		newPath := filepath.Join(opts.Path, newName)
		if _, err := os.Stat(newPath); err != nil {
			t.Fatalf("renamed file missing: %v", err)
		}
		if _, err := os.Stat(filepath.Join(opts.Path, opts.Name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("old file still exists: %v", err)
		}
	})
}

func TestRenameTaskRejectsInvalidNamesConflictsAndMissingTasks(t *testing.T) {
	doTest(func() {
		opts := createOpts.Clone()
		opts.Name = "rename-invalid.bin"
		done := make(chan struct{}, 1)
		Downloader.Listener(func(event *download.Event) {
			if event.Key == download.EventKeyDone && event.Task != nil {
				select {
				case done <- struct{}{}:
				default:
				}
			}
		})
		id := httpRequestCheckOk[string](http.MethodPost, "/api/v1/tasks", &model.CreateTask{Req: taskReq, Opts: opts})
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("task did not finish")
		}
		code, result := httpRequest[any](http.MethodPost, "/api/v1/tasks/"+id+"/rename", &model.RenameTask{Name: "../escape"})
		if code == int(model.CodeOk) || result.Msg == "" {
			t.Fatalf("invalid name accepted: code=%d result=%+v", code, result)
		}
		if err := os.WriteFile(filepath.Join(opts.Path, "rename-taken.bin"), []byte("other"), 0o600); err != nil {
			t.Fatal(err)
		}
		code, result = httpRequest[any](http.MethodPost, "/api/v1/tasks/"+id+"/rename", &model.RenameTask{Name: "rename-taken.bin"})
		if code == int(model.CodeOk) || result.Msg == "" {
			t.Fatalf("conflict accepted: code=%d result=%+v", code, result)
		}
		code, _ = httpRequest[any](http.MethodPost, "/api/v1/tasks/missing/rename", &model.RenameTask{Name: "x.bin"})
		checkCode(code, model.CodeTaskNotFound)
	})
}
