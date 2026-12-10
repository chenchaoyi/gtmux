## 1. OpenSpec & Sealed Test Design
- [ ] 1.1 Create and validate `openspec/changes/proactive-hq-runtime-wiring-docs`
- [ ] 1.2 Author, seal, and commit `docs/test/designs/proactive-hq-runtime-wiring-docs.json` before any test code edits

## 2. Live Runtime Wiring (Yield, VoI & Passive Omissions)
- [ ] 2.1 Add `hq.AuditEventYielded` (`gtmux:audit:yielded`), `hq.EnforceCommanderYield`, and `hq.PaneFocusIdle` in `internal/hq/yieldguard.go`, and wire `--l2 [--observed-seq N] [--planned-at N]` into `gtmux send` and `gtmux reap`
- [ ] 2.2 Wire `server.Deps.HQNotifyVoI` (`hq.EvaluateVoI`) into `POST /api/hq/notify` (`internal/server/hq_proactive.go`, `internal/server/server.go`, `internal/app/hq_proactive.go`, `internal/app/serve.go`)
- [ ] 2.3 Add `hq.ExtractSuppressedAlerts` + `passiveOmissionSelfCheckHint` in `internal/hq/silentevo.go`, enrich `hqNotifyAudit` with `harm=<tier>`, and wire into due `selfCheckSensor` passes

## 3. CLI Help & Playbook v85
- [ ] 3.1 Fix `gtmux hq proposals --help` and `gtmux hq notify --help` to exit 0 with clear usage, and add `proposals --help` & `notify --help` to `internal/hq/help.go`
- [ ] 3.2 Update bilingual Playbooks (`workspace.md`, `dispatch.md`, `maintenance.md`, `startup.md`), bump `hqPlaybookVersion` to `85`, and file fingerprint `85`

## 4. Full HQ Documentation, API Contract, OpenSpec & Citation Sync
- [ ] 4.1 Update `docs/design/PROACTIVE-HQ.{md,zh.md}` with status header sync, runtime wiring details, schema fixes, and explicit *SilentEvo* paper citation
- [ ] 4.2 Update `api/contract.md` with all 7 missing `/api/hq/*` routes and updated `/knowledge/act`, `/workspace`, `/board`, `/push/register` contracts
- [ ] 4.3 Sync `docs/guides/hq-supervisor.{md,zh.md}`, `docs/guides/phone-and-web.{md,zh.md}`, `docs/cli.{md,zh.md}`, `docs/knowledge.{md,zh.md}`, and `AGENTS.md`

## 5. Verification, Archive & Merge
- [ ] 5.1 Add unit tests (`PHRW-001`–`PHRW-004`), archive OpenSpec, refresh test registry, verify all local checks & PR history, and merge after green CI
