package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func sendTestFrame(t *testing.T, w io.Writer, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err = binary.Write(w, binary.NativeEndian, uint32(len(data))); err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write(data); err != nil {
		t.Fatal(err)
	}
}
func readTestFrame(t *testing.T, r io.Reader) []byte {
	t.Helper()
	var size uint32
	if err := binary.Read(r, binary.NativeEndian, &size); err != nil {
		t.Fatal(err)
	}
	if size > maxFrameBytes {
		t.Fatalf("oversize frame: %d", size)
	}
	buf := make([]byte, size)
	if _, err := io.ReadFull(r, buf); err != nil {
		t.Fatal(err)
	}
	return buf
}

// Released browser extensions send ping/create without hello or request IDs.
// The first response must belong to the first call, with no extra frames.
func TestLegacyNativeSession(t *testing.T) {
	var input, output bytes.Buffer
	sendTestFrame(t, &input, map[string]any{"method": "ping"})
	const task = "eyJyZXEiOnsidXJsIjoiaHR0cHM6Ly9leGFtcGxlLm9yZy9hIn19"
	sendTestFrame(t, &input, map[string]any{"method": "create", "params": task, "meta": map[string]bool{"silent": true}})
	handlers := map[string]func(*Message) (any, error){
		"ping": func(*Message) (any, error) { return true, nil },
		"create": func(msg *Message) (any, error) {
			if msg.ID != "" || msg.Meta["silent"] != true || string(msg.Params) != `"`+task+`"` {
				t.Fatal("unexpected legacy handoff")
			}
			return nil, nil
		},
	}
	if err := serve(io.NopCloser(&input), &output, handlers); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`{"code":0,"data":true}`, `{"code":0}`} {
		if got := string(readTestFrame(t, &output)); got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	}
	if output.Len() != 0 {
		t.Fatal("unexpected extra frame on a legacy connection")
	}
}

func TestConcurrentNativeRequests(t *testing.T) {
	input, client := io.Pipe()
	browser, output := io.Pipe()
	defer input.Close()
	defer browser.Close()
	ready := make(chan struct{})
	release := make(chan struct{})
	handlers := map[string]func(*Message) (any, error){
		"ping": func(*Message) (any, error) { return true, nil },
		"create": func(*Message) (any, error) {
			close(ready)
			select {
			case <-release:
			case <-time.After(time.Second * 5):
			}
			return nil, errors.New("declined")
		},
	}
	done := make(chan error, 1)
	go func() { done <- serve(input, output, handlers) }()
	sendTestFrame(t, client, map[string]any{"_id": "h", "method": "hello", "params": map[string]any{"protocolVersion": 2}})
	if got := string(readTestFrame(t, browser)); got != `{"_id":"h","code":0,"data":{"protocolVersion":2}}` {
		t.Fatalf("unexpected handshake: %s", got)
	}
	sendTestFrame(t, client, Message{ID: "first", Method: "create"})
	<-ready
	sendTestFrame(t, client, Message{ID: "second", Method: "ping"})
	if s := string(readTestFrame(t, browser)); s != `{"_id":"second","code":0,"data":true}` {
		t.Fatal(s)
	}
	close(release)
	if s := string(readTestFrame(t, browser)); s != `{"_id":"first","code":1,"message":"declined"}` {
		t.Fatal(s)
	}
	client.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestChunkedAndLegacyResponses(t *testing.T) {
	data := strings.Repeat("中文", 250000)
	response := Response{ID: "large", Data: map[string]any{"code": 0, "data": data}}
	var out bytes.Buffer
	writer := frameWriter{out: &out}
	if err := writer.reply(response, true); err != nil {
		t.Fatal(err)
	}
	var reconstructed bytes.Buffer
	for i := 0; out.Len() > 0; i++ {
		var frame struct {
			ID         string `json:"_id"`
			Type       string
			Seq, Total int
			Data       []byte
		}
		if err := json.Unmarshal(readTestFrame(t, &out), &frame); err != nil {
			t.Fatal(err)
		}
		if frame.ID != "large" || frame.Type != "chunk" || frame.Seq != i || frame.Total != 3 {
			t.Fatal("bad frame metadata")
		}
		reconstructed.Write(frame.Data)
	}
	want, _ := json.Marshal(response)
	if !bytes.Equal(want, reconstructed.Bytes()) {
		t.Fatal("response changed")
	}
	if err := writer.reply(response, false); err != nil {
		t.Fatal(err)
	}
	var failure Response
	json.Unmarshal(readTestFrame(t, &out), &failure)
	if failure.ID != "large" || failure.Code != 1 {
		t.Fatal(failure)
	}
	var in bytes.Buffer
	sendTestFrame(t, &in, Message{Method: "ping"})
	err := serve(io.NopCloser(&in), &out, map[string]func(*Message) (any, error){"ping": func(*Message) (any, error) { return true, nil }})
	if err != nil {
		t.Fatal(err)
	}
	if s := string(readTestFrame(t, &out)); s != `{"code":0,"data":true}` {
		t.Fatal(s)
	}
}

func TestAPIPath(t *testing.T) {
	for path, valid := range map[string]bool{"/api/v1/tasks?id=a&id=b": true, "https://unrelated.invalid": false, "/api/v1/%2e%2e/info": false, "/api/v1/a\\b": false} {
		if validAPIPath(path) != valid {
			t.Error(path)
		}
	}
}

func TestLargeV2Response(t *testing.T) {
	if testing.Short() {
		t.Skip("large native response")
	}
	// Stream to a pipe so the test never buffers all the base64 frames.
	in, out := io.Pipe()
	defer in.Close()
	const length = 64<<20 + 1
	go func() {
		w := frameWriter{out: out}
		err := w.reply(Response{ID: "big", Data: strings.Repeat("x", length)}, true)
		out.CloseWithError(err)
	}()
	const total = length/chunkBytes + 1
	size := 0
	for i := range total {
		var frame struct {
			ID         string `json:"_id"`
			Type       string
			Seq, Total int
			Data       []byte
		}
		if err := json.Unmarshal(readTestFrame(t, in), &frame); err != nil {
			t.Fatal(err)
		}
		if frame.ID != "big" || frame.Type != "chunk" || frame.Seq != i || frame.Total != total || len(frame.Data) > chunkBytes {
			t.Fatalf("bad metadata for chunk %d", i)
		}
		size += len(frame.Data)
	}
	if size != length+len(`{"_id":"big","code":0,"data":""}`) {
		t.Fatalf("reassembled size %d", size)
	}
	if _, err := in.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("unexpected end of response: %v", err)
	}
}

func TestTruncatedLargeRequest(t *testing.T) {
	var in bytes.Buffer
	if err := binary.Write(&in, binary.NativeEndian, ^uint32(0)); err != nil {
		t.Fatal(err)
	}
	in.WriteString("short")
	if err := serve(io.NopCloser(&in), io.Discard, nil); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected truncated frame, got %v", err)
	}
}

func TestDisconnectCancelsInFlightIPC(t *testing.T) {
	input, client := io.Pipe()
	defer input.Close()
	started := make(chan struct{})
	handlers := map[string]func(*Message) (any, error){
		"forward": func(m *Message) (any, error) {
			close(started)
			<-m.ctx.Done()
			return nil, m.ctx.Err()
		},
	}
	done := make(chan error, 1)
	go func() { done <- serve(input, io.Discard, handlers) }()
	sendTestFrame(t, client, map[string]any{"_id": "h", "method": "hello", "params": map[string]any{"protocolVersion": 2}})
	sendTestFrame(t, client, Message{ID: "request", Method: "forward"})
	<-started
	client.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("port close left a desktop request in flight")
	}
}
