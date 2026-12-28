# Regression checks

The required quality job checks the merged candidate against the PR base, or the main push against its previous revision. Use a full checkout and an ancestor as the base.

```sh
python3 scripts/regression_guard.py --base origin/main --head HEAD
make probe-check
(cd mobileapp && npm run typecheck && npm run lint)
python3 scripts/regression_guard.py --base origin/main --audit /tmp/gtmux-history.csv
```

- The Go race job requires an explicit pass for each tracked issue (#1109, #1156, #1160, #1542). Missing, skipped and duplicate results fail. When renaming a test, update its package and name in `scripts/acceptance_cases.py` and verify it still catches the defect.
- The Go syntax check covers synchronous process calls in background probes on all platforms. Use a deadline or the existing bounded helper. It does not infer deadlines from context values or follow arbitrary aliases.
- Mobile checks compile the app and the automation project separately. Typed ESLint rules reject unhandled promises and async callbacks passed to synchronous APIs in automation.
- A history alert gives the file, line and prior repair. Inspect that change and reproduce its failure before deciding how to keep the behavior. Intentional reversals can also trigger this check. Add a focused behavior test and refine a noisy rule with a negative control.

## Reading the audit

Each first-parent commit gets a CSV row. Subject and body keywords select candidates. One commit may contain several fixes, a documentation change or a false match. The scan reads Git objects and never runs past code.

For each matching source path, compare unique three-line token windows of at least six tokens. Ignore blank lines, common comment lines and very long generated lines. A complete reversal must restore old windows and remove their replacements. A partial reversal must match all changed windows on one side and at least half on the other. Renames, rewritten logic, repeated fragments, and changes outside the selected file types can escape detection.

- `paired_files` counts files detected on full reversal. Count a candidate once if any file matched. Include zeroes.
- `first_hits` and `last_hits` replay the first and last observable edit separately for each of `multi_edit_files`. The two trials may overlap. Files above 20,000 combined lines skip the partial experiment.
- `prior_alerts` records earlier fixes matched by actual later changes in chronological order. Review these for false positives. Only this column uses rules available before the candidate.

Historical reversal rates measure recurrence detection. Establish behavioral protection separately by running a test against both working and faulty versions.
