package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCreatePanelStream(t *testing.T) {
	click := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var meta struct {
			ID     string `json:"_id"`
			Events bool
		}
		if err := json.Unmarshal([]byte(r.Header.Get("X-Gopeed-Host-Meta")), &meta); err != nil {
			t.Error(err)
			return
		}
		if !meta.Events || r.Header.Get("Accept") != panelMediaType || r.URL.Path != "/create" {
			t.Errorf("unexpected /create request, meta=%+v", meta)
			return
		}
		if meta.ID == "old" {
			return
		}
		w.Header().Set("Content-Type", panelMediaType)
		fmt.Fprintf(w, "{\"_id\":%q,\"code\":0}\n", meta.ID)
		w.(http.Flusher).Flush()
		select {
		case <-click:
		case <-r.Context().Done():
			return
		}
		for _, event := range []string{"changed", "changed", "returnToBrowser", "returnToBrowser"} {
			fmt.Fprintf(w, "{\"_id\":%q,\"type\":\"event\",\"event\":%q,\"data\":1}\n", meta.ID, event)
		}
	}))
	defer server.Close()
	original := desktopTransport
	desktopTransport = &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
	}}
	defer func() { desktopTransport.CloseIdleConnections(); desktopTransport = original }()
	left, right := net.Pipe()
	defer right.Close()
	right.SetDeadline(time.Now().Add(5 * time.Second))
	done := make(chan error, 1)
	go func() {
		done <- serve(left, left, map[string]func(*Message) (any, error){
			"create": func(m *Message) (any, error) { return desktopCreate(m, m.Params) },
			"ping":   func(*Message) (any, error) { return true, nil },
		})
	}()
	defer func() { right.Close(); <-done }()
	sendTestFrame(t, right, map[string]any{"_id": "h", "method": "hello", "params": map[string]int{"protocolVersion": 2}})
	readTestFrame(t, right)
	open := func(id string) {
		sendTestFrame(t, right, Message{ID: id, Method: "create", Meta: map[string]any{"events": true}, Params: json.RawMessage(`"task"`)})
		if got := string(readTestFrame(t, right)); got != fmt.Sprintf(`{"_id":%q,"code":0}`, id) {
			t.Fatal(got)
		}
	}
	// Every open panel must release its normal command slot immediately.
	for i := 0; i < maxConcurrent; i++ {
		open(fmt.Sprint(i))
	}
	sendTestFrame(t, right, Message{ID: "ping", Method: "ping"})
	if got := string(readTestFrame(t, right)); got != `{"_id":"ping","code":0,"data":true}` {
		t.Fatal(got)
	}
	open("old")
	if got := string(readTestFrame(t, right)); got != `{"_id":"old","type":"event","event":"closed"}` {
		t.Fatal(got)
	}
	close(click)
	count := map[string]int{}
	for i := 0; i < maxConcurrent*3; i++ {
		var e panelEvent
		if err := json.Unmarshal(readTestFrame(t, right), &e); err != nil {
			t.Fatal(err)
		}
		want := []string{"changed", "changed", "returnToBrowser"}
		if count[e.ID] >= len(want) || e.Event != want[count[e.ID]] || string(e.Data) != "1" {
			t.Fatal(e)
		}
		count[e.ID]++
	}
	if len(count) != maxConcurrent {
		t.Fatal(count)
	}
}

func TestPanelRejectsMismatchedOrMalformedEvents(t *testing.T) {
	for _, line := range []string{`{"_id":"unrelated","type":"event","event":"returnToBrowser"}`, `{"_id":"here","event":"returnToBrowser"}`, "broken"} {
		p := panelStream{lines: bufio.NewScanner(strings.NewReader(line))}
		var out bytes.Buffer
		if err := p.forward(&frameWriter{out: &out}, "here"); err != nil {
			t.Fatal(err)
		}
		if got := string(readTestFrame(t, &out)); got != `{"_id":"here","type":"event","event":"closed"}` {
			t.Fatal(got)
		}
	}
}

func TestShowMainWindow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Route string }
		if r.Method != "POST" || r.URL.Path != "/show" || json.NewDecoder(r.Body).Decode(&body) != nil || body.Route != "/tasks" {
			t.Errorf("unexpected show request: %s %+v", r.URL, body)
		}
	}))
	defer server.Close()
	original := desktopTransport
	desktopTransport = &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
	}}
	defer func() { desktopTransport.CloseIdleConnections(); desktopTransport = original }()
	if _, err := apiMap["show"](&Message{ctx: context.Background(), Params: json.RawMessage(`{"route":"/tasks"}`)}); err != nil {
		t.Fatal(err)
	}
}

func TestGetStoreExtensions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/store/extensions" {
			t.Errorf("unexpected store request: %s", r.URL)
		}
		fmt.Fprint(w, `{"items":[{"identity":"demo","manifest":{"scripts":[{"event":"onResolve"}]}}]}`)
	}))
	defer server.Close()
	original := desktopTransport
	desktopTransport = &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
	}}
	defer func() { desktopTransport.CloseIdleConnections(); desktopTransport = original }()
	got, err := apiMap["getStoreExtensions"](&Message{ctx: context.Background()})
	if err != nil || string(got.(json.RawMessage)) != `[{"identity":"demo","manifest":{"scripts":[{"event":"onResolve"}]}}]` {
		t.Fatal(got, err)
	}
}
