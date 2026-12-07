# callmeback

[![Go version](https://img.shields.io/github/go-mod/go-version/audryus/callmeback)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**callmeback** gives you URLs that catch and forward callbacks. Sign in, create an endpoint (`/c/{uuid}`) to inspect incoming requests, or a callback (`/f/{uuid}`) to forward them to your own URL with retries and fixed headers.

- 🔑 **Sign in**: one-time code by email, or GitHub, Google or Microsoft, through Supabase Auth. No passwords.
- 🔗 **Endpoint (`/c/{uuid}`)**: a random UUID, so nobody can guess it. The free plan has one.
- 🔎 **Inspect (`/e/{uuid}`)**: every request sent to the endpoint is stored and shown exactly as it arrived. The link is the key: anyone who has it can send and see requests, with no API key. Only the owner can clear or delete it.
- 📤 **Callback (`/f/{uuid}`)**: receives requests on its own URL and forwards them to your target URL through an outbox (up to 3 attempts, fixed encrypted headers, 24-hour retention, soft delete). The free plan has one, independent of your endpoint.

> **Status:** working: sign-in, endpoints (`/c/{uuid}`), request inspector (`/e/{uuid}`), and callbacks (`/f/{uuid}` with outbox retries and soft delete) are in place.

Built with Go and [Fiber v3](https://gofiber.io). The frontend is React 19 + TypeScript (Vite). It's built into `web/dist` and embedded in the Go binary, so `bin/callmeback` is one self-contained file. The data lives in Supabase Postgres, and only the backend talks to Supabase.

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
| `CALLMEBACK_HTTP_ADDR`                | listen address (default `:8080`)                           |
| `CALLMEBACK_LOG_LEVEL`                | `DEBUG`, `INFO` (default), `WARN`, `ERROR`                 |
| `CALLMEBACK_DATABASE_URL`             | Supabase Postgres connection string. **Required**          |
| `CALLMEBACK_SUPABASE_URL`             | `https://<project-ref>.supabase.co`. **Required**          |
| `CALLMEBACK_SUPABASE_PUBLISHABLE_KEY` | project publishable key. **Required**                      |
| `CALLMEBACK_SUPABASE_SECRET_KEY`      | admin API key, bypasses all access rules. Optional         |
| `CALLMEBACK_PUBLIC_URL`               | the site's URL, e.g. `https://callmeback.example`. **Required** |
| `CALLMEBACK_SESSION_KEY`              | 32 bytes, base64 (`openssl rand -base64 32`): encrypts stored Supabase tokens and callback headers. **Required** |
| `CALLMEBACK_TEST_DATABASE_URL`        | database for the Postgres tests; they're skipped without it |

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

[MIT](LICENSE)
