-- CreateForward inserts a forward and returns its creation time.
-- name: CreateForward :one
INSERT INTO callmeback.forwards (id, user_id, name, url, idempotency_header, headers, via_browser)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING created_at;

-- ListForwardsByUser reads a user's forwards, newest first, soft-deleted
-- ones included until the cleanup removes them.
-- name: ListForwardsByUser :many
SELECT id, user_id, name, url, idempotency_header, headers, created_at, deleted_at, via_browser
FROM callmeback.forwards
WHERE user_id = $1
ORDER BY created_at DESC, id;

-- GetForward reads one of a user's forwards, soft-deleted or not.
-- name: GetForward :one
SELECT id, user_id, name, url, idempotency_header, headers, created_at, deleted_at, via_browser
FROM callmeback.forwards
WHERE id = $1 AND user_id = $2;

-- CreateDelivery queues a request received at /f/{id} for delivery to the
-- callback's URL. The request ID is the delivery ID (UUIDv7, made by the
-- backend) and goes out as the idempotency key. Zero rows: the callback
-- doesn't exist or was soft-deleted.
-- name: CreateDelivery :one
INSERT INTO callmeback.deliveries (id, forward_id, callback_id, method, path, query, headers, body, received_at)
SELECT @id, f.id, @id, @method, @path, @query, @headers, @body, @received_at
FROM callmeback.forwards f
WHERE f.id = @forward_id::uuid AND f.deleted_at IS NULL
RETURNING id;

-- DeleteForward soft-deletes a user's forward: nothing new is queued for it,
-- what is queued is still sent, and the cleanup deletes it once spent. Zero
-- rows: not the user's, gone, or already deleted.
-- name: DeleteForward :execrows
UPDATE callmeback.forwards
SET deleted_at = now()
WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL;

-- LockUserForwards holds, until the transaction ends, a lock on creating
-- forwards for the user, so two creates can't both pass the limit check.
-- name: LockUserForwards :exec
SELECT pg_advisory_xact_lock(hashtextextended('callmeback.forwards:' || @user_id::text, 0));

-- CountForwardsByUser counts the user's live forwards: a soft-deleted one
-- no longer counts against the free plan's limit.
-- name: CountForwardsByUser :one
SELECT count(*) FROM callmeback.forwards WHERE user_id = @user_id::uuid AND deleted_at IS NULL;

-- DeleteDeliveriesBefore deletes deliveries queued before @before, with
-- their attempts.
-- name: DeleteDeliveriesBefore :execrows
DELETE FROM callmeback.deliveries WHERE created_at < @before;

-- DeleteSpentForwards deletes the soft-deleted forwards that have nothing
-- left to send or were deleted before @before, with their deliveries and
-- attempts.
-- name: DeleteSpentForwards :execrows
DELETE FROM callmeback.forwards f
WHERE f.deleted_at IS NOT NULL
  AND (f.deleted_at < @before::timestamptz
       OR NOT EXISTS (
           SELECT 1 FROM callmeback.deliveries d
           WHERE d.forward_id = f.id AND d.status = 'pending'
       ));

-- LockClaims holds, until the transaction ends, the right to claim, so
-- two workers can't both fill a forward's in-flight slots.
-- name: LockClaims :exec
SELECT pg_advisory_xact_lock(hashtextextended('callmeback.deliveries:claim', 0));

-- ClaimDeliveries holds up to @max_rows pending deliveries whose lease has
-- ended, oldest first, but never more than @per_forward in flight for one
-- forward: a URL that hangs can't take every worker. Reads what they send.
-- A soft-deleted forward's queued deliveries are still sent: nothing new is
-- queued for it (CreateDelivery skips it), but what it already has drains.
-- A via_browser forward's deliveries are left to its owner's browser
-- (ClaimBrowserDeliveries).
-- name: ClaimDeliveries :many
WITH claimed AS (
    UPDATE callmeback.deliveries d
    SET lease_until = now() + make_interval(secs => @lease_seconds::int)
    WHERE d.id IN (
        SELECT ready.id
        FROM (
            SELECT p.id, p.forward_id, p.created_at, p.callback_id, @per_forward::int AS slots,
                   row_number() OVER (PARTITION BY p.forward_id ORDER BY p.created_at, p.callback_id) AS n
            FROM callmeback.deliveries p
            JOIN callmeback.forwards pf ON pf.id = p.forward_id AND NOT pf.via_browser
            WHERE p.status = 'pending' AND p.lease_until <= now()
        ) AS ready
        LEFT JOIN (
            SELECT b.forward_id, count(*) AS in_flight
            FROM callmeback.deliveries b
            WHERE b.status = 'pending' AND b.lease_until > now()
            GROUP BY b.forward_id
        ) AS busy ON busy.forward_id = ready.forward_id
        WHERE ready.n <= ready.slots - coalesce(busy.in_flight, 0)
        ORDER BY ready.created_at, ready.callback_id
        LIMIT @max_rows::int
    )
    RETURNING d.id, d.forward_id, d.callback_id, d.method, d.path, d.query, d.headers, d.body, d.received_at, d.created_at
)
SELECT claimed.id, claimed.forward_id, f.url, f.idempotency_header, f.headers AS forward_headers,
       claimed.callback_id, claimed.method, claimed.path, claimed.query, claimed.headers, claimed.body, claimed.received_at
FROM claimed
JOIN callmeback.forwards f ON f.id = claimed.forward_id
ORDER BY claimed.created_at, claimed.callback_id;

-- ClaimBrowserDeliveries holds up to @max_rows pending deliveries of the
-- user's via_browser forwards whose lease has ended, oldest first, for the
-- browser to send. SKIP LOCKED: two tabs claiming at once take different
-- rows. Reads what they send, like ClaimDeliveries.
-- name: ClaimBrowserDeliveries :many
WITH claimed AS (
    UPDATE callmeback.deliveries d
    SET lease_until = now() + make_interval(secs => @lease_seconds::int)
    WHERE d.id IN (
        SELECT p.id
        FROM callmeback.deliveries p
        JOIN callmeback.forwards f ON f.id = p.forward_id
        WHERE f.user_id = @user_id::uuid AND f.via_browser
          AND p.status = 'pending' AND p.lease_until <= now()
        ORDER BY p.created_at, p.callback_id
        LIMIT @max_rows::int
        FOR UPDATE OF p SKIP LOCKED
    )
    RETURNING d.id, d.forward_id, d.callback_id, d.method, d.path, d.query, d.headers, d.body, d.received_at, d.created_at
)
SELECT claimed.id, claimed.forward_id, f.url, f.idempotency_header, f.headers AS forward_headers,
       claimed.callback_id, claimed.method, claimed.path, claimed.query, claimed.headers, claimed.body, claimed.received_at
FROM claimed
JOIN callmeback.forwards f ON f.id = claimed.forward_id
ORDER BY claimed.created_at, claimed.callback_id;

-- LockBrowserDelivery locks a pending delivery of the user's via_browser
-- forward until the transaction ends and counts its attempts so far.
-- name: LockBrowserDelivery :one
SELECT d.id, (SELECT count(*) FROM callmeback.delivery_attempts a WHERE a.delivery_id = d.id) AS attempts
FROM callmeback.deliveries d
JOIN callmeback.forwards f ON f.id = d.forward_id
WHERE d.id = @id::uuid AND f.user_id = @user_id::uuid AND f.via_browser AND d.status = 'pending'
FOR UPDATE OF d;

-- HoldDelivery keeps a pending delivery from being claimed for @seconds:
-- the backoff before the browser tries it again.
-- name: HoldDelivery :exec
UPDATE callmeback.deliveries
SET lease_until = now() + make_interval(secs => @seconds::int)
WHERE id = @id;

-- InsertAttempt stores one try at a delivery.
-- name: InsertAttempt :exec
INSERT INTO callmeback.delivery_attempts (id, delivery_id, started_at, duration_ms, status_code, error, response_body)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- TrimAttempts deletes a delivery's attempts older than its newest @keep.
-- name: TrimAttempts :exec
DELETE FROM callmeback.delivery_attempts t
WHERE t.delivery_id = sqlc.arg(delivery_id)::uuid
  AND t.id <= (
    SELECT a.id FROM callmeback.delivery_attempts a
    WHERE a.delivery_id = sqlc.arg(delivery_id)::uuid
    ORDER BY a.id DESC
    OFFSET @keep::int LIMIT 1
  );

-- FinishDelivery marks a delivery delivered or failed.
-- name: FinishDelivery :exec
UPDATE callmeback.deliveries
SET status = @status, finished_at = now()
WHERE id = @id;

-- ListDeliveries reads a forward's deliveries, newest first.
-- name: ListDeliveries :many
SELECT id, forward_id, callback_id, method, path, received_at, status, created_at, finished_at
FROM callmeback.deliveries
WHERE forward_id = $1
ORDER BY created_at DESC, callback_id DESC;

-- ListAttemptsByForward reads the attempts of a forward's deliveries,
-- oldest first.
-- name: ListAttemptsByForward :many
SELECT a.delivery_id, a.started_at, a.duration_ms, a.status_code, a.error, a.response_body
FROM callmeback.delivery_attempts a
JOIN callmeback.deliveries d ON d.id = a.delivery_id
WHERE d.forward_id = $1
ORDER BY a.id;
