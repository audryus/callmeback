# callmeback

[![Go version](https://img.shields.io/github/go-mod/go-version/audryus/callmeback)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**callmeback** gives you a URL that catches callbacks. Sign in, create an endpoint (`/c/{uuid}`), paste its URL into any system that sends callbacks or webhooks, and see every request that arrives: method, headers, query string and body.

- 🔑 **Sign in**: one-time code by email, or GitHub, Google or Microsoft, through Supabase Auth. No passwords.
- 🔗 **Endpoints**: each one is a random UUID, so nobody can guess it. Make one per integration or environment.
- 🔎 **Inspect**: every request sent to the endpoint is stored and shown exactly as it arrived. Only the owner can read it.

> **Status:** early. The landing page, server, config and database connection are in place. Sign-in, endpoints and the `/c/{uuid}` capture route are next.

Built with Go and [Fiber v3](https://gofiber.io). The frontend is React 19 + TypeScript (Vite). It's built into `web/dist` and embedded in the Go binary, so `bin/callmeback` is one self-contained file. The data lives in Supabase Postgres, and only the backend talks to Supabase.

## Running

Requires Go 1.27+ and Node 22+.

```bash
make install      # Go modules, npm packages, Playwright's Chromium; creates .env from .env.example
make dev          # Go API on :8080 + Vite on http://localhost:5173 (proxies /api), live reload
make build        # frontend build + bin/callmeback with the frontend embedded
make run          # build, then serve the binary
make test         # Go tests (race) + Playwright e2e (desktop and mobile)
make lint         # go vet + oxlint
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

The server refuses to start if a required variable is missing or the database doesn't answer.

## Project structure

The layout follows Ben Johnson's [Standard Package Layout](https://www.gobeyond.dev/standard-package-layout/). The root package holds the domain types and interfaces. Each subpackage implements them for one dependency, and `main` wires everything together.

```plaintext
config.go, database.go   root package: Config and the Database interface
http/                    Fiber server: /api routes, slog request logs, embedded SPA with index.html fallback
postgres/                Database on a pgx pool
cmd/server/              main: loads .env and config, opens the database, serves, shuts down gracefully
web/                     React app (Vite); embed.go embeds web/dist
  src/landing/           landing page and the demo inspector
  e2e/                   Playwright tests
```

Routes under `/api` are the JSON API. Unknown `/api/...` paths return 404. Every other path serves the React app, so client-side routes work on reload.

## License

[MIT](LICENSE)
