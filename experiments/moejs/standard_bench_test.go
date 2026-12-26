// SPDX-License-Identifier: 0BSD
// V8 selection and batch methodology adapted from Ekuma v0.3.0.
// SPDX-FileCopyrightText: 2026 Hajime Hoshi
package evaluation

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/experiments/moejs/internal/benchfixtures"
	"github.com/MoeForge/moejs"
	"github.com/dop251/goja"
	"github.com/hajimehoshi/ekuma"
)

func TestFetchStandardBenchmarks(t *testing.T) {
	if os.Getenv("GOPEED_FETCH_STANDARD") != "1" {
		t.Skip("set GOPEED_FETCH_STANDARD=1 to fetch checksum-pinned upstream benchmarks")
	}
	root, err := benchfixtures.Root()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	for _, s := range []*benchfixtures.Suite{benchfixtures.V8, benchfixtures.Micro} {
		if err = s.Fetch(ctx, root); err != nil {
			t.Fatal(err)
		}
	}
}

func standardEval(engine string) func(string) error {
	switch engine {
	case "goja":
		vm := goja.New()
		return func(src string) error { _, err := vm.RunString(src); return err }
	case "moejs":
		vm := moejs.NewRuntime(moejs.Options{MutableIntrinsics: true})
		return func(src string) error {
			s, err := moejs.CompileScript("benchmark", src)
			if err != nil {
				return err
			}
			_, err = vm.RunScript(s)
			return err
		}
	case "ekuma":
		vm := &ekuma.VM{}
		return func(src string) error {
			s, err := vm.ParseScript("benchmark", src)
			if err != nil {
				return err
			}
			_, err = s.Evaluate(context.Background())
			return err
		}
	default:
		panic("unknown engine " + engine)
	}
}

const standardV8Select = `
var __benchmark=(function(name){
 var suites=BenchmarkSuite.suites;
 for(var i=0;i<suites.length;i++){
  var bs=suites[i].benchmarks;
  for(var j=0;j<bs.length;j++){
   if(bs[j].name!==name)continue;
   for(var k=0;k<j;k++){bs[k].Setup();bs[k].run();bs[k].TearDown();}
   bs[j].Setup();return bs[j];
  }
 }
 throw new Error('no benchmark '+name);
})(%q);
function __run(n){for(var i=0;i<n;i++)__benchmark.run();}
`

func BenchmarkStandardV8(b *testing.B) {
	if os.Getenv("GOPEED_STANDARD_ENGINE") == "" {
		b.Skip("use measure_standard.py for isolated engine runs")
	}
	root, err := benchfixtures.Root()
	if err != nil {
		b.Fatal(err)
	}
	sources, err := benchfixtures.V8.Load(root)
	if err != nil {
		b.Fatal(err)
	}
	for _, bm := range benchfixtures.V8Benchmarks {
		// Retain one VM across b.N calibration calls, as in the upstream harness.
		var run func(string) error
		b.Run(bm.Name, func(b *testing.B) {
			if run == nil {
				run = standardEval(os.Getenv("GOPEED_STANDARD_ENGINE"))
				for _, src := range []string{sources["base.js"], sources[bm.File], fmt.Sprintf(standardV8Select, bm.Name)} {
					if err := run(src); err != nil {
						b.Fatal(err)
					}
				}
			}
			b.ResetTimer()
			if err := run(fmt.Sprintf("__run(%d)", b.N)); err != nil {
				b.Fatal(err)
			}
		})
	}
}

func BenchmarkStandardMicro(b *testing.B) {
	if os.Getenv("GOPEED_STANDARD_ENGINE") == "" {
		b.Skip("use measure_standard.py for isolated engine runs")
	}
	root, err := benchfixtures.Root()
	if err != nil {
		b.Fatal(err)
	}
	sources, err := benchfixtures.Micro.Load(root)
	if err != nil {
		b.Fatal(err)
	}
	src, names, err := benchfixtures.Microbench(sources["microbench.js"])
	if err != nil {
		b.Fatal(err)
	}
	for _, name := range names {
		var run func(string) error
		b.Run(name, func(b *testing.B) {
			if run == nil {
				run = standardEval(os.Getenv("GOPEED_STANDARD_ENGINE"))
				if err := run(src); err != nil {
					b.Fatal(err)
				}
			}
			b.ResetTimer()
			if err := run(fmt.Sprintf(`if (!(%s(%d)>0)) throw new Error(%q);`, name, b.N, name+" failed")); err != nil {
				b.Fatal(err)
			}
		})
	}
}
