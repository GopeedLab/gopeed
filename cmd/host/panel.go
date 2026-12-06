package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"time"
)

const panelMediaType = "application/x-ndjson"
const panelLifetime = 30 * time.Minute

// A native host process serves one browser Port.
var panelSlots = make(chan struct{}, 64)

type panelStream struct {
	lines *bufio.Scanner
	close func()
}

type panelEvent struct {
	ID    string          `json:"_id"`
	Type  string          `json:"type"`
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data,omitempty"`
}

func desktopCreate(msg *Message, body []byte) (any, error) {
	meta := make(map[string]any, len(msg.Meta)+1)
	for k, v := range msg.Meta {
		if k != "_id" && k != "events" {
			meta[k] = v
		}
	}
	if msg.ID != "" {
		meta["_id"] = msg.ID
	}
	requested := msg.ID != "" && msg.Meta["events"] == true && msg.Meta["silent"] != true
	streaming := false
	if requested {
		select {
		case panelSlots <- struct{}{}:
			streaming = true
			meta["events"] = true
		default:
			// Still open the ordinary create panel.
		}
	}
	ctx, cancel := context.WithCancel(msg.ctx)
	release := func() {
		cancel()
		if streaming {
			<-panelSlots
		}
	}
	transferred := false
	defer func() {
		if !transferred {
			release()
		}
	}()
	headers := make(map[string]string)
	if len(meta) > 0 {
		b, err := json.Marshal(meta)
		if err != nil {
			return nil, err
		}
		headers["X-Gopeed-Host-Meta"] = string(b)
	}
	if streaming {
		headers["Accept"] = panelMediaType
	}
	// Bound only the initial handoff. Waiting for a user has a separate deadline.
	deadline := time.AfterFunc(10*time.Second, cancel)
	defer deadline.Stop()
	resp, err := postToFlutter(ctx, "/create", body, headers, 0)
	if err != nil {
		return nil, err
	}
	defer func() {
		if !transferred {
			resp.Body.Close()
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("desktop create: %s", resp.Status)
	}
	media, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if !streaming || media != panelMediaType {
		if requested {
			// A plain HTTP success means an older desktop accepted the task.
			return &panelStream{close: func() {}}, nil
		}
		return nil, nil
	}

	lines := bufio.NewScanner(resp.Body)
	lines.Buffer(make([]byte, 4096), maxFrameBytes)
	var ack struct {
		ID      string `json:"_id"`
		Code    *int   `json:"code"`
		Message string `json:"message"`
	}
	if !lines.Scan() || json.Unmarshal(lines.Bytes(), &ack) != nil || ack.ID != msg.ID || ack.Code == nil {
		return nil, errors.New("invalid desktop create acknowledgement")
	}
	if *ack.Code != 0 {
		return nil, fmt.Errorf("desktop create: %s", ack.Message)
	}
	if !deadline.Stop() {
		return nil, context.DeadlineExceeded
	}
	expiry := time.AfterFunc(panelLifetime, cancel)
	transferred = true
	return &panelStream{lines: lines, close: func() {
		expiry.Stop()
		release()
		resp.Body.Close()
	}}, nil
}

func (p *panelStream) forward(writer *frameWriter, id string) error {
	for p.lines != nil && p.lines.Scan() {
		var event panelEvent
		if json.Unmarshal(p.lines.Bytes(), &event) != nil || event.ID != id ||
			event.Type != "event" || event.Event == "" {
			break
		}
		frame, err := json.Marshal(event)
		if err != nil || len(frame) > maxFrameBytes {
			break
		}
		if err := writer.frame(frame); err != nil {
			return err
		}
		if event.Event == "returnToBrowser" || event.Event == "closed" {
			return nil
		}
	}
	// EOF, expiry and malformed desktop events all retire the callback.
	frame, _ := json.Marshal(panelEvent{ID: id, Type: "event", Event: "closed"})
	return writer.frame(frame)
}
