package callmeback

import "context"

// Database is the connection to Postgres (Supabase). Implemented by
// postgres.DB.
type Database interface {
	// Open connects the pool and checks that the database answers.
	Open() error

	// Ping checks that the database answers, within ctx's deadline.
	Ping(ctx context.Context) error

	// Close closes the pool.
	Close()
}
