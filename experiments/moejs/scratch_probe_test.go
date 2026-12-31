//go:build darwin || linux

package evaluation

import (
	"github.com/MoeForge/moejs"
	"os"
	"runtime"
	"testing"
)

// Diagnostic only: probe the documented end-of-request scratch release before
// attributing retained temporary execution data to permanent runtime memory.
func TestMoeScratchProbe(t *testing.T) {
	if os.Getenv("GOPEED_SCRATCH_PROBE") != "1" {
		t.Skip("set GOPEED_SCRATCH_PROBE=1 for a diagnostic GC probe")
	}
	for _, name := range []string{"bilibili", "youtube", "twitter"} {
		t.Run(name, func(t *testing.T) {
			r := setup(t, "moejs", name).(*Moe)
			if _, err := r.Eval("resolveOnce()"); err != nil {
				t.Fatal(err)
			}
			settledGC(t)
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			done := make(chan struct{})
			if !r.loop.RunOnLoop(func(rt *moejs.Runtime) { rt.ReleaseCallData(); close(done) }) {
				t.Fatal("loop stopped")
			}
			<-done
			settledGC(t)
			runtime.ReadMemStats(&after)
			runtime.KeepAlive(r)
			t.Logf("heap before=%.3f MiB after=%.3f MiB reduction=%.3f MiB", float64(before.HeapAlloc)/(1<<20), float64(after.HeapAlloc)/(1<<20), float64(int64(before.HeapAlloc)-int64(after.HeapAlloc))/(1<<20))
		})
	}
}
