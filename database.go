package izengo

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

// Database owns the process SQLite connection pool. The database file is read
// from config/database.yaml for the current APP_ENV (default "development").
var (
	dbMu       sync.Mutex
	dbInstance *sql.DB
	dbConnPath string
)

const DefaultBusyTimeoutMS = 5000

// DBEnv returns the active environment name.
func DBEnv() string {
	return Env("APP_ENV", "development")
}

// Env returns an environment variable or fallback when unset/empty.
func Env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

// DBConfigPath finds config/database.yaml or .yml under Root().
func DBConfigPath() (string, error) {
	return findConfigFile(Root(), "config/database.yaml", "config/database.yml")
}

// DBConfig loads the parsed database config file.
func DBConfig() (map[string]any, error) {
	path, err := DBConfigPath()
	if err != nil {
		return nil, err
	}
	return LoadYAML(path)
}

// DBPath resolves the SQLite database path for the current environment.
func DBPath() (string, error) {
	cfg, err := DBConfig()
	if err != nil {
		return "", err
	}
	envCfg, ok := cfg[DBEnv()].(map[string]any)
	if !ok {
		return "", fmt.Errorf("no database configuration for environment %q", DBEnv())
	}
	raw, ok := envCfg["path"].(string)
	if !ok || raw == "" {
		return "", fmt.Errorf("database configuration for %q has no path", DBEnv())
	}
	if filepath.IsAbs(raw) {
		return filepath.Clean(raw), nil
	}
	root := Root()
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	return filepath.Join(root, raw), nil
}

// BusyTimeoutMS reads SQLITE_BUSY_TIMEOUT (ms) or falls back to 5000.
func BusyTimeoutMS() int {
	raw := os.Getenv("SQLITE_BUSY_TIMEOUT")
	if raw == "" {
		return DefaultBusyTimeoutMS
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return DefaultBusyTimeoutMS
	}
	return n
}

// DB returns the process-wide SQLite connection, opening it lazily.
// The common path is a cached lookup: resolving DBPath() rereads and parses
// config/database.yaml, so it must not run on every query.
func DB() *sql.DB {
	dbMu.Lock()
	if dbInstance != nil {
		db := dbInstance
		dbMu.Unlock()
		return db
	}
	dbMu.Unlock()
	db, err := OpenDB()
	if err != nil {
		panic(err)
	}
	return db
}

// OpenDB returns the process-wide SQLite connection or an error.
func OpenDB() (*sql.DB, error) {
	path, err := DBPath()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}

	dbMu.Lock()
	defer dbMu.Unlock()
	if dbInstance != nil {
		if dbConnPath == path {
			return dbInstance, nil
		}
		_ = dbInstance.Close()
		dbInstance = nil
	}

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(%d)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)",
		filepath.ToSlash(path), BusyTimeoutMS())
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// Keep the pool warm under concurrent requests. With database/sql's
	// defaults (MaxIdleConns=2) bursts of requests open new SQLite connections,
	// and every new connection parses the schema and applies PRAGMAs, which is
	// far more expensive than reusing an idle one. SQLite WAL supports many
	// concurrent readers; writes remain serialized by SQLite itself.
	db.SetMaxOpenConns(32)
	db.SetMaxIdleConns(32)
	if _, err := db.Exec("PRAGMA journal_mode = WAL"); err != nil {
		_ = db.Close()
		return nil, err
	}
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		_ = db.Close()
		return nil, err
	}
	if _, err := db.Exec(fmt.Sprintf("PRAGMA busy_timeout = %d", BusyTimeoutMS())); err != nil {
		_ = db.Close()
		return nil, err
	}
	dbInstance, dbConnPath = db, path
	return db, nil
}

// Disconnect closes the cached connection, if any.
func Disconnect() {
	dbMu.Lock()
	defer dbMu.Unlock()
	if dbInstance != nil {
		_ = dbInstance.Close()
	}
	dbInstance = nil
	dbConnPath = ""
}

// ResetDatabase flushes cached connection state (alias of Disconnect).
func ResetDatabase() { Disconnect() }
