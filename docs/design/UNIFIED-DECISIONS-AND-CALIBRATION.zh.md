# 统一 HQ 决策与调教校准模型

> **状态**：生效设计权威文档
> **英文原版**：[UNIFIED-DECISIONS-AND-CALIBRATION.md](UNIFIED-DECISIONS-AND-CALIBRATION.md)
> **关联权威文档**：[PROACTIVE-HQ.zh.md](PROACTIVE-HQ.zh.md) · [UI-CRAFT.zh.md](UI-CRAFT.zh.md) · [api/contract.md](../../api/contract.md)
> **覆盖面**：`internal/advice`、`internal/hqworkspace`、`internal/hq`、`internal/app`、`internal/server`、Web 工作台、macOS 菜单栏应用与 iPhone/iPad/Android 客户端。

---

## 一、背景动机：消除四处割裂

随着 gtmux 从被动 tmux 雷达演进为主动式个人管家，各端逐渐沉淀出四套彼此割裂、形态相近的“待决策/建议”概念：

1. **窗格级 `waiting` / 等待输入**：coding agent 正在卡住等待权限、计划或提问选项。
2. **态势板 A 区（`Waiting on your decision` / `待你处理`）**：`notes/board.md` 里手工记录的升级事项。
3. **主动提案托盘（`Proposals` / `主动建议`）**：`proposals.jsonl` 里的非阻塞 L1/L2 建议——此前在 Web 与移动端排在阻塞项**上方**，在 macOS 却排在**下方**。
4. **仅限 CLI 的 `gtmux advice` 台账**：HQ 内部建议记录（`advice.jsonl`），一次性旧建议会长期悬在 `open` 状态（实测残留 40–58 天），且 SilentEvo 自校准状态在任何图形界面都不可见、也无法由用户调节。

用户不该为了弄清“现在谁卡着等我”或“怎么让 HQ 别总提醒我清理 worktree”，去理解底层四种数据源（tmux hook、`board.md`、`proposals.jsonl`、`advice.jsonl`）。本设计将这四块割裂体验收敛为**三个干净、正交的用户概念**，配以全端一致的排序规则和单向反馈闭环。

---

## 二、三概念心智模型

终端 CLI、macOS 工作台、Web HQ 中心、iPhone 与 iPad 统一呈现以下三项互不重叠的职责：

| 概念 | 回答用户的核心问题 | 内容与边界规则 |
|---|---|---|
| **1. 待你拍板（Decisions）** | “现在有哪些事需要我做决定？” | 统一决策收件箱，严格按紧急度分层：**第一层「阻塞待决（Blocking）」** 永远置顶，**第二层「HQ 建议（HQ Suggestions）」** 紧随其后；底层 `advice` 编号不再作为独立待办暴露。 |
| **2. 态势板（Situation Board）** | “全局舰队现在运行得怎样？” | 全局运行快照（舰队健康度、活跃事项、主机资源、交接日志），同时保留 `notes/board.md` 中的升级事项并支持一键带入 HQ 对话框回复。 |
| **3. 知识与调教（Knowledge & HQ Calibration）** | “HQ 该记住什么，以及主动程度如何调节？” | 同一知识入口下的两个并列子视图：**知识库（Knowledge Base）** 存长期复用规则与偏好；**HQ 调教（HQ Calibration）** 展示近 30 天判断成绩单、分类主动度覆盖、漏报上报与反馈一键转存知识库。 |

### 两层决策排序规则

- **第一层——阻塞待决（Blocking）**：缺少用户裁决就无法继续推进的工作（未填写 `answer_id` 的 `Matter.UserInput`）。在 Web、macOS、iPhone 与 iPad 的视觉与 DOM/无障碍顺序中，**始终严格排在 HQ 建议之上**。
- **第二层——HQ 建议（HQ Suggestions）**：非阻塞主动 `Proposal` 卡片，按可预防伤害等级降序（`high` > `medium`/未设 > `low`）、新创建优先排列。支持一键**批准**、**稍后**、**忽略**（附内联可选短原因输入，不阻塞单次点击直接忽略）以及**以后自动允许**（严格限定可逆 `L1`/`L2` 提案）。

---

## 三、单向数据闭环与过期建议自动清理

数据严格单向流动，避免长期知识反向污染瞬时待办队列：

```mermaid
flowchart LR
    D["1. 待你拍板\n（阻塞待决 + HQ 建议）"] -->|"批准 / 忽略（附原因）/\n以后自动 / 过期 / 漏报"| C["2. 校准台账\n（advice.jsonl + 覆盖配置）"]
    C -->|"以后自动 / 忽略原因 /\n一键存入知识库 / distill"| K["3. 知识库\n（Kind: preference / corrections）"]
    K -.->|"下次提案与派活前\n由 HQ 检索参考"| D
```

### 7 天过期待定建议自动归档（`advice.ExpireStale`）

通过 `gtmux advice` 单独记录（未绑定限时 Proposal）的建议在时过境迁后，此前会无限期停留在 `open` 状态，虚增待定计数。

- **默认窗口**：`advice.DefaultAdviceTTLSec = 7 * 86400`（7 天）。
- **执行机制**：`advice.ExpireStale(now, ttlSec)` 在 `.advice.lock` 锁内原子扫描 `at <= now - ttlSec` 的 `open` 记录，追加写入 `op:"mark", outcome:"moot", words:"auto-expired after <N>d"`。重复执行完全幂等；`moot` 不计入采纳率分母。
- **触发路径**：
  - HQ 到期自检（`internal/hq/selfcheck.go`）时自动执行。
  - 读取校准快照（`GET /api/hq/calibration` 与 `gtmux hq calibration status`）时顺带执行，并在有归档时通过 `expired_stale` 返回条数。
  - 手动按需执行：`gtmux advice --expire-stale [--days 7] [--json]`。

### 提案过期回写同步

当 `Proposal` 超时变为 `expired` 且其关联的 `advice_id` 仍处于 `open` 时，`reconcileExpiredProposalAdvice`（`internal/app/hq_proactive.go`）会在读取提案或校准快照时自动将该建议标为 `moot`（`words: "proposal expired"`），避免在 `advice.jsonl` 中遗留孤儿 `open` 条目。

### 提案动作与忽略原因回流

- `approve` → 将关联建议标为 `taken`。
- `always`（仅限可逆 `L1`/`L2`）→ 将关联建议标为 `taken`，并在 `internal/knowledge` 写入 `KindPreference` 条目（标签含 `autonomy`、类别与可选项目名）。
- `dismiss` → 将关联建议标为 `declined`，并把用户填写的可选 `reason` 写入 `advice.words`；若 `reason` 非空，同时向 `corrections` 投递候选（`knowledge.KnowledgeCapture`），并在校准页的 `recent_feedback` 列表中展示，支持一键投递知识库候选（`taken` 进 `best-practices`，`declined`/`omission` 进 `corrections`）供 HQ 蒸馏沉淀为长期规则。

---

## 四、用户校准覆盖、漏报上报与 SilentEvo 协同

### 存储与无环包归属

用户按类别设置的覆盖配置保存在 `<HQHome>/calibration-overrides.json`（权限 `0600`，在 `.advice.lock` 下原子写入），由叶子包 `internal/advice/overrides.go` 独占管理。因为 `internal/advice` 位于 `internal/state` 之上、所有业务包之下，`StatsByAboutAt`、`CalibrationSummaryExtended`、`gtmux advice --tally`、`distillSensor`、`selfCheckSensor`、`gtmux hq calibration` 以及 HTTP `/api/hq/calibration*` 共享完全一致的生效口径，绝不引入循环依赖。

### 覆盖模式与生效状态解析

每个类别支持三种规范化模式（`NormalizeOverrideMode`）：

| 模式 | 可接受别名 | 是否落盘 | 对 `AboutStats` 的作用 | `effectiveMode` |
|---|---|---|---|---|
| `auto` | `""`、`"default"` | 删除覆盖项 | 完全交由 SilentEvo 双窗口伤害加权校准决定 | `normal` \| `throttled` \| `l3_ready` |
| `normal` | `"active"` | 写入 `"normal"` | 强制保持提醒：清零 `shouldThrottle = false`（即使采纳率低于自动降频阈值） | `normal` |
| `quiet` | `"mute"`、`"muted"` | 写入 `"quiet"` | 强制静音降噪：置 `shouldThrottle = true` 且 `eligibleForL3 = false` | `quiet` |

在各端界面中，这三档展示为 **自动（Auto）** / **保持提醒（Active）** / **静音（Quiet）**。

### 与 SilentEvo 双窗口伤害加权校准的协同

当类别处于 `auto` 模式时，SilentEvo 自动校准（见 [PROACTIVE-HQ.zh.md 第三/五节](PROACTIVE-HQ.zh.md)）作为基线生效：

- **可预防伤害权重**：`low = 1`、`medium = 3`（默认）、`high = 10`。
- **短长双窗口防抖门控**：对比 7 天短窗与长窗，方向冲突时置 `holdState: "hold"`（`short-long-disagree`），避免策略来回震荡。
- **自动降频与 L3 升档条件**：普通类别有效样本 `>= 5` 且 `< 30%` 触发降频（高影响类别需 `>= 8` 且 `< 20%`）；有效样本 `>= 5`、采纳率 `>= 85%` 且无近期漏报标记 `eligibleForL3 = true`（`effectiveMode: "l3_ready"`）。
- **用户覆盖优先级**：`ApplyOverrides` 在 `StatsByAboutAt` 结果之上叠加用户显式设定：
  - `quiet` 立即抑制该类提醒（`shouldThrottle = true`、`eligibleForL3 = false`、`throttleRecovered = false`、`holdState = "hold"`、`holdReason = "user-override"`、`effectiveMode = "quiet"`），零样本时同样生效；用户显式静音的类别不进入 SilentEvo 静默抽检（`SelectSilentSpotChecks`），也不会在蒸馏提示中再触发自动降频告警。
  - `normal` 立即保持提醒（`shouldThrottle = false`、`eligibleForL3 = false`、`throttleRecovered = false`、`holdState = "hold"`、`holdReason = "user-override"`、`effectiveMode = "normal"`），覆盖低采纳率自动降频，同时保留历史统计便于审阅。
  - 即使尚无近期样本，已覆盖的类别也会出现在结果中（`holdReason: "user-override"`）；四大标准主动类别（`neglect`、`momentum`、`hygiene`、`autonomy_upgrade`）始终由 `BuildCalibrationSnapshot` 补全展示，方便用户在样本攒够前直接调节。

### 漏报上报（`POST /api/hq/calibration/omission`）

用户可在任意图形界面（或 CLI `gtmux hq calibration omission`）直接记录 HQ 漏掉的提醒。写入操作会在 `advice.jsonl` 原子追加 `omission` 记录（默认 `about: "general"`、`harm: "medium"`），记入 `gtmux:audit:hq-calibration` 审计流，并即时驱动 SilentEvo 的选择性标签恢复机制：

- 在 `auto` 模式下，核实漏报自动解除该类降频（`throttleRecovered = true`）并阻断过早 L3 升档。
- 若用户已显式将该类设为 `quiet`，系统仍尊重用户覆盖，直至用户切回 `auto` 或 `normal`。

---

## 五、跨端接口契约与界面一致性

### CLI 命令

- `gtmux hq calibration [status] [--json]`：查看近 30 天成绩单、各类 `effectiveMode`、采纳率与用户覆盖（读取前先同步过期提案并清理超过 7 天的过期待定建议）。
- `gtmux hq calibration override --about <类别> --mode auto|normal|quiet [--reason "..."] [--json]`：设置或清除分类覆盖，并写 `gtmux:audit:hq-calibration`。
- `gtmux hq calibration omission --what "..." [--about <类别>] [--harm low|medium|high] [--why "..."] [--json]`：上报漏报并返回 `{ "id", "snapshot" }`。
- `gtmux advice --expire-stale [--days 7] [--json]`：将超过 `N` 天的未决建议自动标为 `moot`。
- `gtmux advice --tally [--since 30d|12h|all] [--json]`：叠加用户覆盖并标出 `用户静音` / `用户强制提醒`。

### HTTP 路由与工作台总览

所有校准路由均为 **owner 专属**（主令牌或完整配对设备可访问；访客链接返回 `403`，权限组为 `hq`）：

- `GET /api/hq/workspace`：`overview.decisions` 新增 `{ "blocking_count", "suggestions_count", "total_count" }`（`blocking_count` 统计全部未决阻塞事项，不受 3 条预览切片上限限制；`suggestions_count == len(proposals)`）。
- `GET /api/hq/calibration`：返回 `CalibrationSnapshot`（`window_days`、`tally`、`categories`、`recent_feedback`、可选 `overrides` 与 `expired_stale`）。
- `POST /api/hq/calibration/override`：接收 `{ "about", "mode", "reason?" }`，返回刷新后的 `CalibrationSnapshot`。
- `POST /api/hq/calibration/omission`：接收 `{ "what", "about?", "harm?", "why?" }`，返回 `{ "id", "snapshot" }`。

完整请求/响应结构与错误码见 [api/contract.md](../../api/contract.md)。

### 全端一致性矩阵

| 端侧 | 统一决策排序 | 忽略附简短原因 | HQ 调教面板 |
|---|---|---|---|
| **终端 CLI** | `gtmux hq workspace list --overview --json`（`overview.decisions`）与 `gtmux hq proposals list` | `gtmux hq proposals act --action dismiss --reason "..."` | `gtmux hq calibration [status\|override\|omission]` |
| **Web HQ 中心** | 事项页签内**阻塞待决**置顶、**HQ 建议**紧随其后；态势板 A 区保留 `board.md` 升级事项并支持一键带入回复 | 忽略操作提供内联可选短原因输入 | **知识库**页签内分段切换：**知识库 \| HQ 调教**（成绩单、`自动 / 保持提醒 / 静音`、内联漏报表单、反馈一键投递知识库候选） |
| **macOS 工作台** | `HQWorkspaceOverview` 严格将**阻塞待决**置于**HQ 建议**之上 | 忽略操作提供内联可选短原因输入 | `HQKnowledgeView` 分段切换：**知识库 \| HQ 调教**（由 `gtmux hq calibration` 驱动） |
| **iPhone 与 iPad** | `HQOverview` 严格将**阻塞待决**置于**HQ 建议**之上（iPad 宽屏使用受限阅读列） | 忽略操作提供内联可选短原因输入 | `KnowledgeSheet` 分段切换：**知识库 \| HQ 调教**（由 `/api/hq/calibration*` 驱动） |

所有图形端调教界面严格遵循 [UI-CRAFT.zh.md](UI-CRAFT.zh.md)：4px 间距基准、分割线上下对称留白、桌面阅读列宽上限 `<= 960px`、`>= 14px` 描边图标与明确的悬停/聚焦/激活态反馈。
