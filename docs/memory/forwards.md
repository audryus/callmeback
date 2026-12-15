# Callbacks (code name Forward) and deliveries

## Decisions

### A callback has its own URL and no link to an endpoint (user) (2026-12-06)
- `/f/{id}` receives and forwards; `/c/{id}` receives and shows.
- **Rejected:** a callback attached to an endpoint (the earlier design).

### Deliveries go through an outbox with their own copy of the request (2026-12-06)
- The idempotency key sent on is the captured request's ID; its header name is set by the user and defaults to `Idempotency-Key`.

### Only retries: no hedge, breaker, limiter or budget (user) (2026-12-06)
- A cap of 2 deliveries at once per callback instead.
- **Rejected:** hedging (sends twice); a shared breaker (one dead target would block everyone).

### Deleting a callback is soft: what is queued is still sent (user) (2026-12-06)
- Its URL answers 404 at once. The row goes when nothing is pending, or after 24 h at most. Only live callbacks count for the limit.
- **Rejected:** a hard delete (loses history); hiding the row but keeping it.

### The server never sends to private addresses in cloud mode (2026-12-06)
- The address is checked after DNS; no proxy and no redirects. `CALLMEBACK_ALLOW_PRIVATE_TARGETS` turns the check off, in self-hosted mode only.

### Fixed header values are encrypted and not shown again (2026-12-06)
- Their key is derived from `CALLMEBACK_SESSION_KEY`, so changing that key makes them unreadable.
- **Exception:** for a localhost callback they go to the owner's browser, which sends them. The page says to use development keys.

### A localhost callback is sent by the owner's open browser tab (2026-12-07)
- **Why:** developers often can't open a tunnel or install a CLI, but their browser can reach their localhost. The server still builds the request and decides the retries.
- Loopback only: an https page can't fetch plain-http LAN addresses.
- **Rejected:** a CLI relay; a tunnel; `mode: 'no-cors'` (no custom headers, no readable answer).
- **Known limits:** the local server must answer CORS, and requests wait while no tab is open.

### A delivery that panics fails at once (2026-12-07)
- **Why:** the same bug would hit it every time. The user sees "internal error"; the reason goes to the log.

### A callback can't be edited: delete it and make a new one (2026-12-06)

## Lessons

### resili7: give each attempt its own context, and stop retrying when ctx is done (2026-12-06)
- **Failed:** `TryDeadline` (enforced only in resili7's own `HttpHandler`); relying on it to notice a cancelled context (shutdown waited about 7 s).
- **Works:** `context.WithTimeout` per attempt, and `ctx.Err() == nil` in `ShouldRetry`. The sleep after the last attempt was fixed in v1.2.2.
