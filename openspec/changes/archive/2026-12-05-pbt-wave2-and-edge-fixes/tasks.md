# Tasks

- [x] Seal Wave 2 PBT & edge-fix design (`docs/test/designs/pbt-wave2.json`) and update bilingual `docs/test/PBT.md` / `PBT.zh.md`
- [x] Fix `stripBoxChrome` continuation-row prompt stripping (`internal/dispatch/region.go`) and tighten `PBT-001`
- [x] Fix `IsStartupGate` / `IsStartupPicker` boxed-composer isolation (`internal/prompt/prompt.go`) and tighten `PBT-002`
- [x] Implement `PBT-011` (`internal/hqnudge/pbt_test.go`) wake queue & recovery state machine
- [x] Implement `PBT-012` (`internal/hqwake/pbt_test.go`) watermark monotonicity & skip-ahead state machine
- [x] Implement `PBT-013` (`internal/server/share_pbt_test.go`) share permission lattice & epoch state machine
- [x] Implement `PBT-014` (`internal/usage/pbt_test.go`) incremental vs full-read algebraic conservation property
- [x] Update `Makefile` (`test-pbt` / `test-pbt-deep`), map selectors in `docs/test/implementations.json`, refresh `docs/test/*`, archive OpenSpec change, and verify full gates
