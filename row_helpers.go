package izengo

import (
	"time"
)

// IntPtr returns a pointer to n (handy for ContractField Min/Max).
func IntPtr(n int) *int { return &n }

// BoolAttribute reads a boolean column stored as INTEGER 0/1 (or string) from a row.
func BoolAttribute(row map[string]any, key string) bool {
	if row == nil {
		return false
	}
	switch v := row[key].(type) {
	case bool:
		return v
	case int64:
		return v != 0
	case int:
		return v != 0
	case float64:
		return v != 0
	case string:
		return v == "1" || v == "true" || v == "t"
	}
	return false
}

// FloatAttribute reads a float column from a row map.
func FloatAttribute(row map[string]any, key string) float64 {
	if row == nil {
		return 0
	}
	switch v := row[key].(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int64:
		return float64(v)
	case int:
		return float64(v)
	case string:
		var f float64
		_, _ = fmtSscanFloat(v, &f)
		return f
	}
	return 0
}

// TimeAttribute reads a time column from a row map, returning nil when absent/null.
func TimeAttribute(row map[string]any, key string) *time.Time {
	if row == nil || row[key] == nil {
		return nil
	}
	switch v := row[key].(type) {
	case time.Time:
		t := v
		return &t
	case *time.Time:
		return v
	case string:
		t, err := parseFlexibleTime(v)
		if err != nil {
			return nil
		}
		return &t
	case []byte:
		t, err := parseFlexibleTime(string(v))
		if err != nil {
			return nil
		}
		return &t
	}
	return nil
}

// CoerceValue exposes type coercion as a convenience for generated modules.
func CoerceValue(value any, kind string) (any, error) {
	return Coerce(value, kind)
}
