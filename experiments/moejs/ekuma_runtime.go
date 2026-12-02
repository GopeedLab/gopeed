package evaluation

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/hajimehoshi/ekuma"
)

// Ekuma's VM is owned by Eval's caller. Goroutines only enqueue completions;
// timer callbacks and PromiseResolver calls run on that owner, never on I/O threads.
// This adapter supports the metadata workloads, not the full Gopeed host.
type Ekuma struct {
	activeCtx   context.Context
	evalTimeout time.Duration
	vm          ekuma.VM
	ctx         context.Context
	cancel      context.CancelFunc
	jobs        chan func() error
	timers      map[int]*time.Timer
	nextTimer   int
	mu          sync.Mutex
	requests    map[string]context.CancelFunc
	bodies      map[string][]byte
	network     bool
	client      *http.Client
}

func newEkuma(network bool) (*Ekuma, error) {
	ctx, cancel := context.WithCancel(context.Background())
	e := &Ekuma{evalTimeout: 30 * time.Second, ctx: ctx, cancel: cancel, jobs: make(chan func() error, 256), timers: map[int]*time.Timer{}, requests: map[string]context.CancelFunc{}, bodies: map[string][]byte{}, network: network, client: &http.Client{Timeout: 20 * time.Second}}
	bindings := map[string]ekuma.Func{
		"__evaluation_parse_url": e.parseURL,
		"setTimeout":             e.setTimeout,
		"clearTimeout": func(_ ekuma.Value, args []ekuma.Value) (any, error) {
			id := arg(args, 0).Int()
			if t := e.timers[id]; t != nil {
				t.Stop()
				delete(e.timers, id)
			}
			return nil, nil
		},
		"__gopeed_fetch_open":  e.fetchOpen,
		"__gopeed_fetch_read":  e.fetchRead,
		"__gopeed_fetch_close": func(_ ekuma.Value, args []ekuma.Value) (any, error) { e.abort(arg(args, 0).String()); return nil, nil },
		"__gopeed_fetch_abort": func(_ ekuma.Value, args []ekuma.Value) (any, error) { e.abort(arg(args, 0).String()); return nil, nil },
	}
	for name, fn := range bindings {
		if err := e.vm.Global().Set(ctx, name, e.vm.FuncOf(name, fn)); err != nil {
			e.Close()
			return nil, err
		}
	}
	urlScript, err := os.ReadFile("ekuma_url.js")
	if err != nil {
		e.Close()
		return nil, err
	}
	scripts := []string{string(urlScript)}
	for _, path := range []string{"polyfill/out/index.js", "inject/stream/stream.js", "inject/fetch/fetch.js", "inject/xhr/xhr.js"} {
		s, err := readHostScript(path)
		if err != nil {
			e.Close()
			return nil, err
		}
		scripts = append(scripts, s)
	}
	for _, s := range scripts {
		if _, err = e.Eval(s); err != nil {
			e.Close()
			return nil, err
		}
	}
	return e, nil
}
func arg(args []ekuma.Value, i int) ekuma.Value {
	if i >= len(args) {
		return ekuma.Undefined
	}
	return args[i]
}
func (e *Ekuma) Close() {
	e.cancel()
	for _, t := range e.timers {
		t.Stop()
	}
	e.timers = nil
	e.mu.Lock()
	for _, cancel := range e.requests {
		cancel()
	}
	e.requests = nil
	e.bodies = nil
	e.mu.Unlock()
	e.client.CloseIdleConnections()
}
func (e *Ekuma) Eval(source string) (any, error) {
	s, err := e.vm.ParseScript("evaluation.js", source)
	if err != nil {
		return nil, err
	}
	return e.evalScript(s)
}
func (e *Ekuma) Prepare(source string) (func() (any, error), error) {
	s, err := e.vm.ParseScript("prepared.js", source)
	if err != nil {
		return nil, err
	}
	return func() (any, error) { return e.evalScript(s) }, nil
}
func (e *Ekuma) evalScript(script *ekuma.Script) (any, error) {
	ctx, cancel := context.WithTimeout(e.ctx, e.evalTimeout)
	previous := e.activeCtx
	e.activeCtx = ctx
	defer func() { e.activeCtx = previous; cancel() }()
	v, err := script.Evaluate(ctx)
	if err != nil {
		return nil, err
	}
	for v.IsPromise() {
		state, result := v.PromiseState()
		if state == ekuma.PromiseFulfilled {
			v = result
			break
		}
		if state == ekuma.PromiseRejected {
			return nil, (&ekuma.ScriptError{Value: result})
		}
		select {
		case task := <-e.jobs:
			if err := task(); err != nil {
				return nil, err
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	switch v.Type() {
	case ekuma.TypeUndefined, ekuma.TypeNull:
		return nil, nil
	case ekuma.TypeString:
		return v.String(), nil
	case ekuma.TypeBoolean:
		return v.Bool(), nil
	case ekuma.TypeNumber:
		return v.Float(), nil
	default:
		jsonObject, err := e.vm.Global().Get(ctx, "JSON")
		if err != nil {
			return nil, err
		}
		text, err := jsonObject.Call(ctx, "stringify", v)
		if err != nil {
			return nil, err
		}
		if text.IsUndefined() {
			return nil, nil
		}
		var out any
		err = json.Unmarshal([]byte(text.String()), &out)
		return out, err
	}
}
func (e *Ekuma) post(fn func() error) {
	select {
	case e.jobs <- fn:
	case <-e.ctx.Done():
	}
}
func (e *Ekuma) setTimeout(_ ekuma.Value, args []ekuma.Value) (any, error) {
	fn := arg(args, 0)
	delay := time.Duration(0)
	if value := arg(args, 1); value.Type() == ekuma.TypeNumber && !value.IsNaN() {
		delay = time.Duration(value.Float()) * time.Millisecond
	}
	if delay < time.Millisecond {
		delay = time.Millisecond
	}
	extra := make([]any, 0, len(args))
	for _, v := range args[minimum(2, len(args)):] {
		extra = append(extra, v)
	}
	e.nextTimer++
	id := e.nextTimer
	e.timers[id] = time.AfterFunc(delay, func() {
		e.post(func() error {
			if _, ok := e.timers[id]; !ok {
				return nil
			}
			delete(e.timers, id)
			_, err := fn.Invoke(e.executionContext(), extra...)
			return err
		})
	})
	return id, nil
}
func minimum(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func (e *Ekuma) parseURL(_ ekuma.Value, args []ekuma.Value) (any, error) {
	raw, base := arg(args, 0).String(), arg(args, 1).String()
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if base != "" {
		b, err := url.Parse(base)
		if err != nil {
			return nil, err
		}
		u = b.ResolveReference(u)
	}
	if u.Scheme == "" {
		return nil, fmt.Errorf("invalid absolute URL: %s", raw)
	}
	if (u.Scheme == "http" || u.Scheme == "https") && u.Host == "" {
		return nil, fmt.Errorf("URL has no host")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	if u.Scheme == "http" && u.Port() == "80" || u.Scheme == "https" && u.Port() == "443" {
		u.Host = u.Hostname()
	}
	if u.Path == "" && u.Host != "" {
		u.Path = "/"
	}
	origin := "null"
	if u.Host != "" {
		origin = u.Scheme + "://" + u.Host
	}
	search, hash := "", ""
	if u.RawQuery != "" {
		search = "?" + u.RawQuery
	}
	if u.Fragment != "" {
		hash = "#" + u.EscapedFragment()
	}
	return map[string]any{"href": u.String(), "origin": origin, "protocol": u.Scheme + ":", "host": u.Host, "hostname": u.Hostname(), "port": u.Port(), "pathname": u.EscapedPath(), "search": search, "hash": hash}, nil
}
func (e *Ekuma) abort(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if cancel := e.requests[id]; cancel != nil {
		cancel()
	}
	delete(e.requests, id)
	delete(e.bodies, id)
}
func (e *Ekuma) reject(resolver *ekuma.PromiseResolver, err error) error {
	constructor, x := e.vm.Global().Get(e.executionContext(), "Error")
	if x != nil {
		return x
	}
	value, x := constructor.New(e.executionContext(), err.Error())
	if x != nil {
		return x
	}
	return resolver.Reject(e.executionContext(), value)
}
func (e *Ekuma) fetchOpen(_ ekuma.Value, args []ekuma.Value) (any, error) {
	if !e.network {
		return nil, fmt.Errorf("network disabled in extension replay")
	}
	snapshot, err := e.vm.Global().Get(e.executionContext(), "__evaluation_request_json")
	if err != nil {
		return nil, err
	}
	value, err := snapshot.Invoke(e.executionContext(), arg(args, 0))
	if err != nil {
		return nil, err
	}
	var req struct {
		ID       string      `json:"id"`
		URL      string      `json:"url"`
		Method   string      `json:"method"`
		Headers  [][2]string `json:"headers"`
		Body     any         `json:"body"`
		Redirect string      `json:"redirect"`
	}
	if err = json.Unmarshal([]byte(value.String()), &req); err != nil {
		return nil, err
	}
	var body []byte
	switch v := req.Body.(type) {
	case string:
		body = []byte(v)
	case []any:
		for _, b := range v {
			body = append(body, byte(b.(float64)))
		}
	case nil:
	default:
		return nil, fmt.Errorf("request body not implemented: %T", v)
	}
	ctx, cancel := context.WithCancel(e.ctx)
	request, err := http.NewRequestWithContext(ctx, req.Method, req.URL, bytes.NewReader(body))
	if err != nil {
		cancel()
		return nil, err
	}
	for _, header := range req.Headers {
		request.Header.Add(header[0], header[1])
	}
	e.mu.Lock()
	e.requests[req.ID] = cancel
	e.mu.Unlock()
	promise, resolver := e.vm.NewPromise()
	go func() {
		client := *e.client
		if req.Redirect == "manual" {
			client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		}
		response, err := client.Do(request)
		var data []byte
		var metadata map[string]any
		if err == nil {
			data, err = io.ReadAll(io.LimitReader(response.Body, (16<<20)+1))
			response.Body.Close()
			if len(data) > 16<<20 {
				err = fmt.Errorf("metadata response exceeded 16 MiB limit")
			}
			headers := []any{}
			for key, values := range response.Header {
				for _, value := range values {
					headers = append(headers, []any{key, value})
				}
			}
			metadata = map[string]any{"id": req.ID, "status": response.StatusCode, "statusText": http.StatusText(response.StatusCode), "url": response.Request.URL.String(), "redirected": response.Request.URL.String() != req.URL, "headers": headers}
		}
		e.post(func() error {
			if err != nil {
				e.abort(req.ID)
				return e.reject(resolver, err)
			}
			e.mu.Lock()
			if e.bodies != nil {
				e.bodies[req.ID] = data
			}
			e.mu.Unlock()
			return resolver.Resolve(e.executionContext(), metadata)
		})
	}()
	return promise, nil
}
func (e *Ekuma) fetchRead(_ ekuma.Value, args []ekuma.Value) (any, error) {
	id := arg(args, 0).String()
	size := arg(args, 1).Int()
	if size <= 0 {
		size = 64 << 10
	}
	e.mu.Lock()
	data := e.bodies[id]
	if len(data) == 0 {
		e.mu.Unlock()
		e.abort(id)
		return nil, nil
	}
	if size > len(data) {
		size = len(data)
	}
	chunk := append([]byte(nil), data[:size]...)
	e.bodies[id] = data[size:]
	e.mu.Unlock()
	return e.vm.NewArrayBuffer(chunk), nil
}

func (e *Ekuma) executionContext() context.Context {
	if e.activeCtx != nil {
		return e.activeCtx
	}
	return e.ctx
}
