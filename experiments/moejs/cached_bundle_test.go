//go:build darwin || linux

package evaluation

import (
	"fmt"
	"os"
	"testing"

	"github.com/MoeForge/moejs"
	"github.com/dop251/goja"
	"github.com/hajimehoshi/ekuma"
)

// Cache only the extension bundle, retaining per-event host/runtime creation.
// This is deliberately distinct from reusing a fully initialized environment.
func compileBundle(engine, source string) (func(Runtime) error, error) {
	switch engine {
	case "goja":
		program, err := goja.Compile("extension.js", source, false)
		return func(r Runtime) error {
			g := r.(*Goja)
			_, err := g.CallFunction(goja.Callable(func(_ goja.Value, _ ...goja.Value) (goja.Value, error) {
				return g.Runtime.RunProgram(program)
			}))
			return err
		}, err
	case "moejs":
		program, err := moejs.CompileScript("extension.js", source)
		return func(r Runtime) error { _, err := r.(*Moe).evalScript(program); return err }, err
	case "ekuma":
		program, err := ekuma.ParseUnboundScript("extension.js", source)
		return func(r Runtime) error {
			e := r.(*Ekuma)
			_, err := e.evalScript(e.vm.BindScript(program))
			return err
		}, err
	default:
		return nil, fmt.Errorf("unknown engine %s", engine)
	}
}

func TestCachedBundle(t *testing.T) {
	for _, engine := range []string{"goja", "moejs", "ekuma"} {
		for _, name := range []string{"bilibili", "youtube", "twitter"} {
			t.Run(engine+"/"+name, func(t *testing.T) {
				src := source(t, name)
				load, err := compileBundle(engine, src)
				if err != nil {
					t.Fatal(err)
				}
				var expected string
				for i := 0; i < 3; i++ {
					r := setupCached(t, engine, name, load)
					hash := resolveResource(t, r)
					if i > 0 && hash != expected {
						t.Fatal("cached output differs between environments")
					}
					expected = hash
					r.Close()
				}
				r := setup(t, engine, name)
				if resolveResource(t, r) != expected {
					t.Fatal("cached output differs from uncached")
				}
			})
		}
	}
}

func setupCached(t *testing.T, engine, name string, load func(Runtime) error) Runtime {
	t.Helper()
	host, err := os.ReadFile("replay.js")
	if err != nil {
		t.Fatal(err)
	}
	return resourceRuntimeCached(t, engine, name, string(host), load)
}

func resourceRuntimeCached(t *testing.T, engine, name, host string, load func(Runtime) error) Runtime {
	t.Helper()
	r, err := New(engine)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{fmt.Sprintf("var extensionName=%q;", name), host} {
		if _, err = r.Eval(s); err != nil {
			r.Close()
			t.Fatal(err)
		}
	}
	if err = load(r); err != nil {
		r.Close()
		t.Fatal(err)
	}
	return r
}
