package download

import (
	"reflect"
	"testing"
)

func TestMultipleSettingValidationAndUpgrade(t *testing.T) {
	languages := func(values ...string) *Setting {
		f := &Setting{Name: "langs", Type: SettingTypeString, Multiple: true}
		for _, v := range values {
			f.Options = append(f.Options, &Option{Label: v, Value: v})
		}
		return f
	}
	for _, field := range []*Setting{
		languages(), languages("zh", "zh"),
		{Name: "test", Type: SettingTypeBoolean, Multiple: true, Options: []*Option{{Value: true}}},
		{Name: "test", Type: SettingTypeString, Multiple: true, Options: []*Option{nil}},
		{Name: "test", Type: SettingTypeString, Multiple: true, Options: []*Option{{Value: "en"}}, Value: "en"},
		{Name: "test", Type: SettingTypeNumber, Multiple: true, Options: []*Option{{Value: "1"}}},
	} {
		if validateMultiSetting(field) == nil {
			t.Fatalf("invalid definition %+v", field)
		}
	}
	ext := &Extension{Settings: []*Setting{{Name: "langs", Type: SettingTypeString, Value: "en"}}}
	upgrade := func(field *Setting, want any) {
		t.Helper()
		next := &Extension{Name: "test", Title: "Test", Version: "1.0", Settings: []*Setting{field}}
		if err := next.validate(); err != nil {
			t.Fatal(err)
		}
		if err := ext.update(next); err != nil {
			t.Fatal(err)
		}
		if got := ext.Settings[0]; got.Multiple != field.Multiple || got.Required != field.Required || !reflect.DeepEqual(got.Value, want) {
			t.Fatalf("after update: %+v, want %v", got, want)
		}
	}
	upgrade(languages("zh", "en"), []any{"en"})
	ext.Settings[0].Value = []any{"en", "zh"}
	snapshot := ext.snapshot()
	snapshot.Settings[0].Value.([]any)[0] = "other"
	if ext.Settings[0].Value.([]any)[0] != "en" {
		t.Fatal("snapshot shares a mutable selection")
	}
	upgrade(languages("en", "jp"), []any{"en"})
	next := languages("fr", "jp")
	next.Value = []any{"fr"}
	next.Required = true
	upgrade(next, []any{"fr"})
	upgrade(&Setting{Name: "langs", Type: SettingTypeString, Value: "jp"}, "jp")
}

func TestExtensionPasswordUpgrade(t *testing.T) {
	ext := &Extension{Settings: []*Setting{{Name: "token", Type: SettingTypeString, Value: "saved"}}}
	for _, kind := range []SettingType{SettingTypePassword, SettingTypeString} {
		next := &Extension{Settings: []*Setting{{Name: "token", Type: kind}}}
		if err := ext.update(next); err != nil {
			t.Fatal(err)
		}
		field := ext.Settings[0]
		if field.Type != kind || (kind == SettingTypePassword && field.Value != "saved") || (kind == SettingTypeString && field.Value != nil) {
			t.Fatalf("unexpected credential migration to %s", kind)
		}
	}
}
