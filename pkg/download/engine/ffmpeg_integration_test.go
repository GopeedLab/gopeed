package engine

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"github.com/GopeedLab/gopeed/internal/blob"
	"github.com/GopeedLab/gopeed/internal/production"
	"github.com/GopeedLab/gopeed/pkg/base"
	media "github.com/GopeedLab/gopeed/pkg/download/engine/ffmpeg"
	"github.com/GopeedLab/gopeed/pkg/download/engine/inject/stream"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFFmpegJSStreams(t *testing.T) {
	video, err := os.ReadFile("testdata/ffmpeg/video.mp4")
	if err != nil {
		t.Fatal(err)
	}
	audio, err := os.ReadFile("testdata/ffmpeg/audio.mp4")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"streams", "http", "mixed"} {
		t.Run(mode, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b := video
				if r.URL.Path == "/audio" {
					b = audio
				}
				http.ServeContent(w, r, "media", time.Time{}, bytes.NewReader(b))
			}))
			defer srv.Close()
			e := NewEngine(nil)
			defer e.Close()
			// Input data is deliberately interleaved through one JS producer.
			// Native push/read operations must never block the event loop.
			e.Runtime.Set("videoBytes", e.Runtime.NewArrayBuffer(video))
			e.Runtime.Set("audioBytes", e.Runtime.NewArrayBuffer(audio))
			e.Runtime.Set("sourceURL", srv.URL)
			e.Runtime.Set("inputMode", mode)
			result, err := e.RunString(`(async()=>{
		  let vc, ac, offset=0;
		  const v=new Uint8Array(videoBytes), a=new Uint8Array(audioBytes);
		  const video=new ReadableStream({start(c){vc=c;}});
		  const audio=new ReadableStream({start(c){ac=c;}});
		  const timer=setInterval(()=>{
		    if(offset<v.length)vc.enqueue(v.slice(offset,offset+97));
		    if(offset<a.length)ac.enqueue(a.slice(offset,offset+97));
		    offset+=97;
		    if(offset>=Math.max(v.length,a.length)){clearInterval(timer);vc.close();ac.close();}
		  },1);
		  const stream=__gopeed_ffmpeg.merge({
		    inputs: () => ({ video:inputMode==='http'?{url:sourceURL+'/video'}:video,
		    audio:inputMode==='streams'?audio:{url:sourceURL+'/audio'} }),
		    args:['-metadata','title=gopeed-test']
		  });
		  const bytes=await new Response(stream).arrayBuffer();
		  return new Uint8Array(bytes);
		})()`)
			if err != nil {
				t.Fatal(err)
			}
			out, ok := result.([]byte)
			if !ok {
				t.Fatalf("output %T", result)
			}
			if !bytes.Contains(out, []byte("moof")) || !bytes.Contains(out, []byte("gopeed-test")) {
				t.Fatalf("invalid output (%d bytes)", len(out))
			}
		})
	}
}

func TestFFmpegJSErrorAndCancel(t *testing.T) {
	for _, scenario := range []string{"input-error", "abort", "output-cancel", "invalid-args"} {
		t.Run(scenario, func(t *testing.T) {
			e := NewEngine(nil)
			defer e.Close()
			e.Runtime.Set("scenario", scenario)
			result, err := e.RunString(`(async()=>{
		 let cancelled=0;
		 const source=()=>new ReadableStream({
		   pull(c){if(scenario==='input-error')c.error(new Error('upstream failed'));else return new Promise(()=>{});},
		   cancel(){cancelled++;}
		 });
		 const controller=new AbortController();
		 const output=__gopeed_ffmpeg.merge({inputs:()=>({video:source(),audio:source()}),signal:controller.signal,
		   args:scenario==='invalid-args'?['-i','/outside']:[]});
		 const reader=output.getReader();
		 const pending=reader.read().then(()=>'',e=>e.message);
		 if(scenario==='abort')setTimeout(()=>controller.abort(),20);
		 if(scenario==='output-cancel')setTimeout(()=>reader.cancel(),20);
		 const message=await pending;
		 await new Promise(r=>setTimeout(r,10));
		 return {message,cancelled};
		})()`)
			if err != nil {
				t.Fatal(err)
			}
			m := result.(map[string]any)
			if scenario != "output-cancel" && m["message"] == "" {
				t.Fatalf("missing error: %v", m)
			}
			if scenario == "abort" || scenario == "output-cancel" {
				if fmt.Sprint(m["cancelled"]) != "2" {
					t.Fatalf("inputs not cancelled: %v", m)
				}
			}
		})
	}
}

func TestFFmpegMalformedMediaFails(t *testing.T) {
	e := NewEngine(nil)
	defer e.Close()
	_, err := e.RunString(`(async()=>{
	  const source=()=>new ReadableStream({start(c){c.enqueue(new Uint8Array([1,2,3]));c.close();}});
	  return await new Response(__gopeed_ffmpeg.merge({inputs:()=>({video:source(),audio:source()})})).arrayBuffer();
	})()`)
	if err == nil || !strings.Contains(err.Error(), "ffmpeg") {
		t.Fatalf("expected FFmpeg error: %v", err)
	}
}

func TestFFmpegBlobOpener(t *testing.T) {
	var open stream.ObjectURLOpener
	e := NewEngine(&Config{StreamConfig: &stream.Config{CreateObjectURL: func(opts *stream.ObjectURLOptions, opener stream.ObjectURLOpener) (string, error) {
		if opts.Range || opts.Size != 0 {
			t.Fatal("merged output must not advertise range or a guessed size")
		}
		open = opener
		return "blob:ffmpeg-test", nil
	}}})
	defer e.Close()
	video, _ := os.ReadFile("testdata/ffmpeg/video.mp4")
	audio, _ := os.ReadFile("testdata/ffmpeg/audio.mp4")
	e.Runtime.Set("videoBytes", e.Runtime.NewArrayBuffer(video))
	e.Runtime.Set("audioBytes", e.Runtime.NewArrayBuffer(audio))
	_, err := e.RunString(`__gopeed_blob_create_object_url(()=>{
	  const source=b=>new ReadableStream({start(c){c.enqueue(new Uint8Array(b));c.close();}});
	  return __gopeed_ffmpeg.merge({inputs:()=>({video:source(videoBytes),audio:source(audioBytes)})});
	},{contentType:'video/mp4'})`)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		r, err := open(ctx, stream.ObjectURLOpenRequest{End: -1})
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		cancel()
		if err != nil || !bytes.Contains(b, []byte("moof")) {
			t.Fatalf("Blob read: %v (%d bytes)", err, len(b))
		}
	}
}

func TestFFmpegEngineCloseCancelsRequest(t *testing.T) {
	started, closed := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(closed)
	}))
	defer srv.Close()
	e := NewEngine(nil)
	defer e.Close()
	_, err := e.RunString(fmt.Sprintf(`
	globalThis.cancelCount=0;
	const audio=new ReadableStream({cancel(){cancelCount++;}});
	__gopeed_ffmpeg.merge({inputs:()=>({video:{url:%q},audio})}).getReader().read().catch(()=>{});
	"started";`, srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("HTTP did not start")
	}
	e.Close()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("HTTP leaked after engine shutdown")
	}
	if e.Runtime.Get("cancelCount").ToInteger() != 1 {
		t.Fatal("JS input not cancelled on shutdown")
	}
}

func TestFFmpegInputsStartBeforeCapacity(t *testing.T) {
	for _, mode := range []string{"factory", "http", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			release1, _ := media.Acquire(context.Background())
			defer release1()
			release2, _ := media.Acquire(context.Background())
			defer release2()
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); http.Error(w, "test", 500) }))
			defer srv.Close()
			e := NewEngine(nil)
			defer e.Close()
			e.Runtime.Set("mode", mode)
			e.Runtime.Set("sourceURL", srv.URL)
			result, err := e.RunString(`(async()=>{
     globalThis.factoryCalls=0;
     globalThis.abortQueue=new AbortController();
     const options=mode==='http'?{video:{url:sourceURL},audio:{url:sourceURL}}:
       {inputs:()=>{factoryCalls++;throw new Error('factory failed');}};
     options.signal=abortQueue.signal;
     globalThis.work=__gopeed_ffmpeg.merge(options).getReader().read().then(()=>'',e=>e.message);
     await new Promise(r=>setTimeout(r,50));
     if(mode==='cancel')abortQueue.abort();
     return factoryCalls;
   })()`)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "http" {
				if requests.Load() != 1 {
					t.Fatalf("queued HTTP did not start: %d", requests.Load())
				}
			} else if fmt.Sprint(result) != "1" {
				t.Fatalf("queued factory did not start: %v", result)
			}
			if mode == "cancel" {
				if _, err = e.RunString(`work`); err != nil {
					t.Fatal(err)
				}
			}
			release1()
			if _, err = e.RunString(`work`); err != nil {
				t.Fatal(err)
			}
			calls, err := e.RunString(`factoryCalls`)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "factory" && fmt.Sprint(calls) != "1" {
				t.Fatal(calls)
			}
			if mode == "cancel" && fmt.Sprint(calls) != "1" {
				t.Fatal("cancelled factory ran")
			}
			if mode == "http" && requests.Load() != 1 {
				t.Fatal("HTTP was restarted unnecessarily")
			}
			// Failure/cancellation must return the acquired slot even with the other held.
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			release, err := media.Acquire(ctx)
			if err != nil {
				t.Fatalf("slot leaked: %v", err)
			}
			release()
		})
	}
}

func TestFFmpegRequiresFactoryForStreams(t *testing.T) {
	e := NewEngine(nil)
	defer e.Close()
	result, err := e.RunString(`(()=>{
  const source=()=>new ReadableStream({});
  let rejected=0;
  for(const opts of [
   {video:source(),audio:source()},
   {video:{url:'https://example.test'},audio:source()},
   {inputs:()=>({}),video:{url:'https://example.test'}},
   {inputs:{video:source(),audio:source()}}
  ]) {try{__gopeed_ffmpeg.merge(opts);}catch(e){if(e instanceof TypeError)rejected++;}}
  return rejected;
 })()`)
	if err != nil || fmt.Sprint(result) != "4" {
		t.Fatalf("validation: %v %v", result, err)
	}
}

func TestFFmpegCancelPendingFactoryCleansLateInputs(t *testing.T) {
	e := NewEngine(nil)
	defer e.Close()
	result, err := e.RunString(`(async()=>{
   let ready,finish,cancelled=0,signal;
   const entered=new Promise(r=>ready=r);
   const abort=new AbortController();
   const output=__gopeed_ffmpeg.merge({signal:abort.signal,inputs:async opts=>{
     signal=opts.signal;ready();await new Promise(r=>finish=r);
     const source=()=>new ReadableStream({cancel(){cancelled++;}});
     return {video:source(),audio:source()};
   }});
   const work=output.getReader().read().catch(e=>e.name);
   await entered;abort.abort();await work;finish();
   await new Promise(r=>setTimeout(r,30));
   return {cancelled,aborted:signal.aborted};
 })()`)
	if err != nil {
		t.Fatal(err)
	}
	state := result.(map[string]any)
	if fmt.Sprint(state["cancelled"]) != "2" || state["aborted"] != true {
		t.Fatal(state)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	first, err := media.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer first()
	second, err := media.Acquire(ctx)
	if err != nil {
		t.Fatal("factory cancellation leaked capacity")
	}
	second()
}

func TestQueuedMergePrefetchFailureAndCancel(t *testing.T) {
	for _, mode := range []string{"failure", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			release1, _ := media.Acquire(context.Background())
			defer release1()
			release2, _ := media.Acquire(context.Background())
			defer release2()
			second := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Range") == "bytes=0-1048575" {
					w.Header().Set("Content-Range", "bytes 0-1048575/33554432")
					w.Header().Set("Content-Length", "1048576")
					w.WriteHeader(206)
					w.Write(make([]byte, 1048576))
					return
				}
				close(second)
				if mode == "cancel" {
					<-r.Context().Done()
					return
				}
				http.Error(w, "upstream failed", 503)
			}))
			defer srv.Close()
			root := t.TempDir()
			e := NewEngine(&Config{TempDir: root})
			defer e.Close()
			e.Runtime.Set("sourceURL", srv.URL)
			_, err := e.RunString(`
   globalThis.abortJob=new AbortController();
   globalThis.result=__gopeed_ffmpeg.merge({signal:abortJob.signal,inputs:()=>({video:{url:sourceURL},audio:new ReadableStream({start(c){c.close();}})})})
    .getReader().read().then(()=>'',e=>String(e.message||e));
   'started';`)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-second:
			case <-time.After(3 * time.Second):
				t.Fatal("queued input did not download")
			}
			if mode == "cancel" {
				if _, err := e.RunString(`abortJob.abort()`); err != nil {
					t.Fatal(err)
				}
			}
			result, err := e.RunString(`Promise.race([result,new Promise(r=>setTimeout(()=>r('test timeout'),3000))])`)
			if err != nil || fmt.Sprint(result) == "test timeout" || fmt.Sprint(result) == "" {
				t.Fatal(result, err)
			}
			if mode == "failure" && !strings.Contains(fmt.Sprint(result), "503") {
				t.Fatal("lost upstream failure", result)
			}
			deadline := time.Now().Add(3 * time.Second)
			for {
				entries, err := os.ReadDir(root)
				if err == nil && len(entries) == 0 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("queued input files leaked", entries, err)
				}
				time.Sleep(10 * time.Millisecond)
			}
		})
	}
}

func TestFFmpegUnavailableTempDirReportsBlobError(t *testing.T) {
	root := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(root, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	var open stream.ObjectURLOpener
	e := NewEngine(&Config{TempDir: root, StreamConfig: &stream.Config{CreateObjectURL: func(_ *stream.ObjectURLOptions, opener stream.ObjectURLOpener) (string, error) {
		open = opener
		return "blob:test", nil
	}}})
	defer e.Close()
	_, err := e.RunString(`__gopeed_blob_create_object_url(()=>__gopeed_ffmpeg.merge({inputs:()=>({video:new ReadableStream(),audio:new ReadableStream()})}),{})`)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	reader, err := open(ctx, stream.ObjectURLOpenRequest{End: -1})
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	produced := reader.(production.Reader)
	if err := produced.WaitProduction(ctx); err != nil {
		t.Fatal(err)
	}
	source := produced.Production()
	if source == nil {
		t.Fatal("missing producer")
	}
	if _, err := io.ReadAll(reader); err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatal("missing useful disk error", err)
	}
	if downloaded, received := source.Progress(); downloaded != 0 || received != 0 {
		t.Fatal(downloaded, received)
	}
}

func TestFFmpegMediaOperations(t *testing.T) {
	video, err := os.ReadFile("testdata/ffmpeg/video.mp4")
	if err != nil {
		t.Fatal(err)
	}
	audio, err := os.ReadFile("testdata/ffmpeg/audio.mp4")
	if err != nil {
		t.Fatal(err)
	}
	subtitle := []byte("1\n00:00:00,000 --> 00:00:00,200\nhello\n\n")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/video":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(video)
		case "/audio":
			w.Header().Set("Content-Type", "audio/mp4")
			_, _ = w.Write(audio)
		case "/audio-with-header":
			if r.Header.Get("X-Convert-Test") != "yes" {
				http.Error(w, "missing conversion header", http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "audio/mp4")
			_, _ = w.Write(audio)
		case "/subtitle":
			w.Header().Set("Content-Type", "application/x-subrip")
			_, _ = w.Write(subtitle)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	e := NewEngine(nil)
	defer e.Close()
	e.Runtime.Set("videoBytes", e.Runtime.NewArrayBuffer(video))
	e.Runtime.Set("audioBytes", e.Runtime.NewArrayBuffer(audio))
	e.Runtime.Set("videoURL", srv.URL+"/video")
	e.Runtime.Set("audioURL", srv.URL+"/audio")
	e.Runtime.Set("audioWithHeaderURL", srv.URL+"/audio-with-header")
	e.Runtime.Set("subtitleURL", srv.URL+"/subtitle")
	result, err := e.RunString(`(async()=>{
	  const source=b=>new ReadableStream({start(c){c.enqueue(new Uint8Array(b));c.close();}});
	  const mp3=await new Response(__gopeed_ffmpeg.convert({
	    input:async ({signal})=>{if(!signal||typeof signal.addEventListener!=='function')throw new Error('missing AbortSignal');return source(audioBytes);},
	    output:{format:'mp3',audio:{codec:'mp3'}}
	  })).arrayBuffer();
	  const m4a=await new Response(__gopeed_ffmpeg.convert({
	    input:{url:audioWithHeaderURL,headers:{'X-Convert-Test':'yes'}},
	    output:{format:'m4a',audio:{codec:'copy'}}
	  })).arrayBuffer();
	  const legacyMerge=await new Response(__gopeed_ffmpeg.merge({
	    video:{url:videoURL},audio:{url:audioURL},format:'mp4'
	  })).arrayBuffer();
	  const directSubtitleMerge=await new Response(__gopeed_ffmpeg.merge({
	    video:{url:videoURL},audio:{url:audioURL},subtitle:{url:subtitleURL},format:'mp4'
	  })).arrayBuffer();
	  const combined=await new Response(__gopeed_ffmpeg.merge({
	    inputs:()=>({video:source(videoBytes),audio:source(audioBytes)})
	  })).arrayBuffer();
	  const converted=await new Response(__gopeed_ffmpeg.convert({
	    input:async ({signal})=>source(combined),
	    output:{format:'mp4',video:{codec:'h264'},audio:{codec:'aac'}}
	  })).arrayBuffer();
	  const caption=new TextEncoder().encode('1\\n00:00:00,000 --> 00:00:00,200\\nhello\\n\\n');
	  const merged=await new Response(__gopeed_ffmpeg.merge({
	    withSubtitle:true,format:'mp4',chapters:[{startMs:0,endMs:200,title:'Opening'}],
	    inputs:()=>({video:source(videoBytes),audio:source(audioBytes),subtitle:source(caption)})
	  })).arrayBuffer();
	  return mp3.byteLength>0 && m4a.byteLength>0 && legacyMerge.byteLength>0 &&
	    directSubtitleMerge.byteLength>legacyMerge.byteLength && converted.byteLength>combined.byteLength &&
	    merged.byteLength>combined.byteLength && __gopeed_ffmpeg.supportsChapters===true &&
	    typeof __gopeed_ffmpeg.convert==='function' && typeof __gopeed_ffmpeg.merge==='function';
	})()`)
	if err != nil || fmt.Sprint(result) != "true" {
		t.Fatalf("media operations: %v %v", result, err)
	}
}

// Exercise the public conversion contract independently of merge and verify
// cancellation before opening an input, while its factory is pending, and
// after a stream has been handed to the runtime.
func TestFFmpegConvertCancellationAndValidation(t *testing.T) {
	for _, scenario := range []string{"pre-aborted", "factory-pending", "stream-abort", "reader-cancel", "stream-error", "invalid-output", "invalid-option"} {
		t.Run(scenario, func(t *testing.T) {
			e := NewEngine(nil)
			defer e.Close()
			e.Runtime.Set("scenario", scenario)
			result, err := e.RunString(`(async()=>{
			  let calls=0, cancelled=0, signalled=false;
			  const control=new AbortController();
			  if(scenario==='pre-aborted')control.abort();
			  const output={format:'mp3',audio:{codec:'mp3'}};
			  if(scenario==='invalid-output')output.audio.codec='unknown';
			  const options={output,signal:control.signal,input:async ({signal})=>{
			    calls++;
			    signal.addEventListener('abort',()=>{signalled=true;},{once:true});
			    if(scenario==='factory-pending')await new Promise(r=>setTimeout(r,40));
			    return new ReadableStream({
			      pull(c){if(scenario==='stream-error')c.error(new Error('convert input failed'));else return new Promise(()=>{});},
			      cancel(){cancelled++;}
			    });
			  }};
			  if(scenario==='invalid-option')options.args=['-i','/outside'];
			  let message='';
			  try {
			    const reader=__gopeed_ffmpeg.convert(options).getReader();
			    const pending=reader.read().then(()=>'',e=>e.message);
			    if(scenario==='factory-pending'||scenario==='stream-abort')setTimeout(()=>control.abort(),10);
			    if(scenario==='reader-cancel')setTimeout(()=>reader.cancel(),10);
			    message=await pending;
			  } catch(e){message=e.message;}
			  await new Promise(r=>setTimeout(r,80));
			  return {calls,cancelled,signalled,message};
			})()`)
			if err != nil {
				t.Fatal(err)
			}
			m := result.(map[string]any)
			switch scenario {
			case "invalid-output", "invalid-option", "pre-aborted":
				if fmt.Sprint(m["calls"]) != "0" || m["message"] == "" {
					t.Fatalf("unexpected early validation: %v", m)
				}
			case "factory-pending", "stream-abort", "reader-cancel":
				if fmt.Sprint(m["calls"]) != "1" || fmt.Sprint(m["cancelled"]) != "1" || m["signalled"] != true {
					t.Fatalf("cancellation leaked producer: %v", m)
				}
			case "stream-error":
				if !strings.Contains(fmt.Sprint(m["message"]), "convert input failed") {
					t.Fatalf("upstream error not propagated: %v", m)
				}
			}
		})
	}
}

func TestFFmpegCancelBeforeInputFactoryStarts(t *testing.T) {
	e := NewEngine(nil)
	defer e.Close()
	result, err := e.RunString(`(async()=>{
	  let called = false;
	  const stream = __gopeed_ffmpeg.convert({
	    input: async () => { called = true; return { url: 'https://example.test/audio.mp4' }; },
	    output: { format: 'mp3', audio: { codec: 'mp3' } },
	  });
	  await stream.cancel();
	  await new Promise(resolve => setTimeout(resolve, 20));
	  return called;
	})()`)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(result) != "false" {
		t.Fatalf("input factory ran after cancellation: %v", result)
	}
}

func TestFFmpegStartRejectsInvalidConvertOptions(t *testing.T) {
	e := NewEngine(nil)
	defer e.Close()
	result, err := e.RunString(`(()=>{
	  const id = __gopeed_ffmpeg_create({ convert: { format: 'mp3', audio: { codec: 'mp3' } } });
	  try {
	    __gopeed_ffmpeg_start(id, { convert: { format: 'avi', audio: { codec: 'copy' } } });
	    return false;
	  } catch (error) {
	    return /unsupported conversion output format/.test(error.message);
	  } finally {
	    __gopeed_ffmpeg_cancel(id);
	  }
	})()`)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(result) != "true" {
		t.Fatalf("invalid conversion options were not rejected at start: %v", result)
	}
}

func TestFFmpegSeekableBlobInputs(t *testing.T) {
	r := blob.NewRegistry(t.TempDir())
	defer r.Close()
	var pinned, active, opened atomic.Int32
	cfg := &stream.Config{PinObjectURL: func(raw string) func() {
		release := r.Pin(raw)
		if release == nil {
			return nil
		}
		pinned.Add(1)
		active.Add(1)
		return func() { release(); active.Add(-1) }
	}}
	e := NewEngine(&Config{
		StreamConfig: cfg,
		ProxyConfig:  &base.DownloaderProxyConfig{Enable: true, Scheme: "http", Host: "127.0.0.1:1"},
	})
	defer e.Close()
	for _, name := range []string{"video", "audio"} {
		data, err := os.ReadFile("testdata/ffmpeg/" + name + ".mp4")
		if err != nil {
			t.Fatal(err)
		}
		if name == "video" {
			// Push the tail moov beyond the initial HTTP read, forcing a backwards seek.
			pos := bytes.Index(data, []byte("moov")) - 4
			if pos < 0 {
				t.Fatal("missing moov")
			}
			padding := make([]byte, 2<<20)
			binary.BigEndian.PutUint32(padding, uint32(len(padding)))
			copy(padding[4:], "free")
			data = append(data[:pos:pos], append(padding, data[pos:]...)...)
		}
		url, err := r.CreateOpener(func(ctx context.Context, q blob.OpenRequest) (io.ReadCloser, error) {
			if active.Load() == 0 || q.End < q.Offset {
				return nil, fmt.Errorf("unexpected range %+v", q)
			}
			opened.Add(1)
			return io.NopCloser(bytes.NewReader(data[q.Offset : q.End+1])), nil
		}, &blob.CreateOptions{Size: int64(len(data)), Range: true})
		if err != nil {
			t.Fatal(err)
		}
		e.Runtime.Set(name+"URL", url)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result, err := e.RunStringContext(ctx, `(async()=>{
 const stream=__gopeed_ffmpeg.merge({inputs:()=>({video:{url:videoURL},audio:{url:audioURL}})});
 return new Uint8Array(await new Response(stream).arrayBuffer());
 })()`)
	if err != nil {
		t.Fatal(err)
	}
	out, ok := result.([]byte)
	if !ok || !bytes.Contains(out, []byte("moof")) || pinned.Load() != 2 || active.Load() != 0 || opened.Load() < 3 {
		t.Fatal("invalid merge or input lifetime", len(out), pinned.Load(), active.Load(), opened.Load())
	}
}
