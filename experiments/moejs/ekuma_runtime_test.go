package evaluation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/hajimehoshi/ekuma"
	"strings"
	"testing"
	"time"
)

func TestEkumaTimersAndURL(t *testing.T) {
	r, err := New("ekuma")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	v, err := r.Eval(`new Promise(resolve=>setTimeout(()=>resolve(42),2))`)
	if err != nil || fmt.Sprint(v) != "42" {
		t.Fatalf("timer: %v, %v", v, err)
	}
	scripts := []string{
		`new URL('../watch?v=1','https://EXAMPLE.com:443/a/b').href`,
		`(()=>{const u=new URL('https://x.com/a?x=1&x=2');u.host='twitter.com';u.searchParams.set('x','a b');u.searchParams.append('y','中');return u.href})()`,
		`(()=>{const u=new URL('https://example.com/video/BV123?p=1-3');return JSON.stringify([u.host,u.hostname,u.pathname,u.searchParams.get('p'),u.origin])})()`,
	}
	base, err := New("goja")
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	expected := []string{"https://example.com/watch?v=1", "https://twitter.com/a?x=a+b&y=%E4%B8%AD", `["example.com","example.com","/video/BV123","1-3","https://example.com"]`}
	for i, script := range scripts {
		a, e := base.Eval(script)
		if e != nil {
			t.Fatal(e)
		}
		b, e := r.Eval(script)
		if e != nil || b != expected[i] {
			t.Fatalf("URL difference: %v / %v, %v", a, b, e)
		}
		if a != b {
			t.Logf("existing goja URL behavior differs: %v / %v", a, b)
		}
	}
}
func TestEkumaGoInterop(t *testing.T) {
	var vm ekuma.VM
	data := map[string]any{"url": "before"}
	if err := vm.Global().Set(context.Background(), "req", vm.ValueOf(data)); err != nil {
		t.Fatal(err)
	}
	script, err := vm.ParseScript("bridge", `req.url='after';req.url`)
	if err != nil {
		t.Fatal(err)
	}
	v, err := script.Evaluate(context.Background())
	if err != nil || v.String() != "after" || data["url"] != "before" {
		t.Fatalf("conversion: %v, %v, %v", v, data, err)
	}
	t.Log("map input is copied; JS writes do not update the Go map")
	defer func() {
		if p := recover(); p == nil {
			t.Fatal("expected struct pointer to require an explicit bridge")
		} else if !strings.Contains(fmt.Sprint(p), "invalid value of type") {
			t.Fatalf("unexpected panic: %v", p)
		} else {
			t.Log(p)
		}
	}()
	vm.ValueOf(&hostInteropContext{})
}

func TestEkumaResolveWriteback(t *testing.T) {
	r := setup(t, "ekuma", "bilibili").(*Ekuma)
	req := &base.Request{URL: "https://www.bilibili.com/video/BV1BJ4m1e7g8?p=2"}
	encoded, err := json.Marshal(map[string]any{"req": req})
	if err != nil {
		t.Fatal(err)
	}
	var input map[string]any
	if err = json.Unmarshal(encoded, &input); err != nil {
		t.Fatal(err)
	}
	if err = r.vm.Global().Set(r.ctx, "hostContext", r.vm.ValueOf(input)); err != nil {
		t.Fatal(err)
	}
	value, err := r.Eval(`(async()=>{await handlers.onResolve(hostContext);for(const f of hostContext.res.files){if(f.req.labels)f.req.labels=Object.fromEntries(Object.entries(f.req.labels).map(([k,v])=>[k,String(v)]));}return JSON.stringify(hostContext.res)})()`)
	if err != nil {
		t.Fatal(err)
	}
	var res base.Resource
	if err = json.Unmarshal([]byte(fmt.Sprint(value)), &res); err != nil {
		t.Fatal(err)
	}
	if err = res.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1 || res.Files[0].Name != "BV1BJ4m1e7g8.真实扩展 Replay 测试(P2).1080p.mp4" {
		t.Fatalf("unexpected resource: %+v", res)
	}
	t.Logf("explicit Go request/JS resource bridge validated: %s", res.Files[0].Name)
}

func TestEkumaCallbackCancellation(t *testing.T) {
	r, err := newEkuma(false)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	r.evalTimeout = 30 * time.Millisecond
	_, err = r.Eval(`new Promise(resolve=>setTimeout(()=>{while(true){}},1))`)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("callback deadline: %v", err)
	}
}
