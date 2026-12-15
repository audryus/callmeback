# Project memory

Lessons and decisions from building this project, for any person or AI agent working on it. You need no special tool or skill: this page has all the rules. Entries say what is true now; git history has the past.

**Before you work:** read this page, then only the topics that match your task. Search an error with `grep -rni "<text>" docs/memory/`. If your task conflicts with an entry, or repeats something rejected, say so and ask before changing anything. `(user)` in a heading marks the project owner's own choice.

**After you decide something, the user corrects you, or a fix took 2+ attempts:** add it to the matching topic file, and tell the user in one line. From a correction, write the rule behind it, not the edit, and mark it: `### The rule (user) (YYYY-MM-DD)`. Skip one-time slips and the user's personal taste.

- Write only what the code can't show **and** what could change a future decision: why, what was rejected, what failed. Skip summaries of your work and passing status (CI results, open PRs, commit ids).
- Subagents read this memory but don't write to it: they report what they learned, and the main agent records it.
- If an entry already answers the question, rewrite it; never leave two answers. A new topic file needs a row in the table below and in the one in `AGENTS.md`.
- Never write secrets, personal data or unfixed security holes: this folder is committed.

```markdown
### The conclusion, as a sentence (YYYY-MM-DD)

- **Why:** the reason
- **Rejected:** the option (why not)

### Exact error or symptom: what fixes it (YYYY-MM-DD)

- **Failed:** what didn't work, and the cause
- **Works:** what did
```

Decisions go under `## Decisions`, failures under `## Lessons`. When the session ends, overwrite `state.md` (15 lines or fewer): in progress, blocked, next steps.

## Always

- This repository is **public**. Write nothing here that only insiders should know.
- In the UI a "callback" forwards requests; in code it is `Forward`, because `Callback` there means a captured request.
- Endpoints and callbacks are independent features (user): don't link them.
- The frontend never knows about Supabase.
- Cloud and self-hosted are one binary. Every change must work in both modes.
- Plan limits come from `Config.Limits`, never from the constants.

## Topics

| Topic | Read when |
| --- | --- |
| [product.md](product.md) | Changing plan limits, retention, the cloud or self-hosted edition, or the license |
| [capture.md](capture.md) | Changing endpoints, capturing requests (`/c/`) or live updates |
| [forwards.md](forwards.md) | Changing callbacks: `/f/`, deliveries, retries, browser delivery, deletion |
| [backend.md](backend.md) | Changing sessions, security, HTTP, transactions, panics or migrations |
| [frontend.md](frontend.md) | Changing pages, languages, SEO, dialogs or layout |
| [testing-ci.md](testing-ci.md) | Writing or debugging tests, benchmarks or CI |

[state.md](state.md) has the work in progress, if there is any.
