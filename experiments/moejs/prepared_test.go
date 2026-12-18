package evaluation

import "testing"

func TestPreparedExtensions(t *testing.T) {
	for _, name := range []string{"bilibili", "youtube", "twitter"} {
		for _, engine := range []string{"goja", "moejs", "ekuma"} {
			t.Run(name+"/"+engine, func(t *testing.T) {
				r := setup(t, engine, name)
				want, err := r.Eval("resolveOnce()")
				if err != nil {
					t.Fatal(err)
				}
				call, err := r.Prepare("resolveOnce()")
				if err != nil {
					t.Fatal(err)
				}
				for i := 0; i < 3; i++ {
					got, err := call()
					if err != nil || got != want {
						t.Fatalf("prepared result differs: %v / %v, %v", want, got, err)
					}
				}
			})
		}
	}
}
