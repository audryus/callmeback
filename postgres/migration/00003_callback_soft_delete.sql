-- +goose Up
-- Endpoints and callbacks (forwards) are separate features: the endpoint
-- captures what arrives, the callback sends it on. Deleting an endpoint
-- deletes what arrived (callbacks cascade), never the callback or what it
-- still has to send.
ALTER TABLE callmeback.forwards DROP CONSTRAINT forwards_endpoint_id_fkey;

-- A callback is soft-deleted: nothing new is queued for it, what is already
-- queued is still sent, and the row (with its delivery history) is deleted
-- once the outbox is empty or DeletedForwardRetention passes, whichever
-- comes first.
ALTER TABLE callmeback.forwards ADD COLUMN deleted_at TIMESTAMPTZ;

CREATE INDEX idx_forwards_deleted_at ON callmeback.forwards (deleted_at) WHERE deleted_at IS NOT NULL;

-- +goose Down
DROP INDEX callmeback.idx_forwards_deleted_at;
ALTER TABLE callmeback.forwards DROP COLUMN deleted_at;
-- Fails if a forward outlived its endpoint (the Up drops the relation).
ALTER TABLE callmeback.forwards ADD CONSTRAINT forwards_endpoint_id_fkey
    FOREIGN KEY (endpoint_id) REFERENCES callmeback.endpoints (id) ON DELETE CASCADE;
