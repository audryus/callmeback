---
name: project-memory
description: Read and maintain a project's memory in docs/memory/ - why things are the way they are, which options were rejected, and which approaches already failed. Use before planning, changing or debugging anything non-trivial in a repo that has docs/memory/; after a decision is made or reversed, the user corrects you, or a fix took two or more attempts; when the user says "remember this", "log this decision", "why did we do it this way", "have we tried this", "session end", "wrapping up" or "let's stop here"; to clean up project memory; and to set it up or convert MEMORY.md, ERRORS.md or decision logs into it. Use it even if the user doesn't say "memory".
---

# Project memory

Code shows what the project does. This memory holds what code can't show: why, what was rejected, and what already failed. It saves the next agent or teammate from reopening settled questions and repeating failed attempts.

It is a cache, not a log. Each entry says what is true **now**, and a reader loads only the topics the task needs. Git history keeps the past.

```
docs/memory/
├── INDEX.md     read first: project-wide rules and one line per topic
├── state.md     work in progress, overwritten each time
└── <topic>.md   decisions and lessons for one area (auth.md, database.md)
```

Find your job:

| Situation                                                                          | Do                          |
| ---------------------------------------------------------------------------------- | --------------------------- |
| Starting non-trivial work, or asked "why"                                          | [Recall](#recall)           |
| A decision was made or reversed, the user corrected you, or a fix took 2+ attempts | [Record](#record)           |
| The user is ending the session                                                     | [Session end](#session-end) |
| Memory is long, stale or contradictory                                             | [Clean up](#clean-up)       |
| Install: no `docs/memory/` yet, or old MEMORY.md / ERRORS.md / logs                | Read `references/setup.md`  |

If the repo has no `docs/memory/` and the user didn't ask for one, offer to set it up; don't create it unasked.

## Recall

1. Read `docs/memory/INDEX.md`, unless it's already in your context. Read `state.md` when continuing earlier work.
2. Open the topics whose "Read when" matches the task. Usually that's one or two, not all.
3. For an error or a specific name, search it: `grep -rni "<error text or name>" docs/memory/`. List what is settled with `grep -rn "^### " docs/memory/`.

Then use what you found:

- **The task conflicts with an entry:** stop, name the entry and its reason, and ask before going on. The user may have forgotten it, or may want to reverse it.
- **You want to propose something listed as rejected:** say it was rejected and why, and what has changed since. If nothing has changed, don't propose it.
- **Memory and code disagree:** the code shows what runs, but not whether that was intended. Tell the user, then correct whichever is wrong.

## Record

Record without asking, then tell the user in one line: `Memory: auth.md, sessions moved to cookies (replaces localStorage)`. They can correct a visible line; a silent write can't be corrected, and a question each time interrupts them.

**Worth an entry** if a capable newcomer reading the code would get it wrong, undo it or waste time on it:

- a choice between real alternatives, including what the user chose or refused
- a constraint from outside the code (law, vendor, cost, a user's stated rule)
- an approach that failed, with the cause and what worked
- the rule behind a correction from the user (see below)

If you aren't sure, ask: could this change a decision someone makes a month from now? If not, skip it.

**Not worth an entry:** what the code, tests or git log already show; a summary of what you just did; passing status, such as CI results, test counts, open pull requests and commit ids (if it matters for resuming, it goes in `state.md`); cosmetic details nobody would question; guesses. Where things are and how to run them belongs in the repo's navigation skill or README. A good memory is small, because every line costs each future reader.

**When the user corrects you,** fix it, then ask what you would have needed to know to get it right the first time. That is the entry, marked `(user)`, with what you did as `Rejected`. "No, the fee can't be inside the total, the accountant needs it apart" becomes `### Delivery fees are never part of the order total (user) (2026-12-15)`. The user shouldn't have to give the same correction twice, to you or to another agent. If they give no reason and you can't tell the rule, ask in one line.

Not every correction belongs here:

- A one-time slip (a typo, a misread request): fix it and write nothing.
- How the user likes to work in every project (tone, length of answers): that belongs in their own global instructions. The memory is shared with the team, so offer to put it there instead.
- How to do a task with several steps: that belongs in a skill or the project's docs.

**Never write** secrets, tokens, personal data, private hostnames, or details of an unfixed vulnerability. The folder is committed, and anyone who can read the repo can read it.

**If you are a subagent,** read the memory but don't write to it. Put what you learned in your report, and the main agent records it. You see only part of the work, and parallel agents would write the same lesson twice. If you start subagents, tell them this.

**To write it:**

1. Find the topic file and search it for an entry on the same question.
2. If there is one, **rewrite it in place**. The old choice becomes a `Rejected` item with the reason it was dropped. Never leave two entries that answer the same question: a reader who finds only the old one will follow it.
3. If not, add one. Create a new topic only when no existing one fits, and add its row to INDEX.md and to the table in AGENTS.md.
4. Put a rule in INDEX.md itself only if breaking it is costly _and_ it applies whatever the topic.

### Entry format

The heading states the conclusion, so that a search over headings already answers most questions.

```markdown
## Decisions

### Tokens live in HttpOnly cookies, not localStorage (2026-12-03)

- **Why:** a script injected in the page can't read them.
- **Rejected:** localStorage behind the CSP (one CSP mistake leaks every token).
- **Where:** `request()` in `src/lib/api.ts`

## Lessons

### sqlc "edited query syntax is invalid": use sqlc.arg(), not @param (2026-12-05)

- **Failed:** `@random % (h.max - h.min)`; sqlc's rewriter breaks `@param` inside expressions.
- **Works:** `sqlc.arg(random)` and `mod(a, b)`.
```

- The date is when the entry was last true. Use absolute dates.
- Keep exact error text in lessons: it's what the next person will search for.
- Mark a choice the user made with `(user)`, before the date. An agent may revisit another agent's choice, but should ask before touching the user's.
- If the cause isn't known, write `**Cause:** unknown` and what was ruled out. A guess written as fact misleads for months.
- Leave out fields that have nothing to say. `Where` should name symbols or files, not line numbers, which go stale.

## Session end

1. Record any decision or lesson from the session that isn't written yet.
2. **Overwrite** `state.md`, in 15 lines or fewer: date and branch, in progress, blocked or waiting on the user, next steps. Finished work belongs in git, not here.
3. Run the check below.

## Clean up

Do this when asked, or suggest it when the check reports problems.

- Merge entries that answer the same question, and keep the current answer.
- Compare doubtful entries with the code. Fix or remove what is no longer true.
- Remove what fails the "worth an entry" test.
- Split a topic only when its halves are needed by different tasks.

Tell the user what you removed and why, so that nothing disappears unnoticed.

## Check

```sh
python3 <this skill's folder>/scripts/check.py <repo root>
```

It reports broken or missing index rows, undated or duplicate headings, oversized files and text that looks like a secret. It can't see contradictions, so read for those yourself.
