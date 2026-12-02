package evaluation

import (
	"github.com/MoeForge/moejs"
	"github.com/dop251/goja"
	"github.com/hajimehoshi/ekuma"
	"testing"
)

// Compiler-only control: no host APIs or prototype initialization are involved.
// This checks whether cold-path gains survive removing adapter differences.
func BenchmarkCompileBundle(b *testing.B) {
	for _, name := range []string{"bilibili", "youtube", "twitter"} {
		src := source(b, name)
		for _, engine := range []string{"goja", "moejs", "ekuma"} {
			b.Run(name+"/"+engine, func(b *testing.B) {
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					var err error
					switch engine {
					case "goja":
						_, err = goja.Compile(name, src, false)
					case "moejs":
						_, err = moejs.CompileScript(name, src)
					case "ekuma":
						_, err = ekuma.ParseUnboundScript(name, src)
					}
					if err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
