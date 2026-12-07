# callmeback

[![Go version](https://img.shields.io/github/go-mod/go-version/audryus/callmeback)](go.mod)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue.svg)](LICENSE)

**callmeback** gives you URLs that catch and forward callbacks. Sign in, create an endpoint (`/c/{uuid}`) to inspect incoming requests, or a callback (`/f/{uuid}`) to forward them to your own URL with retries and fixed headers.

- 🔑 **Sign in**: one-time code by email, or GitHub, Google or Microsoft, through Supabase Auth. No passwords. A [self-hosted](#self-hosting) server has no sign-in.
- 🔗 **Endpoint (`/c/{uuid}`)**: a random UUID, so nobody can guess it. The free plan has one.
- 🔎 **Inspect (`/e/{uuid}`)**: every request sent to the endpoint is stored and shown exactly as it arrived. The link is the key: anyone who has it can send and see requests, with no API key. Only the owner can clear or delete it.
- 📤 **Callback (`/f/{uuid}`)**: receives requests on its own URL and forwards them to your target URL through an outbox (up to 3 attempts, fixed encrypted headers, 24-hour retention, soft delete). The free plan has one, independent of your endpoint.
- 💻 **Localhost delivery**: point a callback at `http://localhost:3000/...` and keep callmeback open in a tab: your browser takes each request from the server and sends it to your local app. No tunnel, no CLI. Your local server must answer CORS for callmeback's origin, and Chrome may ask once for local-network access. Fixed header values reach your browser for these callbacks, so use development keys.

> **Status:** working: sign-in, endpoints (`/c/{uuid}`), request inspector (`/e/{uuid}`), and callbacks (`/f/{uuid}` with outbox retries and soft delete) are in place.

Built with Go and [Fiber v3](https://gofiber.io). The frontend is React 19 + TypeScript (Vite). It's built into `web/dist` and embedded in the Go binary, so `bin/callmeback` is one self-contained file. The data lives in Supabase Postgres, and only the backend talks to Supabase.

## Self-hosting

Run callmeback on your own machine or network, free, with no account anywhere. A self-hosted server has **no sign-in**: open it and create endpoints and callbacks right away. Anyone who can reach it can see and change everything, so keep it on a private network or behind a proxy that asks for a login.

You need Docker with Compose. [`build/compose.local.yml`](build/compose.local.yml) starts the server, a Postgres database, and a one-off job that creates the tables:

1. Copy `build/compose.local.yml` and open it. Every setting is in it, with a comment saying what it does.
2. Set `CALLMEBACK_SESSION_KEY` to the output of `openssl rand -base64 32`.
3. Change the database password `change-me` in **both** places: `CALLMEBACK_DATABASE_URL` and `POSTGRES_PASSWORD`.
4. Set `CALLMEBACK_PUBLIC_URL` to the address your browser will use, e.g. `http://callmeback.lan:8080`. The API refuses changes from any other origin.
5. Start it:

   ```bash
   docker compose -f build/compose.local.yml up -d
   ```

6. Open `CALLMEBACK_PUBLIC_URL` and click **Get started**.

Limits (endpoints and callbacks per user, how many requests are kept and for how long, delivery attempts, rate limit) are environment variables. Leave one out to keep the cloud's free-plan default; see [Configuration](#configuration). To update, pull the new image and run `up -d` again: the migration job runs before the server starts.

Callbacks may send to private addresses (localhost, 10.x, 192.168.x, Tailscale…), so you can point one at the app you're developing: the compose file sets `CALLMEBACK_ALLOW_PRIVATE_TARGETS=true`. Inside the container `localhost` is the container itself; reach a server on your machine as `http://host.docker.internal:<port>`. Set it to `false` to allow public addresses only, as the cloud does.

## Running

Requires Go 1.27+ and Node 22+.

```bash
make install      # Go modules, npm packages, Playwright's Chromium; creates .env from .env.example
make dev          # Go API on :8080 + Vite on http://localhost:5173 (proxies /api, /c/ and /f/), live reload
make build        # frontend build + bin/callmeback with the frontend embedded
make run          # build, then serve the binary
make test         # Go tests (race) + Playwright e2e (desktop and mobile) + full stack
make bench        # Go benchmarks with allocations
make escape       # escape analysis: what our code moves to the heap
make lint         # go vet + oxlint
make air          # Go API only, rebuilt and restarted on every .go/.sql change
make deps         # goose, sqlc and air CLIs
make migrate      # apply database migrations (schema `callmeback`)
make sqlc         # regenerate Go from postgres/query/*.sql
```

Run `make` with no target to list them all. `make dev-web` runs only the frontend and needs no database.

### Configuration

The server reads `CALLMEBACK_*` environment variables. Locally they come from `.env`, which is ignored by git: copy `.env.example`. Variables already set in the environment win over `.env`.

| Variable                              | Meaning                                                    |
|---------------------------------------|------------------------------------------------------------|
| `CALLMEBACK_MODE`                     | `cloud` (default): sign-in with Supabase. `selfhosted`: no sign-in, no Supabase, no landing page or crawler files |
| `CALLMEBACK_ALLOW_PRIVATE_TARGETS`    | `true` lets callbacks send to private addresses (localhost, 192.168.x…). Self-hosted only; default `false` |
| `CALLMEBACK_HTTP_ADDR`                | listen address (default `:8080`)                           |
| `CALLMEBACK_LOG_LEVEL`                | `DEBUG`, `INFO` (default), `WARN`, `ERROR`                 |
| `CALLMEBACK_DATABASE_URL`             | Postgres connection string. **Required**                   |
| `CALLMEBACK_SUPABASE_URL`             | `https://<project-ref>.supabase.co`. **Required** in cloud mode |
| `CALLMEBACK_SUPABASE_PUBLISHABLE_KEY` | project publishable key. **Required** in cloud mode        |
| `CALLMEBACK_SUPABASE_SECRET_KEY`      | admin API key, bypasses all access rules. Optional         |
| `CALLMEBACK_PUBLIC_URL`               | the site's URL, e.g. `https://callmeback.example`. **Required** |
| `CALLMEBACK_SESSION_KEY`              | 32 bytes, base64 (`openssl rand -base64 32`): encrypts stored Supabase tokens and callback headers. **Required** |
| `CALLMEBACK_TEST_DATABASE_URL`        | database for the Postgres tests; they're skipped without it |

Limits. Unset, each keeps the cloud's free-plan value shown. Counts are whole numbers of at least 1; durations are Go's (`90m`, `2h`, `168h`).

| Variable                                | Default | Meaning                                                  |
|-----------------------------------------|---------|----------------------------------------------------------|
| `CALLMEBACK_ENDPOINTS_PER_USER`         | `1`     | endpoints one user may have                              |
| `CALLMEBACK_REQUESTS_PER_ENDPOINT`      | `10`    | requests an endpoint keeps, the newest                   |
| `CALLMEBACK_REQUEST_RETENTION`          | `2h`    | how long an endpoint keeps a request                     |
| `CALLMEBACK_CALLBACKS_PER_USER`         | `1`     | live callbacks one user may have                         |
| `CALLMEBACK_DELIVERY_ATTEMPTS`          | `3`     | sends of a request before it fails, 1 to 5               |
| `CALLMEBACK_DELIVERY_RETENTION`         | `24h`   | how long a callback's requests and attempts are kept     |
| `CALLMEBACK_DELETED_CALLBACK_RETENTION` | `24h`   | how long a deleted callback is kept while its queue drains |
| `CALLMEBACK_REQUESTS_PER_MINUTE`        | `120`   | requests one endpoint or callback URL accepts a minute   |

The server refuses to start if a required variable is missing or the database doesn't answer.

## Languages and SEO

The frontend speaks English (`/`), Portuguese (`/pt-BR/`) and German (`/de/`). Texts live in `web/messages/{locale}.json` (Paraglide); add each new key to all three. The Go server fills each page's head for its language (title, description, canonical, hreflang, Open Graph), keeps everything but the landing pages out of search, and serves `/robots.txt`, `/sitemap.xml` and `/llms.txt` built from `CALLMEBACK_PUBLIC_URL`. Link previews in every language use one English image, `web/public/og.png`; regenerate it with `node web/scripts/og-image.mjs` after changing the brand or the hero copy.

## Security headers

Every response carries the same headers as waitline: a strict Content-Security-Policy, `X-Frame-Options: DENY`, `Strict-Transport-Security` (sent even over plain HTTP, since TLS ends at the proxy), `Referrer-Policy: strict-origin-when-cross-origin`, a `Permissions-Policy` that turns off camera, microphone, geolocation, payment and USB, `X-Content-Type-Options: nosniff`, `X-XSS-Protection: 0` and same-origin `Cross-Origin-Opener-Policy`/`Cross-Origin-Resource-Policy`. No CORS: only this site's pages can read the API.

## Project structure

The layout follows Ben Johnson's [Standard Package Layout](https://www.gobeyond.dev/standard-package-layout/). The root package holds the domain types and interfaces. Each subpackage implements them for one dependency, and `main` wires everything together.

```plaintext
*.go                     root package: domain types, service interfaces, errors, Config
http/                    Fiber server: API, /c/ and /f/ capture, sessions, middleware, embedded SPA
postgres/                services on pgx; goose migrations and sqlc queries
supabase/                Supabase Auth client (email code, OAuth with PKCE, refresh, sign-out)
forward/                 outbox worker and HTTP client that forward /f/ requests to the user's URL (resili7 retries)
cmd/server/              main: loads .env and config, migrate subcommand, serves, shuts down gracefully
web/                     React app (Vite); embed.go embeds web/dist
  src/routes/            file routes, SvelteKit style: +page.tsx, +layout.tsx, [id]
  src/landing/           landing page and the demo inspector
  e2e/                   Playwright tests
```

Routes under `/api` are the JSON API (auth, endpoints, callbacks, forwards). The inspector polls for new requests every 2 seconds. Unknown `/api/...` paths return 404. `/c/{uuid}` captures any method, from anywhere: bodies up to 1 MiB, newest 10 per endpoint, kept for 2 hours (free plan). A callback ("forward" in the code) receives on its own URL, `/f/{uuid}`, and sends each request on to the user's URL: up to 3 attempts, its last 3 attempts kept, deleted after 24 hours, soft-deleted on demand. Endpoints and callbacks are independent; the free plan has one of each. Every other path serves the React app, so client-side routes work on reload.

### Supabase setup

- Enable the GitHub, Google and Azure (Microsoft) providers.
- Add `CALLMEBACK_PUBLIC_URL/api/auth/callback` to the allowed redirect URLs.
- The email template must show the code: `{{ .Token }}`.

## License

Copyright (C) 2025-2026 Audryus

callmeback is free software: you can redistribute it and/or modify it under the terms of the GNU Affero General Public License, version 3 only ([AGPL-3.0-only](LICENSE)).
