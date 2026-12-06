-- CreateSession inserts a signed-in user's session.
-- name: CreateSession :exec
INSERT INTO callmeback.sessions (id, token_hash, user_id, email, access_token, refresh_token, access_expires_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- GetSessionByTokenHash finds an unexpired session by its token's SHA-256
-- hash.
-- name: GetSessionByTokenHash :one
SELECT id, user_id, email, access_token, refresh_token, access_expires_at, expires_at
FROM callmeback.sessions
WHERE token_hash = @token_hash
  AND expires_at > @now;

-- LockSession reads a session and locks it until the transaction ends, so
-- that simultaneous requests refresh its tokens once.
-- name: LockSession :one
SELECT id, user_id, email, access_token, refresh_token, access_expires_at, expires_at
FROM callmeback.sessions
WHERE id = $1
FOR UPDATE;

-- UpdateSessionTokens stores the tokens of a refresh.
-- name: UpdateSessionTokens :exec
UPDATE callmeback.sessions
SET access_token = $2, refresh_token = $3, access_expires_at = $4, email = $5
WHERE id = $1;

-- DeleteSession signs out: it deletes the session of a token, returning what
-- Supabase needs to end its own.
-- name: DeleteSession :one
DELETE FROM callmeback.sessions
WHERE token_hash = $1
RETURNING id, user_id, access_token;

-- DeleteExpiredSessions deletes the sessions that expired before a time.
-- name: DeleteExpiredSessions :execrows
DELETE FROM callmeback.sessions
WHERE expires_at < $1;
