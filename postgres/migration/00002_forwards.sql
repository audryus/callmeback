-- +goose Up
-- forwards send every callback an endpoint captures on to the user's own
-- URL ("callbacks" in the UI). headers holds the fixed headers (API keys,
-- bearer tokens) as JSON, encrypted with a key derived from
-- CALLMEBACK_SESSION_KEY (AES-256-GCM, the forward's id authenticated with
-- it), so a leaked dump holds none that work.
CREATE TABLE callmeback.forwards (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL,
    endpoint_id UUID NOT NULL REFERENCES callmeback.endpoints (id) ON DELETE CASCADE,
    name VARCHAR(60) NOT NULL DEFAULT '',
    url TEXT NOT NULL,
    idempotency_header TEXT NOT NULL,
    headers BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_forwards_user ON callmeback.forwards (user_id, created_at DESC);
CREATE INDEX idx_forwards_endpoint ON callmeback.forwards (endpoint_id);

-- deliveries are the outbox: storing a callback queues one per forward of
-- its endpoint, in the same transaction, with its own copy of the request:
-- captures are kept 2 hours, deliveries 24 (MessageRetention,
-- DeliveryRetention), so a delivery can't lean on its callback. callback_id
-- is the ID the request got when it arrived (no foreign key: it outlives
-- the callback); it goes out as the idempotency key.
-- A worker claims pending ones whose lease has ended (FOR UPDATE SKIP
-- LOCKED) and holds them until lease_until; one that dies leaves them to be
-- claimed again.
-- id is v4 (Postgres 17 has no uuidv7()): deliveries sort by created_at.
CREATE TABLE callmeback.deliveries (
    id UUID PRIMARY KEY,
    forward_id UUID NOT NULL REFERENCES callmeback.forwards (id) ON DELETE CASCADE,
    callback_id UUID NOT NULL,

    method TEXT NOT NULL,
    path TEXT NOT NULL,
    query TEXT NOT NULL,
    headers JSONB NOT NULL,
    body BYTEA NOT NULL,
    received_at TIMESTAMPTZ NOT NULL,

    status TEXT NOT NULL DEFAULT 'pending',
    lease_until TIMESTAMPTZ NOT NULL DEFAULT '-infinity',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    finished_at TIMESTAMPTZ,

    CONSTRAINT valid_status CHECK (status IN ('pending', 'delivered', 'failed')),
    CONSTRAINT body_size CHECK (octet_length(body) <= 1048576)
);

CREATE INDEX idx_deliveries_forward ON callmeback.deliveries (forward_id, created_at DESC);
-- what the cleanup deletes by age.
CREATE INDEX idx_deliveries_created_at ON callmeback.deliveries (created_at);
-- what the worker polls: small, only the pending ones.
CREATE INDEX idx_deliveries_pending ON callmeback.deliveries (lease_until, created_at) WHERE status = 'pending';

-- delivery_attempts are the tries at sending a delivery (id UUIDv7, made by
-- the backend, so they sort by time); each keeps its
-- newest 3 (MaxDeliveryAttempts). status_code is NULL when no answer came.
CREATE TABLE callmeback.delivery_attempts (
    id UUID PRIMARY KEY,
    delivery_id UUID NOT NULL REFERENCES callmeback.deliveries (id) ON DELETE CASCADE,
    started_at TIMESTAMPTZ NOT NULL,
    duration_ms INT NOT NULL,
    status_code INT,
    error TEXT NOT NULL DEFAULT '',
    response_body BYTEA NOT NULL,

    -- MaxAttemptResponseBody
    CONSTRAINT response_body_size CHECK (octet_length(response_body) <= 1024)
);

CREATE INDEX idx_delivery_attempts_delivery ON callmeback.delivery_attempts (delivery_id, id DESC);

-- captures older than MessageRetention (2 hours) are deleted by age.
CREATE INDEX idx_callbacks_received_at ON callmeback.callbacks (received_at);

-- +goose Down
DROP INDEX callmeback.idx_callbacks_received_at;
DROP TABLE callmeback.delivery_attempts;
DROP TABLE callmeback.deliveries;
DROP TABLE callmeback.forwards;
