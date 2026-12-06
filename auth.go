package callmeback

import (
	"context"
	"time"
)

// SessionLifetime is how long a sign-in lasts, however active the user is.
const SessionLifetime = 30 * 24 * time.Hour

// User is a signed-in account. ID is Supabase's user ID (a UUID); the
// account is created on its first sign-in, so there is no sign-up.
type User struct {
	ID    string
	Email string
}

// Session is a signed-in user. The browser holds only its random token
// (TokenHash is the SHA-256 hash); Supabase's tokens stay in the backend,
// stored encrypted.
type Session struct {
	ID        string
	TokenHash []byte
	User      User

	// Supabase's tokens. AccessToken is refreshed with RefreshToken near
	// AccessExpiresAt.
	AccessToken     string
	RefreshToken    string
	AccessExpiresAt time.Time

	// ExpiresAt ends the session, SessionLifetime after the sign-in.
	ExpiresAt time.Time
}

// Provider is an external account that can sign someone in.
type Provider string

// The providers offered. The values are Supabase's names: Microsoft
// accounts sign in through its "azure" provider.
const (
	ProviderGitHub    Provider = "github"
	ProviderGoogle    Provider = "google"
	ProviderMicrosoft Provider = "azure"
)

// SignInService signs people in with Supabase, by a code sent to their email
// or by a GitHub, Google or Microsoft account (OAuth with PKCE). The sessions
// it returns hold only User and Supabase's tokens.
type SignInService interface {
	// SendEmailCode emails a one-time code to email, creating the account
	// if there is none.
	SendEmailCode(ctx context.Context, email string) error

	// VerifyEmailCode exchanges the code sent to email for a session.
	// Returns ErrInvalidCode if it is wrong or expired.
	VerifyEmailCode(ctx context.Context, email, code string) (*Session, error)

	// OAuthURL is where to send the browser to sign in with provider. The
	// provider sends it back to redirectTo with a code, which only the
	// verifier behind codeChallenge (S256) can exchange.
	OAuthURL(provider Provider, redirectTo, codeChallenge string) string

	// ExchangeOAuthCode exchanges the code given to redirectTo for a
	// session. Returns ErrInvalidCode if it is wrong, expired or used.
	ExchangeOAuthCode(ctx context.Context, code, codeVerifier string) (*Session, error)

	// Refresh replaces s's Supabase tokens and email with new ones. Returns
	// ErrUnauthorized if Supabase ended the session (signed out elsewhere,
	// user banned or deleted).
	Refresh(ctx context.Context, s *Session) error
}

// SignOutService ends Supabase's sessions.
type SignOutService interface {
	// SignOut ends Supabase's session of accessToken. A session already
	// ended is not an error.
	SignOut(ctx context.Context, accessToken string) error
}

// SessionService stores the sessions.
type SessionService interface {
	// CreateSession stores s.
	CreateSession(ctx context.Context, s *Session) error

	// FindSession returns the unexpired session of tokenHash, or
	// ErrUnauthorized.
	FindSession(ctx context.Context, tokenHash []byte) (*Session, error)

	// LockSession returns the session id, locked until the transaction
	// ends, or ErrUnauthorized. It must run in a transaction.
	LockSession(ctx context.Context, id string) (*Session, error)

	// UpdateSessionTokens stores s's Supabase tokens and email.
	UpdateSessionTokens(ctx context.Context, s *Session) error

	// DeleteSession deletes the session of tokenHash and returns it, with
	// its ID, user ID and access token only; ErrUnauthorized if none.
	DeleteSession(ctx context.Context, tokenHash []byte) (*Session, error)

	// DeleteExpiredSessions deletes the sessions expired before before and
	// returns how many.
	DeleteExpiredSessions(ctx context.Context, before time.Time) (int64, error)
}
