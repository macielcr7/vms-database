package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
)

const (
	bootstrapTimeout    = 5 * time.Second
	connectionCharset   = "utf8mb4"
	connectionCollation = "utf8mb4_unicode_ci"
)

type DB struct {
	*sql.DB
	observer   QueryObserver
	repository string
}

func Open(dsn string) (*DB, error) {
	return OpenContext(context.Background(), dsn)
}

// OpenContext configures the pool and verifies the initial connection within the startup budget.
func OpenContext(ctx context.Context, dsn string) (*DB, error) {
	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse MySQL DSN: %w", err)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = bootstrapTimeout
	}
	if err := cfg.Apply(mysqldriver.Charset(connectionCharset, connectionCollation)); err != nil {
		return nil, fmt.Errorf("configure MySQL connection charset: %w", err)
	}
	// These session variables would override SET NAMES after each handshake.
	delete(cfg.Params, "character_set_client")
	delete(cfg.Params, "character_set_connection")
	delete(cfg.Params, "character_set_results")
	delete(cfg.Params, "collation_connection")

	connector, err := mysqldriver.NewConnector(cfg)
	if err != nil {
		return nil, fmt.Errorf("create MySQL connector: %w", err)
	}

	db := sql.OpenDB(connector)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)

	startupCtx, cancel := context.WithTimeout(ctx, bootstrapTimeout)
	defer cancel()
	if err := db.PingContext(startupCtx); err != nil {
		_ = db.Close()
		if ctxErr := startupCtx.Err(); ctxErr != nil {
			err = ctxErr
		}
		return nil, fmt.Errorf("ping MySQL: %w", err)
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
