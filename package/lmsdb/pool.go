package lmsdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
)

var (
	poolsMu sync.Mutex
	pools   = map[string]*sql.DB{}
)

// sharedDB returns one connection pool per DSN for the whole process. Readers and writers
// used to open and ping a new pool on every call, including the per-request activity check.
// A failed connection is not cached, so the next call retries.
//
// The first ping runs outside poolsMu and under ctx: while MySQL hangs, a caller (the
// /readyz probe, a login) gives up at its own deadline instead of queueing behind the
// mutex for another caller's ping. Two callers racing on an empty cache both ping; the
// loser closes its pool and takes the winner's.
func sharedDB(ctx context.Context, dsn, label string) (*sql.DB, error) {
	poolsMu.Lock()
	db := pools[dsn]
	poolsMu.Unlock()
	if db != nil {
		return db, nil
	}
	cfg, err := mysqlConfig(dsn, tlsCAPath())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	db = sql.OpenDB(connector)
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("%s ping: %w", label, err)
	}
	poolsMu.Lock()
	defer poolsMu.Unlock()
	if cached := pools[dsn]; cached != nil {
		_ = db.Close()
		return cached, nil
	}
	pools[dsn] = db
	return db, nil
}

// CloseAll closes the shared pools on shutdown.
func CloseAll(context.Context) error {
	poolsMu.Lock()
	defer poolsMu.Unlock()
	var errs []error
	for dsn, db := range pools {
		errs = append(errs, db.Close())
		delete(pools, dsn)
	}
	return errors.Join(errs...)
}

// Ping checks the configured LMS MySQL (readiness probe).
func Ping(ctx context.Context) error {
	db, err := sharedDB(ctx, readDSN(), "lms mysql")
	if err != nil {
		return err
	}
	return db.PingContext(ctx)
}
