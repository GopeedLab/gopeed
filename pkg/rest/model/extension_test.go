package model

import (
	"testing"

	"github.com/GopeedLab/gopeed/pkg/download"
)

func TestMaskExtensionPasswordSettingsEdgeCases(t *testing.T) {
	if got := MaskExtensionPasswordSettings(nil); got != nil {
		t.Fatalf("nil extension masked = %v, want nil", got)
	}

	empty := &download.Extension{Identity: "empty"}
	masked := MaskExtensionPasswordSettings(empty)
	if masked == nil || masked.Identity != "empty" || masked.Settings != nil {
		t.Fatalf("extension without settings masked = %#v", masked)
	}
	if masked == empty {
		t.Fatal("masked extension must be a copy")
	}

	secret := &download.Extension{
		Identity: "ext",
		Settings: []*download.Setting{
			nil,
			{Name: "unset", Type: download.SettingTypePassword},
			{Name: "secret", Type: download.SettingTypePassword, Value: "plain-secret"},
			{Name: "visible", Type: download.SettingTypeString, Value: "hello"},
		},
	}
	masked = MaskExtensionPasswordSettings(secret)
	if masked.Settings[0] != nil {
		t.Fatalf("nil setting should stay nil, got %#v", masked.Settings[0])
	}
	if got := masked.Settings[1].Value; got != nil {
		t.Fatalf("unset password value = %v, want nil", got)
	}
	if got := masked.Settings[2].Value; got != ExtensionPasswordMask {
		t.Fatalf("password value = %v, want mask", got)
	}
	if got := masked.Settings[3].Value; got != "hello" {
		t.Fatalf("string value = %v, want hello", got)
	}
	if secret.Settings[2].Value != "plain-secret" {
		t.Fatalf("original extension mutated: %v", secret.Settings[2].Value)
	}

	list := MaskExtensionsPasswordSettings([]*download.Extension{nil, secret})
	if len(list) != 2 || list[0] != nil {
		t.Fatalf("masked list = %#v", list)
	}
	if got := list[1].Settings[2].Value; got != ExtensionPasswordMask {
		t.Fatalf("list password value = %v, want mask", got)
	}
}

func TestFilterMaskedExtensionSettingsEdgeCases(t *testing.T) {
	if got := FilterMaskedExtensionSettings(nil, nil); got != nil {
		t.Fatalf("nil incoming = %v, want nil", got)
	}

	incoming := map[string]any{
		"password": ExtensionPasswordMask,
		"plain":    "keep",
		"number":   float64(1),
	}
	filtered := FilterMaskedExtensionSettings(nil, incoming)
	if _, ok := filtered["password"]; !ok {
		t.Fatal("without extension metadata, password entry should pass through")
	}
	if len(filtered) != len(incoming) {
		t.Fatalf("filtered = %#v, want all entries kept", filtered)
	}

	ext := &download.Extension{Settings: []*download.Setting{
		nil,
		{Name: "password", Type: download.SettingTypePassword},
		{Name: "plain", Type: download.SettingTypeString},
	}}
	filtered = FilterMaskedExtensionSettings(ext, incoming)
	if _, ok := filtered["password"]; ok {
		t.Fatalf("masked password should be dropped: %#v", filtered)
	}
	if filtered["plain"] != "keep" || filtered["number"] != float64(1) {
		t.Fatalf("non-password entries changed: %#v", filtered)
	}
	if len(incoming) != 3 {
		t.Fatalf("incoming map mutated: %#v", incoming)
	}

	updated := FilterMaskedExtensionSettings(ext, map[string]any{"password": "new-secret"})
	if got := updated["password"]; got != "new-secret" {
		t.Fatalf("new password = %v, want new-secret", got)
	}
}
