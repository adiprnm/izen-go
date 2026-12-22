package izengo

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

type txContextKey struct{}

// WithTx attaches a transaction to ctx for nested Repository calls.
func WithTx(ctx context.Context, tx *sql.Tx) context.Context {
	return context.WithValue(ctx, txContextKey{}, tx)
}

// TxFromContext returns the transaction attached to ctx, if any.
func TxFromContext(ctx context.Context) *sql.Tx {
	tx, _ := ctx.Value(txContextKey{}).(*sql.Tx)
	return tx
}

// Repository is a thin wrapper over the SQLite connection using raw SQL.
type Repository struct {
	db *sql.DB
}

// NewRepository wraps db; pass nil to use the process DB() lazily.
func NewRepository(db ...*sql.DB) *Repository {
	r := &Repository{}
	if len(db) > 0 {
		r.db = db[0]
	}
	return r
}

// DB returns the repository connection (or the process connection).
func (r *Repository) DB() *sql.DB {
	if r != nil && r.db != nil {
		return r.db
	}
	return DB()
}

type sqlRunner interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func (r *Repository) runner(ctx context.Context) sqlRunner {
	if ctx != nil {
		if tx := TxFromContext(ctx); tx != nil {
			return tx
		}
	}
	return r.DB()
}

// Query runs a SELECT and returns rows keyed by column name.
func (r *Repository) Query(query string, params ...any) ([]map[string]any, error) {
	return r.QueryContext(context.Background(), query, params...)
}

// QueryContext is Query with a context (and optional transaction).
func (r *Repository) QueryContext(ctx context.Context, query string, params ...any) ([]map[string]any, error) {
	rows, err := r.runner(ctx).QueryContext(ctx, query, normalizeParams(params)...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return scanRows(rows)
}

// FindOne runs a query and returns the first row, or nil when none match.
func (r *Repository) FindOne(query string, params ...any) (map[string]any, error) {
	return r.FindOneContext(context.Background(), query, params...)
}

// FindOneContext is FindOne with a context (and optional transaction).
func (r *Repository) FindOneContext(ctx context.Context, query string, params ...any) (map[string]any, error) {
	rows, err := r.runner(ctx).QueryContext(ctx, query, normalizeParams(params)...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	all, err := scanRows(rows)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, nil
	}
	return all[0], nil
}

// Exec runs a statement.
func (r *Repository) Exec(query string, params ...any) (sql.Result, error) {
	return r.ExecContext(context.Background(), query, params...)
}

// ExecContext is Exec with a context (and optional transaction).
func (r *Repository) ExecContext(ctx context.Context, query string, params ...any) (sql.Result, error) {
	return r.runner(ctx).ExecContext(ctx, query, normalizeParams(params)...)
}

// Transaction runs fn in one atomic unit. When ctx already carries a
// transaction, fn runs in place (SQLite has no nested transactions) unless
// Savepoint is used.
func (r *Repository) Transaction(ctx context.Context, fn func(ctx context.Context) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if TxFromContext(ctx) != nil {
		return fn(ctx)
	}
	tx, err := r.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	if err := fn(WithTx(ctx, tx)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}

// Savepoint runs fn atomically even when a transaction is already open.
func (r *Repository) Savepoint(ctx context.Context, fn func(ctx context.Context) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if TxFromContext(ctx) == nil {
		return r.Transaction(ctx, fn)
	}
	tx := TxFromContext(ctx)
	name := "izen_savepoint_" + randomHex(4)
	if _, err := tx.Exec("SAVEPOINT " + name); err != nil {
		return err
	}
	err := fn(ctx)
	if err != nil {
		_, _ = tx.Exec("ROLLBACK TO SAVEPOINT " + name)
		_, _ = tx.Exec("RELEASE SAVEPOINT " + name)
		return err
	}
	if _, relErr := tx.Exec("RELEASE SAVEPOINT " + name); relErr != nil {
		return relErr
	}
	return nil
}

// BeginTx starts a transaction the caller manages.
func (r *Repository) BeginTx(ctx context.Context) (*sql.Tx, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	return r.DB().BeginTx(ctx, nil)
}

func normalizeParams(params []any) []any {
	if len(params) == 1 {
		// Allow callers to pass a slice like the Ruby params array.
		switch v := params[0].(type) {
		case []any:
			return v
		}
	}
	out := make([]any, len(params))
	for i, p := range params {
		switch v := p.(type) {
		case time.Time:
			out[i] = SQLiteTime(v)
		case *time.Time:
			if v == nil {
				out[i] = nil
			} else {
				out[i] = SQLiteTime(*v)
			}
		default:
			out[i] = p
		}
	}
	return out
}

func scanRows(rows *sql.Rows) ([]map[string]any, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for rows.Next() {
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(cols))
		for i, col := range cols {
			switch v := values[i].(type) {
			case []byte:
				row[col] = string(v)
			default:
				row[col] = v
			}
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []map[string]any{}
	}
	return out, nil
}

// StringAttribute reads a string column from a row map.
func StringAttribute(row map[string]any, key string, fallback ...string) string {
	if row == nil {
		if len(fallback) > 0 {
			return fallback[0]
		}
		return ""
	}
	value, ok := row[key]
	if !ok || value == nil {
		if len(fallback) > 0 {
			return fallback[0]
		}
		return ""
	}
	switch v := value.(type) {
	case string:
		return v
	case []byte:
		return string(v)
	default:
		return strings.TrimSpace(strings.Trim(fmtSprint(v), `"`))
	}
}

// IntAttribute reads an int64 column from a row map.
func IntAttribute(row map[string]any, key string) int64 {
	if row == nil {
		return 0
	}
	switch v := row[key].(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case float64:
		return int64(v)
	case string:
		var n int64
		_, _ = fmtSscan(v, &n)
		return n
	}
	return 0
}

// ErrNotFound can be returned by app repositories.
var ErrNotFound = errors.New("not found")
