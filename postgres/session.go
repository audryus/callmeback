package postgres

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/audryus/callmeback"
	"github.com/jackc/pgx/v5"
)

// Ensure service implements interface.
var _ callmeback.SessionService = (*SessionService)(nil)

// SessionService stores the signed-in users' sessions, with the provider's
// tokens encrypted (see seal).
type SessionService struct {
	db     *DB
	aead   cipher.AEAD
	logger *slog.Logger
}

// NewSessionService returns a SessionService that encrypts the provider's
// tokens with key, 32 bytes (AES-256-GCM).
func NewSessionService(db *DB, key []byte, logger *slog.Logger) (*SessionService, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("session key is %d bytes, want 32", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &SessionService{db: db, aead: aead, logger: logger.With("component", "session_service")}, nil
}

// sealVersion starts every sealed token: the key and format it was sealed
// with, so a rotated key can tell its tokens from the old key's.
const sealVersion = 1

// errUnreadableToken is a stored token that doesn't open with the key: the
// key changed or the row was tampered with.
var errUnreadableToken = errors.New("stored token unreadable")

// seal encrypts token as version || nonce || ciphertext. The session ID and
// which token it is are authenticated with it, so a sealed token copied to
// another session, or swapped with the other token, doesn't open.
func (s *SessionService) seal(sessionID, which, token string) []byte {
	out := make([]byte, 1, 1+s.aead.NonceSize()+len(token)+s.aead.Overhead())
	out[0] = sealVersion
	out = append(out, make([]byte, s.aead.NonceSize())...)
	rand.Read(out[1:]) // never fails (crypto/rand)
	return s.aead.Seal(out, out[1:], []byte(token), []byte(sessionID+"/"+which))
}

// open decrypts what seal returned.
func (s *SessionService) open(sessionID, which string, sealed []byte) (string, error) {
	n := 1 + s.aead.NonceSize()
	if len(sealed) < n || sealed[0] != sealVersion {
		return "", errUnreadableToken
	}
	token, err := s.aead.Open(nil, sealed[1:n], sealed[n:], []byte(sessionID+"/"+which))
	if err != nil {
		return "", errUnreadableToken
	}
	return string(token), nil
}

// CreateSession stores s.
func (s *SessionService) CreateSession(ctx context.Context, session *callmeback.Session) error {
	err := New(s.db.Acquire(ctx)).CreateSession(ctx, CreateSessionParams{
		ID:              session.ID,
		TokenHash:       session.TokenHash,
		UserID:          session.User.ID,
		Email:           session.User.Email,
		AccessToken:     s.seal(session.ID, "access", session.AccessToken),
		RefreshToken:    s.seal(session.ID, "refresh", session.RefreshToken),
		AccessExpiresAt: session.AccessExpiresAt,
		ExpiresAt:       session.ExpiresAt,
	})
	if err != nil {
		return err
	}
	s.logger.InfoContext(ctx, "session created",
		slog.String("session_id", session.ID), slog.String("user_id", session.User.ID))
	return nil
}

// FindSession returns the unexpired session of tokenHash.
func (s *SessionService) FindSession(ctx context.Context, tokenHash []byte) (*callmeback.Session, error) {
	row, err := New(s.db.Acquire(ctx)).GetSessionByTokenHash(ctx, GetSessionByTokenHashParams{
		TokenHash: tokenHash,
		Now:       s.db.Now(),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		s.logger.InfoContext(ctx, "unknown or expired session token")
		return nil, callmeback.ErrUnauthorized
	} else if err != nil {
		return nil, err
	}
	session, err := s.sessionFromRow(ctx, LockSessionRow(row))
	if err != nil {
		return nil, err
	}
	session.TokenHash = tokenHash
	return session, nil
}

// LockSession returns the session id, locked until the transaction ends.
func (s *SessionService) LockSession(ctx context.Context, id string) (*callmeback.Session, error) {
	row, err := New(s.db.Acquire(ctx)).LockSession(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		// Signed out while this request was on its way.
		s.logger.InfoContext(ctx, "session gone before its refresh", slog.String("session_id", id))
		return nil, callmeback.ErrUnauthorized
	} else if err != nil {
		return nil, err
	}
	return s.sessionFromRow(ctx, row)
}

// UpdateSessionTokens stores s's provider tokens and email.
func (s *SessionService) UpdateSessionTokens(ctx context.Context, session *callmeback.Session) error {
	err := New(s.db.Acquire(ctx)).UpdateSessionTokens(ctx, UpdateSessionTokensParams{
		ID:              session.ID,
		AccessToken:     s.seal(session.ID, "access", session.AccessToken),
		RefreshToken:    s.seal(session.ID, "refresh", session.RefreshToken),
		AccessExpiresAt: session.AccessExpiresAt,
		Email:           session.User.Email,
	})
	if err != nil {
		return err
	}
	s.logger.InfoContext(ctx, "session refreshed",
		slog.String("session_id", session.ID), slog.Time("access_expires_at", session.AccessExpiresAt))
	return nil
}

// DeleteSession deletes the session of tokenHash and returns it.
func (s *SessionService) DeleteSession(ctx context.Context, tokenHash []byte) (*callmeback.Session, error) {
	row, err := New(s.db.Acquire(ctx)).DeleteSession(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		s.logger.InfoContext(ctx, "no session to delete")
		return nil, callmeback.ErrUnauthorized
	} else if err != nil {
		return nil, err
	}
	s.logger.InfoContext(ctx, "session deleted",
		slog.String("session_id", row.ID), slog.String("user_id", row.UserID))
	// Deleted already: an unreadable access token only leaves the
	// provider's session to expire by itself.
	access, err := s.open(row.ID, "access", row.AccessToken)
	if err != nil {
		s.logger.ErrorContext(ctx, "deleted session's token unreadable", slog.String("session_id", row.ID))
	}
	return &callmeback.Session{
		ID:          row.ID,
		TokenHash:   tokenHash,
		User:        callmeback.User{ID: row.UserID},
		AccessToken: access,
	}, nil
}

// DeleteExpiredSessions deletes the sessions expired before before.
func (s *SessionService) DeleteExpiredSessions(ctx context.Context, before time.Time) (int64, error) {
	return New(s.db.Acquire(ctx)).DeleteExpiredSessions(ctx, before)
}

// sessionFromRow returns the session of a sessions row, its tokens opened;
// GetSessionByTokenHash rows convert to LockSessionRow, having the same
// columns. A session whose tokens don't open can't be used: ErrUnauthorized.
func (s *SessionService) sessionFromRow(ctx context.Context, row LockSessionRow) (*callmeback.Session, error) {
	access, err := s.open(row.ID, "access", row.AccessToken)
	if err != nil {
		s.logger.ErrorContext(ctx, "session tokens unreadable, wrong CALLMEBACK_SESSION_KEY?", slog.String("session_id", row.ID))
		return nil, fmt.Errorf("%w (%w)", callmeback.ErrUnauthorized, err)
	}
	refresh, err := s.open(row.ID, "refresh", row.RefreshToken)
	if err != nil {
		s.logger.ErrorContext(ctx, "session tokens unreadable, wrong CALLMEBACK_SESSION_KEY?", slog.String("session_id", row.ID))
		return nil, fmt.Errorf("%w (%w)", callmeback.ErrUnauthorized, err)
	}
	return &callmeback.Session{
		ID:              row.ID,
		User:            callmeback.User{ID: row.UserID, Email: row.Email},
		AccessToken:     access,
		RefreshToken:    refresh,
		AccessExpiresAt: row.AccessExpiresAt,
		ExpiresAt:       row.ExpiresAt,
	}, nil
}
