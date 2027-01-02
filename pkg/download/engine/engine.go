package engine

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"sync"

	"github.com/GopeedLab/gopeed/internal/production"
	"github.com/GopeedLab/gopeed/internal/tempfiles"
	"github.com/GopeedLab/gopeed/pkg/base"
	gojaerror "github.com/GopeedLab/gopeed/pkg/download/engine/inject/error"
	fetchapi "github.com/GopeedLab/gopeed/pkg/download/engine/inject/fetch"
	ffmpegapi "github.com/GopeedLab/gopeed/pkg/download/engine/inject/ffmpeg"
	"github.com/GopeedLab/gopeed/pkg/download/engine/inject/file"
	"github.com/GopeedLab/gopeed/pkg/download/engine/inject/stream"
	"github.com/GopeedLab/gopeed/pkg/download/engine/inject/vm"
	"github.com/GopeedLab/gopeed/pkg/download/engine/inject/xhr"
	"github.com/dop251/goja"
	"github.com/dop251/goja_nodejs/eventloop"
	gojaurl "github.com/dop251/goja_nodejs/url"
)

//go:embed polyfill/out/index.js
var polyfillScript string

type Engine struct {
	loop *eventloop.EventLoop
	done chan struct{}

	closeOnce sync.Once
	cleanupMu sync.Mutex
	cleanups  []func()

	Runtime *goja.Runtime
}

type JSFunction func(goja.FunctionCall) goja.Value

// RunString executes the script and returns the go type value
// if script result is promise, it will be resolved
func (e *Engine) RunString(script string) (value any, err error) {
	return e.RunStringContext(context.Background(), script)
}

// RunStringContext bounds an execution, including awaited promises. Cancelling
// an execution closes its engine so outstanding operations cannot outlive it.
func (e *Engine) RunStringContext(ctx context.Context, script string) (any, error) {
	return e.runOnLoopContext(ctx, func(runtime *goja.Runtime) (goja.Value, error) {
		return runtime.RunString(script)
	})
}

// CallFunction calls the function and returns the go type value
// if function result is promise, it will be resolved
func (e *Engine) CallFunction(fn any, args ...any) (value any, err error) {
	return e.CallFunctionContext(context.Background(), fn, args...)
}

func (e *Engine) CallFunctionContext(ctx context.Context, fn any, args ...any) (value any, err error) {
	return e.runOnLoopContext(ctx, func(runtime *goja.Runtime) (goja.Value, error) {
		var jsArgs []goja.Value
		for _, arg := range args {
			jsArgs = append(jsArgs, runtime.ToValue(arg))
		}
		switch f := fn.(type) {
		case goja.Callable:
			if args == nil {
				return f(nil)
			}
			return f(nil, jsArgs...)
		case JSFunction:
			return callExportedFunction(func(call goja.FunctionCall) goja.Value {
				return f(call)
			}, jsArgs...)
		default:
			return nil, fmt.Errorf("unsupported function type: %T", fn)
		}
	})
}

func (e *Engine) runOnLoop(fn func(runtime *goja.Runtime) (goja.Value, error)) (any, error) {
	return e.runOnLoopContext(context.Background(), fn)
}

var ErrClosed = errors.New("engine closed")

func (e *Engine) runOnLoopContext(ctx context.Context, fn func(runtime *goja.Runtime) (goja.Value, error)) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case <-e.done:
		return nil, ErrClosed
	default:
	}
	type result struct {
		value any
		err   error
	}
	ch := make(chan result, 1)
	ok := e.loop.RunOnLoop(func(runtime *goja.Runtime) {
		var once sync.Once
		sendResult := func(res result) {
			once.Do(func() {
				ch <- res
			})
		}
		defer func() {
			if r := recover(); r != nil {
				switch v := r.(type) {
				case error:
					sendResult(result{err: v})
				case goja.Value:
					sendResult(result{err: exportJSError(v)})
				default:
					sendResult(result{err: fmt.Errorf("panic: %v", r)})
				}
			}
		}()
		value, err := fn(runtime)
		if err != nil {
			sendResult(result{err: err})
			return
		}
		if p, ok := value.Export().(*goja.Promise); ok {
			switch p.State() {
			case goja.PromiseStateFulfilled:
				sendResult(result{value: exportJSValue(p.Result())})
				return
			case goja.PromiseStateRejected:
				sendResult(result{err: exportJSError(p.Result())})
				return
			}
			promiseObj := value.ToObject(runtime)
			thenVal := promiseObj.Get("then")
			thenFn, ok := goja.AssertFunction(thenVal)
			if !ok {
				sendResult(result{err: errors.New("promise.then is not callable")})
				return
			}
			onFulfilled := runtime.ToValue(func(call goja.FunctionCall) goja.Value {
				sendResult(result{value: exportJSValue(call.Argument(0))})
				return goja.Undefined()
			})
			onRejected := runtime.ToValue(func(call goja.FunctionCall) goja.Value {
				sendResult(result{err: exportJSError(call.Argument(0))})
				return goja.Undefined()
			})
			if _, err := thenFn(promiseObj, onFulfilled, onRejected); err != nil {
				sendResult(result{err: err})
			}
			return
		}
		sendResult(result{value: exportJSValue(value)})
	})
	if !ok {
		return nil, errors.New("engine loop terminated")
	}
	select {
	case res := <-ch:
		return res.value, res.err
	case <-ctx.Done():
		// Interrupt synchronous JS too; a select alone only stops Promise waiting.
		e.Close()
		return nil, ctx.Err()
	case <-e.done:
		return nil, ErrClosed
	}
}

func (e *Engine) Close() {
	e.closeOnce.Do(func() {
		close(e.done)
		e.Runtime.Interrupt(ErrClosed)
		// Wait for interrupted JS to leave the loop, then allow cleanup hooks
		// to execute their JS cancellation callbacks before terminating it.
		cleared := make(chan struct{})
		if e.loop.RunOnLoop(func(runtime *goja.Runtime) {
			runtime.ClearInterrupt()
			close(cleared)
		}) {
			<-cleared
		}
		e.cleanupMu.Lock()
		cleanups := e.cleanups
		e.cleanups = nil
		e.cleanupMu.Unlock()
		for _, cleanup := range cleanups {
			cleanup()
		}
		e.loop.Terminate()
	})
}

func (e *Engine) addCleanup(cleanup func()) {
	if cleanup == nil {
		return
	}
	e.cleanupMu.Lock()
	e.cleanups = append(e.cleanups, cleanup)
	e.cleanupMu.Unlock()
}

type Config struct {
	TempFiles *tempfiles.Scope
	// HTTPUserAgent is a snapshot of the downloader HTTP default. Nil leaves standalone engines unchanged.
	TempDir       string
	HTTPUserAgent *string
	ProxyConfig   *base.DownloaderProxyConfig
	StreamConfig  *stream.Config
}

func NewEngine(cfg *Config) *Engine {
	if cfg == nil {
		cfg = &Config{}
	}
	loop := eventloop.NewEventLoop()
	engine := &Engine{
		loop: loop,
		done: make(chan struct{}),
	}
	loop.Start()
	done := make(chan struct{})
	loop.RunOnLoop(func(runtime *goja.Runtime) {
		defer close(done)
		engine.Runtime = runtime
		runtime.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
		vm.Enable(runtime)
		gojaurl.Enable(runtime)
		if err := gojaerror.Enable(runtime); err != nil {
			return
		}
		if err := file.Enable(runtime); err != nil {
			return
		}
		if _, err := runtime.RunString(polyfillScript); err != nil {
			return
		}
		// polyfill global
		if err := runtime.Set("global", runtime.GlobalObject()); err != nil {
			return
		}
		// polyfill window
		if err := runtime.Set("window", runtime.GlobalObject()); err != nil {
			return
		}
		// polyfill window.location
		if _, err := runtime.RunString("global.location = new URL('http://localhost');"); err != nil {
			return
		}
		producers := &production.Registry{}
		streamCfg := stream.Config{}
		if cfg.StreamConfig != nil {
			streamCfg = *cfg.StreamConfig
		}
		streamCfg.Producers = producers
		if err := stream.Enable(runtime, loop, &streamCfg); err != nil {
			return
		}
		if err := ffmpegapi.Enable(runtime, loop, &ffmpegapi.Config{
			PinObjectURL:     streamCfg.PinObjectURL,
			Producers:        producers,
			TempDir:          cfg.TempDir,
			TempFiles:        cfg.TempFiles,
			ProxyHandler:     cfg.ProxyConfig.ToHandler(),
			DefaultUserAgent: cfg.HTTPUserAgent,
			RegisterCleanup:  engine.addCleanup,
		}); err != nil {
			return
		}
		if err := fetchapi.Enable(runtime, loop, &fetchapi.Config{
			ProxyHandler:     cfg.ProxyConfig.ToHandler(),
			DefaultUserAgent: cfg.HTTPUserAgent,
			RegisterCleanup:  engine.addCleanup,
		}); err != nil {
			return
		}
		if err := xhr.Enable(runtime); err != nil {
			return
		}
		return
	})
	<-done
	return engine
}

func Run(script string) (value any, err error) {
	engine := NewEngine(nil)
	return engine.RunString(script)
}

func exportJSValue(value goja.Value) any {
	if value == nil {
		return nil
	}
	return value.Export()
}

func exportJSError(value goja.Value) error {
	if value == nil || goja.IsUndefined(value) || goja.IsNull(value) {
		return errors.New("promise rejected")
	}
	if err, ok := value.Export().(error); ok {
		return err
	}
	stack := value.String()
	if ro, ok := value.(*goja.Object); ok {
		stackVal := ro.Get("stack")
		if stackVal != nil && stackVal.String() != "" {
			stack = stackVal.String()
		}
	}
	return errors.New(stack)
}

func callExportedFunction(fn func(goja.FunctionCall) goja.Value, args ...goja.Value) (ret goja.Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			switch v := r.(type) {
			case error:
				err = v
			case goja.Value:
				err = exportJSError(v)
			default:
				err = fmt.Errorf("panic: %v", r)
			}
		}
	}()
	return fn(goja.FunctionCall{
		This:      nil,
		Arguments: args,
	}), nil
}

// Post queues a notification without waiting for its callback or returned promise.
func (e *Engine) Post(fn func(*goja.Runtime)) bool {
	return e.loop.RunOnLoop(fn)
}
