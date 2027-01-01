## Decisions

Review each change for regressions and obsolete checks. Bind declared fixes to a new reviewed case and an actual changed test through existing PR history checks. Use a short review entry to state the suite decision and what needs a person. Keep the review semantic, without guessing intent from title keywords. Local checks and historical snapshots do not need a PR event. Never echo PR prose into CI logs or reports.

PR smoke must work with a fresh device and empty photo library. Main exercises the system photo picker over a long Chat, cancel, reselect, editor retention and send. These transitions have escaped isolated tests before. The existing smoke/full verification boundary continues to prevent substituting reduced coverage for full acceptance. Device-only usability checks require a named action and visible expected result.
