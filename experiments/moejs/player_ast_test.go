//go:build darwin || linux

package evaluation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/MoeForge/moejs"
	"github.com/dop251/goja"
	"github.com/hajimehoshi/ekuma"
)

// Dedicated process worker: real player source, real library extraction, no HTTP.
func TestPlayerASTWorker(t *testing.T) {
	if os.Getenv("GOPEED_PLAYER_WORKER") != "1" {
		t.Skip("isolated player AST worker")
	}
	engine := os.Getenv("PLAYER_ENGINE")
	source, err := os.ReadFile("testdata/player/base.js")
	if err != nil {
		t.Fatal(err)
	}
	library, err := os.ReadFile("testdata/player/ast.js")
	if err != nil {
		t.Fatal(err)
	}
	quoted, _ := json.Marshal(string(source))
	started := time.Now()
	var eval func(string) (string, error)
	var run func() (string, error)
	switch engine {
	case "goja":
		vm := goja.New()
		eval = func(s string) (string, error) {
			v, e := vm.RunString(s)
			if e != nil {
				return "", e
			}
			return v.String(), nil
		}
		s, e := goja.Compile("call", "playerASTExtract(__playerSource)", false)
		if e != nil {
			t.Fatal(e)
		}
		run = func() (string, error) {
			v, e := vm.RunProgram(s)
			if e != nil {
				return "", e
			}
			return v.String(), nil
		}
	case "moejs":
		vm := moejs.NewRuntime(moejs.Options{MutableIntrinsics: true})
		eval = func(src string) (string, error) {
			s, e := moejs.CompileScript("setup", src)
			if e != nil {
				return "", e
			}
			v, e := vm.RunScript(s)
			if e != nil {
				return "", e
			}
			return v.String(), nil
		}
		s, e := moejs.CompileScript("call", "playerASTExtract(__playerSource)")
		if e != nil {
			t.Fatal(e)
		}
		run = func() (string, error) {
			v, e := vm.RunScript(s)
			if e != nil {
				return "", e
			}
			return v.String(), nil
		}
	case "ekuma":
		vm := &ekuma.VM{}
		ctx, cancel := context.WithTimeout(context.Background(), 170*time.Second)
		defer cancel()
		eval = func(src string) (string, error) {
			s, e := vm.ParseScript("setup", src)
			if e != nil {
				return "", e
			}
			v, e := s.Evaluate(ctx)
			if e != nil {
				return "", e
			}
			return v.String(), nil
		}
		s, e := vm.ParseScript("call", "playerASTExtract(__playerSource)")
		if e != nil {
			t.Fatal(e)
		}
		run = func() (string, error) {
			v, e := s.Evaluate(ctx)
			if e != nil {
				return "", e
			}
			return v.String(), nil
		}
	default:
		t.Fatal("unknown engine", engine)
	}
	for _, src := range []string{string(library), "var __playerSource=" + string(quoted) + ";"} {
		if _, err = eval(src); err != nil {
			t.Fatal(err)
		}
	}
	setup := time.Since(started).Seconds()
	runtime.GC()
	before := selfUsage(t)
	started = time.Now()
	text, err := run()
	elapsed := time.Since(started).Seconds()
	after := selfUsage(t)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err = json.Unmarshal([]byte(text), &result); err != nil {
		t.Fatal(err)
	}
	data, ok := result["result"].(map[string]any)
	if !ok {
		t.Fatal("missing result")
	}
	output, ok := data["output"].(string)
	if !ok || output == "" {
		t.Fatal("missing extracted output")
	}
	if timestamp, _ := data["signature_timestamp"].(float64); timestamp <= 0 {
		t.Fatal("signature timestamp extraction failed")
	}
	functions, _ := data["exported"].([]any)
	found := false
	for _, name := range functions {
		if name == "nsigFunction" {
			found = true
		}
	}
	if !found {
		t.Fatal("nsigFunction extraction failed")
	}
	hash := sha256.Sum256([]byte(output))
	delete(data, "output")
	data["output_sha256"] = hex.EncodeToString(hash[:])
	data["output_bytes"] = len(output)
	result["engine"] = engine
	result["setup_seconds"] = setup
	result["wall_seconds"] = elapsed
	result["cpu_seconds"] = float64(timevalNS(after.Utime)-timevalNS(before.Utime)+timevalNS(after.Stime)-timevalNS(before.Stime)) / 1e9
	peak := int64(after.Maxrss)
	if runtime.GOOS == "linux" {
		peak *= 1024
	}
	result["peak_rss_bytes"] = peak
	encoded, _ := json.MarshalIndent(result, "", "  ")
	if err = os.WriteFile(os.Getenv("PLAYER_OUTPUT"), append(encoded, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	t.Log(string(encoded))
}
