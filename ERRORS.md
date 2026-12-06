# Approaches that took more than one try

- **Fiber 413 in tests**: `app.Test` errors ("body size exceeds the given limit") instead of answering 413, and a real POST raced the server closing the connection. What works: on a raw TCP conn, write only headers declaring a Content-Length over the limit and read the 413.
- **Captured bodies corrupted / 500 in tests**: Fiber reuses request buffers. Fix: `Immutable: true` and copy `c.BodyRaw()`.
- **sqlc "ambiguous column" in TrimCallbacks**: alias the table and use `sqlc.arg(endpoint_id)::uuid`.
- **Race test passed without the lock it guards** (endpoint limit): pgxpool opens connections lazily, so the first goroutine finished before the others connected. What works: `warmPool` (open n connections first) + release all goroutines from a closed channel; then verify the test fails with the lock removed.
- **Double copy of captured bodies**: with `Immutable: true`, `c.BodyRaw()` already returns a copy; our own `append` copied again (found with `make bench` + pprof). Removed, guarded by `TestStoredBodySurvivesTheNextRequest`.
- **Playwright tested a stale build**: a `vite preview` left running on :4173 was reused (`reuseExistingServer`), so fixes seemed not to work. Never leave a preview server running; `pkill -f "vite preview"` before `npm test`.
- **Postgres tests "passed" in 4 ms**: a bare `go test` doesn't read `.env`, so every DB test skipped. Load it (`set -a; . ./.env; set +a`) and look for `SKIP` in `-v` output.
