// Package postgres implements the callmeback storage interfaces on Postgres.
// The queries are in query/*.sql; sqlc generates their Go code (make sqlc).
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/audryus/callmeback"
)

var _ callmeback.TxManager = (*txManager)(nil)
var _ callmeback.Database = (*DB)(nil)

// txManager implements callmeback.TxManager on a Database.
type txManager struct {
	db callmeback.Database
}

// NewTxManager returns a TxManager whose transactions run on db.
func NewTxManager(db callmeback.Database) callmeback.TxManager {
	return &txManager{db: db}
}

// Within runs fn in a transaction stored in fn's ctx (see DB.Acquire),
// committing it if fn returns nil and rolling it back otherwise: also when
// fn panics or exits its goroutine (t.Fatal), so the connection always goes
// back to the pool.
func (m *txManager) Within(ctx context.Context, fn func(ctx context.Context) error) error {
	tx, err := m.db.BeginTx(ctx)
	if err != nil {
		return err
	}
	// After Commit this does nothing. fn's error is the one worth
	// returning; a failed rollback closes the connection anyway.
	defer func() { _ = tx.Rollback(ctx) }()
	ctx = context.WithValue(ctx, callmeback.TxKey{}, tx)

	if err := fn(ctx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// openTimeout bounds the connection check at startup.
const openTimeout = 5 * time.Second

// DB is the Postgres connection pool. It implements callmeback.Database.
type DB struct {
	databaseURL string
	pool        *pgxpool.Pool

	// Now returns the current time; tests may replace it.
	Now func() time.Time
}

// NewDB returns a DB for databaseURL; call Open before using it.
func NewDB(databaseURL string) *DB {
	return &DB{databaseURL: databaseURL, Now: time.Now}
}

// Open creates the pool and pings the database, so a bad URL or an
// unreachable database fails at startup rather than on the first request.
func (db *DB) Open() error {
	ctx, cancel := context.WithTimeout(context.Background(), openTimeout)
	defer cancel()

	pool, err := pgxpool.New(ctx, db.databaseURL)
	if err != nil {
		return fmt.Errorf("create pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return fmt.Errorf("ping: %w", err)
	}
	db.pool = pool
	return nil
}

// Ping checks that the database answers.
func (db *DB) Ping(ctx context.Context) error {
	return db.pool.Ping(ctx)
}

// Close closes the pool. Safe to call when Open failed.
func (db *DB) Close() {
	if db.pool != nil {
		db.pool.Close()
	}
}

// Acquire returns the transaction TxManager.Within put in ctx, or the pool
// when there is none. Queries on the pool autocommit, so a FOR UPDATE lock
// taken there ends with the statement.
func (db *DB) Acquire(ctx context.Context) callmeback.DBTX {
	if tx, ok := ctx.Value(callmeback.TxKey{}).(pgx.Tx); ok {
		return tx
	}
	return db.pool
}

// BeginTx starts a READ COMMITTED transaction, Postgres's default.
func (db *DB) BeginTx(ctx context.Context) (pgx.Tx, error) {
	return db.pool.BeginTx(ctx, pgx.TxOptions{})
}

// isForeignKeyViolation reports whether err is a foreign key violation: the
// row referenced is gone.
func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}
