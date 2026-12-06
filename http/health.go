package http

import (
	"context"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
)

// pingTimeout bounds the database check, so a hung connection fails the
// health check instead of hanging it.
const pingTimeout = 2 * time.Second

// handleHealth reports whether the server is up and can reach its database.
func (s *Server) handleHealth(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), pingTimeout)
	defer cancel()

	if err := s.Database.Ping(ctx); err != nil {
		s.log.ErrorContext(ctx, "database unreachable", slog.Any("error", err))
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"status": "nok"})
	}
	return c.JSON(fiber.Map{"status": "ok"})
}
