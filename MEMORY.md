# Decisions

## 2026-12-06: sign-in, endpoints, capture, frontend

- **Sessions like waitline-api**: opaque cookie token (hash in DB); Supabase tokens AES-256-GCM sealed with `CALLMEBACK_SESSION_KEY`, refreshed under a row lock. Rejected: handing Supabase JWTs to the browser (the frontend must not know Supabase).
- **Schema `callmeback` + goose table `callmeback_goose_db_version`**: the database is shared with other apps.
- **Retention**: bodies ≤ 1 MiB, newest 500 callbacks per endpoint, trimmed in the insert transaction. Rejected: a cleanup job (extra moving part).
- **`endpoints.last_callback_at` column**, set on capture. Rejected: computing it with an aggregate, because sqlc typed it non-null or `interface{}`.
- **Endpoint IDs UUIDv4** (unguessable), **callback IDs UUIDv7** (ordered, so `?after=` polling needs no timestamp).
- **Fiber `Immutable: true`**: handlers keep request strings and bodies past the handler (the capture stores them).
- **No csrf or cors middleware**: an Origin/Sec-Fetch-Site check on `/api` covers CSRF; everything is same origin. `/c/` is deliberately open to every origin.
- **Frontend: SvelteKit-style file routes on React Router** (`+page.tsx`, `+layout.tsx`, `[id]`, exported `load`). Rejected: a hand-written route table.
- **Brand font**: Montserrat Alt1 Light, always uppercase (from waitline-client).
- **Hot reload**: `make air` for the API (`.air.toml`), Vite for the frontend.

## 2026-12-06: free plan, public endpoints, performance

- **One endpoint per user (free plan, the only plan)**, enforced in Postgres with a per-user advisory lock + count. Rejected: a unique index on user_id (would hard-code 1 for future plans).
- **Endpoints are public by link**: anyone with the ID sends to `/c/{id}` and reads at `/e/{id}`; only the owner clears/deletes. The capture URL and the inspector share one ID (user's choice; a separate read ID was not asked for).
- **Live updates: polling every 2 s with `?after=`**. SSE/WebSocket not adopted (yet): see the options discussed on 2026-12-06.
- **Performance work is measured**: `make bench`, `make escape`. Capture responses use a struct, lists use `[]T`; `Immutable: true` already copies `BodyRaw`, so no second copy.
