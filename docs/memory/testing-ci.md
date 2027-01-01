# Tests, benchmarks, CI

## Decisions

### Performance claims are measured (2026-12-06)
- `make bench` before and after, and `make escape`. Queueing inside the capture's insert was kept because a separate call cost 11%.

## Lessons

### Postgres tests "pass" in 4 ms: they were skipped (2026-12-06)
- **Cause:** a bare `go test` doesn't read `.env`.
- **Works:** `set -a; . ./.env; set +a`, then look for `SKIP` with `-v`.

### A race test passed without the lock it guards: open the connections first (2026-12-06)
- **Cause:** pgxpool connects lazily, so the first goroutine finished before the others started.
- **Works:** `warmPool`, and release every goroutine from one closed channel. Then check that the test fails without the lock.

### A Postgres test run hangs for minutes: a connection was never returned (2026-12-07)
- **Cause:** `t.Fatal` left a transaction open. `Within` now defers its rollback.
- **Find it:** `idle in transaction (aborted)` in `pg_stat_activity`, and `go test -timeout 30s` for the stack.

### Fiber "body size exceeds the given limit" instead of a 413: test on a raw TCP connection (2026-12-06)
- **Failed:** `app.Test`; a real POST (races the server closing the connection).
- **Works:** send only the headers, with a Content-Length over the limit, and read the 413.

### Playwright tests an old build: stop any running `vite preview` (2026-12-06)
- **Cause:** `reuseExistingServer` picks up the one on port 4173.

### go vet fails in CI on web/embed.go: build the frontend first (2026-12-07)

### The playwright-report artifact is empty in CI (2026-12-07)
- **Cause:** the reporter is `github`, so no trace survives a failure.

### Playwright "Executable doesn't exist" in CI: install the browser from web/ (2026-12-15)
- **Cause:** in the repo root, `npx playwright` is the newest release, not the one pinned in `web/package-lock.json`, so it downloads another browser build. It only fails once a newer release is out.

### `make dev` shows "Failed to resolve import virtual:paraglide/…" after the tests: restart it (user) (2027-01-01)
- **Cause:** `npm run build` (run by `make build` and by the mocked Playwright suite's web server) compiles Paraglide with the CLI into `src/lib/paraglide/` while Vite's plugin is watching it; the running plugin then stops resolving its virtual messages. Restarting `make dev` fixes it.
- **Works:** run the Playwright suites and the build first, start `make dev` last, then load the pages in a browser. An answer of 200 from curl doesn't show the error: it lives in the module graph.
