package download

import (
	"encoding/json"
	"fmt"
)

// Multiple settings use the same homogeneous string or number arrays as file options.
func validateMultiSetting(field *Setting) error {
	if len(field.Options) == 0 {
		return fmt.Errorf("multiple setting %q requires options", field.Name)
	}
	// A required selection can be left for the user to supply on first save.
	values, err := multiSettingValues(field, field.Value, field.Value != nil)
	if err != nil {
		return err
	}
	field.Value = values
	return nil
}

func multiChoiceType(kind SettingType, value any) bool {
	switch value.(type) {
	case string:
		return kind == SettingTypeString
	case float64:
		return kind == SettingTypeNumber
	}
	return false
}

func multiSettingValues(field *Setting, value any, enforceRequired bool) ([]any, error) {
	// REST and MCP decode to []any. Direct Go callers may also supply typed slices.
	values, ok := value.([]any)
	if !ok && value != nil {
		raw, err := json.Marshal(value)
		if err != nil || json.Unmarshal(raw, &values) != nil {
			return nil, fmt.Errorf("setting %q expects an array", field.Name)
		}
	}
	if enforceRequired && field.Required && len(values) == 0 {
		return nil, fmt.Errorf("setting %q requires at least one selection", field.Name)
	}
	allowed := make(map[any]bool, len(field.Options))
	for _, option := range field.Options {
		if option == nil || !multiChoiceType(field.Type, option.Value) || allowed[option.Value] {
			return nil, fmt.Errorf("invalid or duplicate option for setting %q", field.Name)
		}
		allowed[option.Value] = true
	}
	for _, item := range values {
		if !multiChoiceType(field.Type, item) || !allowed[item] {
			return nil, fmt.Errorf("invalid or duplicate selection for setting %q", field.Name)
		}
		delete(allowed, item)
	}
	return append([]any{}, values...), nil
}

func mergeMultiSetting(old, next *Setting) any {
	values, _ := old.Value.([]any)
	if !old.Multiple && old.Value != nil {
		values = []any{tryParse(old.Value, old.Type)}
	}
	allowed := make(map[any]bool, len(next.Options))
	for _, option := range next.Options {
		allowed[option.Value] = true
	}
	kept := make([]any, 0, len(values))
	for _, value := range values {
		if multiChoiceType(next.Type, value) && allowed[value] {
			kept = append(kept, value)
		}
	}
	if len(kept) > 0 || old.Multiple && len(values) == 0 && !next.Required {
		return kept
	}
	return next.Value
}
