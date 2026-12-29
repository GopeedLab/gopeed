package base

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/GopeedLab/gopeed/pkg/util"
)

// SanitizeExtensionResult applies the same filename policy to previews and
// selected files. Drop malformed previews without losing the download.
func (r *Resource) SanitizeExtensionResult() {
	r.Name = util.ReplaceInvalidFilename(r.Name)
	for _, file := range r.Files {
		file.Name = util.ReplaceInvalidFilename(file.Name)

		if file.Thumbnail != "" && !validThumbnail(file.Thumbnail) {
			file.Thumbnail = ""
		}
	}
}

func validThumbnail(raw string) bool {
	if strings.HasPrefix(raw, "https://") {
		u, err := url.Parse(raw)
		return err == nil && u.Hostname() != "" && u.User == nil
	}
	header, encoded, ok := strings.Cut(raw, ",")
	if !ok {
		return false
	}
	switch header {
	case "data:image/jpeg;base64", "data:image/png;base64", "data:image/webp;base64":
	default:
		return false
	}
	// Sniff the prefix, then validate the remaining base64 without keeping a
	// second copy of the entire image in memory.
	decoder := base64.NewDecoder(base64.StdEncoding, strings.NewReader(encoded))
	prefix, err := io.ReadAll(io.LimitReader(decoder, 512))
	if err != nil || header != "data:"+http.DetectContentType(prefix)+";base64" {
		return false
	}
	_, err = io.Copy(io.Discard, decoder)
	return err == nil
}

// Normalize Goja integers and REST floats to the same JSON number type before
// checking a selection. The extension checks availability when the task starts.
func validateExtensionOptions(values map[string]any) error {
	if len(values) == 0 {
		return nil
	}
	encoded, err := json.Marshal(values)
	if err != nil || len(encoded) > 64<<10 {
		return fmt.Errorf("invalid or oversized extension options")
	}
	var normalized map[string]any
	if err := json.Unmarshal(encoded, &normalized); err != nil {
		return err
	}
	for name, value := range normalized {
		if name == "" || !validSelection(value) {
			return fmt.Errorf("invalid extension option %q", name)
		}
	}
	return nil
}

func validSelection(value any) bool {
	switch v := value.(type) {
	case string, float64, bool:
		return true
	case []any:
		seen := make(map[any]bool, len(v))
		for _, item := range v {
			switch item.(type) {
			case string, float64:
				_, number := item.(float64)
				_, firstNumber := v[0].(float64)
				if number != firstNumber || seen[item] {
					return false
				}
				seen[item] = true
			default:
				return false
			}
		}
		return true
	}
	return false
}

type SettingType string

const (
	SettingTypeString   SettingType = "string"
	SettingTypeNumber   SettingType = "number"
	SettingTypeBoolean  SettingType = "boolean"
	SettingTypePassword SettingType = "password"
)

type Setting struct {
	Name        string      `json:"name"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Required    bool        `json:"required"`
	Type        SettingType `json:"type"`
	Value       any         `json:"value"`
	Multiple    bool        `json:"multiple,omitempty"`

	Options []*Option `json:"options"`
}

type Option struct {
	Label string `json:"label"`
	Value any    `json:"value"`
}
