# Backend: sessions, security, database, panics

## Decisions

### The browser holds an opaque session cookie, never a Supabase token (2026-12-06)
- Supabase's tokens are encrypted in the database and refreshed under a row lock.

### CSRF is stopped by an Origin check on /api, with no CSRF or CORS middleware (2026-12-06)
- **Why:** everything is on the same origin.

### The app sets HSTS itself on every response (2026-12-06)
- **Why:** helmet sends it only over TLS, which ends at the proxy.

### Tables are in the schema `callmeback`; goose's table is in `public` (2026-12-06)
- **Why:** the database is shared with other apps.

### Background work recovers from a panic per unit (2026-12-07)
- **Rejected:** restarting the whole goroutine, or relying on the container's restart (both drop every delivery in flight).

### Unknown paths answer 200 with the app, which shows its own 404 (user) (2026-12-07)
- **Rejected:** Go answering 404 (needs a second copy of the routes; a page left off it would break in production).

## Lessons

### Nested TxManager.Within deadlocks: pass the caller's *Queries (2026-12-07)
- **Cause:** the inner `Within` opens another transaction, which waits for the outer one's row lock.
- **Rejected:** making `Within` join an outer transaction (nothing else nests it).

### "relation already exists" on the second migration run: name the schema of goose's table (2026-12-07)
- **Cause:** with a role named `callmeback`, the schema created by migration 1 hides the version table in `public`.
- **Works:** `postgres.MigrationTable` is `public.callmeback_goose_db_version`. CI keeps a role with that name to guard it.

### sqlc "ambiguous column": alias the table and use sqlc.arg() (2026-12-06)

### sqlc types a timestamp parameter as *time.Time: cast it (2026-12-06)
- **Cause:** a bare `@before` inside `OR NOT EXISTS` is taken as nullable.
- **Works:** `@before::timestamptz`
