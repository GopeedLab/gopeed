package rest

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/download"
	"github.com/GopeedLab/gopeed/pkg/rest/model"
)

func TestFinishTaskEndpoint(t *testing.T) {
	doTest(func() {
		var wg sync.WaitGroup
		wg.Add(1)
		Downloader.Listener(func(event *download.Event) {
			if event.Key == download.EventKeyFinally {
				wg.Done()
			}
		})

		taskID := httpRequestCheckOk[string](http.MethodPost, "/api/v1/tasks", createReq)
		wg.Wait()

		code, body := httpRequest[any](http.MethodPut, "/api/v1/tasks/"+taskID+"/finish", nil)
		if code != int(model.CodeError) || !strings.Contains(body.Msg, "unsupported operation") {
			t.Fatalf("finish unsupported protocol = code %d, msg %q", code, body.Msg)
		}
		task := httpRequestCheckOk[*download.Task](http.MethodGet, "/api/v1/tasks/"+taskID, nil)
		if task.Status != base.DownloadStatusDone || task.Uploading {
			t.Fatalf("unsupported finish changed task: status %s, uploading %t", task.Status, task.Uploading)
		}

		code, _ = httpRequest[any](http.MethodPut, "/api/v1/tasks/missing/finish", nil)
		checkCode(code, model.CodeTaskNotFound)
	})
}
