package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
)

const (
	maxFrameBytes = 1 << 20
	chunkBytes    = 512 << 10
	maxConcurrent = 8
)

type frameWriter struct {
	mu  sync.Mutex
	out io.Writer
}

func (w *frameWriter) frame(body []byte) error {
	if len(body) > maxFrameBytes {
		return errors.New("frame too large")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := binary.Write(w.out, binary.NativeEndian, uint32(len(body))); err != nil {
		return err
	}
	_, err := w.out.Write(body)
	return err
}

func (w *frameWriter) reply(response Response, v2 bool) error {
	body, err := json.Marshal(response)
	if err != nil {
		return err
	}
	if len(body) <= maxFrameBytes {
		return w.frame(body)
	}
	if !v2 {
		small, _ := json.Marshal(Response{ID: response.ID, Code: 1, Message: "response exceeds native message size limit"})
		return w.frame(small)
	}
	total := 1 + (len(body)-1)/chunkBytes
	for seq := 0; len(body) > 0; seq++ {
		n := min(len(body), chunkBytes)
		// JSON encodes each byte slice as its own base64 string.
		data, err := json.Marshal(struct {
			ID    string `json:"_id"`
			Type  string `json:"type"`
			Seq   int    `json:"seq"`
			Total int    `json:"total"`
			Data  []byte `json:"data"`
		}{response.ID, "chunk", seq, total, body[:n]})
		if err != nil {
			return err
		}
		if err = w.frame(data); err != nil {
			return err
		}
		body = body[n:]
	}
	return nil
}

func serve(in io.ReadCloser, out io.Writer, handlers map[string]func(*Message) (any, error)) error {
	writer := &frameWriter{out: out}
	var workers sync.WaitGroup
	ctx, cancel := context.WithCancelCause(context.Background())
	defer func() { cancel(context.Canceled); workers.Wait() }()
	slots := make(chan struct{}, maxConcurrent)
	stop := func(err error) {
		cancel(err)
		_ = in.Close()
	}
	first, v2 := true, false
	for {
		var size uint32
		if err := binary.Read(in, binary.NativeEndian, &size); err != nil {
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
			if err == io.EOF {
				return nil
			}
			return err
		}
		if size == 0 {
			return fmt.Errorf("invalid native message length %d", size)
		}
		// Grow with the bytes received, never preallocate an untrusted length.
		body, err := io.ReadAll(io.LimitReader(in, int64(size)))
		if err != nil {
			return err
		}
		if int64(len(body)) != int64(size) {
			return io.ErrUnexpectedEOF
		}
		var msg Message
		if err := json.Unmarshal(body, &msg); err != nil {
			return err
		}
		if len(msg.ID) > 128 {
			return fmt.Errorf("invalid request ID")
		}
		if first && msg.Method == "hello" && msg.ID != "" {
			first = false
			var hello struct {
				ProtocolVersion int `json:"protocolVersion"`
			}
			if err := json.Unmarshal(msg.Params, &hello); err != nil || hello.ProtocolVersion != 2 {
				if err := writer.reply(Response{ID: msg.ID, Code: 1, Message: "unsupported protocol version"}, false); err != nil {
					return err
				}
				continue
			}
			v2 = true
			if err := writer.reply(Response{ID: msg.ID, Data: hello}, false); err != nil {
				return err
			}
			continue
		}
		first = false
		msg.ctx = ctx
		handle := func() error {
			response := Response{ID: msg.ID}
			handler, ok := handlers[msg.Method]
			if v2 != (msg.ID != "") {
				response.Code = 1
				response.Message = "request ID does not match connection mode"
			} else if !ok {
				response.Code = 1
				response.Message = "Unknown method: " + msg.Method
			} else {
				data, err := handler(&msg)
				if err != nil {
					response.Code = 1
					response.Message = err.Error()
					if errors.Is(err, errForwardUnavailable) {
						response.Code = 2
					}
				} else if panel, ok := data.(*panelStream); ok {
					if err := writer.reply(response, true); err != nil {
						panel.close()
						return err
					}
					// Release the command slot as soon as the panel is acknowledged.
					workers.Add(1)
					go func() {
						defer workers.Done()
						defer panel.close()
						if err := panel.forward(writer, msg.ID); err != nil {
							stop(err)
						}
					}()
					return nil
				} else {
					response.Data = data
				}
			}
			return writer.reply(response, v2)
		}
		if !v2 {
			if err := handle(); err != nil {
				return err
			}
			continue
		}
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return context.Cause(ctx)
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer func() { <-slots }()
			if err := handle(); err != nil {
				stop(err)
			}
		}()
	}
}
