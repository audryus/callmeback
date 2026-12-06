package postgres

import (
	"context"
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
	sealer *callmeback.Sealer
	logger *slog.Logger
}

// NewSessionService returns a SessionService that encrypts the provider's
// tokens with key, 32 bytes.
func NewSessionService(db *DB, key []byte, logger *slog.Logger) (*SessionService, error) {
	sealer, err := callmeback.NewSealer(key)
	if err != nil {
		return nil, err
	}
	return &SessionService{db: db, sealer: sealer, logger: logger.With("component", "session_service")}, nil
}

// seal encrypts token. The session ID and which token it is are bound to
// it, so a sealed token copied to another session, or swapped with the
// other token, doesn't open.
func (s *SessionService) seal(sessionID, which, token string) []byte {
	return s.sealer.Seal([]byte(token), sessionID+"/"+which)
}

// open decrypts what seal returned.
func (s *SessionService) open(sessionID, which string, sealed []byte) (string, error) {
	token, err := s.sealer.Open(sealed, sessionID+"/"+which)
	return string(token), err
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
