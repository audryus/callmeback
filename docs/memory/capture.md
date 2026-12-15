# Endpoints and captured requests

## Decisions

### An endpoint is public by link, with one ID to send and to read (user) (2026-12-06)
- Anyone with the ID can send to `/c/{id}` and read at `/e/{id}`; only the owner clears or deletes.

### Endpoint IDs are UUIDv4, captured request IDs UUIDv7 (2026-12-06)
- **Why:** an endpoint must not be guessable; requests must be ordered, so `?after=` needs no timestamp.

### Live updates poll every 2 s with ?after= (2026-12-06)
- SSE and WebSocket were discussed and not adopted yet.

### /c/ accepts every origin on purpose (2026-12-06)

### The capture URL shown is built from the page's origin (2026-12-06)
- **Rejected:** the API's `url` (wrong when Go runs alone with `PUBLIC_URL` on Vite's port).

### last_callback_at is a column set on capture (2026-12-06)
- **Rejected:** an aggregate (sqlc typed it as non-null or `interface{}`).

## Lessons

### Captured bodies corrupted, or 500: Fiber reuses request buffers (2026-12-06)
- **Works:** `Immutable: true`. `c.BodyRaw()` then already returns a copy, so don't copy it again.
