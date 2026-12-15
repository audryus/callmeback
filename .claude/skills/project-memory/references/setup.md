# Install project memory in a repo

## Contents

- Before you start
- Pick the starting point: new project, project with history, or old logs to convert
- Adapt INDEX.md to the project
- Connect it to the agents
- Finish

Do them in this order. Work alone: ask the user only where a step says so, and put everything else in the final report.

## Before you start

- Work at the root of the repo. Run `git status` first, and leave changes that aren't yours alone.
- If `docs/memory/INDEX.md` already exists and has these rules, memory is installed, so this is an update. Replace the skill's files. Then replace the part of `INDEX.md` above `## Always` with the one in `assets/INDEX.md`, because those are the skill's rules and they improve over time. If the project changed that part on purpose, keep its change and say so. Leave everything from `## Always` down, the topic files and `state.md` as they are, then go to "Finish". If `docs/memory/` is used for something else, ask.
- Run `git check-ignore docs/memory/INDEX.md AGENTS.md`. Memory that git ignores never reaches the team, so tell the user if either is listed.
- Find out whether the repo is public (`gh repo view --json visibility`, or ask). It decides what may be written.

## New project

Copy `assets/INDEX.md` to `docs/memory/INDEX.md` and go to "Adapt INDEX.md". Create topics when there is something to put in them: an empty file teaches readers that memory isn't worth opening.

## Project with history but no logs

Copy `assets/INDEX.md` to `docs/memory/INDEX.md`, then collect the reasons that people already wrote down:

- instruction files, README, `docs/`, architecture decision records (ADRs)
- commit messages and merged pull requests that give a reason: `git log --format='%h %ad %s%n%b' --date=short`, and look for reverts, "instead of", "because", "workaround"
- comments that explain a why: `git grep -nEi "because|workaround|hack|on purpose|do not|don't"`

Write an entry only when a source **states** the reason, and date it from that source. Never invent a why from the code: a guess written as fact is worse than no entry. A few true entries are a good start; memory grows with the work. If nothing is stated, create no topics.

## Convert MEMORY.md, ERRORS.md or a decision log

Old logs are in date order, so later entries quietly reverse earlier ones. The work is to find the final answer to each question, not to move text around.

1. **Protect the source.** Run `git ls-files MEMORY.md ERRORS.md` and `git check-ignore MEMORY.md ERRORS.md`. If a file isn't committed, git can't restore it. Don't delete or change the old files until the user has accepted the result.
2. **Read all of it** before writing. A reversal may be many sections later, or in the middle of an unrelated one.
3. **Choose topics by task**, using names someone would look for: the area they're about to change. 4 to 10 is typical. Check the navigation skill or README so the names match the ones already used in the project.
4. **Settle each question.** Keep the latest answer and turn earlier ones into `Rejected`, with the reason for the change. When the log doesn't make the final state clear, check the code. If it is still unclear, ask.
5. **Put lessons in the topic they concern**, next to its decisions, with their exact error text. If an old entry has no date, use the nearest dated one and say so in the report.
6. **Filter** with the "worth an entry" test in SKILL.md. Keep what the user decided or refused, unless it was later replaced.
7. **Check what may be published.** If the old file was ignored by git, its author may have written things not meant for others. Find out whether the repo is public (`gh repo view --json visibility`), and show the user anything doubtful before it is committed: personal details, internal hosts, security or legal gaps.
8. **Go through the old file once more**, section by section, to confirm that each decision is kept, replaced or dropped on purpose.
9. **Report:** size before and after, reversals settled, what was dropped, and open questions.
10. **After the user accepts:** remove the old files and their `.gitignore` lines. Commit only if asked.

## Adapt INDEX.md to the project

`assets/INDEX.md` is a template. Agents read this page in every session, so what you add has to be about this project and short (the whole file under 6,000 bytes).

1. **Keep the rules at the top as they are** ("Before you work", "After you decide", the entry format). They are what lets an agent without the skill use the memory.
2. **Fill `## Always`** with 3 to 6 rules, and delete `(none yet)`. A rule belongs here only if breaking it is costly **and** it applies whatever the topic. Take them from what you read; don't make them up. Look for:
   - names that mislead: the product has one name and the code another, or one word means two things
   - a boundary that must hold everywhere: "only the API talks to the payment provider"
   - something that must change together: "when data handling changes, update the privacy page"
   - an order that matters: "deploy the API before the client"
   - if the repo is public: "This repository is **public**. Write nothing here that only insiders should know."
3. **Fill `## Topics`**, one row per topic file. "Read when" names the **task**, in the words someone would use to ask for it, because that is how a reader decides what to open. "Changing sign-in, sessions or cookies" works; "Authentication notes" doesn't.
4. If there is nothing for one of them yet, leave `(none yet)` or the empty table. Both fill up with use.

For an online shop, the adapted part could be:

```markdown
## Always

- The product is **Cesta**, but packages and tables stay `shopkit`.
- Prices are integers in cents, everywhere (user).
- Only `billing/` talks to the payment provider.

## Topics

| Topic                      | Read when                                          |
| -------------------------- | -------------------------------------------------- |
| [checkout.md](checkout.md) | Changing the cart, payment, refunds or order email |
| [catalog.md](catalog.md)   | Changing products, search, stock or import jobs    |
```

## Connect it to the agents

A skill is loaded only when an agent thinks of it, and a teammate may not have it. The instructions file makes sure that memory is read. Replace any older MEMORY.md / ERRORS.md section with this one; two sets of rules would send notes to two places.

Use `AGENTS.md`: most coding agents read it. Claude Code 2.1.277 or later reads it too, but by default only when there is no `CLAUDE.md` or `CLAUDE.local.md` in the folder or above it. If the project has only a `CLAUDE.md`, offer to rename it. If it has to keep one, put `@AGENTS.md` in it. If it has neither, create `AGENTS.md` with only this section.

```markdown
## Project memory: read first, update last

`docs/memory/` holds this project's decisions, rejected options and failed approaches. The code doesn't show them, so a change that looks right can undo something the owner already decided.

1. **Before your first edit, open the topic file for the area you are changing.** An edit made without reading it is not done, however small.

| Changing                   | Open first            | Already rejected there: ask before building |
| -------------------------- | --------------------- | ------------------------------------------- |
| Sign-in, sessions, cookies | `docs/memory/auth.md` | tokens in localStorage                      |

2. **If the request conflicts with an entry, or asks for something rejected:** edit nothing. Reply with the entry and its reason, and ask whether to go ahead.
3. **After the change, before your final answer:** update the topic file if something was decided, changed or learned the hard way, or if the user corrected you (write the rule behind the correction). Rewrite an entry that is no longer true. `docs/memory/INDEX.md` shows the format.
4. **When the user ends the session** ("session end", "wrapping up", "let's stop here"): write no code. Add what was learned to the topic file, even if it was only a prototype, then overwrite `docs/memory/state.md` with what's in progress and the next steps. Saying it in the chat doesn't save it.

@docs/memory/INDEX.md
```

- The sign-in row is an example: replace it. Give the table one row per topic, the same topics as in INDEX.md. With no topics yet, leave the table out and write "`docs/memory/INDEX.md` lists them" in step 1. In the last column, name the few rejected options someone is most likely to ask for again, not all of them.
- Put the section at the **top** of the file: agents tend to skip a rule buried under a hundred lines.
- Don't mention this skill in it: agents without the skill try to call it and fail.
- Claude Code loads the `@` line at every start. Other agents may just see a path, which is why the table is in this file too.

Search the repo for other mentions of the old files (`grep -rnE "MEMORY\.md|ERRORS\.md" --include="*.md" .`) and update them, for example in debugging rules or a navigation skill.

## Finish

1. Run `python3 <this skill's folder>/scripts/check.py <repo root>`. It only reads files. Fix every error; explain any warning you leave. Without Python, check by hand that every topic file has a row in both tables.
2. Report to the user, briefly: files created or changed, the `Always` rules and topics you chose and where they came from, anything doubtful to review before it is committed, and open questions.
3. Don't commit unless asked. Tell the user that the memory has to be committed for others to get it.
