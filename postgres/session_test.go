package postgres

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/audryus/callmeback"
)

func newSessionService(t *testing.T, db *DB, key string) *SessionService {
	t.Helper()
	s, err := NewSessionService(db, []byte(key), discard())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const testKey = "0123456789abcdef0123456789abcdef"

func createTestSession(t *testing.T, db *DB, s *SessionService, expiresAt time.Time) (*callmeback.Session, string) {
	t.Helper()
	token, hash, err := callmeback.GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	session := &callmeback.Session{
		ID:              uuid.NewV7().String(),
		TokenHash:       hash,
		User:            callmeback.User{ID: newUser(t, db), Email: "ana@example.com"},
		AccessToken:     "access-" + token,
		RefreshToken:    "refresh-" + token,
		AccessExpiresAt: time.Now().Add(time.Hour).Truncate(time.Microsecond),
		ExpiresAt:       expiresAt,
	}
	if err := s.CreateSession(t.Context(), session); err != nil {
		t.Fatal(err)
	}
	return session, token
}

func TestSessionIsFoundByItsTokenWithSupabaseTokensIntact(t *testing.T) {
	db := openTestDB(t)
	s := newSessionService(t, db, testKey)
	want, token := createTestSession(t, db, s, time.Now().Add(time.Hour))

	got, err := s.FindSession(t.Context(), callmeback.HashToken(token))
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != want.ID || got.User != want.User || got.AccessToken != want.AccessToken ||
		got.RefreshToken != want.RefreshToken || !got.AccessExpiresAt.Equal(want.AccessExpiresAt) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestStoredSupabaseTokensAreEncrypted(t *testing.T) {
	db := openTestDB(t)
	s := newSessionService(t, db, testKey)
	session, _ := createTestSession(t, db, s, time.Now().Add(time.Hour))

	var access, refresh []byte
	err := db.pool.QueryRow(t.Context(), "SELECT access_token, refresh_token FROM callmeback.sessions WHERE id = $1", session.ID).Scan(&access, &refresh)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(access, []byte(session.AccessToken)) || bytes.Contains(refresh, []byte(session.RefreshToken)) {
		t.Error("a Supabase token is stored in clear")
	}
}

func TestExpiredSessionIsUnauthorized(t *testing.T) {
	db := openTestDB(t)
	s := newSessionService(t, db, testKey)
	_, token := createTestSession(t, db, s, time.Now().Add(time.Second))
	db.Now = func() time.Time { return time.Now().Add(time.Minute) }

	if _, err := s.FindSession(t.Context(), callmeback.HashToken(token)); !errors.Is(err, callmeback.ErrUnauthorized) {
		t.Errorf("err = %v, want ErrUnauthorized", err)
	}
}

func TestSessionUnderAnotherKeyIsUnauthorized(t *testing.T) {
	db := openTestDB(t)
	_, token := createTestSession(t, db, newSessionService(t, db, testKey), time.Now().Add(time.Hour))

	other := newSessionService(t, db, "fedcba9876543210fedcba9876543210")
	if _, err := other.FindSession(t.Context(), callmeback.HashToken(token)); !errors.Is(err, callmeback.ErrUnauthorized) {
		t.Errorf("err = %v, want ErrUnauthorized", err)
	}
}

func TestRefreshedTokensReplaceTheOldOnes(t *testing.T) {
	db := openTestDB(t)
	s := newSessionService(t, db, testKey)
	session, token := createTestSession(t, db, s, time.Now().Add(time.Hour))

	err := NewTxManager(db).Within(t.Context(), func(ctx context.Context) error {
		locked, err := s.LockSession(ctx, session.ID)
		if err != nil {
			return err
		}
		locked.AccessToken, locked.RefreshToken = "new-access", "new-refresh"
		return s.UpdateSessionTokens(ctx, locked)
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.FindSession(t.Context(), callmeback.HashToken(token))
	if err != nil || got.AccessToken != "new-access" || got.RefreshToken != "new-refresh" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestSignedOutTokenStopsWorking(t *testing.T) {
	db := openTestDB(t)
	s := newSessionService(t, db, testKey)
	session, token := createTestSession(t, db, s, time.Now().Add(time.Hour))

	deleted, err := s.DeleteSession(t.Context(), callmeback.HashToken(token))
	if err != nil || deleted.AccessToken != session.AccessToken {
		t.Fatalf("deleted %+v, %v: Supabase needs the access token to end its session", deleted, err)
	}
	if _, err := s.FindSession(t.Context(), callmeback.HashToken(token)); !errors.Is(err, callmeback.ErrUnauthorized) {
		t.Errorf("err = %v, want ErrUnauthorized", err)
	}
}

func TestExpiredSessionsAreCleanedUp(t *testing.T) {
	db := openTestDB(t)
	s := newSessionService(t, db, testKey)
	_, expired := createTestSession(t, db, s, time.Now().Add(time.Second))
	_, live := createTestSession(t, db, s, time.Now().Add(time.Hour))

	if _, err := s.DeleteExpiredSessions(t.Context(), time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	var n int
	db.pool.QueryRow(t.Context(), "SELECT count(*) FROM callmeback.sessions WHERE token_hash = $1", callmeback.HashToken(expired)).Scan(&n)
	if n != 0 {
		t.Error("expired session kept")
	}
	if _, err := s.FindSession(t.Context(), callmeback.HashToken(live)); err != nil {
		t.Errorf("live session deleted: %v", err)
	}
}
