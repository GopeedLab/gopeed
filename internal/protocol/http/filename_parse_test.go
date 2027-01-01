package http

import (
	"testing"
)

func TestParseFilenameMatchesExactParameter(t *testing.T) {
	tests := []struct {
		name        string
		disposition string
		want        string
	}{
		{"similar parameter name", "attachment; x-filename*=UTF-8''preview.zip; filename=release.zip", "release.zip"},
		{"quoted parameter value", `attachment; note="text; filename*=UTF-8''preview.zip"; filename=release.zip`, "release.zip"},
		{"escaped backslash in preceding parameter", `attachment; note="text\\"; filename*=UTF-8''release%2520.zip`, "release%20.zip"},
		{"extended filename takes precedence", "attachment; filename=release.zip; filename*=UTF-8''preview.zip", "preview.zip"},
		{"Latin-1 extended filename", "attachment; filename=cafe.txt; filename*=iso-8859-1'fr'caf%E9%2Bnotes.txt", "café+notes.txt"},
		{"GBK extended filename", "attachment; filename=download.zip; filename*=GBK''%B2%E2%CA%D4.zip", "测试.zip"},
		{"GB2312 extended filename", "attachment; filename*=gb2312''%B2%E2%CA%D4%20(1).zip", "测试 (1).zip"},
		{"Shift_JIS extended filename", "attachment; filename*=Shift_JIS'ja'%83e%83X%83g.zip", "テスト.zip"},
		{"unknown charset", "attachment; filename*=x-unknown''report.zip", "report.zip"},
		{"quoted extended filename", `attachment; filename="report.zip"; filename*="UTF-8''%E6%B5%8B%E8%AF%95.zip"`, "测试.zip"},
		{"quoted extended filename with semicolon", `attachment; filename*="UTF-8''a;b.zip"; size=3`, "a;b.zip"},
		{"adjacent encoded words", `attachment; filename="=?UTF-8?Q?caf=C3=A9?= =?UTF-8?Q?_notes.pdf?="`, "café notes.pdf"},
		{"UTF8 aliases with plain extension", `attachment; filename="=?UTF8?B?5rWL?= =?UTF8?B?6K+V?=.zip"`, "测试.zip"},
		{"GBK encoded word", `attachment; filename="=?GBK?B?suLK1C56aXA=?="`, "测试.zip"},
		{"GB2312 encoded word in Q encoding", `attachment; filename="=?gb2312?Q?=B2=E2=CA=D4.zip?="`, "测试.zip"},
		{"Shift_JIS encoded words", `attachment; filename="=?Shift_JIS?B?g2WDWINn?= =?Shift_JIS?B?LnppcA==?="`, "テスト.zip"},
		{"unquoted Big5 encoded word", "attachment; filename==?Big5?B?tPq41S56aXA=?=; size=3", "測試.zip"},
		{"lowercase utf8 alias", `attachment; filename="=?utf8?B?5rWL6K+VLnppcA==?="`, "测试.zip"},
		{"UTF8 character split across encoded words", `attachment; filename="=?UTF8?B?5rU=?= =?UTF8?B?iw==?=.zip"`, "测.zip"},
		{"unknown encoded word charset", `attachment; filename="=?x-unknown?B?YQ==?="`, "=?x-unknown?B?YQ==?="},
		{"unsupported encoded word charset", `attachment; filename="=?iso-2022-kr?B?YQ==?="`, "=?iso-2022-kr?B?YQ==?="},
		{"invalid encoded word", `attachment; filename="=?UTF8?B?%21?="`, "=?UTF8?B?!?="},
		{"fallback matches the full name", "attachment; x-filename=preview.zip; filename= release notes.zip", "release notes.zip"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseFilename(tt.disposition); got != tt.want {
				t.Errorf("parseFilename() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestParseFilenameWithAmpersand tests the fix for filenames containing & character
// Issue: filenames with & are HTML-encoded as &amp; and then truncated at the semicolon
func TestParseFilenameWithAmpersand(t *testing.T) {
	tests := []struct {
		name        string
		disposition string
		want        string
	}{
		{
			name:        "quoted filename with &amp;",
			disposition: `attachment; filename="查询处理&amp;优化.pptx"`,
			want:        "查询处理&优化.pptx",
		},
		{
			name:        "unquoted filename with &amp;",
			disposition: `attachment; filename=test&amp;file.txt`,
			want:        "test&file.txt",
		},
		{
			name:        "quoted filename with &amp; and extra params",
			disposition: `attachment; filename="test&amp;file.txt"; charset=utf-8`,
			want:        "test&file.txt",
		},
		{
			name:        "filename with multiple HTML entities",
			disposition: `attachment; filename="test&amp;&lt;&gt;.txt"`,
			want:        "test&<>.txt",
		},
		{
			name:        "normal filename without entities",
			disposition: `attachment; filename="normal.txt"`,
			want:        "normal.txt",
		},
		{
			name:        "filename with actual ampersand (no encoding)",
			disposition: `attachment; filename="test&file.txt"`,
			want:        "test&file.txt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseFilename(tt.disposition)
			if got != tt.want {
				t.Errorf("parseFilename() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestParseFilenameLeadingWhitespace checks that whitespace after "=" does not
// cut the last characters off a value that is followed by more parameters.
func TestParseFilenameLeadingWhitespace(t *testing.T) {
	tests := []struct {
		name        string
		disposition string
		want        string
	}{
		{
			name:        "extended filename with space after equals and more params",
			disposition: "attachment; filename*= UTF-8''report.zip; filename=report.zip",
			want:        "report.zip",
		},
		{
			name:        "unquoted filename with space after equals and more params",
			disposition: `attachment; filename= my report.zip; size=3`,
			want:        "my report.zip",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseFilename(tt.disposition)
			if got != tt.want {
				t.Errorf("parseFilename() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestFindParamValueEnd tests the helper function for finding parameter value boundaries
func TestFindParamValueEnd(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  int
	}{
		{
			name:  "quoted value with semicolon inside",
			value: `"test&amp;file.txt"; charset=utf-8`,
			want:  19, // Position of semicolon after closing quote
		},
		{
			name:  "quoted value without semicolon after",
			value: `"test.txt"`,
			want:  -1,
		},
		{
			name:  "unquoted value with semicolon",
			value: `test.txt; charset=utf-8`,
			want:  8,
		},
		{
			name:  "unquoted value without semicolon",
			value: `test.txt`,
			want:  -1,
		},
		{
			name:  "leading whitespace before unquoted value",
			value: `  test.txt; charset=utf-8`,
			want:  10, // index into the untrimmed input
		},
		{
			name:  "leading whitespace before quoted value",
			value: ` "a;b.txt"; charset=utf-8`,
			want:  10, // index into the untrimmed input
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := findParamValueEnd(tt.value)
			if got != tt.want {
				t.Errorf("findParamValueEnd() = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestUnescapeHTMLEntities tests HTML entity unescaping
func TestUnescapeHTMLEntities(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "ampersand",
			in:   "test&amp;file.txt",
			want: "test&file.txt",
		},
		{
			name: "less than and greater than",
			in:   "&lt;test&gt;.txt",
			want: "<test>.txt",
		},
		{
			name: "quote",
			in:   "test&quot;file.txt",
			want: "test\"file.txt",
		},
		{
			name: "multiple entities",
			in:   "a&amp;b&lt;c&gt;d&quot;e",
			want: "a&b<c>d\"e",
		},
		{
			name: "no entities",
			in:   "normal.txt",
			want: "normal.txt",
		},
		{
			name: "escaped ampersand before entity name is decoded once",
			in:   "a&amp;lt;b.txt",
			want: "a&lt;b.txt",
		},
		{
			name: "escaped ampersand before quote entity is decoded once",
			in:   "a&amp;quot;b.txt",
			want: "a&quot;b.txt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Run repeatedly so that an order-dependent implementation fails reliably.
			for i := 0; i < 200; i++ {
				got := unescapeHTMLEntities(tt.in)
				if got != tt.want {
					t.Fatalf("unescapeHTMLEntities() = %q, want %q (run %d)", got, tt.want, i)
				}
			}
		})
	}
}

func TestAppendFilenameExtension(t *testing.T) {
	tests := []struct {
		name        string
		filename    string
		contentType string
		want        string
	}{
		{
			name:        "adds extension from content type",
			filename:    "download",
			contentType: "image/png",
			want:        "download.png",
		},
		{
			name:        "parses MIME parameters",
			filename:    "download",
			contentType: "image/png; charset=binary",
			want:        "download.png",
		},
		{
			name:        "preserves existing extension",
			filename:    "download.zip",
			contentType: "application/zip",
			want:        "download.zip",
		},
		{
			name:        "ignores invalid content type",
			filename:    "download",
			contentType: "not a content type",
			want:        "download",
		},
		{
			name:        "keeps name for generic binary type",
			filename:    "kubectl",
			contentType: "application/octet-stream",
			want:        "kubectl",
		},
		{
			name:        "uses .txt for plain text",
			filename:    "README",
			contentType: "text/plain; charset=utf-8",
			want:        "README.txt",
		},
		{
			name:        "uses .jpg for JPEG images",
			filename:    "photo",
			contentType: "image/jpeg",
			want:        "photo.jpg",
		},
		{
			name:        "uses .html for HTML pages",
			filename:    "about",
			contentType: "text/html; charset=utf-8",
			want:        "about.html",
		},
		{
			name:        "uses .mp4 for MP4 videos",
			filename:    "clip",
			contentType: "video/mp4",
			want:        "clip.mp4",
		},
		{
			name:        "ignores unknown content type",
			filename:    "download",
			contentType: "application/x-gopeed-unknown",
			want:        "download",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := appendFilenameExtension(tt.filename, tt.contentType)
			if got != tt.want {
				t.Errorf("appendFilenameExtension() = %q, want %q", got, tt.want)
			}
		})
	}
}
