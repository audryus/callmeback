-- +goose Up
-- A callback receives on its own URL (/f/{id}) and sends on to the user's
-- URL: it is not tied to an endpoint. Endpoints capture and show; callbacks
-- forward. The free plan has one of each.
ALTER TABLE callmeback.forwards DROP COLUMN endpoint_id;

-- +goose Down
-- Not fully reversible: forwards created since have no endpoint.
ALTER TABLE callmeback.forwards ADD COLUMN endpoint_id UUID
    REFERENCES callmeback.endpoints (id) ON DELETE CASCADE;
