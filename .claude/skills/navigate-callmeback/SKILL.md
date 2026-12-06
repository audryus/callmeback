---
name: navigate-callmeback
description: Map of the callmeback repo - where things live, commands, architecture (Go root package + http/postgres/supabase, React file routes), how sqlc, goose, transactions, errors, routes, middleware and sessions work, and the product rules. Use before adding or changing a query, migration, service, handler, route, error, config value, frontend page or test, or to explain or test code in this repo.
---

# Navigating callmeback

CLAUDE.md holds the working rules; this is the map of the code.

callmeback gives a signed-in user URLs (`PUBLIC_URL/c/{uuid}`) that catch callbacks/webhooks, and shows each request as it arrived: method, path, query, headers, body. One Go binary (Fiber v3) serves the JSON API, the capture route and the embedded React app.

| To change | Go to | Then |
| --- | --- | --- |
| A query | `postgres/query/*.sql` | `make sqlc`, see [Database](#database) |
| The schema | `make migrate-create name=x` (`postgres/migration/`) | `make sqlc`; running migrations needs an explicit yes (CLAUDE.md) |
| A model or service interface | root: `endpoint.go`, `callback.go`, `auth.go`, `session.go` | implement in `postgres/` or `supabase/` |
| A service | `postgres/endpoint.go`, `callback.go`, `session.go` | see [Transactions](#transactions) |
| Sign-in with Supabase | `supabase/supabase.go` | only the backend knows Supabase |
| A route or handler | `http/`, registered in `NewServer` (`http/server.go`) | see [Routes](#routes) |
| Middleware, rate limits, CSP | `http/middleware.go`, `http/cookie.go` | see [Middleware](#middleware) |
| An error | `error.go` | map its code to a status in `http/error.go` |
| Configuration | `config.go` | add the `CALLMEBACK_` key to `.env.example` and the README table |
| Wiring | `cmd/server/main.go` (`migrate` subcommand in `cmd/server/migrate.go`) | |
| A page | `web/src/routes/**/+page.tsx` | see [Frontend](#frontend) |
| Go tests | `http/*_test.go` (stubs in `stub_test.go`), `postgres/*_test.go` | `make test` |
| e2e tests | `web/e2e/*.spec.ts` | `make test-web`; they mock `/api` with `page.route` |

## Guiding principle

Ben Johnson's layout (github.com/benbjohnson/wtf), kept **as simple as possible**: domain types and interfaces in the root package `callmeback`, one subpackage per dependency, `main` wires them. Root never imports subpackages. Standard library first (`log/slog`, `uuid`, `crypto`); a new dependency must pay for itself.

## Commands

```sh
make install          # Go modules, npm packages, Playwright Chromium; .env from .env.example
make dev              # API :8080 + Vite :5173 (proxies /api and /c/)
make air              # API alone with hot reload (air, .air.toml); pair with make dev-web
make build            # web/dist + bin/callmeback with it embedded
make test             # Go (race) + Playwright desktop and mobile
make lint             # go vet + oxlint
make sqlc             # regenerate postgres/*.sql.go after query or migration changes
make migrate          # apply migrations with the binary's embedded copy
make migrate-status
go test ./http -run TestName
```

Postgres tests need `CALLMEBACK_TEST_DATABASE_URL` (skipped otherwise); Supabase tests use `CALLMEBACK_SUPABASE_*` and only make side-effect-free calls.

## Database

- Postgres (Supabase), schema `callmeback`; goose table `callmeback_goose_db_version`. The database is shared with other apps: never touch other schemas.
- Migrations: goose SQL files in `postgres/migration/`, embedded and run by `callmeback migrate` (`postgres/migrate.go`).
- Queries: sqlc (pgx/v5) from `postgres/query/`; never edit generated `db.go`, `models.go`, `querier.go`, `*.sql.go`. UUIDs map to `string`, timestamps to `time.Time` (nullable → pointer).
- Tables: `sessions` (tokens encrypted), `endpoints` (`last_callback_at` is kept up to date on capture, not computed), `callbacks` (FK cascade, body capped by a CHECK).

## Transactions

`postgres.NewTxManager(db).Within(ctx, fn)` puts the tx in ctx under `callmeback.TxKey{}`; `db.Acquire(ctx)` returns it, else the pool. Services call `Acquire`, so they join a caller's transaction. `CreateCallback` inserts, touches the endpoint and trims to 500 in one tx.

## Errors

`*callmeback.Error{Code, Message}` in `error.go`; codes are API (the frontend reads them). Services return them; `http/error.go` maps code → status and answers `{"error":{"code","message"}}`. Anything else is logged and becomes `INTERNAL_ERROR`. JSON fields are snake_case.

## Routes

- `ANY /c/:id` and `/c/:id/*`: capture, open to any origin, no auth. Unknown or malformed id → 404.
- `/api` (Origin must be `PUBLIC_URL`, see `crossOriginProtection`):
  - `GET /health`
  - `POST /auth/email`, `POST /auth/email/verify` (email OTP), `GET /auth/oauth/:provider` (github, google, microsoft) → Supabase → `GET /auth/callback`, `POST /auth/signout`, `GET /auth/me`
  - `GET|POST /endpoints`, `GET|DELETE /endpoints/:id`, `GET|DELETE /endpoints/:id/callbacks` (`?after=<id>` for polling), `GET /endpoints/:id/callbacks/:cid`
  - unknown `/api/*` → 404 JSON
- Everything else: the SPA (`index.html` fallback); `/assets/*` cached a year, immutable.

## Sessions

Cookie `cmb_session` (HttpOnly, Secure, SameSite=Strict, path `/api`) holds a random token; the DB keeps its hash. Supabase access/refresh tokens are AES-256-GCM sealed with `CALLMEBACK_SESSION_KEY`, refreshed under a row lock when within a minute of expiry. `requireUser` puts the user in `c.Locals`; read it with `userFrom(c)`. OAuth uses PKCE; verifier and `return_to` live in `cmb_oauth`. `returnPath` refuses anything but a local path.

## Middleware

recover → requestid → slog request log → helmet (CSP) → compress. Limiter: 5/min per IP on `POST /api/auth/email`, 120/min per endpoint on `/c/`. CSRF is the Origin check above (no csrf middleware); no CORS (same origin). Behind a proxy, configure Fiber's proxy header or every client shares one IP.

## Frontend

`web/`: React 19 + TS + Vite, embedded via `web/embed.go`. SvelteKit-style file routes on React Router (`web/src/lib/router.tsx`):

- `routes/+page.tsx` → `/`; `routes/app/e/[id]/+page.tsx` → `/app/e/:id`; `+layout.tsx` wraps its folder with `<Outlet />`.
- A route file default-exports its component and may export `load` (a loader; read it with `useLoaderData`). `routes/app/+layout.tsx`'s `load` is the auth guard.
- API calls go through `api()` in `web/src/lib/api.ts` (throws `ApiError{status, code}`); types mirror the Go responses.
- Styles: tokens and `.btn` in `src/index.css`, app pages in `routes/app/app.css`, landing in `src/landing/`. Green dark theme. The brand name uses `Montserrat Alt1` in capitals (`.brand`), written in lowercase in the markup.

## Product rules

- Endpoint IDs are UUIDv4 (unguessable); callback IDs are UUIDv7 (time ordered, so `after=` polling works).
- Bodies up to 1 MiB (larger → 413); an endpoint keeps its newest 500 callbacks.
- Only the owner reads or deletes an endpoint; another user's endpoint answers `ENDPOINT_NOT_FOUND`, never 403.
- Bodies are stored as sent; non-UTF-8 bodies are returned base64 with `body_encoding`.
- Sessions last 30 days. Sign-in only by email code or GitHub/Google/Microsoft; no passwords.
