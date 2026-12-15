# Set up project memory, or convert old logs

## Contents

- New project
- Convert MEMORY.md, ERRORS.md or a decision log
- Connect it to the agents

## New project

1. Copy `assets/INDEX.md` to `docs/memory/INDEX.md`.
2. Add topics only when there is something to put in them. Don't fill them by guessing reasons from the code: an invented "why" is worse than none.
3. Connect it to the agents (below).

## Convert MEMORY.md, ERRORS.md or a decision log

Old logs are in date order, so later entries quietly reverse earlier ones. The work is to find the final answer to each question, not to move text around.

1. **Protect the source.** Run `git ls-files MEMORY.md ERRORS.md` and `git check-ignore MEMORY.md ERRORS.md`. If a file isn't committed, git can't restore it. Don't delete or change the old files until the user has accepted the result.
2. **Read all of it** before writing. A reversal may be many sections later, or in the middle of an unrelated one.
3. **Choose topics by task**, using names someone would look for: the area they're about to change. 4 to 10 is typical. Check the navigation skill or README so the names match the ones already used in the project.
4. **Settle each question.** Keep the latest answer and turn earlier ones into `Rejected`, with the reason for the change. When the log doesn't make the final state clear, check the code. If it is still unclear, ask.
5. **Put lessons in the topic they concern**, next to its decisions, with their exact error text. If an old entry has no date, use the nearest dated one and say so in the report.
6. **Filter** with the "worth an entry" test in SKILL.md. Keep what the user decided or refused, unless it was later replaced.
7. **Check what may be published.** If the old file was ignored by git, its author may have written things not meant for others. Find out whether the repo is public (`gh repo view --json visibility`), and show the user anything doubtful before it is committed: personal details, internal hosts, security or legal gaps.
8. **Run the check**, then go through the old file once more, section by section, to confirm that each decision is kept, replaced or dropped on purpose.
9. **Report:** size before and after, reversals settled, what was dropped, and open questions.
10. **After the user accepts:** remove the old files and their `.gitignore` lines, and replace the old instructions (below). Commit only if asked.

## Connect it to the agents

A skill is loaded only when an agent thinks of it, and a teammate may not have it. The instructions file makes sure that memory is read. Replace any older MEMORY.md / ERRORS.md section with this one; two sets of rules would send notes to two places.

Use `AGENTS.md`: most coding agents read it. Claude Code 2.1.277 or later reads it too, but by default only when there is no `CLAUDE.md` or `CLAUDE.local.md` in the folder or above it. If the project has only a `CLAUDE.md`, offer to rename it. If it has to keep one, put `@AGENTS.md` in it.

```markdown
## Project memory: read first, update last

`docs/memory/` holds this project's decisions, rejected options and failed approaches. The code doesn't show them, so a change that looks right can undo something the owner already decided.

1. **Before your first edit, open the topic file for the area you are changing.** An edit made without reading it is not done, however small.

| Changing                   | Open first            | Already rejected there: ask before building |
| -------------------------- | --------------------- | ------------------------------------------- |
| Sign-in, sessions, cookies | `docs/memory/auth.md` | tokens in localStorage                      |

2. **If the request conflicts with an entry, or asks for something rejected:** edit nothing. Reply with the entry and its reason, and ask whether to go ahead.
3. **After the change, before your final answer:** update the topic file if something was decided, changed or learned the hard way. Rewrite an entry that is no longer true. `docs/memory/INDEX.md` shows the format.
4. **When the user ends the session** ("session end", "wrapping up", "let's stop here"): write no code. Add what was learned to the topic file, even if it was only a prototype, then overwrite `docs/memory/state.md` with what's in progress and the next steps. Saying it in the chat doesn't save it.

@docs/memory/INDEX.md
```

- Give the table one row per topic. In the last column, name the few rejected options someone is most likely to ask for again, not all of them.
- Put the section at the **top** of the file: agents tend to skip a rule buried under a hundred lines.
- Don't mention this skill in it: agents without the skill try to call it and fail.
- Claude Code loads the `@` line at every start. Other agents may just see a path, which is why the table is in this file too.

Search the repo for other mentions of the old files (`grep -rnE "MEMORY\.md|ERRORS\.md" --include="*.md" .`) and update them, for example in debugging rules or a navigation skill.
