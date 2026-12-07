# Decisions

## 2026-12-06: sign-in, endpoints, capture, frontend

- **Sessions like waitline-api**: opaque cookie token (hash in DB); Supabase tokens AES-256-GCM sealed with `CALLMEBACK_SESSION_KEY`, refreshed under a row lock. Rejected: handing Supabase JWTs to the browser (the frontend must not know Supabase).
- **Schema `callmeback` + goose table `public.callmeback_goose_db_version`**: the database is shared with other apps.
- **Retention**: bodies ≤ 1 MiB, newest 10 callbacks per endpoint (free plan; was 500 until 2026-12-06), trimmed in the insert transaction. Rejected: a cleanup job (extra moving part; endpoints would exceed the cap between runs). The trim is an index walk of at most keep+1 rows, so a smaller cap makes the hot path cheaper.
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
- **i18n (2026-12-06)**: Paraglide like waitline-client; English at `/`, `/pt-BR/…`, `/de/…` (user's choice over pt-BR-at-root and no-prefix). The prefix is React Router's basename. Rejected: language from the browser only (one indexable language).
- **SEO head is filled by Go**, not prerendered: `index.html` has `<!-- seo -->` markers, Go puts in per-language title/description/canonical/hreflang/OG/JSON-LD for landings and `noindex` elsewhere. robots.txt, sitemap.xml, llms.txt are generated from `PUBLIC_URL`, so no domain is hard-coded.
- **Security headers mirror waitline**: X-Frame-Options DENY, Referrer-Policy strict-origin-when-cross-origin, Permissions-Policy, HSTS on every response (helmet sends it only over TLS, which ends at the proxy).
- **Language switch** (2026-12-06): a dropdown of links in every top bar, not the footer (user: "in the footer is not okay"). Links, not a `<select>`: crawlable, work without JS state, a change is a page load under the new prefix. Rejected: inline links (too wide in the app header).
- **Link preview** (2026-12-06): one English `og.png` for all languages (user's choice), rendered from `web/scripts/og-image.mjs` so it can be rebuilt. Rejected: an image per language (three files to keep in step for little gain).
- **Dialogs** (2026-12-06): own `Modal`/`ConfirmDialog` on the native `<dialog>` with a blurred `::backdrop`, replacing `window.confirm` (user: "browser alert... that's terrible"). Rejected: a dialog library (the browser already traps focus and handles Esc).
- **Capture URL from the page's origin** (2026-12-06): the frontend shows `location.origin + /c/{id}`, not the API's `url`, which is wrong when Go runs alone with `PUBLIC_URL` on Vite's port.

## 2026-12-06: forwards ("callbacks" in the UI)

- **Forward = a target on an endpoint** (name, URL, fixed headers), not a second receive URL. Code name `Forward` because `Callback` already means a captured request. One per user (free), advisory lock like endpoints.
- **Outbox**: `deliveries` rows are inserted in the capture tx with their **own copy of the request** (`INSERT … SELECT`, no extra round trip), because deliveries are kept 24 h and captures 2 h. `callback_id` (no FK) is the idempotency key.
- **Retries only inside resili7** (3 attempts, 1 s/2 s), each attempt recorded; no outbox rescheduling. Rejected: hedge (duplicate sends); shared breaker/limiter/budget (one user's dead URL would block everyone).
- **Idempotency header**: user-defined name, default `Idempotency-Key` (IETF draft, Stripe); value = callback ID.
- **Security**: fixed headers sealed AES-256-GCM with an HKDF key derived from `CALLMEBACK_SESSION_KEY` (no new config; rotating that key makes forward headers unreadable); values never returned to the browser. SSRF: dialer `Control` refuses non-public IPs after DNS (incl. CGNAT/Tailscale, link-local metadata); no proxy, no redirects.
- **Retention by age (reverses "Rejected: a cleanup job")**: user asked for captures deleted after 2 h and deliveries after 24 h; only a job removes them from idle endpoints. `deleteOldMessages` in main, every minute. The count caps for captures (10) and attempts (3 per delivery) stay; deliveries have no count cap (user: "we keep the last 3 attempt, after 24 all is removed. free plan tho.").
- **Option A, retry only** (user chose it): no hedge, breaker, limiter or budget. Per-forward in-flight cap of 2 instead, in `ClaimDeliveries` under `LockClaims` (advisory xact lock). Rejected: a shared breaker (one bad target would trip it for everyone).
- **Queueing inside `InsertCallback`** (data-modifying CTE): no extra round trip, capture benchmark at trunk parity. Rejected: a separate QueueDeliveries call (+11%, 62 vs 54 allocs).
- **UI**: a left menu in `/app` (Endpoints, Callbacks), tabs under the top bar at ≤860px. `/app` stays the endpoint page; callbacks at `/app/callbacks` and `/app/callbacks/:id` (deliveries as `<details>`, polled every 2 s). Editing a callback is not built: delete and recreate.

## 2026-12-06: callback soft delete, endpoints and callbacks independent

- **Soft delete (option A, user chose it)**: `DELETE /forwards/:id` sets `forwards.deleted_at` instead of deleting. Nothing new is queued for it (its `/f/` URL answers 404: `CreateDelivery` finds no live forward), what is already queued is still sent, and the cleanup deletes the row once the outbox is empty or 24 h pass (`DeletedForwardRetention`), whichever first. The free-plan limit counts live callbacks only, so a new one can be created at once. The list keeps it marked Deleted; the detail is read-only and stops polling (the row disappears when spent). Rejected: hiding it while keeping it in the DB (no visible benefit), a hard delete (loses history the user could still want).
- **Endpoints and callbacks are independent (user: "don't mix those features")**: migration 00003 drops `forwards.endpoint_id`'s FK. Deleting an endpoint deletes only what arrived (its captured callbacks); the callback and its queued deliveries survive. A callback can outlive its endpoint and still drains. Rejected: endpoint delete soft-deleting its callbacks (mixes the features), refusing while a callback exists, keeping the hard cascade.
- **The 24 h is a maximum, not a promise**: the row goes as soon as nothing is pending, so the deleted callback usually disappears on the next cleanup tick.
- **A callback receives on its own URL (00004)** (user, twice: "one thing have no relation to another", "i create a callback, another endpoint another url (lets call /f/[uuid])"): `ANY /f/{id}` queues the outbox row directly (`CreateDelivery`), `forwards.endpoint_id` is dropped, and the create form no longer selects an endpoint. Endpoint = receive/show (10 kept), callback = receive/forward (3 attempts, 24 h, soft delete); the free plan has one of each. Rejected: keeping the callback attached to an endpoint.

## 2026-12-07: self-hosted edition, license

- **One repo, one binary, mode chosen by config (option A, user chose it)**: cloud = Supabase sign-in + plan limits; self-hosted = no login, the operator runs it on their own infra. Rejected: Go build tags (two builds, silent breakage, no real secrecy), two repos (two release cycles; revisit only if the cloud gains private code such as billing).
- **Self-hosted has no login (user's choice)**: every request acts as one fixed user. Rejected: local password, SMTP email codes, generic OIDC.
- **License MIT → AGPL-3.0-only**, so a hosted fork must publish its changes. External contributions will need a CLA (or similar) for the cloud to stay relicensable.
- **Self-hosted is `CALLMEBACK_MODE=selfhosted`; `cloud` is the default** so the running deploy needs no change. Switch point: `Server.LocalUser` in `authenticate` (option 1, user chose it). Rejected: a root `Authenticator` interface (moves working cookie/refresh code for one `if`).
- **Every plan limit is an env value (user's choice), defaulting to today's constants**: `Config.Limits`, env names use the UI's words (requests, callbacks), not the code's. `CALLMEBACK_DELIVERY_ATTEMPTS` capped at 5: more could outlast the worker's 2-minute lease and send twice. Body size (1 MiB) stays fixed: a DB CHECK enforces it.
- **`build/compose.local.yml`** for self-hosters: Postgres 17 + a `migrate` one-shot + the server, `audryus/callmeback:latest`.
- **App texts read the limits from `/api/auth/me`** (`limits`), as a "label: value" line so no noun needs plural forms in three languages; durations via `Intl.NumberFormat` units. Landing copy stays static cloud marketing (self-hosted has no landing).
- **Self-hosted has no landing page or crawler files**: `/`, `/pt-BR/`, `/de/` redirect to the app; robots/sitemap/llms answer 404.
- **`CALLMEBACK_ALLOW_PRIVATE_TARGETS`** (default false, refused in cloud mode): drops the SSRF guard so a self-hosted callback can reach localhost/LAN; compose sets it true plus `host.docker.internal`. Cloud delivery to a developer's machine: decided 2026-12-07, see browser delivery below.

## 2026-12-07: browser delivery to localhost (cloud)

- **Decided:** a callback whose URL is loopback (localhost, *.localhost, 127.x, ::1) is sent by its owner's open callmeback tab: the server queues it (`forwards.via_browser`), the tab claims, fetches, and reports each attempt; the server builds the request (`forward.NewRequest`) and decides retries (`AttemptOutcome`). Why: devs testing a webhook handler locally often can't open a tunnel or install a CLI; the open browser can reach their localhost. Marketed as a feature: landing section, FAQ, promo on the callbacks page, requirements panel on the callback page.
- **Only loopback**, not 192.168.x/10.x: an https page can't fetch plain-http LAN addresses (mixed content). Self-hosted with `ALLOW_PRIVATE_TARGETS` sends everything itself.
- **Security rule changed:** fixed header values used to never leave the server; for a localhost callback they go to the owner's browser, which sends them. The panel says to use development keys.
- **Rejected:** a CLI relay (devs often can't install one), a tunnel (same), `mode: 'no-cors'` (can't send custom headers or read the answer).
- **Known limits:** the dev's server must answer CORS; Chrome may ask for local-network permission; requests wait while no tab is open (until retention); the app polls the claim endpoint every 2 s while open.

## 2026-12-07: panics never stop the server

- **Decided:** background work recovers per unit (`callmeback.Recover`, deferred in each claim, delivery and cleanup round): logs the panic with its stack, the loop continues. A delivery that panics is failed at once (the same bug would hit it on every claim), with an attempt saying "internal error"; the reason and stack go to the log with delivery_id and callback_id, never to the user. HTTP already had Fiber's `recover` middleware.
- **Rejected:** restarting the whole goroutine after a panic (one bad delivery would drop every in-flight one), relying on the container restart policy (drops everything in flight).
- `Within` defers its rollback, so a panic or `t.Fatal` inside a transaction returns the connection to the pool. Making `Within` join an outer transaction was rejected: nothing nests it now, so it would only serve nesting we don't have.


## 2026-12-07: error pages, cloud compose

- **404/500 pages in React only (option A, user chose it)**: the router's `errorElement` (`ErrorPage.tsx`) shows not-found for unmatched paths and an error with Try again for anything else. Unknown paths still answer HTTP 200 with `index.html`. Rejected: Go answering 404 for unknown paths (it would need its own copy of the frontend's routes, and a new page left off that list would 404 in production); plain HTML pages from Go (a second copy of the styles and translations).
- **Probes like `/.env` are harmless**: the image is `scratch` with only the binary (`.dockerignore` lets in `bin/callmeback` alone), and the binary serves only the embedded `web/dist`.
- **`build/compose.cloud.yml`** for the cloud deploy: env from `.env`, a `migrate` one-shot, external `nginx` network, Supabase Session pooler for `CALLMEBACK_DATABASE_URL`.
