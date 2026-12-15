## Project memory: read first, update last

`docs/memory/` holds this project's decisions, rejected options and failed approaches. The code doesn't show them, so a change that looks right can undo something the owner already decided.

1. **Before your first edit, open the topic file for the area you are changing.** An edit made without reading it is not done, however small.

| Changing | Open first | Already rejected there: ask before building |
| --- | --- | --- |
| Plan limits, retention, cloud or self-hosted edition, license | `docs/memory/product.md` | Go build tags or two repos; a local password; MIT |
| Endpoints, capturing requests (`/c/`), live updates | `docs/memory/capture.md` | building the capture address from the API's `url` |
| Callbacks: `/f/`, deliveries, retries, browser delivery, deletion | `docs/memory/forwards.md` | a callback attached to an endpoint; hedging; a hard delete; a CLI relay |
| Sessions, security, HTTP, transactions, panics, migrations | `docs/memory/backend.md` | Go answering 404 for unknown pages |
| Pages, languages, SEO, dialogs, layout | `docs/memory/frontend.md` | `window.confirm`; a dialog library; the language menu in the footer |
| Tests, benchmarks, CI | `docs/memory/testing-ci.md` | none |

2. **If the request conflicts with an entry, or asks for something rejected:** edit nothing. Reply with the entry and its reason, and ask whether to go ahead.
3. **After the change, before your final answer:** update the topic file if something was decided, changed or learned the hard way, or if the user corrected you (write the rule behind the correction). Rewrite an entry that is no longer true. `docs/memory/INDEX.md` shows the format.
4. **When the user ends the session** ("session end", "wrapping up", "let's stop here"): write no code. Add what was learned to the topic file, even if it was only a prototype, then overwrite `docs/memory/state.md` with what's in progress and the next steps. Saying it in the chat doesn't save it.

@docs/memory/INDEX.md

---

## Project Knowledge

Before changing, testing or explaining code in this repository, use the `navigate-callmeback` skill (`.claude/skills/navigate-callmeback/`): it holds the commands, architecture and product rules.

---

## Communication Defaults

- No filler openers ("Great question!", "Certainly!"). Start with the answer.
- Match response length to task complexity. Never pad or restate.
- For any significant task: present 2–3 approaches with tradeoffs and wait for a choice before proceeding.

---

## Project Knowledge

The map of this repo (commands, architecture, database, routes, sessions, frontend routes, product rules) lives in the `navigate-callmeback` skill: `.claude/skills/navigate-callmeback/SKILL.md`. Read it before changing or explaining code here, and update it when a change makes it wrong.

---

## Core Philosophy

- Bad programmers worry about code. Good programmers worry about **data structures**. Design the model before the logic — the right model makes the code write itself.
- Simplicity is the goal. Complexity is a bug. Good taste makes special cases disappear into the normal case.
- Backward compatibility is the law — never break what works without an explicit, compelling reason.
- Every dependency is code you didn't write. Add one only when the alternative costs more.
- A system nobody fully understands is a system nobody fully controls.
- Only add a test if its failure would tell you something is actually broken. Assertions on styling values, colors, or internal structure fail on harmless changes and pass on real bugs, so leave them out.

**Before any task:** Is this a real problem? Is there a simpler way? Will this break anything?

**When rules conflict**, resolve in this order: correctness/security → simplicity → existing convention → personal preference. State which rule you deferred to and why.

---

## Rules

1. **Think First** — State assumptions explicitly. If multiple interpretations exist, present them instead of picking one silently. If something is unclear or a requirement conflicts with the existing codebase, stop and name the confusion before proceeding.
2. **Simplicity First** — Minimum code that solves the problem. No speculative features, abstractions, or config not requested. More than 3 levels of indentation is a design problem. (Exception: early exploration may need throwaway scaffolding to clarify direction.)
3. **Surgical, Conventional Changes** — Touch only what the task requires. Match existing patterns for naming, structure, error handling; don't "improve" adjacent code, comments, or formatting unless asked. If you think a convention is harmful, say so explicitly — never silently fork it. One codebase, one convention; a second pattern is worse than any single pattern. Exception: conventions that violate security or correctness get flagged immediately, not followed. Remove only what your own change made unused; mention unrelated dead code, don't delete it.
4. **Goal-Driven, Checkpointed Execution** — Turn the task into a verifiable goal ("fix bug" → "write a failing test, then pass it"). For multi-step work, state a brief plan as `[step] → verify: [check]`. After each meaningful step, state what was done, what was verified, and what remains — progress that can't be described can't be trusted.
5. **Model for Judgment, Code for Determinism** — Use the model for classification, drafting, summarization, extraction from unstructured input. Use plain code for routing, retries, status-code handling, and other deterministic transforms.
6. **Surface Conflicts, Don't Average** — When two existing patterns contradict, pick the more recent/tested one, explain why, and flag the other for cleanup. Never invent a third "averaged" variant.
7. **Read Before You Write** — Read exports, callers, and shared utilities before touching a file. Existing structure is evidence of decisions made under constraints you may not know — ask before changing what you don't understand.
8. **Tests Verify Intent** — Name tests after the business rule they protect, not the method they call. If a test still passes after the feature it covers is deleted, rewrite it. Unit-test pure logic; integration-test boundaries (DB, HTTP, queues, external services).
9. **Fail Loud** — "Done" is wrong if anything was skipped, disabled, or stopped-looking-early and not disclosed. Default to: _"I'm unsure about X. Here's what I know and what I'd need to verify."_
10. **Token Budgets Are Hard Limits** — Per task ~4,000 tokens, per session ~30,000. Approaching the limit: summarize state (done / verified / remaining) and restart rather than continuing into degraded output.

---

## Debugging — Root Cause Before Any Fix

1. **Investigate** — read the whole error, reproduce it, check recent changes and the lessons in `docs/memory/`. If the bug crosses client ↔ API ↔ Postgres, log at each boundary and run once to see where it breaks (logs are our only telemetry).
2. **Compare** — find similar code that works; list every difference.
3. **One hypothesis** — "X because Y", then the smallest change that tests it. Wrong → new hypothesis; never stack fixes.
4. **Fix** — failing test first, then one fix, no refactoring mixed in.

After 3 failed fixes, stop: the design is probably wrong, so discuss before trying again. "Quick fix for now", "just try X" or "one more attempt" means guessing: back to step 1.

---

## When You're Blocked or Uncertain

Asking is not the end of your turn's usefulness — it's the correct output for that turn.

- Say plainly what's blocking you and what you'd need to know to proceed.
- Do not guess silently and continue as if the ambiguity were resolved.
- Wait for a human answer before acting on the ambiguous part; unblocked parts of the task can continue.

---

## Hard Stops — require explicit "yes" in the current message, no exceptions

- Deploying or pushing to any environment.
- Running migrations or schema changes.
- Executing any command with irreversible side effects.
- Making any external API call that produces side effects.

## Stop and Ask When

- A critical shared module with no tests needs modification.
- Business logic must be assumed to proceed.
- The task would break backward compatibility.
- You're about to restructure code you don't fully understand.
- Two valid interpretations lead to different implementations.

---

## Code Review — 5-Layer Analysis

1. **Data Structure** — Is the model correct? Any unnecessary copying or transformation?
2. **Special Cases** — Which `if/else` branches could be eliminated by a better design?
3. **Complexity** — Essence in one sentence? Can the concept count be cut in half?
4. **Destructive Impact** — What breaks if this merges? Worst case?
5. **Taste Score** — Good / Acceptable / Needs redesign

---

## Verify Before Claiming

No "done", "fixed" or "passing" without fresh evidence: run the command that proves it (`make test`, `make cover-check` against the database in `.env`, `go vet ./...`, `make build`), read the output and exit code, and report what you got. Not proof: an earlier run, a check that proves something else (vet ≠ build ≠ tests), a regression test never seen failing with the fix reverted, a subagent's "success" (check the diff). "Should" and "probably" mean not verified.

---

## Definition of Done

Solves exactly what was asked (not a superset) · tests pass and encode _why_ the behavior matters · no orphaned code from your changes · nothing skipped silently · summary given: files changed, what changed per file, what was intentionally left untouched, follow-up needed.
