//go:build darwin && cgo

// Runs the same AST extraction in Gopeed's native WKWebView provider.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/GopeedLab/gopeed/internal/webview/goprovider"
	webview "github.com/GopeedLab/gopeed/pkg/download/engine/webview"
)

func init() { runtime.LockOSThread() }
func main() { os.Exit(goprovider.RunMainThreadLoop(run)) }
func run() int {
	if err := execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
func execute() error {
	input := flag.String("input", "testdata/player/base.js", "player input")
	library := flag.String("library", "testdata/player/ast.js", "AST library")
	output := flag.String("output", "", "JSON result")
	flag.Parse()
	src, err := os.ReadFile(*input)
	if err != nil {
		return err
	}
	lib, err := os.ReadFile(*library)
	if err != nil {
		return err
	}
	started := time.Now()
	page, err := goprovider.New().Open(webview.OpenOptions{Headless: true, Title: "Gopeed AST evaluation", Width: 1280, Height: 800})
	if err != nil {
		return err
	}
	defer page.Close()
	quoted, _ := json.Marshal(string(src))
	if _, err = page.Execute("()=>{" + string(lib) + ";globalThis.__playerSource=" + string(quoted) + ";return true;}"); err != nil {
		return err
	}
	setup := time.Since(started).Seconds()
	started = time.Now()
	value, err := page.Execute("()=>playerASTExtract(__playerSource)")
	elapsed := time.Since(started).Seconds()
	if err != nil {
		return err
	}
	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("unexpected result type %T", value)
	}
	var result map[string]any
	if err = json.Unmarshal([]byte(text), &result); err != nil {
		return err
	}
	data, ok := result["result"].(map[string]any)
	if !ok {
		return fmt.Errorf("missing extraction result")
	}
	code, ok := data["output"].(string)
	if !ok || code == "" {
		return fmt.Errorf("no extracted output")
	}
	if timestamp, _ := data["signature_timestamp"].(float64); timestamp <= 0 {
		return fmt.Errorf("missing signature timestamp")
	}
	found := false
	functions, _ := data["exported"].([]any)
	for _, name := range functions {
		if name == "nsigFunction" {
			found = true
		}
	}
	if !found {
		return fmt.Errorf("missing nsigFunction")
	}
	hash := sha256.Sum256([]byte(code))
	delete(data, "output")
	data["output_sha256"] = hex.EncodeToString(hash[:])
	data["output_bytes"] = len(code)
	result["engine"] = "wkwebview"
	result["setup_seconds"] = setup
	result["wall_seconds"] = elapsed
	// WebContent runs in another process. Do not report this wrapper's CPU/RSS
	// as browser CPU or browser memory.
	encoded, _ := json.MarshalIndent(result, "", "  ")
	return os.WriteFile(*output, append(encoded, '\n'), 0644)
}
