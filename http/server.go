// Package http serves the JSON API and the embedded React frontend with Fiber.
package http

import (
	"context"
	"io/fs"
	"log/slog"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/requestid"
	"github.com/gofiber/fiber/v3/middleware/static"

	"github.com/audryus/callmeback"
)

// Server serves /api and the SPA. Its exported dependencies are set by main
// (and by tests, with stubs) after NewServer and before Run.
type Server struct {
	app  *fiber.App
	addr string
	log  *slog.Logger

	// PublicURL is the origin users open (Config.PublicURL): endpoint URLs
	// and sign-in redirects are built from it.
	PublicURL string

	// Limits are the plan's numbers (Config.Limits), DefaultLimits until
	// main sets them.
	Limits callmeback.Limits

	// AllowPrivateTargets lets callbacks send to private addresses
	// (Config.AllowPrivateTargets).
	AllowPrivateTargets bool

	// LocalUser, when set, is the user of every request: a self-hosted
	// server has no sign-in, and its /api/auth routes but /me answer 404.
	LocalUser *callmeback.User

	frontend fs.FS
	// site is built on first use, once PublicURL is set.
	site func() (*site, error)

	Database        callmeback.Database
	TxManager       callmeback.TxManager
	SignInService   callmeback.SignInService
	SignOutService  callmeback.SignOutService
	SessionService  callmeback.SessionService
	EndpointService callmeback.EndpointService
	CallbackService callmeback.CallbackService
	ForwardService  callmeback.ForwardService
}

// NewServer returns a server for addr with every route registered.
// frontend is the built React app (web.Dist()).
func NewServer(addr string, frontend fs.FS, logger *slog.Logger) *Server {
	s := &Server{
		addr:     addr,
		log:      logger.With("component", "http_server"),
		frontend: frontend,
		Limits:   callmeback.DefaultLimits(),
	}
	s.site = sync.OnceValues(s.buildSite)
	s.app = fiber.New(fiber.Config{
		AppName:      "callmeback",
		ErrorHandler: s.handleError,
		// The largest body anyone may send is a callback's; larger ones are
		// refused with 413 before they are read.
		BodyLimit: callmeback.MaxCallbackBody,
		// Strings from Ctx (params, headers) are copies, safe to keep after
		// the handler returns; by default Fiber reuses their memory.
		Immutable: true,
	})

	s.useMiddleware()

	// The capture routes take requests from anywhere, with any method:
	// endpoints store what arrives, callbacks send it on to the user.
	captureLimit := rateLimit(func() int { return s.Limits.CapturesPerMinute }, captureID)
	s.app.All(capturePrefix+":id", captureLimit, s.handleCapture)
	s.app.All(capturePrefix+":id/*", captureLimit, s.handleCapture)
	s.app.All(forwardPrefix+":id", captureLimit, s.handleForwardCapture)
	s.app.All(forwardPrefix+":id/*", captureLimit, s.handleForwardCapture)

	api := s.app.Group("/api", s.crossOriginProtection)
	api.Get("/health", s.handleHealth)

	api.Get("/auth/me", s.requireUser, s.handleMe)
	signIn := api.Group("/auth", s.requireSignIn)
	signIn.Post("/email", rateLimit(func() int { return emailCodesPerMinute }, clientIP), s.handleSendEmailCode)
	signIn.Post("/email/verify", s.handleVerifyEmailCode)
	signIn.Get("/oauth/:provider", s.handleOAuthSignIn)
	signIn.Get("/callback", s.handleOAuthCallback)
	signIn.Post("/signout", s.handleSignOut)

	api.Get("/endpoints", s.requireUser, s.handleListEndpoints)
	api.Post("/endpoints", s.requireUser, s.handleCreateEndpoint)
	// Reading an endpoint needs only its link; changing it needs its owner.
	api.Get("/endpoints/:id", s.optionalUser, s.handleGetEndpoint)
	api.Delete("/endpoints/:id", s.requireUser, s.handleDeleteEndpoint)
	api.Get("/endpoints/:id/callbacks", s.handleListCallbacks)
	api.Delete("/endpoints/:id/callbacks", s.requireUser, s.handleDeleteCallbacks)
	api.Get("/endpoints/:id/callbacks/:cid", s.handleGetCallback)

	// forwards ("callbacks" in the UI) hold secrets: owner only.
	api.Get("/forwards", s.requireUser, s.handleListForwards)
	api.Post("/forwards", s.requireUser, s.handleCreateForward)
	api.Get("/forwards/:id", s.requireUser, s.handleGetForward)
	api.Delete("/forwards/:id", s.requireUser, s.handleDeleteForward)
	// localhost callbacks: the owner's open app sends them (browser.go).
	api.Post("/deliveries/claim", s.requireUser, s.handleClaimBrowserDeliveries)
	api.Post("/deliveries/:id/attempts", s.requireUser, s.handleBrowserAttempt)

	// Unknown API routes are real 404s, not the SPA.
	api.Use(func(c fiber.Ctx) error { return fiber.ErrNotFound })

	// For crawlers and language models, built from PublicURL.
	s.app.Get("/robots.txt", s.crawlerFile("text/plain; charset=utf-8", func(st *site) []byte { return st.robots }))
	s.app.Get("/sitemap.xml", s.crawlerFile("application/xml; charset=utf-8", func(st *site) []byte { return st.sitemap }))
	s.app.Get("/llms.txt", s.crawlerFile("text/plain; charset=utf-8", func(st *site) []byte { return st.llms }))

	// The landing page, here and not from the static files: its head is
	// filled per language (see seo.go).
	s.app.Get("/", s.handleSPA)
	s.app.Use(static.New("", static.Config{
		FS:              frontend,
		NotFoundHandler: s.handleSPA,
		ModifyResponse:  cacheAssets,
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

	code := c.Response().StatusCode()
	if err != nil {
		code = status(err)
	}

	level := slog.LevelInfo
	if code >= 500 {
		level = slog.LevelError
	}
	s.log.LogAttrs(c.Context(), level, "request",
		slog.String("method", c.Method()),
		slog.String("path", c.Path()),
		slog.Int("status", code),
		slog.Duration("duration", time.Since(start)),
		slog.String("request_id", requestid.FromContext(c)),
	)
	return err
}
