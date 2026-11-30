# Design: LOCAL.md Supersede Sync and Carrier Size Budget Guardrails

## 1. Supersede Ancestor Replacement (`internal/knowledge/distribute.go`)
- When `carryIntoLocalWithWriter(op, write)` does not find `<!-- gtmux:knowledge <op.ID> -->` in `LOCAL.md`, it reads `.ledger.jsonl` and walks `op`'s `supersedes` chain (up to 32 hops, cycle-guarded) to collect ancestor IDs in newest-first order.
- For each ancestor ID whose marker `<!-- gtmux:knowledge <ancID> -->` appears in `LOCAL.md`:
  - If the marker appears more than once, refuse (`duplicate LOCAL carrier marker for <ancID>`).
  - Search historical `add`/`supersede` ops for `ancID` (newest-first) for a unique exact match of `localSection(old)`. If found, replace that exact block in place with `localSection(op)` via `write`.
  - If no historical ledger section matches verbatim, refuse (`LOCAL carrier for superseded <ancID> differs from ledger history; compare the user edit before landing`) so operator hand edits are never silently overwritten.
- If no ancestor marker is present in `LOCAL.md`, fall back to the existing append path.

## 2. Carrier Size Budget Guardrails (`internal/knowledge/lint.go`, `internal/app/doctor.go`)
- Define `CarrierBudgetBytes = 24 << 10` (24 KiB) and `CarrierBudgetRow` (`Path`, `Bytes`, `Lines`, `Exists`, `OverBudget`) plus `CarrierBudgetStatus()` for `LocalPath()` and `MachinePath()`.
- `Lint(now)` inspects `LocalPath()` and `MachinePath()` on disk (included in `lintCache` stamp) and emits `carrier-budget` (`Severity: "review"`) for each carrier exceeding `CarrierBudgetBytes`. Pure in-memory `lintWith(ops, now, tools)` remains deterministic and unaffected unless passed carrier sizes via `lintWithCarriers`.
- `gtmux doctor` (`hqSection`) adds `localCharterRow()` reporting `LOCAL.md` byte/line footprint (`stOK` within 24 KiB, `stRec` above 24 KiB with guidance to prune superseded sections back to KB, `stInfo` when absent).
