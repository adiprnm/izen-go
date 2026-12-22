package izengo

import "time"

// BoolInt converts a bool to SQLite's 0/1.
func BoolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// TimeValue formats an optional time for SQLite binding (nil stays nil).
func TimeValue(value *time.Time) any {
	if value == nil {
		return nil
	}
	return SQLiteTime(*value)
}

// StringValue unwraps an optional string for SQLite binding (nil stays nil).
func StringValue(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}
