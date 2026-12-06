package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/audryus/callmeback/postgres"
)

// migrationTimeout bounds a whole run, so a migration stuck on a lock fails
// instead of hanging.
const migrationTimeout = 5 * time.Minute

// migrate applies the pending migrations ("callmeback migrate") or logs the
// state of each one ("callmeback migrate status").
func migrate(logger *slog.Logger, databaseURL string, args []string) error {
	status := len(args) == 1 && args[0] == "status"
	if len(args) > 0 && !status {
		return fmt.Errorf("unknown arguments %q: use \"migrate\" or \"migrate status\"", args)
	}

	logger = logger.With("component", "migrate")
	ctx, cancel := context.WithTimeout(context.Background(), migrationTimeout)
	defer cancel()

	m, err := postgres.NewMigrator(databaseURL)
	if err != nil {
		return err
	}
	defer m.Close()

	if !status {
		results, err := m.Up(ctx)
		for _, r := range results {
			logger.Info("migration applied",
				slog.Int64("version", r.Source.Version),
				slog.Duration("duration", r.Duration))
		}
		if err != nil {
			return err
		}
		logger.Info("migrations done", slog.Int("applied", len(results)))
		return nil
	}

	statuses, err := m.Status(ctx)
	if err != nil {
		return err
	}
	for _, s := range statuses {
		logger.Info("migration",
			slog.Int64("version", s.Source.Version),
			slog.String("state", string(s.State)))
	}
	return nil
}
