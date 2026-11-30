# Proposal: LOCAL.md Supersede Sync and Carrier Size Budget Guardrails

## Why
When an HQ knowledge entry landed in `LOCAL.md` is superseded with a new title (generating a new ID), `carryIntoLocal()` previously only searched for the new ID's marker and appended a duplicate section while leaving the superseded section orphaned in `LOCAL.md`. Combined with the absence of any size guardrail in `gtmux knowledge lint` or `gtmux doctor`, `LOCAL.md` silently grew past 100 KiB and inflated every HQ turn's context window.

## What Changes
- Extend `carryIntoLocalWithWriter()` in `internal/knowledge/distribute.go` to walk the `supersedes` chain when the new ID marker is absent: if a single ancestor marker exists and its section matches the ledger-reproducible form, replace that ancestor section in place with the successor section; if the ancestor section was hand-edited or duplicated, refuse with an explicit conflict error rather than overwriting operator text.
- Export `CarrierBudgetBytes` (`24 KiB`) and `CarrierBudgetStatus()` in `internal/knowledge` to inspect `LOCAL.md` and `machine.md` byte/line footprints.
- Emit a `carrier-budget` (`review` severity) finding in `gtmux knowledge lint` whenever `LOCAL.md` or `machine.md` exceeds `CarrierBudgetBytes`.
- Add a `HQ local charter` row to `gtmux doctor` reporting `LOCAL.md` size and flagging a recommendation when it exceeds `CarrierBudgetBytes`.

## Surfaces
- **terminal**: `gtmux knowledge land` replaces superseded ancestor sections in `LOCAL.md` in place; `gtmux knowledge lint` emits `carrier-budget` review findings above 24 KiB; `gtmux doctor` adds the `HQ local charter` budget check row.
- **menubar**: No UI change; benefits indirectly from cleaner `LOCAL.md` and accurate `doctor` diagnostics.
- **phone**: No UI change; `carry` for `hq` audience runs through the same `carryIntoLocal()` ancestor-replacement path.
- **iPad**: Same as phone.
- **Web**: No UI change.
