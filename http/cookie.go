package http

import (
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/audryus/callmeback"
)

// Tokens travel in HttpOnly cookies, out of reach of the page's scripts.
// The frontend is served by this server, and in development Vite proxies
// /api, so every call is same-origin. Browsers accept Secure cookies from
// http://localhost.

// setCookie sends value in the cookie name under path for maxAge; an empty
// value deletes it.
func setCookie(c fiber.Ctx, name, value, path string, maxAge time.Duration, sameSite string) {
	age := int(maxAge.Seconds())
	if value == "" {
		age = -1
	}
	c.Cookie(&fiber.Cookie{
		Name:     name,
		Value:    value,
		Path:     path,
		MaxAge:   age,
		Secure:   true,
		HTTPOnly: true,
		SameSite: sameSite,
	})
}

// crossOriginProtection refuses state-changing /api requests from other
// origins, which the session cookie would otherwise authenticate (CSRF).
// SameSite=Strict already stops other sites; this also stops other origins
// of the same site, such as a sibling subdomain. Browsers say where a request
// comes from in Sec-Fetch-Site; requests without it come from tools or old
// browsers, where SameSite still keeps other sites from sending the cookie.
// The capture route, /c/, is not under it: other systems post there.
func (s *Server) crossOriginProtection(c fiber.Ctx) error {
	switch c.Method() {
	case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
		return c.Next()
	}
	switch c.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
		return c.Next()
	}
	if c.Get("Origin") == s.PublicURL {
		return c.Next()
	}
	return callmeback.ErrForbidden
}
