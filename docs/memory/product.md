# Product: plans, editions, license

## Decisions

### One repo and one binary; the mode is chosen by config (user) (2026-12-07)
- `CALLMEBACK_MODE=selfhosted`, or `cloud` by default, so the running deploy needed no change.
- **Rejected:** Go build tags (two builds, silent breakage); two repos (two release cycles; revisit only if the cloud gains private code such as billing).

### Self-hosted has no login (user) (2026-12-07)
- Every request acts as one fixed user (`Server.LocalUser`). It also has no landing page or crawler files.
- **Rejected:** a local password, email codes, generic OIDC; a root `Authenticator` interface (moves working code for one `if`).

### The license is AGPL-3.0-only (2026-12-07)
- **Why:** a hosted fork must publish its changes. Outside contributions will need a CLA, so the cloud can be relicensed.
- **Rejected:** MIT (the earlier license).

### The free plan is one endpoint and one callback per user (2026-12-06)
- Enforced in Postgres with a per-user advisory lock and a count.
- **Rejected:** a unique index on the user (would fix the limit at 1 for future plans).

### Every plan limit is an environment value (user) (2026-12-07)
- The names use the UI's words (requests, callbacks). Delivery attempts stop at 5: more could outlast the worker's 2-minute lease and send twice. Body size stays at 1 MiB, because a database CHECK enforces it.
- The app reads the limits from `/api/auth/me`, and shows them as "label: value", so no language needs plural forms.

### Data is deleted by age: requests after 2 h, deliveries after 24 h (user) (2026-12-06)
- A job runs every minute, because only a job can clean an idle endpoint. An endpoint also keeps only its newest 10 requests, trimmed when one arrives.
- **Rejected:** trimming by count alone (the earlier design).
