## ADDED Requirements

### Requirement: Top-of-file mobile delivery rule guard and script scope

`scripts/workflow_guard.py` SHALL verify that `AGENTS.md` declares `mobileapp/scripts/deliver-mobile-package.py` within the top mandatory-workflow header (`<= 80` lines) so harness context truncation cannot omit the local-first / remote-link-fallback rule. `scripts/ci.py` SHALL classify `mobileapp/scripts/deliver-mobile-package.py` and `mobileapp/scripts/deliver_mobile_package_test.py` under `QUALITY_ONLY_SCRIPTS` exercised by `make publisher-test`.

#### Scenario: Mobile delivery handoff rule omitted or buried in AGENTS.md

- **WHEN** `AGENTS.md` omits `deliver-mobile-package.py` or moves it past line 80
- **THEN** `workflow_guard.py` fails closed in the mandatory policy check

#### Scenario: Maintainer mobile handoff script classification

- **WHEN** a change edits only `mobileapp/scripts/deliver-mobile-package.py` and `mobileapp/scripts/deliver_mobile_package_test.py`
- **THEN** `ci.classify` keeps `full=False` and `selected=[]` while `make publisher-test` runs the unit suite in `quality`
