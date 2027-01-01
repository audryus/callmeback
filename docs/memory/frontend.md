# Frontend

## Decisions

### Routes are files, in SvelteKit's style, on React Router (2026-12-06)
- **Rejected:** a hand-written route table.

### English at /, then /pt-BR and /de, with Paraglide (user) (2026-12-06)
- The prefix is React Router's basename.
- **Rejected:** Portuguese at `/`; the browser's language only (one indexable language).

### Go fills in the SEO head; nothing is prerendered (2026-12-06)
- `index.html` has `<!-- seo -->` markers. Robots, sitemap and llms.txt come from `PUBLIC_URL`, so no domain is in the code.

### The language switch is a dropdown of links in every top bar (user) (2026-12-06)
- **Why:** links can be crawled, and a change is a page load.
- **Rejected:** the footer (user); a `<select>`; links in a row (too wide).

### One English link-preview image for every language (user) (2026-12-06)
- Rebuild it with `web/scripts/og-image.mjs`.

### Dialogs are our own, on the native <dialog> (2026-12-06)
- **Rejected:** `window.confirm` (user); a dialog library (the browser already traps focus and handles Esc).

### The brand font is always uppercase (2026-12-06)
- Montserrat Alt1 Light, as in waitline.

### The landing page is a Flash-era show (user) (2027-01-01)
- Intro loader (once per tab, click skips), warp starfield, cursor sparkles, pointer parallax, scenes that tween in, chrome Orbitron type, gel buttons, sound off by default. Effects in `src/landing/Fx.tsx` and `useFx.ts`, all decorative (`aria-hidden`).
- **Why:** the user asked for a "wow", 2000s-Flash look.
- Every effect stops under `prefers-reduced-motion` (no intro, no canvas, content shown at once); the e2e demo test relies on it.

## Lessons

### The page scrolls sideways on phones: the top bars don't shrink (2026-12-07)
- **Failed:** testing only the default 412 px phone, where it passed or failed depending on the fonts.
- **Works:** hide the wordmark and the GitHub link at 480 px or less, and test 360 and 390 px in every language.

### The language menu opened under the hero (2027-01-01)
- **Failed:** lifting the landing's content over the starfield with `.flash > header { position: relative; z-index: 2 }`: it beat `.nav`'s sticky layer, so `main` covered the dropdown (the language e2e test timed out on "intercepts pointer events").
- **Works:** lift only `main` and `footer`; the top bar keeps its own sticky, higher layer.

### The landing's sound was silent for returning visitors (2027-01-01)
- **Failed:** creating the `AudioContext` on the first blip: with sound already on, that first blip is a hover, which is not a user gesture, so the context stays suspended and every blip is silent.
- **Works:** `blip()` calls `resume()` while the context is suspended; the first click (a gesture) starts it. The e2e test fakes a suspended `AudioContext`.

### Toggle buttons keep a fixed name (2027-01-01)
- A toggle is `aria-pressed` plus a name that never changes (the inspector's Format, the landing's Sound). A name that also states the state ("Sound off", not pressed) reads as a double negative.

### Reduced motion still hid the landing's text for seconds (2027-01-01)
- **Failed:** shortening only durations under `prefers-reduced-motion`: animations with `fill-mode: both` still waited out their `animation-delay` hidden (the typed terminal's last line, 3.3 s).
- **Works:** the global rule in `index.css` also zeroes `animation-delay` and `transition-delay`.

### The landing's `pulse` replaced the app's (2027-01-01)
- **Failed:** generic keyframe names (`pulse`, `spin`) in `landing.css`: keyframes are global, the landing's lazy stylesheet loads after the app's and stays, so after a visit the app's `.caret` pulsed with the landing's ring.
- **Works:** the landing's keyframes that share a name get a `flash-` prefix; an e2e test fails on any keyframe name defined twice.
