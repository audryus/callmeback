# State (2027-01-01)

## In progress
- PR #10 (`landing-stage` → `trunk`): the Flash-era landing revamp. Review rounds: 5 of fixes, then tests for them, then a last fix for the clashing `pulse` animation. The user asked to stop iterating; the remaining comments were closed.

## Review threads closed without a fix (user's call)
- Intro not skippable by keyboard (3 threads): it closes by itself after about 2 s.
- Canvas loops never pause (2 threads): browsers already pause rAF in hidden tabs, and idle sparkle frames are skipped.
- `.step`/`.feature`/`.faq` hover transition replaces the reveal's staggered transform: cosmetic, kept so hover feels quick.

## Next steps
- Merge PR #10 (the user merges). An Escape skip for the intro is an option for later.
