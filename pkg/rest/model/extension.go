package model

import "github.com/GopeedLab/gopeed/pkg/download"

// ExtensionPasswordMask is the fixed placeholder that extension APIs return
// instead of a password setting's stored value. Submitting this placeholder
// back in an update request keeps the stored value unchanged. Known tradeoff:
// a user password that is literally this placeholder cannot be written through
// these APIs.
const ExtensionPasswordMask = "********"

type InstallExtension struct {
	DevMode bool   `json:"devMode"`
	URL     string `json:"url"`
}

type UpdateExtensionSettings struct {
	Settings map[string]any `json:"settings"`
}

type SwitchExtension struct {
	Status bool `json:"status"`
}

type UpdateCheckExtensionResp struct {
	NewVersion string `json:"newVersion"`
}

// MaskExtensionPasswordSettings returns a copy of ext with password setting
// values replaced by ExtensionPasswordMask. Unset values stay nil and the
// original extension is left untouched.
func MaskExtensionPasswordSettings(ext *download.Extension) *download.Extension {
	if ext == nil {
		return nil
	}
	masked := *ext
	if len(ext.Settings) == 0 {
		return &masked
	}
	masked.Settings = make([]*download.Setting, len(ext.Settings))
	for i, setting := range ext.Settings {
		if setting == nil {
			continue
		}
		copied := *setting
		if copied.Type == download.SettingTypePassword && copied.Value != nil {
			copied.Value = ExtensionPasswordMask
		}
		masked.Settings[i] = &copied
	}
	return &masked
}

// MaskExtensionsPasswordSettings masks every extension in a list.
func MaskExtensionsPasswordSettings(exts []*download.Extension) []*download.Extension {
	masked := make([]*download.Extension, len(exts))
	for i, ext := range exts {
		masked[i] = MaskExtensionPasswordSettings(ext)
	}
	return masked
}

// FilterMaskedExtensionSettings returns a copy of incoming settings without
// masked password placeholders, so updating settings preserves stored values.
func FilterMaskedExtensionSettings(ext *download.Extension, incoming map[string]any) map[string]any {
	if incoming == nil {
		return nil
	}
	passwordNames := make(map[string]struct{})
	if ext != nil {
		for _, setting := range ext.Settings {
			if setting != nil && setting.Type == download.SettingTypePassword {
				passwordNames[setting.Name] = struct{}{}
			}
		}
	}
	filtered := make(map[string]any, len(incoming))
	for name, value := range incoming {
		if _, isPassword := passwordNames[name]; isPassword {
			if raw, ok := value.(string); ok && raw == ExtensionPasswordMask {
				continue
			}
		}
		filtered[name] = value
	}
	return filtered
}
