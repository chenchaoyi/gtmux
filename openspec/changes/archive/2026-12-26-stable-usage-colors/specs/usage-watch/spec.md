## MODIFIED Requirements

### Requirement: The year at a glance

`history` SHALL also carry `activity` when the ledger knows any day: `since` (the first
day it knows, so "all" names its window rather than claiming a lifetime), `series` (every
day with output, oldest first, empty days omitted), `all_out`, `peak_out` with
`peak_date`, `streak` (consecutive days with output ending today, or yesterday while
today is still empty), `best_streak`, `active_days` and `days_known`.
The calendar SHALL use fixed graphical bands independent of the peak.

#### Scenario: Comparing output over time

- **WHEN** activity is available
- **THEN** every surface draws three figures (today, seven local days, all since), peak,
  streak, daily average, active days and a Monday-first calendar with neutral zero and
  graphical bands starting at 1, 250k, 500k, 1M, 2M, 4M and 8M output tokens.
  Phone, tablet and Mac show a numeric key and a separate wrapping day readout.
  Weekly colors use weekly totals. Terminal glyphs retain the relative peak scale.
  Month labels sit above the grid. The ring marks today until a day is selected.
  Weekly bars and cumulative output use the same series. Phone and iPad fit weeks
  to their width, up to 44 on iPad. The Mac reader shows 44 columns.
  `gtmux usage --activity` fits the terminal width and `gtmux usage` adds a summary
  of total, peak and streak. Older servers without activity retain seven-day bars.

#### Scenario: A day is read off the calendar

- **WHEN** the ledger holds 4.1M on Aug 12 (the peak), 3.5M on Sep 8 and Sep 14, and 450k
  today, Tuesday Sep 15
- **THEN** Sep 15 sits in Tuesday's row of the last column, ringed, at graphical level 2; Sep 8 at
  level 5; Wednesday of the last column is an empty slot; and tapping Sep 8 reads
  「9月8日 · 3.5M · claude 3.3M · codex 200k」
