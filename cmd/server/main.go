package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"github.com/audryus/callmeback"
	"github.com/audryus/callmeback/http"
	"github.com/audryus/callmeback/postgres"
	"github.com/audryus/callmeback/web"
)

// main wires the configuration, the database and the HTTP server, then
// serves until SIGTERM or SIGINT and shuts down gracefully.
func main() {
	time.Local = time.UTC

	// .env is optional; variables already in the environment win over it.
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Error("cannot load .env", slog.Any("error", err))
		os.Exit(1)
	}
	cfg, err := callmeback.LoadConfig(os.Getenv)
	if err != nil {
		slog.Error("cannot load config", slog.Any("error", err))
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

	db := postgres.NewDB(cfg.DatabaseURL)
	logger.Info("opening database")
	if err := db.Open(); err != nil {
		logger.Error("cannot open database", slog.Any("error", err))
		os.Exit(1)
	}

	server := http.NewServer(cfg.HTTPAddr, web.Dist(), logger)
	server.Database = db

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("starting http server", slog.String("addr", cfg.HTTPAddr))
		serverErr <- server.Run()
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM, syscall.SIGINT)
	failed := false
	select {
	case <-quit:
	case err := <-serverErr:
		logger.Error("http server stopped", slog.Any("error", err))
		failed = true
	}

	logger.Info("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Stop(ctx); err != nil {
		logger.Error("stopping http server", slog.Any("error", err))
	}
	db.Close()
	logger.Info("stopped")
	if failed {
		os.Exit(1)
	}
}
