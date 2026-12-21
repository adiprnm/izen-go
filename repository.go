package izengo

import "database/sql"

// Repository is a thin helper over a SQL connection using raw SQL.
type Repository struct {
	db *sql.DB
}

// NewRepository wraps db.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// DB exposes the underlying connection.
func (r *Repository) DB() *sql.DB { return r.db }
