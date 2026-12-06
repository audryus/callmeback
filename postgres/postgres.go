// Package postgres implements the callmeback storage interfaces on Postgres.
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/audryus/callmeback"
)

var _ callmeback.Database = (*DB)(nil)

// openTimeout bounds the connection check at startup.
const openTimeout = 5 * time.Second

// DB is the Postgres connection pool. It implements callmeback.Database.
type DB struct {
	databaseURL string
	pool        *pgxpool.Pool
}

// NewDB returns a DB for databaseURL; call Open before using it.
func NewDB(databaseURL string) *DB {
	return &DB{databaseURL: databaseURL}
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
