-- +goose Up
-- A callback whose URL is on the owner's machine (localhost) is sent by the
-- owner's open browser, not by the server, which can't reach it. The worker
-- never claims its deliveries; the browser claims them through the API.
ALTER TABLE callmeback.forwards ADD COLUMN via_browser BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE callmeback.forwards DROP COLUMN via_browser;
