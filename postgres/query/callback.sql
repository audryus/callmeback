-- InsertCallback stores a request an endpoint received. Endpoints only
-- capture and show: sending it on is the callback's own job (/f/{id}).
-- name: InsertCallback :exec
INSERT INTO callmeback.callbacks (id, endpoint_id, method, path, query, headers, body, content_type, remote_addr, received_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- TouchEndpoint records when an endpoint's newest callback arrived.
-- name: TouchEndpoint :exec
UPDATE callmeback.endpoints
SET last_callback_at = $2
WHERE id = $1;

-- TrimCallbacks deletes an endpoint's callbacks older than its newest @keep.
-- name: TrimCallbacks :exec
DELETE FROM callmeback.callbacks t
WHERE t.endpoint_id = sqlc.arg(endpoint_id)::uuid
  AND t.id <= (
    SELECT c.id FROM callmeback.callbacks c
    WHERE c.endpoint_id = sqlc.arg(endpoint_id)::uuid
    ORDER BY c.id DESC
    OFFSET @keep::int LIMIT 1
  );

-- ListCallbacks reads an endpoint's callbacks, newest first, without headers
-- or body; with @after, only those newer than it (polling).
-- name: ListCallbacks :many
SELECT id, method, path, query, content_type, octet_length(body)::bigint AS size, received_at
FROM callmeback.callbacks
WHERE endpoint_id = @endpoint_id
  AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @max_rows::int;

-- GetCallback reads one callback of an endpoint, whole.
-- name: GetCallback :one
SELECT id, endpoint_id, method, path, query, headers, body, content_type, remote_addr, received_at
FROM callmeback.callbacks
WHERE endpoint_id = $1 AND id = $2;

-- DeleteCallbacks empties an endpoint.
-- name: DeleteCallbacks :exec
DELETE FROM callmeback.callbacks
WHERE endpoint_id = $1;

-- DeleteCallbacksBefore deletes the callbacks that arrived before @before.
-- name: DeleteCallbacksBefore :execrows
DELETE FROM callmeback.callbacks WHERE received_at < @before;
