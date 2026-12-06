# Approaches that took more than one try

- **Fiber 413 in tests**: `app.Test` errors ("body size exceeds the given limit") instead of answering 413, and a real POST raced the server closing the connection. What works: on a raw TCP conn, write only headers declaring a Content-Length over the limit and read the 413.
- **Captured bodies corrupted / 500 in tests**: Fiber reuses request buffers. Fix: `Immutable: true` and copy `c.BodyRaw()`.
- **sqlc "ambiguous column" in TrimCallbacks**: alias the table and use `sqlc.arg(endpoint_id)::uuid`.
