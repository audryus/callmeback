---
name: navigate-callmeback
description: Map of the callmeback repo - where things live, commands, architecture (Go root package + http/postgres/supabase, React file routes), how sqlc, goose, transactions, errors, routes, middleware, sessions, benchmarks and escape analysis work, Fiber's buffer-reuse rules, and the product rules. Use before adding or changing a query, migration, service, handler, route, error, config value, frontend page or test, before touching a hot path (capture, polling), or to explain, test or benchmark code in this repo.
---

# Navigating callmeback

AGENTS.md holds the working rules; this is the map of the code.

callmeback gives a signed-in user URLs that catch callbacks/webhooks. An **endpoint** (`PUBLIC_URL/c/{uuid}`) shows each request as it arrived: method, path, query, headers, body. A **callback** (code name `forward`, `PUBLIC_URL/f/{uuid}`) receives requests on its own URL and sends them on to the user's own URL, through an outbox, with retries. The two are independent: the free plan has one of each. One Go binary (Fiber v3) serves the JSON API, the capture routes and the embedded React app.

| To change | Go to | Then |
| --- | --- | --- |
| A query | `postgres/query/*.sql` | `make sqlc`, see [Database](#database) |
| The schema | `make migrate-create name=x` (`postgres/migration/`) | `make sqlc`; running migrations needs an explicit yes (AGENTS.md) |
| A model or service interface | root: `endpoint.go`, `callback.go`, `forward.go`, `auth.go`, `session.go` | implement in `postgres/` or `supabase/` |
| A service | `postgres/endpoint.go`, `callback.go`, `forward.go`, `session.go` | see [Transactions](#transactions) |
| Sending forwards (worker, HTTP client, retries) | `forward/forward.go` | see [Forwards](#forwards) |
| Sign-in with Supabase | `supabase/supabase.go` | only the backend knows Supabase |
| A route or handler | `http/`, registered in `NewServer` (`http/server.go`) | see [Routes](#routes) |
| Middleware, rate limits, CSP | `http/middleware.go`, `http/cookie.go` | see [Middleware](#middleware) |
| An error | `error.go` | map its code to a status in `http/error.go` |
| Configuration | `config.go` | add the `CALLMEBACK_` key to `.env.example`, the README table and `build/compose.local.yml` |
| A plan limit or retention | `Limits` in `config.go` (defaults = the root constants) | services read it from fields (`MaxPerUser`, `Keep`, `KeepAttempts`, `Worker.MaxAttempts`, `Server.Limits`) set in main, never the constants |
| Wiring | `cmd/server/main.go` (`migrate` subcommand in `cmd/server/migrate.go`) | |
| A page | `web/src/routes/**/+page.tsx` | see [Frontend](#frontend) |
| Go tests | `http/*_test.go` (stubs in `stub_test.go`), `postgres/*_test.go` | `make test` |
| e2e tests | `web/e2e/*.spec.ts` | `make test-web`; they mock `/api` with `page.route` |
| Full-stack e2e | `web/e2e-stack/*.spec.ts` (`playwright.stack.config.ts`) | `make test-stack`: real binary on the test database, seeds with `psql` |
| A hot path (capture, polling, callback view) | `http/capture.go`, `http/endpoint.go`, `postgres/callback.go` | `make bench` before and after, `make escape`, see [Performance](#performance) |

## Guiding principle

Ben Johnson's layout (github.com/benbjohnson/wtf), kept **as simple as possible**: domain types and interfaces in the root package `callmeback`, one subpackage per dependency, `main` wires them. Root never imports subpackages. Standard library first (`log/slog`, `uuid`, `crypto`); a new dependency must pay for itself.

## Commands

```sh
make install          # Go modules, npm packages, Playwright Chromium; .env from .env.example
make dev              # API :8080 + Vite :5173 (proxies /api, /c/ and /f/)
make air              # API alone with hot reload (air, .air.toml); pair with make dev-web
make build            # web/dist + bin/callmeback with it embedded
make test             # Go (race) + Playwright mocked (desktop, mobile) + full stack
make test-stack       # Playwright on the real binary + test database: POST /c/, see it in the inspector
make bench            # Go benchmarks with -benchmem; BENCH=Capture to pick
make escape           # escape analysis of our code (go build -gcflags=-m), sqlc output left out
make lint             # go vet + oxlint
make sqlc             # regenerate postgres/*.sql.go after query or migration changes
make migrate          # apply migrations with the binary's embedded copy
make migrate-status
go test ./http -run TestName
```

Postgres tests need `CALLMEBACK_TEST_DATABASE_URL` (skipped otherwise: a bare `go test` doesn't read `.env`, so run `set -a; . ./.env; set +a` first and check for `SKIP` before claiming they pass); Supabase tests use `CALLMEBACK_SUPABASE_*` and only make side-effect-free calls.

## Database

- Postgres (Supabase), schema `callmeback`; goose table `public.callmeback_goose_db_version` (schema-qualified: unqualified, a role named callmeback would miss it once the callmeback schema exists). The database is shared with other apps: never touch other schemas.
- Migrations: goose SQL files in `postgres/migration/`, embedded and run by `callmeback migrate` (`postgres/migrate.go`).
- Queries: sqlc (pgx/v5) from `postgres/query/`; never edit generated `db.go`, `models.go`, `querier.go`, `*.sql.go`. UUIDs map to `string`, timestamps to `time.Time` (nullable → pointer).
- Tables: `sessions` (tokens encrypted), `endpoints` (`last_callback_at` is kept up to date on capture, not computed), `callbacks` (FK cascade to endpoints, body capped by a CHECK), `forwards` (fixed headers sealed in `headers BYTEA`, `deleted_at` for soft delete, **no FK to endpoints**), `deliveries` (the outbox: its own copy of the request, no FK to callbacks so it outlives them), `delivery_attempts` (FK cascade, response body ≤ 1 KiB).

## Transactions

`postgres.NewTxManager(db).Within(ctx, fn)` puts the tx in ctx under `callmeback.TxKey{}`; `db.Acquire(ctx)` returns it, else the pool. Services call `Acquire`, so they join a caller's transaction. `CreateCallback` inserts, touches the endpoint and trims to `MaxCallbacksPerEndpoint` (10) in one tx (`InsertCallback` is a plain insert). A request to a callback's `/f/{id}` URL goes through `ReceiveCallback`: `CreateDelivery` inserts the outbox row in one statement, guarded by the forward being live.

## Errors

`*callmeback.Error{Code, Message}` in `error.go`; codes are API (the frontend reads them). Services return them; `http/error.go` maps code → status and answers `{"error":{"code","message"}}`. Anything else is logged and becomes `INTERNAL_ERROR`. JSON fields are snake_case.

## Routes

- `ANY /c/:id` and `/c/:id/*`: capture and store, open to any origin, no auth. Unknown or malformed id → 404.
- `ANY /f/:id` and `/f/:id/*`: receive for a callback and queue its delivery, open to any origin, no auth. Unknown or deleted id → 404.
- `/api` (state-changing requests must come from `PUBLIC_URL`, see `crossOriginProtection`):
  - `GET /health`
  - `POST /auth/email`, `POST /auth/email/verify` (email OTP), `GET /auth/oauth/:provider` (github, google, microsoft) → Supabase → `GET /auth/callback`, `POST /auth/signout`, `GET /auth/me`
  - signed in: `GET|POST /endpoints` (POST past the limit → 409 `ENDPOINT_LIMIT`), `DELETE /endpoints/:id`, `DELETE /endpoints/:id/callbacks` (owner only, else `ENDPOINT_NOT_FOUND`)
  - signed in, owner only (else `FORWARD_NOT_FOUND`): `GET|POST /forwards` (POST past the limit → 409 `FORWARD_LIMIT`; bad URL → `INVALID_URL`, bad header → `INVALID_HEADER`; no endpoint involved), `GET /forwards/:id` (the forward and its deliveries with attempts), `DELETE /forwards/:id` (soft: nothing new is queued, queued deliveries still go, the history stays readable until spent or 24 h). Header values never go back: only `header_names`.
  - public, the link is the key: `GET /endpoints/:id` (`optionalUser`: `owner` is true for its owner), `GET /endpoints/:id/callbacks` (`?after=<id>` for polling), `GET /endpoints/:id/callbacks/:cid`
  - unknown `/api/*` → 404 JSON
- `GET /robots.txt`, `/sitemap.xml`, `/llms.txt`: built once from `PUBLIC_URL` and the code's limits (`http/seo.go`).
- Everything else: the SPA. `handleSPA` (also `GET /`) serves `index.html` with the head between its `<!-- seo -->` markers filled per language: landing pages (`/`, `/pt-BR/`, `/de/`) get title, description, canonical, hreflang, Open Graph (with the one English `/og.png`, 1200×630, `twitter:card` summary_large_image) and JSON-LD; every other page gets `noindex`. `/assets/*` cached a year, immutable.

## Forwards

- Outbox: a request received on `/f/{id}` queues a `delivery` (`CreateDelivery`, above); the endpoint route never queues anything. `forward.Worker.Run` (started in main) polls every second, claims free slots (`ClaimDeliveries`: under `LockClaims`, at most 2 in flight per forward, oldest first, 2-minute lease so a crashed worker's rows come back) and sends each in a goroutine.
- Sending: resili7 `rhttp.NewRetryMiddleware` only (no hedge, breaker, limiter or budget): 3 attempts, 10 s each, 4xx is final. Every attempt is recorded; a delivery keeps its last 3. On shutdown an interrupted delivery stays pending. Panics: HTTP handlers have Fiber `recover`; background work defers `callmeback.Recover(logger, work)` per unit (each claim, each delivery, each cleanup round), so a panic is logged (`callmeback.LogPanic`: reason, stack, and for a delivery its `delivery_id`/`callback_id`) and the loop goes on. A delivery that panics is failed at once, with an attempt whose error is the generic `internalError` (the owner never sees the panic text). `TxManager.Within` defers its rollback, so a panic or `t.Fatal` never leaves a connection checked out. resili7 quirks and workarounds: `docs/memory/forwards.md`.
- The request: method, body and the captured headers (hop-by-hop ones dropped), path appended to the forward URL, query merged; then the fixed headers, then the idempotency header (default `Idempotency-Key`) = the received request's UUIDv7 (`delivery.callback_id`), the same on every retry.
- `forward.NewHTTPClient`: SSRF guard in the dialer's `Control` (refuses non-public IPs after DNS), no proxy, no redirects. `ValidateForward` also refuses non-public literal IPs. Postgres test forwards point at 127.0.0.1 so a running dev worker never sends them anywhere.
- Fixed header values are AES-256-GCM sealed with a key derived (HKDF) from `CALLMEBACK_SESSION_KEY`, AAD = forward ID. Rotating that key makes existing forwards undeliverable (marked failed).
- Retention: `deleteOldMessages` in main, every minute: callbacks older than 2 h (`MessageRetention`), deliveries older than 24 h (`DeliveryRetention`), soft-deleted forwards with an empty outbox or deleted 24 h ago (`DeletedForwardRetention`).
- Deleting an endpoint deletes only what it captured (its callbacks); the callback (forward) and its queued deliveries are independent and survive. Deleting a callback soft-deletes it: its `/f/` URL answers 404 (`CreateDelivery` finds no live forward), its queued deliveries still drain, and the cleanup removes it when the outbox is empty or after 24 h.

## Modes

`CALLMEBACK_MODE=cloud` (default): Supabase sign-in, sessions below. `selfhosted`: no sign-in and no Supabase client; main sets `Server.LocalUser = &callmeback.LocalUser` (fixed UUID), `authenticate` returns it for every request, `requireSignIn` makes `/api/auth/*` (but `/me`) answer 404, and `/me` says `self_hosted: true` so the app hides Sign out. The landing pages (`/`, `/pt-BR/`, `/de/`) redirect to the app and `robots.txt`/`sitemap.xml`/`llms.txt` answer 404. `CALLMEBACK_ALLOW_PRIVATE_TARGETS=true` (self-hosted only; refused in cloud) drops the SSRF guard in `ValidateForward` and `forward.NewHTTPClient`. `/me` also returns `limits`; pages under `/app` read them with `useUser()` (`lib/user.ts`, the layout's outlet context) for their texts. Self-hosters run `build/compose.local.yml`; the cloud deploy runs `build/compose.cloud.yml` (env from `.env`, behind the proxy's external `nginx` network). Limits are `Config.Limits` in both modes; the constants are only the defaults. `CALLMEBACK_DELIVERY_ATTEMPTS` is capped at `MaxDeliveryAttemptsLimit` (5) so a delivery fits the worker's 2-minute lease.

## Browser delivery (localhost callbacks)

A callback whose URL is loopback (`localhost`, `*.localhost`, 127.x, ::1: `callmeback.BrowserTarget`) is sent by its owner's open app, not the worker, unless `AllowPrivateTargets` (then the server sends it). `ValidateForward` sets `Forward.ViaBrowser`, stored in `forwards.via_browser` (migration 00005). `ClaimDeliveries` skips those forwards; `ClaimBrowserDeliveries` hands the owner's tab up to 5 (30 s lease) through `POST /api/deliveries/claim` (`http/browser.go`), built with `forward.NewRequest` exactly as the worker would, fixed header values included (the browser sends them). The tab reports each attempt to `POST /api/deliveries/:id/attempts`; `RecordBrowserAttempt` locks the delivery, stores the attempt and applies `AttemptOutcome` (2xx delivered; 3xx/4xx but 408/425 failed; last attempt failed; else pending, held `1s << (n-1)` by `HoldDelivery`). Only loopback, because an https page can't fetch `http://192.168.x` (mixed content). The runner is `web/src/lib/browserDelivery.ts` (`useBrowserDelivery` in the `/app` layout, claims every 2 s); the dev's server must answer CORS, and Chrome may ask for local-network access. CSP `connect-src` allows loopback (`loopbackSources` in `middleware.go`). Texts: `LocalhostPromo`/`BrowserDeliveryPanel` (`components/BrowserDelivery.tsx`), landing `#localhost` section, FAQ 6.

## Sessions

Cookie `cmb_session` (HttpOnly, Secure, SameSite=Strict, path `/api`) holds a random token; the DB keeps its hash. Supabase access/refresh tokens are AES-256-GCM sealed with `CALLMEBACK_SESSION_KEY`, refreshed under a row lock when within a minute of expiry. `requireUser` puts the user in `c.Locals`; read it with `userFrom(c)`. OAuth uses PKCE; verifier and `return_to` live in `cmb_oauth`. `returnPath` refuses anything but a local path.

## Middleware

recover → requestid → slog request log → helmet (CSP, X-Frame-Options DENY, Referrer-Policy strict-origin-when-cross-origin, Permissions-Policy; its defaults add nosniff, X-XSS-Protection 0, COOP/CORP same-origin) → HSTS on every response (TLS ends at the proxy, so helmet's HTTPS-only HSTS would never fire) → compress. The headers mirror waitline's (api `securityHeaderValues`, client `static/_headers`); `TestEveryResponseCarriesTheSecurityHeaders` checks each one and that no `Access-Control-Allow-Origin` is sent. Limiter: 5/min per IP on `POST /api/auth/email`, 120/min per ID on `/c/` and `/f/`. CSRF is the Origin check above (no csrf middleware); no CORS (same origin). CSP `connect-src` adds loopback origins for browser delivery. Behind a proxy, configure Fiber's proxy header or every client shares one IP.

## Frontend

`web/`: React 19 + TS + Vite, embedded via `web/embed.go`. SvelteKit-style file routes on React Router (`web/src/lib/router.tsx`):

- `routes/+page.tsx` → `/`; `routes/e/[id]/+page.tsx` → `/e/:id` (the public inspector); `+layout.tsx` wraps its folder with `<Outlet />`.
- `/app` (behind the auth guard) has a left menu (`routes/app/+layout.tsx`: Endpoints, Callbacks; a row of tabs under the top bar at ≤860px). `/app` lists the user's endpoint, `/app/callbacks` the callbacks (create form while there is no live one; a deleted one stays listed, marked Deleted), `/app/callbacks/:id` its deliveries and attempts (polled every 2 s, read-only once deleted); `/e/:id` is outside it, so anyone with the link opens it, and shows clear/delete only when `owner`.
- The capture and callback URLs shown are `captureUrl(id)` (`/c/{id}`) and `forwardUrl(id)` (`/f/{id}`) in `lib/api.ts`: the page's own origin, not the API's `url` (built from `PUBLIC_URL`, wrong when you run Go alone on :8080 with `PUBLIC_URL` on Vite's :5173).
- Live updates are polling: the inspector asks `?after=<newest id>` every 2 s (`pollEvery`). No SSE or WebSocket.
- Errors: the root route's `errorElement` is `components/ErrorPage.tsx` (sign-in layout): an unmatched path shows the 404 texts (`not_found_*`), any other route error (a loader's 500, a crash) the `error_*` texts with Try again. The server still answers 200 with `index.html` for unknown paths (option A, 2026-12-07).
- A route file default-exports its component and may export `load` (a loader; read it with `useLoaderData`). `routes/app/+layout.tsx`'s `load` is the auth guard.
- API calls go through `api()` in `web/src/lib/api.ts` (throws `ApiError{status, code}`); types mirror the Go responses.
- i18n: Paraglide (like waitline-client). English at `/`, `pt-BR` and `de` under a URL prefix that is the router's `basename`, so routes and `<Link>`s never carry it. Texts in `web/messages/{locale}.json`, used as `m.key()` from `src/lib/i18n.ts`; `src/lib/paraglide` is generated (`npm run build` compiles it). Add a key to all three files. API errors are translated by `code` (`errorMessage` in `api.ts`). `return_to` is the browser's path with its prefix (the backend sends the browser there, and a failed OAuth sign-in to that language's `/signin` via `pageLocale`); pass it to the router through `deLocalizeHref`. Loader redirects get the basename added, so a redirect leaving the SPA (`/api/...`) must be an absolute URL. Go's head texts per language live in `http/seo.go` `locales`. The language switch (`components/LanguageSwitch.tsx`) is a dropdown of links (crawlable, a full page load under the new prefix) in every top bar: landing nav before Sign in, app header between email and Sign out, inspector header, sign-in top-right. Never in a footer. On phones ≤480px the landing hides its Sign in button (Get started goes to the same page).
- Link preview: `web/public/og.png`, rendered by `node web/scripts/og-image.mjs` (Playwright, brand font from `src/assets/fonts`). Rerun it after changing the brand or the English hero copy.
- Shared UI in `src/components/`: `Alert` (tone error/success/warning; error is `role=alert`), `Modal` (native `<dialog>`, blurred backdrop, Esc and backdrop click close), `ConfirmDialog` (in `Dialog.tsx`: Cancel focused, a failed action stays open with an `Alert`). Never `window.confirm`/`alert`.
- Styles: tokens and `.btn` in `src/index.css`, app pages in `routes/app/app.css`, landing in `src/landing/`. Green dark theme. The brand name uses `Montserrat Alt1` in capitals (`.brand`), written in lowercase in the markup.

## Performance

We want fast **and** simple code: measure, don't guess, and keep a change only if the numbers move and the code stays plain.

- Benchmarks: `http/bench_test.go` (handlers through `app.Handler()` with a `fasthttp.RequestCtx`, no network) and `postgres/bench_test.go` (real test database, round trips included). Run `make bench BENCH=X` before and after a change on a hot path, and compare ns/op, B/op and allocs/op (`-count 3`; benchstat if installed).
- `make escape` lists what moves to the heap. On a hot path, prefer a struct to `fiber.Map` for responses, `[]T` to `[]*T` for lists, and no needless copies. Some escapes are the point (the stored callback); leave those alone.
- Baselines on 2026-12-06 (Ryzen 5 8500G): capture of a 1 KiB body ~2.5 µs, 23 allocs; 64 KiB ~10 µs with one body-sized allocation. A DB capture (insert + touch + trim tx) ~2 ms over the homelab network, an empty poll ~0.2 ms.

### Fiber reuses its buffers

Fiber (fasthttp) reuses a request's memory for the next one. Anything kept after the handler returns must be a copy, or stored data changes under us.

- `Immutable: true` (in `NewServer`) makes `c.Params`, `c.Get`, `c.Query`, `c.Cookies`, `c.GetReqHeaders` **and `c.BodyRaw()`** return copies. Don't copy again (the extra `append` doubled capture memory).
- Raw fasthttp accessors (`c.Request().URI().QueryString()`, `c.Request().Header.Peek`) are **not** covered: wrap them in `string(...)` or copy the bytes.
- `TestStoredBodySurvivesTheNextRequest` guards body, path, query and headers; it fails if a copy goes missing. Keep it when changing capture.

### Race tests

`make test` runs Go with `-race`. Concurrency tests: `TestConcurrentCallbacksAreStoredIntact` (http), `TestConcurrentCallbacksKeepTheLimit` , `TestFreeUserGetsOneEndpointEvenWhenCreatingAtOnce` and `TestFreeUserGetsOneForwardEvenWhenCreatingAtOnce` (postgres). A race test against Postgres must call `warmPool` and release goroutines together from a closed channel: otherwise connections open one by one and nothing races (the endpoint-limit test passed without its lock until it did).

## Product rules

The numbers below are the cloud free plan's defaults; every one of them is configurable (see Modes).

- Free plan (the only one): **one endpoint per user** (`MaxEndpointsPerUser`), enforced in `postgres.CreateEndpoint` under a per-user advisory lock, so concurrent creates can't pass it.
- **An endpoint is public:** anyone with its ID may send to `/c/{id}` and read what arrived at `/e/{id}`. No API key, no auth. The capture URL and the inspector share the ID, so whoever has one can use both.
- Endpoint IDs are UUIDv4 (unguessable); callback IDs are UUIDv7 (time ordered, so `after=` polling works).
- Bodies up to 1 MiB (larger → 413); an endpoint keeps its newest 10 callbacks, for 2 hours (free plan).
- **One live forward per user** (`MaxForwardsPerUser`, per-user advisory lock; soft-deleted ones don't count), receiving on its own `/f/{id}` URL and sending to a public http(s) URL, with up to 10 fixed headers. Each delivery: up to 3 attempts, last 3 kept, deleted after 24 h. Only the owner sees or deletes a forward. Endpoints and forwards are independent: deleting an endpoint never deletes a forward, and the free plan has one of each.
- Only the owner clears or deletes an endpoint; for anyone else those answer `ENDPOINT_NOT_FOUND`.
- Bodies are stored as sent; non-UTF-8 bodies are returned base64 with `body_encoding`.
- Sessions last 30 days. Sign-in only by email code or GitHub/Google/Microsoft; no passwords.
