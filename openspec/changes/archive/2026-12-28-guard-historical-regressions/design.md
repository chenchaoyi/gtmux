## Context
Published fixes span multiple languages, migrations and CI changes. A commit can include several changes or none to executable code.

## Decisions
Prefer native type checks and targeted lints. Use the first parent for merged change boundaries. Keep historical reversal detection distinct from semantic coverage. Scan candidate changes against prior repairs only. Never execute a historical checkout. Report misses and negative controls, with no implied pass for untested behavior.

## Risks
Historical examples can overfit. Measure repeat patterns separately from general rules. Reject incomplete history and show the source of a finding so reviewers can investigate it.
