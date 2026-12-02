# Tasks: hq-agy-dsh-support

- [x] Seal test design in `docs/test/designs/hq-agy-dsh-support.json` and commit first.
- [x] Export `agentclient.NormalizeFrame` and update `dispatchbridge` (`agentKey`, `readyCommand`, `RotationIO`) for `dsh` launch and rotation.
- [x] Update `internal/hq/hqagent.go`, `internal/hq/hq.go`, and `internal/hq/briefhere.go` for `dsh` launch/picker expansion and briefing `DispatchIO(pane, agentCmd)`.
- [x] Update `internal/hqnudge/` (`native.go`, `hqnudge.go`, `wake_retry.go`, `rotation_brief.go`) and `internal/hqinput/rotation.go` for `dsh` wake identity, frame normalization, native wake delivery, and `dsh`/`agy` rotation handoff windows.
- [x] Update `internal/hq/selfrotate.go`, `internal/hq/rotate_pending.go`, `internal/transcript/transcript.go`, and `internal/app/doctor.go` for `agy` & `dsh` self-rotation, post-reset briefing, and unsupported-agent knock suppression.
- [x] Update `internal/app/hqworkspace_delivery.go` and `internal/app/hqworkspace_reads.go` for live `dsh` HQ workspace resolution and `dsh.HomeID()` scoping.
- [x] Update `internal/hq/playbook/{en,zh}/startup.md`, bump `hqPlaybookVersion` to 74, and update `playbookFingerprints`.
- [x] Write unit tests covering all sealed cases, map selectors in `docs/test/implementations.json`, refresh test design, run `make check` and `./scripts/check-design.sh`, and archive the OpenSpec change.
