package izengo

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// MigrationsDir returns <root>/migrations.
func MigrationsDir() string {
	return filepath.Join(Root(), "migrations")
}

// EnsureSchemaMigrations creates the schema_migrations table when missing.
func EnsureSchemaMigrations() error {
	_, err := DB().Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
  version    INTEGER NOT NULL PRIMARY KEY,
  applied_at TEXT    NOT NULL DEFAULT (datetime('now'))
);`)
	return err
}

// AppliedVersions returns applied migration versions in ascending order.
func AppliedVersions() ([]int64, error) {
	if err := EnsureSchemaMigrations(); err != nil {
		return nil, err
	}
	rows, err := DB().Query("SELECT version FROM schema_migrations ORDER BY version")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var versions []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	if versions == nil {
		versions = []int64{}
	}
	return versions, rows.Err()
}

// MigrationFiles returns migration files ending with suffix (.up.sql /
// .down.sql) sorted by path.
func MigrationFiles(suffix string) ([]string, error) {
	dir := MigrationsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), suffix) {
			continue
		}
		files = append(files, filepath.Join(dir, entry.Name()))
	}
	sort.Strings(files)
	return files, nil
}

// MigrationVersion parses the numeric version prefix of a migration filename.
func MigrationVersion(path string) int64 {
	base := filepath.Base(path)
	prefix, _, _ := strings.Cut(base, "_")
	n, _ := strconv.ParseInt(prefix, 10, 64)
	return n
}

// NextMigrationVersion returns the highest up-migration version + 1.
func NextMigrationVersion() (int64, error) {
	files, err := MigrationFiles(".up.sql")
	if err != nil {
		return 0, err
	}
	var max int64
	for _, f := range files {
		if v := MigrationVersion(f); v > max {
			max = v
		}
	}
	return max + 1, nil
}

// WriteMigration writes a versioned up/down pair and returns their paths.
func WriteMigration(name, upSQL, downSQL string) (int64, []string, error) {
	version, err := NextMigrationVersion()
	if err != nil {
		return 0, nil, err
	}
	if err := os.MkdirAll(MigrationsDir(), 0o755); err != nil {
		return 0, nil, err
	}
	base := fmt.Sprintf("%06d_%s", version, name)
	upPath := filepath.Join(MigrationsDir(), base+".up.sql")
	downPath := filepath.Join(MigrationsDir(), base+".down.sql")
	if err := os.WriteFile(upPath, []byte(upSQL), 0o644); err != nil {
		return version, nil, err
	}
	if err := os.WriteFile(downPath, []byte(downSQL), 0o644); err != nil {
		return version, []string{upPath}, err
	}
	return version, []string{upPath, downPath}, nil
}

// SplitSQLStatements splits a SQL script on top-level semicolons, respecting
// quotes and line comments.
func SplitSQLStatements(script string) []string {
	var out []string
	var b strings.Builder
	var quote byte
	lineComment := false
	for i := 0; i < len(script); i++ {
		c := script[i]
		if lineComment {
			b.WriteByte(c)
			if c == '\n' {
				lineComment = false
			}
			continue
		}
		if quote != 0 {
			b.WriteByte(c)
			if c == quote {
				if i+1 < len(script) && script[i+1] == quote {
					i++
					b.WriteByte(script[i])
				} else {
					quote = 0
				}
			}
			continue
		}
		if c == '-' && i+1 < len(script) && script[i+1] == '-' {
			lineComment = true
			b.WriteByte(c)
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			b.WriteByte(c)
			continue
		}
		if c == ';' {
			if stmt := strings.TrimSpace(b.String()); stmt != "" {
				out = append(out, stmt)
			}
			b.Reset()
			continue
		}
		b.WriteByte(c)
	}
	if stmt := strings.TrimSpace(b.String()); stmt != "" {
		out = append(out, stmt)
	}
	return out
}

// Migrate runs all pending up migrations in order, returning the migrated
// filenames.
func Migrate() ([]string, error) {
	if err := EnsureSchemaMigrations(); err != nil {
		return nil, err
	}
	applied, err := AppliedVersions()
	if err != nil {
		return nil, err
	}
	appliedSet := make(map[int64]bool, len(applied))
	for _, v := range applied {
		appliedSet[v] = true
	}
	files, err := MigrationFiles(".up.sql")
	if err != nil {
		return nil, err
	}
	var migrated []string
	for _, file := range files {
		version := MigrationVersion(file)
		if appliedSet[version] {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return migrated, err
		}
		tx, err := DB().Begin()
		if err != nil {
			return migrated, err
		}
		for _, stmt := range SplitSQLStatements(string(raw)) {
			if _, err := tx.Exec(stmt); err != nil {
				_ = tx.Rollback()
				return migrated, fmt.Errorf("migration %s: %w", filepath.Base(file), err)
			}
		}
		if _, err := tx.Exec("INSERT INTO schema_migrations (version) VALUES (?)", version); err != nil {
			_ = tx.Rollback()
			return migrated, err
		}
		if err := tx.Commit(); err != nil {
			return migrated, err
		}
		migrated = append(migrated, filepath.Base(file))
	}
	return migrated, nil
}

// Rollback rolls back the most recent step migrations, returning the rolled
// back filenames.
func Rollback(step int) ([]string, error) {
	if step <= 0 {
		step = 1
	}
	if err := EnsureSchemaMigrations(); err != nil {
		return nil, err
	}
	applied, err := AppliedVersions()
	if err != nil {
		return nil, err
	}
	appliedSet := make(map[int64]bool, len(applied))
	for _, v := range applied {
		appliedSet[v] = true
	}
	files, err := MigrationFiles(".down.sql")
	if err != nil {
		return nil, err
	}
	var targets []string
	for _, f := range files {
		if appliedSet[MigrationVersion(f)] {
			targets = append(targets, f)
		}
	}
	sort.SliceStable(targets, func(i, j int) bool {
		return MigrationVersion(targets[i]) > MigrationVersion(targets[j])
	})
	if len(targets) > step {
		targets = targets[:step]
	}
	var rolled []string
	for _, file := range targets {
		version := MigrationVersion(file)
		raw, err := os.ReadFile(file)
		if err != nil {
			return rolled, err
		}
		tx, err := DB().Begin()
		if err != nil {
			return rolled, err
		}
		for _, stmt := range SplitSQLStatements(string(raw)) {
			if _, err := tx.Exec(stmt); err != nil {
				_ = tx.Rollback()
				return rolled, fmt.Errorf("rollback %s: %w", filepath.Base(file), err)
			}
		}
		if _, err := tx.Exec("DELETE FROM schema_migrations WHERE version = ?", version); err != nil {
			_ = tx.Rollback()
			return rolled, err
		}
		if err := tx.Commit(); err != nil {
			return rolled, err
		}
		rolled = append(rolled, filepath.Base(file))
	}
	return rolled, nil
}

// MigrationStatusEntry describes one migration's state.
type MigrationStatusEntry struct {
	Version int64
	File    string
	State   string // "up" or "pending"
}

// MigrationStatus lists up-migration files with their applied state.
func MigrationStatus() ([]MigrationStatusEntry, error) {
	if err := EnsureSchemaMigrations(); err != nil {
		return nil, err
	}
	applied, err := AppliedVersions()
	if err != nil {
		return nil, err
	}
	appliedSet := make(map[int64]bool, len(applied))
	for _, v := range applied {
		appliedSet[v] = true
	}
	files, err := MigrationFiles(".up.sql")
	if err != nil {
		return nil, err
	}
	var entries []MigrationStatusEntry
	for _, file := range files {
		version := MigrationVersion(file)
		state := "pending"
		if appliedSet[version] {
			state = "up"
		}
		entries = append(entries, MigrationStatusEntry{Version: version, File: filepath.Base(file), State: state})
	}
	return entries, nil
}
