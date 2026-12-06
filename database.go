package callmeback

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// TxKey is the context key under which TxManager.Within stores the current
// pgx.Tx, for Database.Acquire to find.
type TxKey struct{}

// DBTX is what queries run on: the pool or a transaction. It matches the
// interface the sqlc-generated code expects.
type DBTX interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// TxManager runs work in a database transaction.
type TxManager interface {
	// Within runs fn in a new transaction and commits it if fn returns nil,
	// otherwise rolls it back and returns fn's error. Services must be given
	// the ctx passed to fn, or their queries run outside the transaction.
	Within(ctx context.Context, fn func(ctx context.Context) error) error
}

// Database is the connection to Postgres (Supabase). Implemented by
// postgres.DB.
type Database interface {
	// Acquire returns the transaction started by TxManager.Within, if ctx
	// carries one, otherwise the pool.
	Acquire(ctx context.Context) DBTX

	// BeginTx starts a transaction on the pool. Used by TxManager.
	BeginTx(ctx context.Context) (pgx.Tx, error)

	// Open connects the pool and checks that the database answers.
	Open() error

	// Ping checks that the database answers, within ctx's deadline.
	Ping(ctx context.Context) error

	// Close closes the pool.
	Close()
}
