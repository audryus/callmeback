// Package http serves the JSON API and the embedded React frontend with Fiber.
package http

import (
	"context"
	"io/fs"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/static"

	"github.com/audryus/callmeback"
)

// Server serves /api and the SPA. Its exported dependencies are set by main
// (and by tests, with stubs) after NewServer and before Run.
type Server struct {
	app  *fiber.App
	addr string
	log  *slog.Logger

	// Database is used by /api/health to ping Postgres.
	Database callmeback.Database
}

// NewServer returns a server for addr with every route registered.
// frontend is the built React app (web.Dist()).
func NewServer(addr string, frontend fs.FS, logger *slog.Logger) *Server {
	s := &Server{
		app:  fiber.New(fiber.Config{AppName: "callmeback"}),
		addr: addr,
		log:  logger.With("component", "http_server"),
	}

	s.app.Use(recover.New())
	s.app.Use(s.logRequests)

	api := s.app.Group("/api")
	api.Get("/health", s.handleHealth)
	// Unknown API routes are real 404s, not the SPA.
	api.Use(func(c fiber.Ctx) error { return fiber.ErrNotFound })

	s.app.Use(static.New("", static.Config{
		FS:              frontend,
		NotFoundHandler: spaFallback(frontend),
	}))
	return s
}

// Run listens until Stop is called.
func (s *Server) Run() error {
	return s.app.Listen(s.addr, fiber.ListenConfig{DisableStartupMessage: true})
}

// Stop waits for requests in flight, until ctx is done.
func (s *Server) Stop(ctx context.Context) error {
	return s.app.ShutdownWithContext(ctx)
}

// logRequests logs each request with slog once it has been handled.
func (s *Server) logRequests(c fiber.Ctx) error {
	start := time.Now()
	err := c.Next()

	status := c.Response().StatusCode()
	if fe, ok := err.(*fiber.Error); ok {
		status = fe.Code
	} else if err != nil {
		status = fiber.StatusInternalServerError
	}

	level := slog.LevelInfo
	if status >= 500 {
		level = slog.LevelError
	}
	s.log.LogAttrs(c.Context(), level, "request",
		slog.String("method", c.Method()),
		slog.String("path", c.Path()),
		slog.Int("status", status),
		slog.Duration("duration", time.Since(start)),
	)
	return err
}

// spaFallback serves index.html for paths that aren't files, so the React
// router can handle them.
func spaFallback(frontend fs.FS) fiber.Handler {
	return func(c fiber.Ctx) error {
		if strings.HasPrefix(c.Path(), "/api") {
			return fiber.ErrNotFound
		}
		index, err := fs.ReadFile(frontend, "index.html")
		if err != nil {
			return c.Status(fiber.StatusNotFound).SendString("frontend not built: run `make build`")
		}
		c.Type("html")
		return c.Status(fiber.StatusOK).Send(index)
	}
}
