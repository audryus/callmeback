# State (2027-01-01)

## In progress
- PR #10 (`landing-stage` → `trunk`): the Flash-era landing revamp, after 5 rounds of fixes from the review bot. CI was green each round. The user stopped iterating after round 5 (`df91400`) plus its tests.

## Open review threads, left unfixed on purpose
- Intro not skippable by keyboard (3 threads): it closes by itself after about 2 s. The user hasn't decided between adding an Escape skip or closing the threads.
- Canvas loops never pause (2 threads): browsers already pause rAF in hidden tabs, and idle sparkle frames are skipped.
- `.step`/`.feature`/`.faq` hover transition replaces the reveal's staggered transform: cosmetic, kept so hover feels quick.

## Next steps
- Close or fix the threads above, then merge PR #10 (the user merges).
