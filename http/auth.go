package http

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/gofiber/fiber/v3"

	"github.com/audryus/callmeback"
)

// sessionCookie holds the signed-in user's session token: random, HttpOnly,
// SameSite=Strict, under /api. Supabase's tokens never reach the browser.
const sessionCookie = "cmb_session"

// sessionCookiePath limits the session cookie to the API: the capture route
// /c/ never receives it.
const sessionCookiePath = "/api"

// refreshMargin is how long before its access token expires a session is
// refreshed, so the token is still valid for the rest of the request.
const refreshMargin = time.Minute

// oauthCookie holds the PKCE verifier and the return path between the
// redirect to the provider and its callback. It is SameSite=Lax because the
// callback is a navigation coming from the provider's site, which a Strict
// cookie wouldn't follow.
const oauthCookie = "cmb_oauth"

// oauthCallbackPath is where the provider sends the browser back, through
// Supabase. PublicURL+oauthCallbackPath must be in Supabase's allowed
// redirect URLs.
const oauthCallbackPath = "/api/auth/callback"

// oauthMaxAge is how long a sign-in with a provider may take.
const oauthMaxAge = 10 * time.Minute

// signInPath is the frontend's sign-in page; failed OAuth sign-ins return
// there with ?auth_error=<code>.
const signInPath = "/signin"

// defaultReturnPath is where a sign-in lands without a return_to.
const defaultReturnPath = "/app"

// maxReturnPath is the longest return_to kept; longer ones fall back to
// defaultReturnPath.
const maxReturnPath = 512

// maxEmailLength is the longest address SMTP allows.
const maxEmailLength = 254

// authTimeout bounds the work of an auth request, Supabase calls included.
const authTimeout = 5 * time.Second

// providers maps the path's provider to Supabase's.
var providers = map[string]callmeback.Provider{
	"github":    callmeback.ProviderGitHub,
	"google":    callmeback.ProviderGoogle,
	"microsoft": callmeback.ProviderMicrosoft,
}

// userResponse is the signed-in user.
type userResponse struct {
	ID         string          `json:"id"`
	Email      string          `json:"email"`
	SelfHosted bool            `json:"self_hosted"` // no sign-in, so no sign-out
	Limits     *limitsResponse `json:"limits,omitempty"`
}

// limitsResponse is Config.Limits for the app's texts; durations in seconds.
type limitsResponse struct {
	EndpointsPerUser         int   `json:"endpoints_per_user"`
	CallbacksPerUser         int   `json:"callbacks_per_user"`
	RequestsPerEndpoint      int   `json:"requests_per_endpoint"`
	RequestRetention         int64 `json:"request_retention"`
	DeliveryAttempts         int   `json:"delivery_attempts"`
	DeliveryRetention        int64 `json:"delivery_retention"`
	DeletedCallbackRetention int64 `json:"deleted_callback_retention"`
}

// handleSendEmailCode emails a sign-in code. Anyone can ask: the first
// sign-in creates the account.
func (s *Server) handleSendEmailCode(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), authTimeout)
	defer cancel()

	var body struct {
		Email string `json:"email"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return callmeback.ErrInvalidRequest
	}
	email, err := emailAddress(body.Email)
	if err != nil {
		return err
	}
	if err := s.SignInService.SendEmailCode(ctx, email); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// handleVerifyEmailCode signs in with the code sent to the email, setting
// the session cookie.
func (s *Server) handleVerifyEmailCode(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), authTimeout)
	defer cancel()

	var body struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return callmeback.ErrInvalidRequest
	}
	email, err := emailAddress(body.Email)
	if err != nil {
		return err
	}
	code := strings.TrimSpace(body.Code)
	if !isEmailCode(code) {
		return callmeback.ErrInvalidRequest
	}

	session, err := s.SignInService.VerifyEmailCode(ctx, email, code)
	if err != nil {
		return err
	}
	if err := s.startSession(ctx, c, session); err != nil {
		return err
	}
	return c.JSON(&userResponse{ID: session.User.ID, Email: session.User.Email})
}

// handleOAuthSignIn starts a sign-in with GitHub, Google or Microsoft: it
// keeps a new PKCE verifier in a cookie and sends the browser to the
// provider, which comes back to handleOAuthCallback. ?return_to is the
// frontend path to land on, kept in the same cookie.
func (s *Server) handleOAuthSignIn(c fiber.Ctx) error {
	provider, ok := providers[c.Params("provider")]
	if !ok {
		return callmeback.ErrInvalidRequest
	}

	verifier := rand.Text() + rand.Text() // 52 base32 characters, 260 bits
	challenge := sha256.Sum256([]byte(verifier))
	returnTo := s.returnPath(c.Context(), c.Query("return_to"))
	setCookie(c, oauthCookie, verifier+"."+base64.RawURLEncoding.EncodeToString([]byte(returnTo)),
		oauthCallbackPath, oauthMaxAge, fiber.CookieSameSiteLaxMode)

	to := s.SignInService.OAuthURL(provider, s.PublicURL+oauthCallbackPath,
		base64.RawURLEncoding.EncodeToString(challenge[:]))
	s.log.InfoContext(c.Context(), "oauth sign-in started",
		slog.String("provider", string(provider)), slog.String("return_to", returnTo))
	return c.Redirect().Status(fiber.StatusFound).To(to)
}

// handleOAuthCallback ends a sign-in with a provider: it exchanges the code
// for a session, sets the session cookie and sends the browser to the
// return path. The browser is navigating, not calling, so failures go to the
// sign-in page as ?auth_error=<code>: SIGN_IN_FAILED, INVALID_CODE or
// INTERNAL_ERROR.
func (s *Server) handleOAuthCallback(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), authTimeout)
	defer cancel()

	// The verifier is single use.
	verifier, returnTo := oauthState(c.Cookies(oauthCookie))
	// Checked again: a sibling subdomain could have planted the cookie.
	returnTo = s.returnPath(ctx, returnTo)
	setCookie(c, oauthCookie, "", oauthCallbackPath, 0, fiber.CookieSameSiteLaxMode)

	session, err := s.oauthSession(ctx, c, verifier)
	if err == nil {
		err = s.startSession(ctx, c, session)
	}
	if err != nil {
		appErr, ok := appError(err)
		if ok {
			s.log.InfoContext(ctx, "oauth sign-in failed", slog.Any("error", err))
		} else {
			s.log.ErrorContext(ctx, "oauth sign-in failed", slog.Any("error", err))
		}
		// returnTo is the page the visitor left, language prefix included:
		// the sign-in page is shown in that language.
		path, _, _ := strings.Cut(returnTo, "?")
		lang, _ := pageLocale(path)
		q := url.Values{"auth_error": {appErr.Code}, "return_to": {returnTo}}
		return c.Redirect().Status(fiber.StatusFound).To(s.PublicURL + lang.prefix + signInPath + "?" + q.Encode())
	}
	return c.Redirect().Status(fiber.StatusFound).To(s.PublicURL + returnTo)
}

// returnPath returns p if it is a path of the frontend, else
// defaultReturnPath. The browser is sent to PublicURL+p, so p must not be
// able to name another site ("//evil.com", "/\evil.com") or a scheme.
func (s *Server) returnPath(ctx context.Context, p string) string {
	if p == "" {
		return defaultReturnPath
	}
	u, err := url.Parse(p)
	if err != nil || len(p) > maxReturnPath || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") ||
		strings.Contains(p, "\\") || u.Scheme != "" || u.Host != "" {
		s.log.InfoContext(ctx, "return_to refused", slog.Int("length", len(p)))
		return defaultReturnPath
	}
	return p
}

// oauthState splits the oauth cookie into the verifier and the return path
// (see handleOAuthSignIn).
func oauthState(cookie string) (verifier, returnTo string) {
	verifier, encoded, _ := strings.Cut(cookie, ".")
	b, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return verifier, ""
	}
	return verifier, string(b)
}

// oauthSession exchanges the callback's code for a session. The provider
// answers with ?error=... when the person refused or the sign-in failed.
func (s *Server) oauthSession(ctx context.Context, c fiber.Ctx, verifier string) (*callmeback.Session, error) {
	if e := c.Query("error"); e != "" {
		return nil, fmt.Errorf("provider refused: %s %s: %w", e, c.Query("error_code"), callmeback.ErrSignInFailed)
	}
	code := c.Query("code")
	if code == "" || verifier == "" {
		return nil, callmeback.ErrInvalidCode
	}
	return s.SignInService.ExchangeOAuthCode(ctx, code, verifier)
}

// startSession stores a new session for Supabase's session and sets its
// token in the session cookie.
func (s *Server) startSession(ctx context.Context, c fiber.Ctx, session *callmeback.Session) error {
	token, hash, err := callmeback.GenerateToken()
	if err != nil {
		return fmt.Errorf("generate session token: %w", err)
	}
	session.ID = uuid.NewV7().String()
	session.TokenHash = hash
	session.ExpiresAt = time.Now().Add(callmeback.SessionLifetime)
	if err := s.SessionService.CreateSession(ctx, session); err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	setSessionCookie(c, token)
	return nil
}

// handleSignOut deletes the session, so its token stops working at once,
// then ends Supabase's session and deletes the cookie. Signing out without a
// session, or twice, answers 204 too.
func (s *Server) handleSignOut(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), authTimeout)
	defer cancel()

	if token := c.Cookies(sessionCookie); token != "" {
		session, err := s.SessionService.DeleteSession(ctx, callmeback.HashToken(token))
		switch {
		case err == nil:
			// Our session is gone already: a failure here leaves only
			// Supabase's, whose tokens nobody holds now.
			if err := s.SignOutService.SignOut(ctx, session.AccessToken); err != nil {
				s.log.ErrorContext(ctx, "supabase sign-out failed", slog.Any("error", err))
			}
		case !errors.Is(err, callmeback.ErrUnauthorized):
			return fmt.Errorf("delete session: %w", err)
		}
	}
	setSessionCookie(c, "")
	return c.SendStatus(fiber.StatusNoContent)
}

// requireSignIn answers 404 on a self-hosted server: it has no sign-in.
func (s *Server) requireSignIn(c fiber.Ctx) error {
	if s.LocalUser != nil {
		return fiber.ErrNotFound
	}
	return c.Next()
}

// handleMe returns the signed-in user.
func (s *Server) handleMe(c fiber.Ctx) error {
	user := userFrom(c)
	l := s.Limits
	return c.JSON(&userResponse{ID: user.ID, Email: user.Email, SelfHosted: s.LocalUser != nil, Limits: &limitsResponse{
		EndpointsPerUser:         l.EndpointsPerUser,
		CallbacksPerUser:         l.ForwardsPerUser,
		RequestsPerEndpoint:      l.CallbacksPerEndpoint,
		RequestRetention:         int64(l.MessageRetention.Seconds()),
		DeliveryAttempts:         l.DeliveryAttempts,
		DeliveryRetention:        int64(l.DeliveryRetention.Seconds()),
		DeletedCallbackRetention: int64(l.DeletedForwardRetention.Seconds()),
	}})
}

// userKey is the Locals key of the signed-in user.
type userKey struct{}

// requireUser lets through only requests with a valid session cookie,
// putting its user in the request's Locals (see userFrom). Others get 401
// SIGN_IN_REQUIRED. The session's Supabase tokens are refreshed here when
// they are about to expire; if Supabase refuses (signed out elsewhere, user
// banned or deleted), the session is deleted.
func (s *Server) requireUser(c fiber.Ctx) error {
	if err := s.authenticate(c); err != nil {
		return err
	}
	return c.Next()
}

// optionalUser is requireUser for pages anyone may read: with a valid
// session the user is in c.Locals, without one the request goes on
// anonymous. A failure other than a dead session still fails the request.
func (s *Server) optionalUser(c fiber.Ctx) error {
	if err := s.authenticate(c); err != nil && !errors.Is(err, callmeback.ErrSignInRequired) {
		return err
	}
	return c.Next()
}

// authenticate puts the session cookie's user in c.Locals, or returns
// ErrSignInRequired. A self-hosted server's user is always LocalUser.
func (s *Server) authenticate(c fiber.Ctx) error {
	if s.LocalUser != nil {
		c.Locals(userKey{}, s.LocalUser)
		return nil
	}
	token := c.Cookies(sessionCookie)
	if token == "" {
		return callmeback.ErrSignInRequired
	}
	ctx, cancel := context.WithTimeout(c.Context(), authTimeout)
	defer cancel()

	session, err := s.currentSession(ctx, token)
	if errors.Is(err, callmeback.ErrUnauthorized) {
		// Unknown, expired or signed out: the browser keeps the dead token
		// no longer.
		setSessionCookie(c, "")
		return fmt.Errorf("%w (%w)", callmeback.ErrSignInRequired, err)
	}
	if err != nil {
		return err
	}
	c.Locals(userKey{}, &session.User)
	return nil
}

// currentSession returns the session of token, refreshed if its Supabase
// tokens are about to expire.
func (s *Server) currentSession(ctx context.Context, token string) (*callmeback.Session, error) {
	session, err := s.SessionService.FindSession(ctx, callmeback.HashToken(token))
	if err != nil {
		return nil, fmt.Errorf("find session: %w", err)
	}
	if time.Until(session.AccessExpiresAt) < refreshMargin {
		return s.refreshSession(ctx, session)
	}
	return session, nil
}

// refreshSession refreshes the session's Supabase tokens, holding its row
// locked so that simultaneous requests refresh once: Supabase's refresh
// tokens work only once. The ones that waited find it refreshed.
func (s *Server) refreshSession(ctx context.Context, session *callmeback.Session) (*callmeback.Session, error) {
	hash := session.TokenHash
	err := s.TxManager.Within(ctx, func(ctx context.Context) error {
		locked, err := s.SessionService.LockSession(ctx, session.ID)
		if err != nil {
			return err
		}
		session = locked
		session.TokenHash = hash
		if time.Until(session.AccessExpiresAt) >= refreshMargin {
			return nil
		}
		if err := s.SignInService.Refresh(ctx, session); err != nil {
			return err
		}
		return s.SessionService.UpdateSessionTokens(ctx, session)
	})
	if errors.Is(err, callmeback.ErrUnauthorized) {
		if _, err := s.SessionService.DeleteSession(ctx, hash); err != nil &&
			!errors.Is(err, callmeback.ErrUnauthorized) {
			s.log.ErrorContext(ctx, "cannot delete refused session", slog.Any("error", err))
		}
		return nil, fmt.Errorf("refresh refused: %w", err)
	} else if err != nil {
		return nil, fmt.Errorf("refresh session: %w", err)
	}
	return session, nil
}

// userFrom returns the user requireUser put in c's Locals.
func userFrom(c fiber.Ctx) *callmeback.User {
	user, _ := c.Locals(userKey{}).(*callmeback.User)
	return user
}

// setSessionCookie sends the session token for SessionLifetime; "" deletes
// the cookie.
func setSessionCookie(c fiber.Ctx, token string) {
	setCookie(c, sessionCookie, token, sessionCookiePath, callmeback.SessionLifetime, fiber.CookieSameSiteStrictMode)
}

// emailAddress returns the trimmed address, or ErrInvalidRequest if it isn't
// a bare address ("Ana <ana@x.com>" isn't) on a domain with a dot ("ana@x"
// isn't: mail.ParseAddress allows it, but no one can receive mail there).
func emailAddress(s string) (string, error) {
	s = strings.TrimSpace(s)
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s || len(s) > maxEmailLength || !isMailDomain(s[strings.LastIndex(s, "@")+1:]) {
		return "", callmeback.ErrInvalidRequest
	}
	return s, nil
}

// isMailDomain reports whether domain has at least two labels, none empty.
func isMailDomain(domain string) bool {
	labels := strings.Split(domain, ".")
	return len(labels) >= 2 && !slices.Contains(labels, "")
}

// isEmailCode reports whether code looks like a Supabase email code: 6 to 10
// digits, depending on the project's settings.
func isEmailCode(code string) bool {
	if len(code) < 6 || len(code) > 10 {
		return false
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
