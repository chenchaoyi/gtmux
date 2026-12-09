## Tasks

- [ ] 1. Write canonical bilingual architecture docs (`docs/design/PROACTIVE-HQ.md` and `docs/design/PROACTIVE-HQ.zh.md`)
- [ ] 2. Seal and commit test design `docs/test/designs/proactive-hq-foundation.json`
- [ ] 3. Implement KB `KindPreference`, HQ decision-time consult actions (`communicate`/`prioritize`/`propose`/`escalate`), and 5-surface display labels
- [ ] 4. Implement `internal/advice` per-category stats, `<30%` throttle detection, and overdue open-advice queries
- [ ] 5. Implement machine-enforced `hqSchedule` quiet hours in `internal/hqsurface` and `gtmux quiet status`
- [ ] 6. Implement `stuck·working`, `matter·neglect`, and zero-change-gated `horizon·brief` wake classes, sensors, and CLI docs
- [ ] 7. Implement deterministic `CheckCommanderYield` real-time anti-collision guard (`internal/hq/yieldguard.go`)
- [ ] 8. Upgrade HQ Playbook to v80 (`en/` + `zh/` + fingerprint) teaching the new wake classes, preference consultation, L0–L4 autonomy, and Yield-to-Commander guard
- [ ] 9. Refresh test catalogue, verify PR commit order, archive OpenSpec change, pass `make check` and `./scripts/check-design.sh`, and merge PR
