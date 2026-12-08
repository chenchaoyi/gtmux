# HQ 工作区存储结构、归档压缩与轻量性能防护

[English](workspace-storage.md)

## 目录结构

每个 HQ 工作区自包含在 `<hq-home>/workspace/` 下（默认 `~/.config/gtmux/hq/workspace/`）：

```text
<hq-home>/workspace/
├── records.json                        # 热态 schema-3 原子快照（纳入自动备份）
├── runtime/                            # 临时轮询游标状态（不纳入自动备份）
│   └── scan-cursor.json                # 目标扫描轮转游标（避免空转重写 records.json）
├── archives/                           # 追加式冷历史归档（不纳入 15 分钟自动核心备份）
│   ├── manifest.json                   # 压缩摘要与分片清单
│   ├── changes/
│   │   └── YYYY-MM.jsonl               # 按 UTC 月份分片的 Change 审计记录
│   ├── reconciliations/
│   │   └── YYYY-MM.jsonl               # 按 UTC 月份分片的已终态 Reconciliation 记录
│   └── assessments/
│       └── YYYY-MM.jsonl               # 按 UTC 月份分片的已终态 AssessmentReceipt 记录
└── .lock / .delivery-lock / .goal-drive-lock / .goal-check
```

### 职责与备份边界

| 路径 | 职责 | 写入方式 | HQ 自动核心备份 (`automatic-v1`) |
|---|---|---|---|
| `workspace/records.json` | 热态工作集（`matters`、`messages`、`intent_attempts`、`observation_cursors`、活跃与近期 `reconciliations`/`assessments` 与近期 `changes`） | 临时文件 + `fsync` + 原子 `rename` | **纳入保护**（64 MiB 上限，恢复预检校验） |
| `workspace/runtime/` | 可丢弃的轮询游标（`scan-cursor.json`） | 临时文件 + 原子 `rename` | **排除** |
| `workspace/archives/` | 按 UTC `YYYY-MM` 分片的结构化冷审计历史 | 追加式 JSONL + 原子更新 `manifest.json` | **排除**（保持 15 分钟自动备份小巧且远低于 128 MiB 恢复上限） |

## 核心机制

### 1. 基于 `stat` 校验的进程内读缓存

`hqworkspace.Store` 按规范化工作区目录维护进程内缓存，并通过 `records.json` 的 `(os.SameFile, size, mtime_ns)` 校验一致性：

- `HasPendingMessages()` 先执行一次 `os.Stat(records.json)`；文件未变时直接返回缓存结果，**0 次磁盘读取、0 次 JSON 反序列化、0 次堆分配**。
- `Store.write()` 在原子 `rename` 后立即失效缓存；当序列化体积加上待投递消息的最坏恢复增量远低于 `MaxSnapshotBytes`（64 MiB）时，跳过冗余的第二次全量 JSON 编码。

### 2. 消除空闲空转重写

- **`ScanGoals`**：从 `runtime/scan-cursor.json` 读取轮转游标（兼容回退 `d.GoalScanAfter`），先使用 O(1) matter 索引只读预检当前批次；若无任何 matter 需要变更，仅更新极小的 `runtime/scan-cursor.json`，不再重写 `records.json` 或写入 `goal-scan` 噪声记录。
- **空事件检查点节流**：当 `events.jsonl` 仅推进无关常规日志且无工作区观察记录或序列缺口时，`ingestWorkspaceObservations` 推迟提交空 `observation-checkpoint` 事务，直到出现真实观察、缺口、累计跳过 400 条事件或满 15 分钟才落盘。

### 3. 先归档后裁剪的压缩机制（Archive-Before-Prune）

`Store.Compact(now, policy)`（CLI：`gtmux hq workspace compact [--json]`；后台：`serve` 慢周期每 6 小时自动执行，或在 `records.json >= 8 MiB` 时按 10 分钟冷却立即触发）：

1. **受保护数据（绝不裁剪）**：
   - 全部 `matters`、`messages`、`intent_attempts`、`observation_cursors`；
   - 全部非终态 `reconciliations`（`pending`、`leased`、`deferred`、`conflict`）；
   - 未关闭 matter 当前的 `goal-followup`、`responsibility`/`drive` 以及被 `intent_attempts` 引用的 relay 观察记录（`relay-*`、`inbox:*`、`fetched:*`、`attribution:*`）；
   - 最近 24 小时内的记录，以及仍被热态 `reconciliation` 引用的 `assessment`；
   - 最近的热态 `changes` 尾部（至少保留 500 条，7 天内最多保留 2,000 条）。
2. **防回灌轻量墓碑（`archived_observations`）**：
   - 凡是裁剪的非单调游标观察 ID（即除 `seq <= observation_cursors["events"]` 的 `event-<seq>` 外的 `relay-*`、`inbox:*`、`fetched:*` 等），压缩时都在 `records.json` 的 `archived_observations` 中保留极轻量的 `id -> archived_at` 墓碑。
   - `recordObservation` 与 `ingestWorkspaceObservations` 均检查 `IsArchivedObservation(id)`，确保磁盘上残留的历史 relay 文件永远不会被当成新的 `pending` 回灌。
3. **崩溃安全顺序**：
   - 在 `.lock` 互斥锁保护下，按 UTC `YYYY-MM` 分组写入并 `fsync` 各个 JSONL 归档分片，随后原子更新并同步 `workspace/archives/manifest.json`；
   - 确认归档落盘后，再从 `Database` 裁剪已归档记录、追加 1 条 `compact` 摘要记录并原子替换 `records.json`。

## 轻量级 CI 性能防回归机制

不依赖容易在 GitHub Actions 共享机器上抖动的墙钟压测，而是在常规 `go test -race` 中直接断言**确定性的操作次数与体积上界**：

- **解码次数预算**：文件未变化时重复调用 `HasPendingMessages()` 的额外 JSON 解码次数必须为 `0`。
- **落盘次数预算**：稳态 `ScanGoals()` 轮询与无观察事件轮询的 `records.json` 重写次数和噪声 `changes` 增量必须为 `0`。
- **体积与备份边界预算**：对数千条历史记录执行 `Compact()` 后，热快照体积必须显著下降、活跃状态与月度 JSONL 归档分片完整可解析，且 HQ 自动备份必须排除 `workspace/runtime/` 与 `workspace/archives/`。
