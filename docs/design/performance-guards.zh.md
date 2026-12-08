# 轻量级 CI 性能防回归机制

[English](performance-guards.md)

## 设计理念

在 GitHub Actions 共享虚拟机上跑墙钟压测（wall-clock benchmark）既重又容易受宿主机抖动干扰，不适合每次发版强制卡点。`gtmux` 采用**确定性、零抖动的操作次数与体积上界断言**，直接运行在常规 `go test -race` 中（总耗时不到 2 秒，无需新增 CI 任务）。

## 防护清单

| 模块 | 防护测试 | 确定性不变量 |
|---|---|---|
| HQ 工作区读缓存 | `TestPerfGuardReadCacheZeroDecodeOnUnchangedFile` | 文件未变时连续 100 次 `HasPendingMessages()` 额外 JSON 解码次数为 **0** |
| HQ 工作区空闲轮询 | `TestPerfGuardScanGoalsZeroRewriteWhenIdle`、`TestPerfGuardEmptyObservationIngestNoRewriteChurn` | 稳态目标扫描与无关常规事件轮询的 `records.json` 重写次数和噪声 `changes` 增量均为 **0** |
| HQ 工作区归档压缩 | `TestPerfGuardCompactionBoundsSnapshotAndPreservesArchives`、`TestAutomaticBackupExcludesWorkspaceRuntimeAndArchives` | 冷历史归档至 `workspace/archives/{changes,reconciliations,assessments}/YYYY-MM.jsonl`，热快照体积显著收缩，且 15 分钟自动备份排除冷归档与临时游标 |
| HQ 自轮换传感器 | `TestPerfGuardSelfRotatePacingGateSkipsProbes` | 处于 `SelfRotateCheckSec` 节流窗口内时，`tmux` / `usage` / `transcript` 探测调用次数为 **0** |
| Server Mode 探测 | `TestPerfGuardCurrentCachesStaticProbesAndDeduplicatesReadback` | 静态 `sw_vers` 与 `pmset` 能力探测每进程最多执行 **1 次**；每次 `Current()` 仅执行 1 次内核读回 |
| Radar 元数据缓存 | `TestPerfGuardRadarMetadataCachesZeroRedundantReads` | 文件未变时 `BuiltinIconPath`、`LoadProfiles`、`gitInfo` 额外文件读取/解析为 **0**，变更后立即失效 |
| Transcript 尾部缓存 | `TestPerfGuardTranscriptStatCachesZeroRedundantReads` | 文件未变时 `AgySessionTitle`、`agyLastMessageError`、`lastMessageTimeInFile`、`codexLastTurnEventIn` 额外读取/解码为 **0** |
| Frame/CPU 状态写入 | `TestPerfGuardFrameAndCPUThrottleUnchangedWrites` | 3 秒节流窗内静态 pane 的 `PaneFrameWorking` 与 `PaneCPUWorking` 额外磁盘读写/截断为 **0**，状态变化时立即落盘 |
| 唤醒证据清理节流 | `TestPerfGuardObserveWakeEvidenceThrottlesEmptyPrune` | 空队列下每 60 秒最多执行 1 次归档清理，避免每 3 秒无意义加锁扫盘 |

## 后续维护约定

新增任何周期性传感器、快周期回调或雷达元数据读取时：
1. 必须将频率门禁放在所有重探测参数求值**之前**；
2. 对文件型元数据使用带容量上限的 `(path, size, mtime_ns)` 缓存；
3. 增加基于确定性计数器的单测（断言稳态下 0 冗余读/写/子进程），而不是依赖墙钟毫秒数。
