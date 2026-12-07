package http

import (
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/compress"
	"github.com/gofiber/fiber/v3/middleware/helmet"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/requestid"

	"github.com/audryus/callmeback"
)

// contentSecurityPolicy allows only this origin, plus Google Fonts (see
// web/index.html). No inline scripts or styles, no eval, no framing.
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; " +
	"style-src 'self' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; " +
	"img-src 'self' data:; connect-src 'self' " + loopbackSources + "; form-action 'self'; frame-ancestors 'none'; " +
	"base-uri 'self'; object-src 'none'"

// loopbackSources let the app send localhost callbacks (browser.go): the
// owner's own machine, on any port.
const loopbackSources = "http://localhost:* https://localhost:* http://*.localhost:* https://*.localhost:* " +
	"http://127.0.0.1:* https://127.0.0.1:* http://[::1]:* https://[::1]:*"

// permissionsPolicy turns off the browser features callmeback never uses
// (copying an endpoint's URL needs none of them).
const permissionsPolicy = "geolocation=(), microphone=(), camera=(), payment=(), usb=()"

// strictTransportSecurity tells browsers to use HTTPS for a year. Set on
// every response, not only on HTTPS ones as helmet does: TLS ends at the
// proxy in front, so the server sees plain HTTP. Browsers ignore it over
// HTTP.
func strictTransportSecurity(c fiber.Ctx) error {
	c.Set(fiber.HeaderStrictTransportSecurity, "max-age=31536000; includeSubDomains")
	return c.Next()
}

// Rate limits. They are per server: with one instance, an in-memory count is
// enough. Supabase limits email codes too; this keeps one client from
// spending the project's quota.
const emailCodesPerMinute = 5 // per client IP

// useMiddleware registers the middleware every request goes through, in
// order: recover → request id → request log → security headers → compression.
func (s *Server) useMiddleware() {
	s.app.Use(recover.New())
	s.app.Use(requestid.New())
	s.app.Use(s.logRequests)
	s.app.Use(helmet.New(helmet.Config{
		ContentSecurityPolicy: contentSecurityPolicy,
		// The rest as waitline sets them; helmet's defaults cover nosniff,
		// X-XSS-Protection: 0 and the Cross-Origin-* policies.
		XFrameOptions:    "DENY",
		ReferrerPolicy:   "strict-origin-when-cross-origin",
		PermissionPolicy: permissionsPolicy,
	}))
	s.app.Use(strictTransportSecurity)
	s.app.Use(compress.New())
}

// rateLimit allows max() requests a minute per key, then answers 429
// TOO_MANY_REQUESTS with Retry-After. max is read per request, so a limit
// set after NewServer (Server.Limits) applies.
func rateLimit(max func() int, key func(fiber.Ctx) string) fiber.Handler {
	return limiter.New(limiter.Config{
		MaxFunc:           func(fiber.Ctx) int { return max() },
		Expiration:        time.Minute,
		KeyGenerator:      key,
		LimiterMiddleware: limiter.SlidingWindow{},
		LimitReached: func(c fiber.Ctx) error {
			c.Set(fiber.HeaderRetryAfter, strconv.Itoa(60))
			return callmeback.ErrTooManyRequests
		},
	})
}

// clientIP keys a limit by the client's address.
func clientIP(c fiber.Ctx) string { return c.IP() }

// captureID keys a limit by the endpoint or callback a capture is for, so
// one noisy sender can't fill the database, while the others keep capturing.
func captureID(c fiber.Ctx) string { return c.Params("id") }

// cacheAssets lets browsers keep the build's assets for a year: Vite puts a
// content hash in their names, so a new build means new URLs. index.html is
// not cached, so it always points at the current assets.
func cacheAssets(c fiber.Ctx) error {
	if strings.HasPrefix(c.Path(), "/assets/") {
		c.Set(fiber.HeaderCacheControl, "public, max-age=31536000, immutable")
	}
	return nil
}
