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
	"github.com/audryus/callmeback/forward"
	"github.com/audryus/callmeback/http"
	"github.com/audryus/callmeback/postgres"
	"github.com/audryus/callmeback/supabase"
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

	// "callmeback migrate [status]" migrates the database and exits; see
	// migrate.go. The server doesn't migrate at startup.
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if err := migrate(logger, cfg.DatabaseURL, os.Args[2:]); err != nil {
			logger.Error("migration failed", slog.Any("error", err))
			os.Exit(1)
		}
		return
	}

	db := postgres.NewDB(cfg.DatabaseURL)
	logger.Info("opening database")
	if err := db.Open(); err != nil {
		logger.Error("cannot open database", slog.Any("error", err))
		os.Exit(1)
	}

	sessions, err := postgres.NewSessionService(db, cfg.SessionKey, logger)
	if err != nil {
		logger.Error("cannot create session service", slog.Any("error", err))
		os.Exit(1)
	}
	auth := supabase.NewClient(cfg.SupabaseURL, cfg.SupabasePublishableKey, logger)

	server := http.NewServer(cfg.HTTPAddr, web.Dist(), logger)
	server.PublicURL = cfg.PublicURL
	server.Database = db
	server.TxManager = postgres.NewTxManager(db)
	server.SignInService = auth
	server.SignOutService = auth
	server.SessionService = sessions
	server.EndpointService = postgres.NewEndpointService(db, logger)
	server.CallbackService = postgres.NewCallbackService(db)

	forwards, err := postgres.NewForwardService(db, cfg.SessionKey, logger)
	if err != nil {
		logger.Error("cannot create forward service", slog.Any("error", err))
		os.Exit(1)
	}
	server.ForwardService = forwards

	stopCleanup := cleanExpiredSessions(sessions, logger)
	stopMessageCleanup := deleteOldMessages(server.CallbackService, forwards, logger)

	// The forward worker sends captured callbacks on to the users' URLs.
	workerCtx, stopWorker := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		forward.NewWorker(forward.NewHTTPClient(), forwards, logger).Run(workerCtx)
	}()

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
	stopCleanup()
	stopMessageCleanup()
	stopWorker()
	<-workerDone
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

// sessionCleanupInterval is how often expired sessions are deleted. They
// can't be used once expired; this only keeps the table small.
const sessionCleanupInterval = time.Hour

// cleanExpiredSessions deletes expired sessions every
// sessionCleanupInterval until the returned func is called.
func cleanExpiredSessions(sessions callmeback.SessionService, logger *slog.Logger) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		ticker := time.NewTicker(sessionCleanupInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				n, err := sessions.DeleteExpiredSessions(ctx, time.Now())
				if err != nil {
					logger.Error("cannot delete expired sessions", slog.Any("error", err))
					continue
				}
				logger.Info("expired sessions deleted", slog.Int64("count", n))
			}
		}
	}()
	return cancel
}

// messageCleanupInterval is how often old callbacks and deliveries are
// deleted: they outlive their retention by at most this.
const messageCleanupInterval = time.Minute

// deleteOldMessages deletes, every messageCleanupInterval, the callbacks
// older than MessageRetention, the deliveries older than DeliveryRetention
// and the soft-deleted forwards that are spent or old, until the returned
// func is called.
func deleteOldMessages(callbacks callmeback.CallbackService, deliveries callmeback.DeliveryService, logger *slog.Logger) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		ticker := time.NewTicker(messageCleanupInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				now := time.Now()
				if n, err := callbacks.DeleteCallbacksBefore(ctx, now.Add(-callmeback.MessageRetention)); err != nil {
					logger.Error("cannot delete old callbacks", slog.Any("error", err))
				} else if n > 0 {
					logger.Info("old callbacks deleted", slog.Int64("count", n))
				}
				if n, err := deliveries.DeleteDeliveriesBefore(ctx, now.Add(-callmeback.DeliveryRetention)); err != nil {
					logger.Error("cannot delete old deliveries", slog.Any("error", err))
				} else if n > 0 {
					logger.Info("old deliveries deleted", slog.Int64("count", n))
				}
				if n, err := deliveries.DeleteSpentForwards(ctx, now.Add(-callmeback.DeletedForwardRetention)); err != nil {
					logger.Error("cannot delete spent forwards", slog.Any("error", err))
				} else if n > 0 {
					logger.Info("spent forwards deleted", slog.Int64("count", n))
				}
			}
		}
	}()
	return cancel
}
