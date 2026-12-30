package hls

import (
	"net/url"
	"testing"
)

func TestParseMediaSegmentURIEscapesBarePercent(t *testing.T) {
	base := mustURL(t, "https://cdn.example.com/vod/index.m3u8")
	tests := []struct {
		name string
		ref  string
		want string
	}{
		{"normal relative path", "seg01.ts", "https://cdn.example.com/vod/seg01.ts"},
		{"bare percent at end of name", "100%.ts", "https://cdn.example.com/vod/100%25.ts"},
		{"bare percent before non-hex", "video%2.ts", "https://cdn.example.com/vod/video%252.ts"},
		{"bare percent in parent-relative path", "../media/50%.ts", "https://cdn.example.com/media/50%25.ts"},
		{"query with percent resolves against base", "seg.ts?token=abc%", "https://cdn.example.com/vod/seg.ts?token=abc%"},
		{"valid percent encoding unchanged", "a%20b.ts", "https://cdn.example.com/vod/a%20b.ts"},
		{"leading colon in first segment", "10:00:00.ts", "https://cdn.example.com/vod/10:00:00.ts"},
		{"absolute url with bare percent", "https://other.example.com/a%.ts", "https://other.example.com/a%25.ts"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := "#EXTM3U\n#EXTINF:5,\n" + tt.ref + "\n#EXT-X-ENDLIST\n"
			media, err := ParseMedia(content, base)
			if err != nil {
				t.Fatalf("ParseMedia: %v", err)
			}
			got := media.Segments[0].URI
			if got != tt.want {
				t.Fatalf("segment URI = %q, want %q", got, tt.want)
			}
			u, err := url.Parse(got)
			if err != nil || !u.IsAbs() {
				t.Fatalf("segment URI is not an absolute fetchable URL: %q (%v)", got, err)
			}
		})
	}
}

func TestResolveURLFallbackOnUnescapableRef(t *testing.T) {
	base := mustURL(t, "https://cdn.example.com/vod/index.m3u8")
	// A control character is rejected by url.Parse even after escaping bare "%",
	// so resolveURL keeps its original fallback of returning ref unchanged.
	ref := "100%\x7fseg.ts"
	if got := resolveURL(base, ref); got != ref {
		t.Fatalf("resolveURL = %q, want fallback %q", got, ref)
	}
}
