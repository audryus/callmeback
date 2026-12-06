# Decisions

## 2026-12-06: sign-in, endpoints, capture, frontend

- **Sessions like waitline-api**: opaque cookie token (hash in DB); Supabase tokens AES-256-GCM sealed with `CALLMEBACK_SESSION_KEY`, refreshed under a row lock. Rejected: handing Supabase JWTs to the browser (the frontend must not know Supabase).
- **Schema `callmeback` + goose table `callmeback_goose_db_version`**: the database is shared with other apps.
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
