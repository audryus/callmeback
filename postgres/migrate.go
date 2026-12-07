package postgres

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// MigrationTable is goose's version table. The database is shared with
// other apps, whose goose tables have the default name; make migrate-*
// passes the same name to the goose CLI. It names its schema: unqualified,
// goose looks in current_schema(), which for a role named callmeback becomes
// the callmeback schema once migration 1 creates it, so the table in public
// would be missed and migration 1 applied again.
const MigrationTable = "public.callmeback_goose_db_version"

// migrations are the goose migrations of postgres/migration, built into the
// binary so it can migrate its database with nothing else at hand.
//
//go:embed migration/*.sql
var migrations embed.FS

// Migrator applies the embedded migrations to one database. A Postgres
// advisory lock is held while it works, so two runs at once take turns.
type Migrator struct {
	provider *goose.Provider
}

// NewMigrator connects to the database at url. Nothing runs until Up or
// Status; call Close when done.
func NewMigrator(url string) (*Migrator, error) {
	config, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	db := stdlib.OpenDB(*config)

	dir, err := fs.Sub(migrations, "migration")
	if err != nil {
		db.Close()
		return nil, err
	}
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		db.Close()
		return nil, err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, dir,
		goose.WithTableName(MigrationTable), goose.WithSessionLocker(locker))
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("load migrations: %w", err)
	}
	return &Migrator{provider: provider}, nil
}

// Up applies every pending migration, each in its own transaction, and
// returns those it applied. It stops at the first that fails.
func (m *Migrator) Up(ctx context.Context) ([]*goose.MigrationResult, error) {
	return m.provider.Up(ctx)
}

// Status returns every embedded migration, applied or pending.
func (m *Migrator) Status(ctx context.Context) ([]*goose.MigrationStatus, error) {
	return m.provider.Status(ctx)
}

// Close closes the connection to the database.
func (m *Migrator) Close() error {
	return m.provider.Close()
}
