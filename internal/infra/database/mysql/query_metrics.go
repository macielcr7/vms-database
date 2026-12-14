package mysql

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"time"
)

type QueryObserver interface {
	ObserveRepositoryQuery(repository string, statement string, kind string, status string, dur time.Duration)
}

type RowScanner interface {
	Scan(dest ...any) error
}

type Rows struct {
	*sql.Rows
	observer   QueryObserver
	repository string
	statement  string
	kind       string
	startedAt  time.Time
	once       sync.Once
}

func (r *Rows) Close() error {
	if r == nil || r.Rows == nil {
		return nil
	}

	err := r.Rows.Close()
	r.observe(err)
	return err
}

func (r *Rows) Err() error {
	if r == nil || r.Rows == nil {
		return nil
	}

	err := r.Rows.Err()
	if err != nil {
		r.observe(err)
	}
	return err
}

func (r *Rows) observe(err error) {
	if r == nil {
		return
	}

	r.once.Do(func() {
		if err == nil && r.Rows != nil {
			err = r.Rows.Err()
		}
		observeQuery(r.observer, r.repository, r.statement, r.kind, r.startedAt, err)
	})
}

type Row struct {
	row        *sql.Row
	observer   QueryObserver
	repository string
	statement  string
	kind       string
	startedAt  time.Time
	once       sync.Once
}

func (r *Row) Scan(dest ...any) error {
	if r == nil || r.row == nil {
		return sql.ErrNoRows
	}

	err := r.row.Scan(dest...)
	r.once.Do(func() {
		observeQuery(r.observer, r.repository, r.statement, r.kind, r.startedAt, err)
	})
	return err
}

type Tx struct {
	*sql.Tx
	observer   QueryObserver
	repository string
}

func (db *DB) BeginTx(ctx context.Context, opts *sql.TxOptions) (*Tx, error) {
	if db == nil || db.DB == nil {
		return nil, errors.New("mysql db is nil")
	}

	tx, err := db.DB.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &Tx{
		Tx:         tx,
		observer:   db.observer,
		repository: db.repository,
	}, nil
}

func (db *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if db == nil || db.DB == nil {
		return nil, errors.New("mysql db is nil")
	}

	startedAt := time.Now()
	result, err := db.DB.ExecContext(ctx, query, args...)
	observeQuery(db.observer, db.repository, classifyStatement(query), "exec", startedAt, err)
	return result, err
}

func (db *DB) QueryContext(ctx context.Context, query string, args ...any) (*Rows, error) {
	if db == nil || db.DB == nil {
		return nil, errors.New("mysql db is nil")
	}

	startedAt := time.Now()
	rows, err := db.DB.QueryContext(ctx, query, args...)
	statement := classifyStatement(query)
	if err != nil {
		observeQuery(db.observer, db.repository, statement, "query", startedAt, err)
		return nil, err
	}
	return &Rows{
		Rows:       rows,
		observer:   db.observer,
		repository: db.repository,
		statement:  statement,
		kind:       "query",
		startedAt:  startedAt,
	}, nil
}

func (db *DB) QueryRowContext(ctx context.Context, query string, args ...any) RowScanner {
	if db == nil || db.DB == nil {
		return &Row{
			row:        nil,
			observer:   nil,
			repository: "unknown",
			statement:  classifyStatement(query),
			kind:       "query_row",
			startedAt:  time.Now(),
		}
	}

	startedAt := time.Now()
	return &Row{
		row:        db.DB.QueryRowContext(ctx, query, args...),
		observer:   db.observer,
		repository: db.repository,
		statement:  classifyStatement(query),
		kind:       "query_row",
		startedAt:  startedAt,
	}
}

func (tx *Tx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if tx == nil || tx.Tx == nil {
		return nil, errors.New("mysql tx is nil")
	}

	startedAt := time.Now()
	result, err := tx.Tx.ExecContext(ctx, query, args...)
	observeQuery(tx.observer, tx.repository, classifyStatement(query), "exec", startedAt, err)
	return result, err
}

func (tx *Tx) QueryContext(ctx context.Context, query string, args ...any) (*Rows, error) {
	if tx == nil || tx.Tx == nil {
		return nil, errors.New("mysql tx is nil")
	}

	startedAt := time.Now()
	rows, err := tx.Tx.QueryContext(ctx, query, args...)
	statement := classifyStatement(query)
	if err != nil {
		observeQuery(tx.observer, tx.repository, statement, "query", startedAt, err)
		return nil, err
	}
	return &Rows{
		Rows:       rows,
		observer:   tx.observer,
		repository: tx.repository,
		statement:  statement,
		kind:       "query",
		startedAt:  startedAt,
	}, nil
}

func (tx *Tx) QueryRowContext(ctx context.Context, query string, args ...any) RowScanner {
	if tx == nil || tx.Tx == nil {
		return &Row{
			row:        nil,
			observer:   nil,
			repository: "unknown",
			statement:  classifyStatement(query),
			kind:       "query_row",
			startedAt:  time.Now(),
		}
	}

	startedAt := time.Now()
	return &Row{
		row:        tx.Tx.QueryRowContext(ctx, query, args...),
		observer:   tx.observer,
		repository: tx.repository,
		statement:  classifyStatement(query),
		kind:       "query_row",
		startedAt:  startedAt,
	}
}

func observeQuery(observer QueryObserver, repository string, statement string, kind string, startedAt time.Time, err error) {
	if observer == nil {
		return
	}

	observer.ObserveRepositoryQuery(
		normalizeMetricLabel(repository, "unknown"),
		normalizeMetricLabel(statement, "unknown"),
		normalizeMetricLabel(kind, "unknown"),
		queryStatus(err),
		time.Since(startedAt),
	)
}

func queryStatus(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, sql.ErrNoRows):
		return "not_found"
	default:
		return "error"
	}
}

func classifyStatement(query string) string {
	cleaned := normalizeSQL(query)
	if cleaned == "" {
		return "unknown"
	}

	tokens := strings.Fields(cleaned)
	if len(tokens) == 0 {
		return "unknown"
	}

	switch tokens[0] {
	case "select":
		return classifyStatementWithAnchor(tokens, "select", "from")
	case "insert":
		return classifyStatementWithAnchor(tokens, "insert", "into")
	case "update":
		if len(tokens) > 1 {
			return normalizeMetricLabel("update_"+tableToken(tokens[1]), "update")
		}
		return "update"
	case "delete":
		return classifyStatementWithAnchor(tokens, "delete", "from")
	default:
		return normalizeMetricLabel(tokens[0], "unknown")
	}
}

func classifyStatementWithAnchor(tokens []string, prefix string, anchor string) string {
	for idx := 0; idx < len(tokens)-1; idx++ {
		if tokens[idx] == anchor {
			return normalizeMetricLabel(prefix+"_"+tableToken(tokens[idx+1]), prefix)
		}
	}
	return normalizeMetricLabel(prefix, "unknown")
}

func tableToken(token string) string {
	token = strings.TrimSpace(token)
	token = strings.Trim(token, ",()")
	token = strings.Trim(token, "`")
	if token == "" {
		return "unknown"
	}

	parts := strings.Split(token, ".")
	token = parts[len(parts)-1]
	return normalizeMetricLabel(token, "unknown")
}

func normalizeSQL(query string) string {
	query = strings.TrimSpace(strings.ToLower(query))
	if query == "" {
		return ""
	}
	return strings.Join(strings.Fields(query), " ")
}

func normalizeMetricLabel(value string, fallback string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return fallback
	}

	var builder strings.Builder
	builder.Grow(len(value))
	lastUnderscore := false
	for _, r := range value {
		isAlphaNum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if isAlphaNum {
			builder.WriteRune(r)
			lastUnderscore = false
			continue
		}
		if !lastUnderscore {
			builder.WriteByte('_')
			lastUnderscore = true
		}
	}

	out := strings.Trim(builder.String(), "_")
	if out == "" {
		return fallback
	}
	return out
}
