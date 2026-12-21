package izengo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrationLifecycle(t *testing.T) {
	setupTestRoot(t)
	v1, paths, err := WriteMigration("create_users", "CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT);\n", "DROP TABLE users;\n")
	if err != nil {
		t.Fatal(err)
	}
	if v1 != 1 || len(paths) != 2 {
		t.Fatalf("v1=%d paths=%v", v1, paths)
	}
	if base := filepath.Base(paths[0]); base != "000001_create_users.up.sql" {
		t.Fatalf("up file = %q", base)
	}
	status, err := MigrationStatus()
	if err != nil || len(status) != 1 || status[0].State != "pending" {
		t.Fatalf("pending status = %#v %v", status, err)
	}
	migrated, err := Migrate()
	if err != nil || len(migrated) != 1 || migrated[0] != "000001_create_users.up.sql" {
		t.Fatalf("migrate = %v %v", migrated, err)
	}
	applied, _ := AppliedVersions()
	if len(applied) != 1 || applied[0] != 1 {
		t.Fatalf("applied = %v", applied)
	}
	if _, err := DB().Exec("INSERT INTO users (name) VALUES ('Adi')"); err != nil {
		t.Fatalf("table missing: %v", err)
	}
	// Migrating again is a no-op.
	if again, err := Migrate(); err != nil || len(again) != 0 {
		t.Fatalf("second migrate = %v %v", again, err)
	}
	v2, _, err := WriteMigration("add_age", "ALTER TABLE users ADD COLUMN age INTEGER;\n", "ALTER TABLE users DROP COLUMN age;\n")
	if err != nil || v2 != 2 {
		t.Fatalf("v2=%d err=%v", v2, err)
	}
	if _, err := Migrate(); err != nil {
		t.Fatal(err)
	}
	status, _ = MigrationStatus()
	if len(status) != 2 || status[1].State != "up" {
		t.Fatalf("status after migrate = %#v", status)
	}
	rolled, err := Rollback(1)
	if err != nil || len(rolled) != 1 || rolled[0] != "000002_add_age.down.sql" {
		t.Fatalf("rollback = %v %v", rolled, err)
	}
	applied, _ = AppliedVersions()
	if len(applied) != 1 {
		t.Fatalf("applied after rollback = %v", applied)
	}
	if rolled, err := Rollback(5); err != nil || len(rolled) != 1 {
		t.Fatalf("rollback all = %v %v", rolled, err)
	}
	status, _ = MigrationStatus()
	if len(status) != 2 || status[0].State != "pending" || status[1].State != "pending" {
		t.Fatalf("status after rollback = %#v", status)
	}
}

func TestMigrateRollsBackOnFailure(t *testing.T) {
	setupTestRoot(t)
	_, _, err := WriteMigration("broken", "CREATE TABLE ok_table (id INTEGER);\nTHIS IS NOT SQL;\n", "DROP TABLE ok_table;\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Migrate(); err == nil {
		t.Fatal("expected migration failure")
	}
	applied, err := AppliedVersions()
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != 0 {
		t.Fatalf("failed migration should not be recorded: %v", applied)
	}
	var count int
	if err := DB().QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='ok_table'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("failed migration should have rolled back its table")
	}
}

func TestSplitSQLStatements(t *testing.T) {
	script := "-- comment; with semicolon\nCREATE TABLE a (x TEXT DEFAULT 'a;b');\nINSERT INTO a (x) VALUES (\"c;d\");\n"
	stmts := SplitSQLStatements(script)
	if len(stmts) != 2 {
		t.Fatalf("statements = %#v", stmts)
	}
	if !strings.Contains(stmts[0], "CREATE TABLE a") {
		t.Fatalf("st0 = %q", stmts[0])
	}
}

func TestWriteMigrationRequiresDirectory(t *testing.T) {
	root := setupTestRoot(t)
	if _, err := os.Stat(filepath.Join(root, "migrations")); !os.IsNotExist(err) {
		t.Fatalf("did not expect migrations dir yet: %v", err)
	}
	if _, _, err := WriteMigration("first", "SELECT 1;", "SELECT 1;"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "migrations", "000001_first.up.sql")); err != nil {
		t.Fatal(err)
	}
}
