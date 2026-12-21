package izengo

import (
	"os"
	"path/filepath"
	"testing"
)

func setupTestRoot(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config", "database.yaml"),
		[]byte("test:\n  path: storage/test.db\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_ENV", "test")
	t.Setenv("SESSION_SECRET", "test-secret-test-secret-test-secret-test-secret-test-secret-test-secret")
	t.Setenv("APP_ENCRYPTION_KEY", "test-encryption-key")
	t.Setenv("JOBS_INLINE", "1")
	SetRoot(dir)
	Disconnect()
	StorageReset()
	SessionReset()
	ResetClientIP()
	t.Cleanup(func() {
		Disconnect()
		StorageReset()
		SessionReset()
		ResetClientIP()
		SetRoot("")
	})
	return dir
}

func setupTestDB(t *testing.T) string {
	t.Helper()
	dir := setupTestRoot(t)
	if _, err := DB().Exec(`CREATE TABLE IF NOT EXISTS widgets (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  price INTEGER NOT NULL DEFAULT 0,
  created_at TEXT
)`); err != nil {
		t.Fatal(err)
	}
	return dir
}
