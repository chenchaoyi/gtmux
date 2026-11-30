## ADDED Requirements

### Requirement: LOCAL.md landing replaces superseded ancestor sections in place
When landing an `hq`-audience entry whose `supersede` created a new ID, `carryIntoLocal` MUST walk the ledger's `supersedes` chain to find any existing ancestor marker in `LOCAL.md`. An untouched ledger-reproducible ancestor section MUST be replaced in place by the successor section; a hand-edited or duplicated ancestor section MUST be refused without overwriting operator text.

#### Scenario: Superseded HQ entry replaces its ancestor block in LOCAL.md
- **WHEN** `pitfalls/old-rule` is landed into `LOCAL.md`, then superseded as `pitfalls/new-rule` and landed for `hq`
- **THEN** `LOCAL.md` contains only the `pitfalls/new-rule` section and marker, and no longer contains the `pitfalls/old-rule` section or marker

#### Scenario: Hand-edited superseded ancestor block is refused safely
- **WHEN** `pitfalls/old-rule` in `LOCAL.md` is edited by hand, then superseded as `pitfalls/new-rule` and landed for `hq`
- **THEN** landing returns a conflict error naming `pitfalls/old-rule` and leaves `LOCAL.md` unchanged

### Requirement: Lint and doctor warn when carrier charters exceed size budget
`gtmux knowledge lint` and `gtmux doctor` MUST enforce a 24 KiB soft budget (`CarrierBudgetBytes`) on always-loaded carrier files (`LOCAL.md` and `machine.md`). `lint` MUST emit a `carrier-budget` (`review`) finding for each carrier exceeding the budget, and `gtmux doctor` MUST report `LOCAL.md` size and flag a recommendation when `LOCAL.md` exceeds 24 KiB.

#### Scenario: Oversized LOCAL.md triggers lint finding and doctor warning
- **WHEN** `LOCAL.md` exceeds 24 KiB on disk
- **THEN** `gtmux knowledge lint` includes a `carrier-budget` review finding for `LOCAL.md` and `gtmux doctor` flags the `HQ local charter` row with a recommendation
