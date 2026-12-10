package mysql

import (
	"database/sql"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

type DB struct {
	*sql.DB
	observer   QueryObserver
	repository string
}

func Open(dsn string) (*DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}

	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}

	// Ensure connection collation matches schema/server defaults to avoid
	// "Illegal mix of collations" errors on comparisons using prepared params.
	if _, err := db.Exec("SET NAMES utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		_ = db.Close()
		return nil, err
	}

	return &DB{DB: db}, nil
}

func (db *DB) Close() error {
	return db.DB.Close()
}

func (db *DB) SetQueryObserver(observer QueryObserver) {
	if db == nil {
		return
	}
	db.observer = observer
}

func (db *DB) WithRepository(repository string) *DB {
	if db == nil {
		return nil
	}

	clone := *db
	clone.repository = normalizeMetricLabel(repository, "unknown")
	return &clone
}
