-- CreateEndpoint inserts an endpoint and returns its creation time.
-- name: CreateEndpoint :one
INSERT INTO callmeback.endpoints (id, user_id, name)
VALUES ($1, $2, $3)
RETURNING created_at;

-- GetEndpoint reads an endpoint with how many callbacks it holds and when
-- the last one arrived.
-- name: GetEndpoint :one
SELECT e.id, e.user_id, e.name, e.created_at, e.last_callback_at,
       (SELECT count(*) FROM callmeback.callbacks c WHERE c.endpoint_id = e.id) AS callback_count
FROM callmeback.endpoints e
WHERE e.id = $1;

-- ListEndpointsByUser reads a user's endpoints, newest first, like
-- GetEndpoint.
-- name: ListEndpointsByUser :many
SELECT e.id, e.user_id, e.name, e.created_at, e.last_callback_at,
       (SELECT count(*) FROM callmeback.callbacks c WHERE c.endpoint_id = e.id) AS callback_count
FROM callmeback.endpoints e
WHERE e.user_id = $1
ORDER BY e.created_at DESC, e.id;

-- DeleteEndpoint deletes a user's endpoint; its callbacks go with it
-- (ON DELETE CASCADE). Zero rows: not the user's, or gone.
-- name: DeleteEndpoint :execrows
DELETE FROM callmeback.endpoints
WHERE id = $1 AND user_id = $2;

-- LockUserEndpoints holds, until the transaction ends, a lock on creating
-- endpoints for the user, so two creates can't both pass the limit check.
-- name: LockUserEndpoints :exec
SELECT pg_advisory_xact_lock(hashtextextended('callmeback.endpoints:' || @user_id::text, 0));

-- CountEndpointsByUser counts the user's endpoints.
-- name: CountEndpointsByUser :one
SELECT count(*) FROM callmeback.endpoints WHERE user_id = @user_id::uuid;
