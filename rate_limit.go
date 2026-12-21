package izengo

import (
	"fmt"
	"strings"
	"time"
)

// RateLimitTable is the database table backing the fixed-window limiter.
const RateLimitTable = "rate_limits"

// SQLiteTime formats a time for a SQLite DATETIME column.
func SQLiteTime(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04:05.000000")
}

// RateLimitEnsureTable creates the rate_limits table when missing.
func RateLimitEnsureTable() error {
	db := DB()
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS ` + RateLimitTable + ` (
  key        TEXT PRIMARY KEY,
  count      INTEGER NOT NULL DEFAULT 0,
  expires_at TEXT NOT NULL,
  updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);`); err != nil {
		return err
	}
	_, err := db.Exec("CREATE INDEX IF NOT EXISTS index_rate_limits_on_expires_at ON " + RateLimitTable + " (expires_at);")
	return err
}

// RateLimitHit atomically increments key's counter and returns the new count.
func RateLimitHit(key string, window time.Duration, now time.Time) (int64, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	now = now.UTC()
	expires := now.Add(window)
	query := fmt.Sprintf(`INSERT INTO %s (key, count, expires_at)
VALUES (?, 1, ?)
ON CONFLICT(key) DO UPDATE SET
  count      = CASE WHEN %s.expires_at <= ? THEN 1 ELSE %s.count + 1 END,
  expires_at = CASE WHEN %s.expires_at <= ? THEN ? ELSE %s.expires_at END,
  updated_at = datetime('now')
RETURNING count`, RateLimitTable, RateLimitTable, RateLimitTable, RateLimitTable, RateLimitTable)
	var count int64
	err := DB().QueryRow(query,
		key, SQLiteTime(expires),
		SQLiteTime(now), SQLiteTime(now), SQLiteTime(expires),
	).Scan(&count)
	return count, err
}

// RateLimitClear removes one key.
func RateLimitClear(key string) error {
	_, err := DB().Exec("DELETE FROM "+RateLimitTable+" WHERE key = ?", key)
	return err
}

// RateLimitSweep drops windows that ended before now.
func RateLimitSweep(now time.Time) error {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	_, err := DB().Exec("DELETE FROM "+RateLimitTable+" WHERE expires_at < ?", SQLiteTime(now))
	return err
}

// RateLimitAllow returns true when key is within limit, incrementing the
// counter as a side effect (so denied requests still count).
func RateLimitAllow(key string, limit int, window time.Duration, now ...time.Time) (bool, error) {
	ref := time.Now().UTC()
	if len(now) > 0 {
		ref = now[0].UTC()
	}
	count, err := RateLimitHit(key, window, ref)
	if err != nil {
		return false, err
	}
	if count == 1 {
		_ = RateLimitSweep(ref)
	}
	return count <= int64(limit), nil
}

// RateLimitCount reads the counter without incrementing.
func RateLimitCount(key string) (int64, error) {
	var count int64
	err := DB().QueryRow("SELECT count FROM "+RateLimitTable+" WHERE key = ? LIMIT 1", strings.TrimSpace(key)).Scan(&count)
	if err != nil {
		return 0, nil
	}
	return count, nil
}
