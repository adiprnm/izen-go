package izengo

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// CoercionError is returned when a value cannot be coerced to a type.
type CoercionError struct{ Message string }

func (e *CoercionError) Error() string { return e.Message }

// Type names accepted by Coerce (mirroring Izen::Base::Types).
const (
	TypeString   = "string"
	TypeText     = "text"
	TypeInteger  = "integer"
	TypeFloat    = "float"
	TypeNumeric  = "numeric"
	TypeBoolean  = "boolean"
	TypeDate     = "date"
	TypeDatetime = "datetime"
	TypeTime     = "time"
	TypeArray    = "array"
	TypeHash     = "hash"
	TypeAny      = "any"
)

func normalizeTypeName(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "", "any", "object", "interface{}":
		return TypeAny
	case ":string", "text":
		return TypeString
	case "int", "int64", "integer":
		return TypeInteger
	case "float", "float64":
		return TypeFloat
	case "numeric", "number":
		return TypeNumeric
	case "bool", "boolean":
		return TypeBoolean
	case "date":
		return TypeDate
	case "datetime":
		return TypeDatetime
	case "time":
		return TypeTime
	case "array", "slice":
		return TypeArray
	case "hash", "map":
		return TypeHash
	default:
		return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(kind)), ":")
	}
}

// Coerce converts value to the named type, returning a *CoercionError when
// impossible.
func Coerce(value any, kind string) (any, error) {
	if value == nil {
		return nil, nil
	}
	key := normalizeTypeName(kind)
	switch key {
	case TypeAny:
		return value, nil
	case TypeString:
		switch v := value.(type) {
		case string:
			return v, nil
		case []byte:
			return string(v), nil
		case bool:
			if v {
				return "true", nil
			}
			return "false", nil
		case time.Time:
			return v.Format("2006-01-02 15:04:05"), nil
		default:
			return fmt.Sprint(value), nil
		}
	case TypeInteger:
		switch v := value.(type) {
		case int:
			return v, nil
		case int64:
			return v, nil
		case int32:
			return int64(v), nil
		case float64:
			return int64(v), nil
		case float32:
			return int64(v), nil
		case bool:
			if v {
				return int64(1), nil
			}
			return int64(0), nil
		case string:
			s := strings.TrimSpace(v)
			if n, err := strconv.ParseInt(s, 10, 64); err == nil {
				return n, nil
			}
			if f, err := strconv.ParseFloat(s, 64); err == nil {
				return int64(f), nil
			}
			return nil, &CoercionError{Message: fmt.Sprintf("invalid value for integer(): %q", v)}
		default:
			return nil, &CoercionError{Message: fmt.Sprintf("cannot coerce %T to integer", value)}
		}
	case TypeFloat, TypeNumeric:
		switch v := value.(type) {
		case float64:
			return v, nil
		case float32:
			return float64(v), nil
		case int:
			return float64(v), nil
		case int64:
			return float64(v), nil
		case int32:
			return float64(v), nil
		case string:
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil {
				return nil, &CoercionError{Message: fmt.Sprintf("invalid value for float(): %q", v)}
			}
			return f, nil
		default:
			return nil, &CoercionError{Message: fmt.Sprintf("cannot coerce %T to float", value)}
		}
	case TypeBoolean:
		return coerceBoolean(value)
	case TypeDate:
		switch v := value.(type) {
		case time.Time:
			return v.Format("2006-01-02"), nil
		case string:
			s := strings.TrimSpace(v)
			if _, err := time.Parse("2006-01-02", s); err != nil {
				// Accept full timestamps and take the date part.
				if t, err2 := parseFlexibleTime(s); err2 == nil {
					return t.Format("2006-01-02"), nil
				}
				return nil, &CoercionError{Message: err.Error()}
			}
			return s, nil
		default:
			return nil, &CoercionError{Message: fmt.Sprintf("cannot coerce %T to date", value)}
		}
	case TypeDatetime, TypeTime:
		switch v := value.(type) {
		case time.Time:
			return v, nil
		case string:
			t, err := parseFlexibleTime(v)
			if err != nil {
				return nil, &CoercionError{Message: err.Error()}
			}
			return t, nil
		default:
			return nil, &CoercionError{Message: fmt.Sprintf("cannot coerce %T to time", value)}
		}
	case TypeArray:
		switch v := value.(type) {
		case []any:
			return v, nil
		case []string:
			out := make([]any, len(v))
			for i, s := range v {
				out[i] = s
			}
			return out, nil
		case string:
			if v == "" {
				return []any{}, nil
			}
			parts := strings.Split(v, ",")
			out := make([]any, len(parts))
			for i, s := range parts {
				out[i] = strings.TrimSpace(s)
			}
			return out, nil
		default:
			return []any{value}, nil
		}
	case TypeHash:
		switch v := value.(type) {
		case map[string]any:
			return v, nil
		case map[string]string:
			out := make(map[string]any, len(v))
			for k, val := range v {
				out[k] = val
			}
			return out, nil
		default:
			return nil, &CoercionError{Message: fmt.Sprintf("cannot coerce %T to hash", value)}
		}
	default:
		return nil, &CoercionError{Message: fmt.Sprintf("unsupported type %q", kind)}
	}
}

func coerceBoolean(value any) (any, error) {
	switch v := value.(type) {
	case bool:
		return v, nil
	case string:
		switch strings.TrimSpace(v) {
		case "true", "1":
			return true, nil
		case "false", "0":
			return false, nil
		}
	case int:
		if v == 1 {
			return true, nil
		}
		if v == 0 {
			return false, nil
		}
	case int64:
		if v == 1 {
			return true, nil
		}
		if v == 0 {
			return false, nil
		}
	case float64:
		if v == 1 {
			return true, nil
		}
		if v == 0 {
			return false, nil
		}
	}
	return nil, &CoercionError{Message: fmt.Sprintf("cannot coerce %v to boolean", value)}
}

// TypesValid reports whether value can be coerced to kind.
func TypesValid(value any, kind string) bool {
	_, err := Coerce(value, kind)
	return err == nil
}

var timeLayoutsWithZone = []string{
	time.RFC3339Nano,
	"2006-01-02 15:04:05.999999999 -07:00",
	"2006-01-02 15:04:05 -07:00",
	"2006-01-02 15:04:05.999999999 -0700",
	"2006-01-02 15:04:05 -0700",
	"2006-01-02 15:04:05.999999999 MST",
	"2006-01-02 15:04:05 MST",
	"2006-01-02 15:04:05Z07:00",
	"2006-01-02T15:04:05.999999999Z07:00",
	"2006-01-02T15:04:05-07:00",
	"2006-01-02T15:04:05-0700",
}

var timeLayoutsNoZone = []string{
	"2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02T15:04:05",
	"2006-01-02",
}

func parseFlexibleTime(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, errors.New("empty time value")
	}
	for _, layout := range timeLayoutsWithZone {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	for _, layout := range timeLayoutsNoZone {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t, nil
		}
	}
	if t, err := time.Parse(time.RFC1123, s); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("cannot parse time %q", raw)
}

// FormatNumber groups thousands with a dot, e.g. 65000 -> "65.000".
func FormatNumber(value int64) string {
	neg := value < 0
	if neg {
		value = -value
	}
	digits := strconv.FormatInt(value, 10)
	var parts []string
	for len(digits) > 3 {
		parts = append([]string{digits[len(digits)-3:]}, parts...)
		digits = digits[:len(digits)-3]
	}
	parts = append([]string{digits}, parts...)
	out := strings.Join(parts, ".")
	if neg {
		out = "-" + out
	}
	return out
}

// FormatMoney formats an amount as Rp65.000 (negative: -Rp1.500).
func FormatMoney(amount int64) string {
	if amount < 0 {
		return "-Rp" + FormatNumber(-amount)
	}
	return "Rp" + FormatNumber(amount)
}

// FormatDatetimeOffset is the zone used by FormatDatetimeIn.
const FormatDatetimeOffset = "+00:00"

// FormatDatetime renders t in UTC as "25 Sep 2026 01:21".
func FormatDatetime(t *time.Time) string {
	return FormatDatetimeIn(t, FormatDatetimeOffset)
}

// FormatDatetimeIn renders t in the given fixed offset.
func FormatDatetimeIn(t *time.Time, offset string) string {
	if t == nil {
		return ""
	}
	loc := time.UTC
	if offset != "" && offset != "+00:00" && offset != "UTC" {
		sign := 1
		o := offset
		if strings.HasPrefix(o, "-") {
			sign = -1
			o = o[1:]
		} else {
			o = strings.TrimPrefix(o, "+")
		}
		o = strings.Replace(o, ":", "", 1)
		if len(o) == 4 {
			h := int(o[0]-'0')*10 + int(o[1]-'0')
			m := int(o[2]-'0')*10 + int(o[3]-'0')
			loc = time.FixedZone(offset, sign*(h*3600+m*60))
		}
	}
	return t.In(loc).Format("02 Jan 2006 15:04")
}

// FormatAge renders a compact relative age (s, m, h, d).
func FormatAge(then *time.Time, now ...time.Time) string {
	if then == nil {
		return ""
	}
	ref := time.Now()
	if len(now) > 0 {
		ref = now[0]
	}
	seconds := int64(ref.Sub(*then).Seconds())
	if seconds < 0 {
		seconds = 0
	}
	switch {
	case seconds < 60:
		return fmt.Sprintf("%ds", seconds)
	case seconds < 3600:
		return fmt.Sprintf("%dm", seconds/60)
	case seconds < 86400:
		return fmt.Sprintf("%dh", seconds/3600)
	default:
		return fmt.Sprintf("%dd", seconds/86400)
	}
}
