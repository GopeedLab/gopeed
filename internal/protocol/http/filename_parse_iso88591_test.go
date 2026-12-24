package http

import "testing"

func TestParseFilenameExtendedISO88591(t *testing.T) {
	tests := []struct {
		disposition string
		want        string
	}{
		{`attachment; filename*=ISO-8859-1''%A3%20rates.pdf`, "\u00a3 rates.pdf"},
		{`attachment; filename*=iso-8859-1'en'caf%E9.txt`, "caf\u00e9.txt"},
	}
	for _, tt := range tests {
		if got := parseFilename(tt.disposition); got != tt.want {
			t.Errorf("parseFilename(%q) = %q, want %q", tt.disposition, got, tt.want)
		}
	}
}
