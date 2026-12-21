package izengo

// Health performs a shallow liveness/readiness probe: the database answers a
// trivial query and the schema is migrated.
func Health() map[string]any {
	db, err := OpenDB()
	if err != nil {
		return map[string]any{"status": "error", "database": "error", "error": "DatabaseError"}
	}

	var one int
	if err := db.QueryRow("SELECT 1").Scan(&one); err != nil || one != 1 {
		return map[string]any{"status": "error", "database": "error", "error": "SQLiteError"}
	}

	var migration any
	var version *int64
	if err := db.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&version); err != nil {
		return map[string]any{"status": "error", "database": "error", "error": "SQLiteError"}
	}
	if version != nil {
		migration = *version
	}
	return map[string]any{"status": "ok", "database": "ok", "migration": migration}
}

// HealthOK reports whether Health is ok.
func HealthOK() bool {
	return Health()["status"] == "ok"
}
