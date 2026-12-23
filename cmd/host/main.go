package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/pkg/browser"
)

type Message struct {
	ctx    context.Context
	ID     string          `json:"_id,omitempty"`
	Method string          `json:"method"`
	Meta   map[string]any  `json:"meta"`
	Params json.RawMessage `json:"params"`
}

type Response struct {
	ID      string `json:"_id,omitempty"`
	Code    int    `json:"code"`
	Data    any    `json:"data,omitempty"`
	Message string `json:"message,omitempty"`
}

func check(ctx context.Context) (data bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	conn, err := Dial(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	return true, nil
}

var wakeupMu sync.Mutex

func wakeup(ctx context.Context, hidden bool) error {
	wakeupMu.Lock()
	defer wakeupMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	running, _ := check(ctx)
	if running {
		return nil
	}

	uri := "gopeed:"
	if hidden {
		uri = uri + "?hidden=true"
	}
	if err := browser.OpenURL(uri); err != nil {
		return err
	}

	for i := 0; i < 10; i++ {
		if ok, _ := check(ctx); ok {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return fmt.Errorf("start gopeed failed")
}

var errForwardUnavailable = errors.New("desktop forward unavailable")

var desktopTransport = &http.Transport{
	DialContext:     func(ctx context.Context, network, addr string) (net.Conn, error) { return Dial(ctx) },
	IdleConnTimeout: 30 * time.Second,
}

// postToFlutter sends a POST request to the desktop IPC socket.
func postToFlutter(ctx context.Context, path string, body []byte, headers map[string]string, timeout time.Duration) (*http.Response, error) {
	client := &http.Client{Transport: desktopTransport, Timeout: timeout}
	req, err := http.NewRequestWithContext(ctx, "POST", "http://127.0.0.1"+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return client.Do(req)
}

var apiMap = map[string]func(message *Message) (data any, err error){
	"ping": func(message *Message) (data any, err error) {
		return check(message.ctx)
	},
	"wakeup": func(message *Message) (data any, err error) {
		silent := false
		if v, ok := message.Meta["silent"]; ok {
			silent, _ = v.(bool)
		}
		err = wakeup(message.ctx, silent)
		return
	},
	"getStoreExtensions": func(message *Message) (any, error) {
		resp, err := postToFlutter(message.ctx, "/store/extensions", []byte("{}"), nil, 5*time.Second)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("desktop store: %s", resp.Status)
		}
		var result struct {
			Items json.RawMessage `json:"items"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil || len(result.Items) == 0 {
			return nil, fmt.Errorf("invalid store response")
		}
		return result.Items, nil
	},
	// Show an existing desktop window via IPC only. Unlike wakeup, this
	// user-facing action must never launch a URL scheme handler.
	"show": func(message *Message) (any, error) {
		resp, err := postToFlutter(message.ctx, "/show", message.Params, nil, 5*time.Second)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("desktop show: %s", resp.Status)
		}
		return nil, nil
	},
	"create": func(message *Message) (data any, err error) {
		buf, err := message.Params.MarshalJSON()
		if err != nil {
			return
		}

		// Task creation owns its presentation: silent requests stay in the
		// background, while non-silent requests open a dedicated create window.
		// Always bootstrap the main process hidden so it never flashes first.
		if err := wakeup(message.ctx, true); err != nil {
			return nil, err
		}

		return desktopCreate(message, buf)
	},
	"forward": func(message *Message) (data any, err error) {
		var request struct {
			Path   string `json:"path"`
			Method string `json:"method"`
		}
		if err := json.Unmarshal(message.Params, &request); err != nil {
			return nil, err
		}
		if message.ID != "" && !validAPIPath(request.Path) {
			return nil, fmt.Errorf("invalid Gopeed API path")
		}
		timeout := time.Minute
		if request.Path == "/api/v1/resolve" && request.Method == "POST" {
			timeout = 5*time.Minute + 5*time.Second
		}
		resp, err := postToFlutter(message.ctx, "/forward", message.Params, nil, timeout)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			if resp.StatusCode == http.StatusNotFound {
				return nil, errForwardUnavailable
			}
			return nil, fmt.Errorf("desktop forward: %s", resp.Status)
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, err
		}
		var result struct {
			Code *int `json:"code"`
		}
		if err := json.Unmarshal(body, &result); err != nil || result.Code == nil {
			return nil, fmt.Errorf("invalid desktop API result")
		}
		return json.RawMessage(body), nil
	},
}

func validAPIPath(raw string) bool {
	uri, err := url.ParseRequestURI(raw)
	if err != nil || !strings.HasPrefix(raw, "/api/v1/") || !strings.HasPrefix(uri.Path, "/api/v1/") || strings.ContainsAny(uri.Path, "\\#") {
		return false
	}
	for _, segment := range strings.Split(uri.Path, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

func main() {
	if err := serve(os.Stdin, os.Stdout, apiMap); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
