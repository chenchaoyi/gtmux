# Lightweight CI Performance Regression Guards

[中文](performance-guards.zh.md)

## Design Philosophy

Wall-clock microbenchmarks are noisy on shared GitHub Actions VMs and heavy to gate on every release. Instead, `gtmux` enforces **deterministic, zero-flake operation-count and size-bound invariants** directly inside regular `go test -race` (<2 seconds total runtime, zero extra CI jobs).

## What Each Guard Enforces

| Area | Guard Test(s) | Deterministic Invariant |
|---|---|---|
| HQ Workspace cache | `TestPerfGuardReadCacheZeroDecodeOnUnchangedFile` | 100 unchanged `HasPendingMessages()` calls perform **0** additional JSON decodes |
| HQ Workspace idle scans | `TestPerfGuardScanGoalsZeroRewriteWhenIdle`, `TestPerfGuardEmptyObservationIngestNoRewriteChurn` | Idle goal sweeps and routine-only event ticks perform **0** `records.json` rewrites and append **0** noise `changes` |
| HQ Workspace compaction | `TestPerfGuardCompactionBoundsSnapshotAndPreservesArchives`, `TestAutomaticBackupExcludesWorkspaceRuntimeAndArchives` | Cold history archives into `workspace/archives/{changes,reconciliations,assessments}/YYYY-MM.jsonl`, shrinks `records.json`, and stays excluded from automatic 15-minute HQ backups |
| HQ self-rotate sensor | `TestPerfGuardSelfRotatePacingGateSkipsProbes` | Gated slow ticks inside `SelfRotateCheckSec` run **0** `tmux` / `usage` / `transcript` probes |
| Server Mode probes | `TestPerfGuardCurrentCachesStaticProbesAndDeduplicatesReadback` | Static `sw_vers` and `pmset` capability probes run **at most once per process**; `Current()` invokes sleep readback once instead of twice |
| Radar metadata caches | `TestPerfGuardRadarMetadataCachesZeroRedundantReads` | Unchanged `BuiltinIconPath`, `LoadProfiles`, and `gitInfo` lookups perform **0** redundant file reads/parses and invalidate immediately on file change |
| Transcript tail caches | `TestPerfGuardTranscriptStatCachesZeroRedundantReads` | Unchanged `AgySessionTitle`, `agyLastMessageError`, `lastMessageTimeInFile`, and `codexLastTurnEventIn` perform **0** redundant tail reads/JSON decodes |
| Frame & CPU state I/O | `TestPerfGuardFrameAndCPUThrottleUnchangedWrites` | Unchanged `PaneFrameWorking` and `PaneCPUWorking` polls inside the 3s throttle window perform **0** redundant disk reads/truncates while flushing immediately on transitions |
| Fast-tick wake prune | `TestPerfGuardObserveWakeEvidenceThrottlesEmptyPrune` | Empty accepted-wake queue runs terminal archive pruning at most once per 60s instead of every 3s |
| `dshfeed` idle persistence | `TestPerfGuardDSHFeedZeroRewriteWhenIdle` | Idle `dsh` attachments perform **0** `saveProgress` atomic rewrites when no bytes were appended |
| Remote-client heartbeat & `/api/resource` | `TestPerfGuardHubClientsHeartbeatThrottledAndResourceEndpointOwnerOnly` | Unchanged SSE client roster heartbeats are paced to 5s (while connect/disconnect emit immediately), and owner-only `GET /api/resource` avoids CLI forks |
| Codex readiness & radar gather cache | `TestPerfGuardCodexFrontendReadinessVerifiesBridgePIDOnce`, `TestPerfGuardGatherCachesResumeAndFrontendPerPane` | `CodexFrontendForPaneReadiness` inspects `BridgePID` once, and one radar gather queries `LoadLive` and `CodexFrontendForPane` at most once per pane |
| HQ pane lookup & restore hook pacing | `TestPerfGuardHQPaneThrottlesSeenStampAndSharesCacheScope`, `TestPerfGuardRestoreClosedHookPacedAfterVerification` | `hqpane` throttles `last-seen-hq` writes to ≤1/30s and shares one lookup per slow tick; verified `session-closed` hook checks re-run at most once per 5m |
| Batched native PID liveness | `TestPerfGuardNativeLiveBatchesExactProcessReads` | `native.Live` inspects all live exact-snapshot PIDs in **1** batched `ps` query (**0** when empty) |
| macOS menu bar (`GtmuxBar`) | `PerformanceGuardsTests` (`testSPR012*`) | Reuses **1** ephemeral `URLSession`, serves `/api/agents`, `/api/resource`, and `/api/awake` via local serve with single decode and CLI fallback, suppresses no-op `@Published` churn, pauses resource/server-mode timers on sleep, and paces `awakeTimer` to 2 FPS |

## How to Extend

When adding a new periodic sensor, fast-tick callback, or radar metadata reader:
1. Gate expensive probes **before** evaluating their inputs.
2. Cache file-backed metadata by `(path, size, mtime_ns)` with a bounded map cap.
3. Add a deterministic counter-based test asserting exact call counts (0 redundant reads/writes/subprocesses on steady state) rather than wall-clock milliseconds.
