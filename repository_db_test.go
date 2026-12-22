package izengo

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestDBReusesPooledConnection(t *testing.T) {
	setupTestDB(t)
	db := DB()
	if got := db.Stats().MaxOpenConnections; got != 32 {
		t.Fatalf("MaxOpenConnections = %d, want 32", got)
	}
	if DB() != db {
		t.Fatal("DB() should reuse the cached connection")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := NewRepository().Query("SELECT 1"); err != nil {
				t.Errorf("query: %v", err)
			}
		}()
	}
	wg.Wait()
	stats := db.Stats()
	if stats.OpenConnections == 0 || stats.OpenConnections > 32 || stats.Idle == 0 {
		t.Fatalf("pool stats after concurrent queries = %+v", stats)
	}
	Disconnect()
	if DB() == db {
		t.Fatal("Disconnect() should drop the cached connection")
	}
}

func TestDatabaseConfigAndPragmas(t *testing.T) {
	root := setupTestRoot(t)
	path, err := DBPath()
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(root, "storage", "test.db") {
		t.Fatalf("path = %q", path)
	}
	var foreignKeys int
	if err := DB().QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil || foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d err %v", foreignKeys, err)
	}
	var timeout int
	if err := DB().QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil || timeout != 5000 {
		t.Fatalf("busy_timeout = %d err %v", timeout, err)
	}
}

func TestRepositoryQueryAndTransactions(t *testing.T) {
	setupTestDB(t)
	repo := NewRepository()
	if _, err := repo.Exec("INSERT INTO widgets (name, price, created_at) VALUES (?, ?, ?)", "A", 100, SQLiteTime(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))); err != nil {
		t.Fatal(err)
	}
	rows, err := repo.Query("SELECT * FROM widgets ORDER BY id")
	if err != nil || len(rows) != 1 {
		t.Fatalf("query = %v %v", rows, err)
	}
	if StringAttribute(rows[0], "name") != "A" || IntAttribute(rows[0], "price") != 100 {
		t.Fatalf("row = %#v", rows[0])
	}
	row, err := repo.FindOne("SELECT * FROM widgets WHERE id = ?", 1)
	if err != nil || row == nil || StringAttribute(row, "name") != "A" {
		t.Fatalf("find = %v %v", row, err)
	}
	missing, err := repo.FindOne("SELECT * FROM widgets WHERE id = ?", 999)
	if err != nil || missing != nil {
		t.Fatalf("missing = %v %v", missing, err)
	}

	err = repo.Transaction(context.Background(), func(ctx context.Context) error {
		if _, err := repo.ExecContext(ctx, "INSERT INTO widgets (name, price) VALUES (?, ?)", "B", 200); err != nil {
			return err
		}
		// Nested Transaction runs in place.
		return repo.Transaction(ctx, func(ctx context.Context) error {
			_, err := repo.ExecContext(ctx, "INSERT INTO widgets (name, price) VALUES (?, ?)", "C", 300)
			return err
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, _ = repo.Query("SELECT * FROM widgets")
	if len(rows) != 3 {
		t.Fatalf("expected 3 rows after commit, got %d", len(rows))
	}

	boom := errors.New("boom")
	err = repo.Transaction(context.Background(), func(ctx context.Context) error {
		if _, err := repo.ExecContext(ctx, "INSERT INTO widgets (name, price) VALUES (?, ?)", "D", 400); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	rows, _ = repo.Query("SELECT * FROM widgets")
	if len(rows) != 3 {
		t.Fatalf("expected rollback to leave 3 rows, got %d", len(rows))
	}

	err = repo.Transaction(context.Background(), func(ctx context.Context) error {
		if err := repo.Savepoint(ctx, func(ctx context.Context) error {
			if _, err := repo.ExecContext(ctx, "INSERT INTO widgets (name, price) VALUES (?, ?)", "E", 500); err != nil {
				return err
			}
			return boom
		}); !errors.Is(err, boom) {
			return err
		}
		_, err := repo.ExecContext(ctx, "INSERT INTO widgets (name, price) VALUES (?, ?)", "F", 600)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, _ = repo.Query("SELECT name FROM widgets ORDER BY id")
	if len(rows) != 4 || StringAttribute(rows[3], "name") != "F" {
		t.Fatalf("savepoint result = %#v", rows)
	}
}

func TestHealthProbe(t *testing.T) {
	setupTestDB(t)
	if err := EnsureSchemaMigrations(); err != nil {
		t.Fatal(err)
	}
	if Health()["status"] != "ok" {
		t.Fatalf("empty schema health = %v", Health())
	}
	if _, err := DB().Exec("INSERT INTO schema_migrations (version) VALUES (5)"); err != nil {
		t.Fatal(err)
	}
	result := Health()
	if result["status"] != "ok" || result["database"] != "ok" || result["migration"] != int64(5) {
		t.Fatalf("health = %#v", result)
	}
	if !HealthOK() {
		t.Fatal("HealthOK should be true")
	}
}

func TestRequestCacheClearAndOutside(t *testing.T) {
	ctx := RequestCacheBegin(context.Background())
	a := RequestCacheFetch(ctx, "k", func() any { return "v1" })
	b := RequestCacheFetch(ctx, "k", func() any { return "v2" })
	if a != "v1" || b != "v1" {
		t.Fatalf("cache = %v %v", a, b)
	}
	RequestCacheClear(ctx, "k")
	c := RequestCacheFetch(ctx, "k", func() any { return "v3" })
	if c != "v3" {
		t.Fatalf("after clear = %v", c)
	}
	RequestCacheFetch(ctx, "x", func() any { return 1 })
	RequestCacheClear(ctx, "")
	if v := RequestCacheFetch(ctx, "x", func() any { return 2 }); v != 2 {
		t.Fatalf("after clear all = %v", v)
	}
	if v := RequestCacheFetch(context.Background(), "k", func() any { return "out" }); v != "out" {
		t.Fatalf("outside = %v", v)
	}
}
