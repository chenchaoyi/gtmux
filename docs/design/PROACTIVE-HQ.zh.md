# Proactive HQ（主动式个人管家）—— 总体架构与分阶段设计权威文档

> **状态**：生效设计权威文档（Phase 1–5 与统一决策调教模型已全部落地）
> **英文原版**：[PROACTIVE-HQ.md](PROACTIVE-HQ.md)
> **关联权威文档**：[UNIFIED-DECISIONS-AND-CALIBRATION.zh.md](UNIFIED-DECISIONS-AND-CALIBRATION.zh.md)
> **覆盖面**：终端 CLI、`gtmux serve` 传感器、`internal/hq`、`internal/knowledge`、`internal/advice`、`internal/hqsurface`、`internal/hqwake`、`internal/hqworkspace`、macOS 菜单栏、iPhone/iPad 与 Web。

---

## 一、核心论点与设计原则

把 HQ 演进为真正的**主动式个人管家 / 参谋长（Chief-of-Staff）**，**绝不是**让 HQ 更频繁地唤醒或更积极地发消息。2024–2026 年的多项学术基准（*ProactiveBench*、*ProAgentBench*、*PROEVENT*）反复证实：前沿大模型存在强烈的**过度行动偏差（Over-Actuation Bias）**，在理应保持沉默的场景中错误打扰率高达 70%+。

真正高水准的主动性满足：

$$\text{主动价值} = \text{零 Token 感知信噪比} \times \text{偏好对齐度} \times \text{打扰时机精度} \times \text{安全推进力}$$

本架构以人机交互决策论（Horvitz 混合主动期望效用 $EU = P(\text{need}) \cdot V(\text{action}) - C(\text{interruption})$；Züger & Fritz *FlowLight* 开发者心流与认知断点；CHI 2025 *Inner Thoughts* 隐式思考与显式发言分离；*Collaborative Gym* 共享工作区；支持时间覆盖与冲突消解的三元记忆架构；以及 Xin Heng, Tote AI, *"SilentEvo: How Proactive Agents Learn What to Check, Keep, and Change"*, 2026 年 11 月）为理论底座，并严格恪守 gtmux 的五条工程红线：

### 不可妥协的工程红线
1. **确定性传感器先于 LLM Token（零变化门控）**：`gtmux serve` 绝不调用 LLM，无实质变化绝不唤醒 HQ；高频巡检全部由单协程确定性 Go 传感器完成。
2. **感知与呈报分离**：全量感知保留在拉取侧（`gtmux events --since-seq`、`gtmux digest`、`hqworkspace`）；何时向人呈报由 HQ 结合偏好、免打扰时段与专注状态裁决。
3. **HQ 职责边界**：HQ 仅通过 `gtmux` 命令、只读 `tmux capture-pane` 和 HQ 自有档案进行协调；具体项目研发（及核心传感器之外的项目探查）始终委派给执行者。
4. **绝不与用户打架（Yield-to-Commander 实时让行 + 草稿保护）**：绝不覆盖未发送草稿（`dispatch.BoxEmpty`），绝不代用户回答其他 Agent 的权限/决策提示；**只要用户在窗口/仓库中刚下了指令或正在操作，任何 L2 自主动作必须立即礼让中止**。
5. **诚实证据与可逆自治**：空闲/`Stop`/排队均不等于目标完成；不可逆或高风险动作永远保留为强制人工门禁（L4）。

---

## 二、总体系统架构

```mermaid
flowchart TB
    subgraph S1["1. 零 Token 确定性感知层 (gtmux serve)"]
        P1["窗格与舰队雷达\n(waiting / stuck·working / crash)"]
        P2["工作台与闭环雷达\n(matter·neglect / GoalHold / advice)"]
        P3["窗格外只读探针\n(Phase 3: 默认本地 git / 可选 gh PR+CI)"]
        P4["在席与节律传感器\n(hqSchedule 静默时段 / Phase 2: HID+tmux 心流)"]
    end

    subgraph S2["2. 时机与效用门控层 (0 Token)"]
        G1["静默时段 + 可打扰性门控\n(零变化门控 / 冷却去重 / 断点批处理)"]
    end

    subgraph S3["3. HQ 认知与偏好决策层"]
        K1["KB 偏好与品味引擎\n(Kind: preference / advice 反馈 / consult)"]
        H1["HQ 参谋长\n(研判忽视事项、推进价值与汇报时机)"]
        Y1["Yield-to-Commander 实时防冲突门禁\n(执行前瞬间核对用户指令/焦点/草稿/新鲜度)"]
        A1["分级自治阶梯 (L0–L4)"]
    end

    subgraph S4["4. 冷静多端呈现与闭环反馈"]
        U0["L0 静默更新\n(board / workspace / KB)"]
        U1["L1 提案托盘 (Phase 2)\n(一键批准 / 延后 / 忽略 / 以后自动)"]
        U2["L2 断点与定时简报\n(horizon·brief 晨间 / 日终 / 回归)"]
        U3["L3 HQ 动态总结手机推送 (Phase 2)\n(由 HQ 提炼值得关注的会话信息，非死模板)"]
    end

    P1 & P2 & P3 --> G1
    P4 --> G1
    G1 -->|"仅跨阈值或到点且有变化时唤醒"| H1
    K1 <-->|"决策前检索偏好 · 事后回流学习"| H1
    H1 --> A1
    A1 -->|"L2 自主动作"| Y1
    Y1 -->|"核验通过"| U0 & U2
    Y1 -.->|"检测到用户已介入 → 立即礼让中止"| U0
    A1 --> U0 & U1 & U2 & U3
    U1 & U2 & U3 -->|"采纳 / 拒绝 / 延后信号回流"| K1
```

---

## 三、四大核心支柱详细设计

### 支柱一：KB 原生偏好与品味引擎（Preference & Taste Engine）

不引入独立黑盒记忆服务，直接基于现有 `internal/knowledge`（本地、零 cgo、追加日志、人类可审计、支持 `dream` 复审）构建：

- **一等类型 `KindPreference = "preference"`**（`internal/knowledge/axes.go`）：与 `facts`、`howto`、`pitfalls`、`judgment`、`decisions` 并列；在 CLI、macOS、移动端与 Web 统一展示为「用户偏好 / User preference」。
- **五大偏好子域**（通过标签/结构化卡片表达）：
  1. `communication`：汇报详略、格式偏好（如表格优先、先结论后依据）、提问风格。
  2. `priority`：项目与仓库权重（哪些值得立即打断，哪些归入日终汇总）。
  3. `autonomy`：按仓库与动作类别细分的自治偏好（L0–L4 覆盖规则）。
  4. `rhythm`：工作时段、简报节律、免打扰容忍度。
  5. `workflow`：模型/档位偏好、PR/测试/审查习惯。
- **决策前按动作检索（`internal/knowledge/consult.go`）**：
  - 新增 4 个 HQ 专属检索动作：`communicate`、`prioritize`、`propose`、`escalate`。
  - `KindPreference` 条目对 `role == "hq"` 直接可检索，默认不混入普通 worker 的派发回显（除非显式标记 `machine`/`repo` 受众）。
- **`internal/advice` 采纳率反馈、双窗口防抖与漏报自恢复**：
  - `advice.StatsByAboutAt(live, now, since)`（及 `StatsByAbout`）按主题统计 `Given / Taken / Declined / Moot / Open / Omissions`、可预防伤害权重（`low=1`、`medium=3`、`high=10`）以及 7 天短窗与长窗采纳率。
  - **采纳率熔断、双窗口防抖门控与漏报恢复**：普通类别有效样本 `>= 5` 且采纳率 `< 30%` 标记 `ShouldThrottle = true`（高影响类别需 `>= 8` 且 `< 20%` 才降频）；有效样本 `>= 5`、采纳率 `>= 85%` 且无近期漏报标记 `EligibleForL3 = true`（仅发起显式 `autonomy_upgrade` 提案，绝不静默升档）。当短长窗口方向不一致时输出 `HoldState = "hold"`（`short-long-disagree`）避免策略抖动；一旦记录核实漏报（`gtmux advice --omission` 或 `POST /api/hq/calibration/omission`），自动解除降频（`ThrottleRecovered = true`）并阻断 L3 升档，打破 Selective Labels 永久失明。
  - **7 天过期建议自动清理与用户校准覆盖**：`advice.ExpireStale`（默认 7 天窗口，在到期自检、校准读取与 `gtmux advice --expire-stale` 时触发）会将过期的未决独立建议标为 `moot`，已过期提案也会同步回写关联 `advice_id` 为 `moot`。用户可通过 `gtmux hq calibration [status|override|omission]` 或 owner 专属 `/api/hq/calibration*` 接口查看近 30 天成绩单并覆盖任意类别主动度（`auto` / `normal` / `quiet`，保存在 `<HQHome>/calibration-overrides.json`）：`normal` 强制保持提醒、`quiet` 强制静音（`shouldThrottle = true`、`eligibleForL3 = false`）。详见 [UNIFIED-DECISIONS-AND-CALIBRATION.zh.md](UNIFIED-DECISIONS-AND-CALIBRATION.zh.md)。
  - Phase 4 已扩展 `internal/mine`，从只挖负面纠错扩展至挖掘正向批准（`KindApproval`）、高频关注仓库热度（`TopProjects`），并在 `knowledge dream` 中完成同范围重叠与 >90 天未命中的偏好漂移时间覆盖。

### 支柱二：沉浸感知、节律调度与 HQ 动态总结推送

- **机器强制的免打扰时段与简报节律（`internal/hqsurface/config.go`，Phase 1）**：
  - 在 `~/.config/gtmux/config.json` 中支持 `hqSchedule`：
    ```json
    {
      "hqSchedule": {
        "quietStart": "23:00",
        "quietEnd": "08:30",
        "morningBrief": "09:30",
        "eodBrief": "18:30",
        "weekendQuiet": false
      }
    }
    ```
  - `ResolveThresholdAt(now)` 在静默时段内（支持跨午夜如 `23:00`–`08:30` 与周末静默）程序级强制将呈现阈值抬升至 `SurfaceCritical`，彻底解决 `LOCAL.md` 纯文本规则无法静音桌面/手机的痛点；手动 `gtmux quiet on` 与环境变量保持最高覆盖权，感知层严重降级永不被静音。
- **在席与认知断点感知（Phase 2）**：
  - 结合 macOS HID 空闲时间与 tmux 输入活跃度，零成本估算 `DeepFocus`（深度心流，拦截非紧急打扰）、`Breakpoint`（切窗口/任务结束/离席 20–30 分钟回归桌面——最佳呈现窗口）、`Available` 与 `Away`（离席 > 5 分钟/锁屏）。
- **HQ 动态总结手机推送（Phase 2）**：
  - 区别于死板预定义模板（如 `"Worker X waiting"`），为 HQ 提供受控推送能力（`gtmux hq notify` → `channel: "hq-highlight"`）：
    - **动态内容**：由 HQ 亲自用 1–2 句话提炼**此刻为什么值得你关注某个会话/事项**（核心进展、风险、或关键分叉），附带深链直达对应会话或工作台事项。
    - **硬门控**：严格受静默时段、`deep_focus` 抑制、可选 `--away-only`（默认 `false`）、VoI 聚焦跳过（`EvaluateVoI` 在用户正聚焦目标窗格 `<60s` 时跳过非紧急推送且不消耗小时配额）、每小时频控（默认 `3/h`，且对 `low` 影响预留最后一个槽位 `harm-budget-reserved`）与同事项去重（`2h`）约束，确保每条推送都高价值、不扰人。

### 支柱三：忽视发现与盲区雷达（Neglect & Blind-Spot Radar）

全部巡检运行在 `gtmux serve` 单协程慢滴答中，零 LLM Token，严格执行零变化门控：

1. **陈旧事项与延期审计唤醒（`matter·neglect`，Phase 1 — `internal/hq/matterwatch.go`）**：
   - 定期扫描 `hqworkspace` 未结事项的 `Health == "stale"`（24h/48h 无进展）与 `ClosureAudit == true`（延期 ≥2 次或 ≥7 天）。
   - 合并为单条 `matter·neglect` 唤醒（每事项 24h 去重冷却），让原本只在 UI 静默显示的徽章真正变成主动跟进。
2. **「假忙碌 / 空转」Worker 检测器（`stuck·working`，Phase 1 — `internal/hq/spinwatch.go`）**：
   - 补齐 `stuck·waiting` 只盯等待态的盲区：当非 HQ 窗格连续处于 `working` 超过阈值（默认 25 分钟）且未完成回合或切换状态时，每回合触发一次 `stuck·working`，让 HQ 及时介入核查（如升级 `deep` 档位或拆任务），避免白烧上下文。
3. **定时地平线简报触发器（`horizon·brief`，Phase 1 — `internal/hq/horizon.go`）**：
   - 在配置的 `morningBrief` / `eodBrief` 时点触发，**严格零变化门控**：若当前没有任何陈旧事项、等待/空转窗格、超时建议或未读变化，则 100% 静默跳过（零 Token），静默时段内自动抑制。
4. **窗格外只读仓库与 PR/CI 探针（Phase 3）**：
   - **本地 Git 卫生（默认开启，扫描活跃非 HQ tmux 窗格所在仓库）**：单飞、只读、默认 20 分钟节律（`hqProactive.gitIntervalMinutes`），识别脏 worktree（含用户直连非 `spawn` 创建的）、超过 `24h` 未推送提交（`gitUnpushedHours`）、可安全回收的已合并 worktree，以及**双窗格同时编辑同一仓库同一分支的冲突**。
   - **开放 PR / CI 缓存探针（当本机已登录 `gh` 且显式配置 `hqProactive.prWatch: true`）**：发现 CI 已全绿超过 1 小时仍未合并的 PR、CI 失败但原 worker 已退出的 PR、以及无人跟进的 `CHANGES_REQUESTED` 评审。
   - **事件条件驱动的 `GoalHold`（Phase 3）**：将 `GoalHold` 从哑定时轮询升级为确定性条件监听（`on_pane_done`、`on_pr_ci`、`on_user_return`、`on_resource_ok`）。

### 支柱四：分级自治（L0–L4）、主动提案与实时防冲突让行协议

#### 五级自治阶梯
| 等级 | 模式 | 适用场景与约束 |
|---|---|---|
| **L0** | 仅静默记录 | 更新态势板 / 工作台 / KB，不打扰用户。 |
| **L1** | 准备并提议 | 先完成只读核查，生成结构化 Proposal 卡片等用户一键确认。 |
| **L2** | 可逆执行并告知（允许直接启用） | 清理干净且已合并的 worktree、派发只读代码审查/状态探查、瞬时崩溃重试 1 次、关闭无关 CLI 问卷。**所有 L2 动作执行前必须通过 Yield-to-Commander 实时防冲突门禁。** |
| **L3** | 信任晋升常驻授权 | 经用户显式点击「以后自动执行」，或连续多次采纳后经用户确认升级至特定 `(action, project)` 的常驻自动策略。 |
| **L4** | 强制人工红线（永不自动） | 线上发布/商店提交、`git push --force`、删除未合并代码、代答其他 Agent 的权限/凭据弹窗、放宽安全/访问策略。 |

#### Yield-to-Commander 实时防冲突协议（`internal/hq/yieldguard.go`，Phase 1 起生效）
既然直接开放 L2，就必须用**程序级硬门禁**杜绝「用户刚在窗口下达了指令，HQ 没看见也同时动手，互相打架」的问题。所有 L2 自主动作在真正派发/执行前的一瞬间，必须同步通过 `CheckCommanderYield` 校验：

1. **决策新鲜度 TTL 围栏**：每个 L2 计划绑定 `PlannedAt` 与 `ObservedSeq`；若 `Now - PlannedAt > MaxAgeSec`（默认 `30s`），计划即作废 → **中止并重感知（`plan-stale`）**。
2. **事件流用户指令围栏**：实时扫描追加事件日志，若目标窗格或会话在 `seq > ObservedSeq` 之后出现了任何用户指令（`origin == "instruction"` 或 `UserPromptSubmit`）→ **立即礼让中止（`user-instruction-after-plan`）**。
3. **实时窗格态与草稿门禁**：
   - 目标窗格当前处于 `working` 或 `waiting` → **立即礼让中止（`pane-busy`）**。
   - 目标窗格存在未发送草稿或输入框状态不明（`dispatch.BoxEmpty` 未通过）→ **立即礼让中止（`draft-or-unclear-composer`）**。
   - 检测到用户当前正聚焦在目标窗格（或同一仓库/worktree 的活跃窗格）且处于近期活跃窗口内 → **立即礼让中止（`active-user-focus`）**。
4. **仓库/分支动作锁（Phase 2/3）**：按 `(repo_root, branch, action_kind)` 加单飞锁，避免相邻慢滴答或并发子任务在同一 worktree/PR 上竞争。

一旦触发礼让，`EnforceCommanderYield`（已通过 `gtmux send --l2` 与 `gtmux reap --l2` 接入运行时）会立即释放动作锁、**零副作用中止**，并追加写入 `gtmux:audit:yielded`（`yielded-to-user`）审计记录，绝不反过来打扰用户。

#### 一等公民「主动提案卡片」与阻塞优先决策层级（Phase 2、Phase 5 与统一模型）
在 CLI（`gtmux hq proposals`）、macOS、移动端与 Web 上，用户决策统一遵循两层优先级结构（`Overview.decisions`：`blocking_count`、`suggestions_count`、`total_count`，详见 [UNIFIED-DECISIONS-AND-CALIBRATION.zh.md](UNIFIED-DECISIONS-AND-CALIBRATION.zh.md)）：
- **第一层——阻塞待决（`Needs Input` / `阻塞待决`）**在视觉与 DOM/无障碍顺序中**始终严格置于第二层——HQ 建议（`Proposals` / `HQ 建议`）之上**。
- 提案字段：`id`、`category`（`neglect | momentum | hygiene | autonomy_upgrade`）、`project`、`matter_id`、`summary`、`why_now`、`evidence_refs`、`proposed_action`、`autonomy_level`、`reversibility`、`harm_tier`（`low | medium | high`，默认等效 `medium`；活跃提案按可预防伤害降序置顶）、`status`、`created_at`、`expires_at`、`decided_at`、`decision_reason`、`defer_until`、`advice_id`。
- 四键闭环：**批准执行** / **延后提醒** / **忽略（支持内联可选短原因）** / **以后同类自动做（仅限 ≤L2 可逆动作）**，结果自动回流 `advice.jsonl`（并在「知识与调教 → HQ 调教」展示）与 KB `kind: preference`，超时过期的提案自动回写关联 `advice_id` 为 `moot`。Web、移动端与 macOS 仅在 `harm_tier == "high"` 时克制展示「高影响 / High impact」标签。

---

## 四、分阶段落地路线与验收指标

| 阶段 | 核心范围 | 当前状态 |
|---|---|---|
| **Phase 1：基础底座** | 中英双语架构权威文档（`PROACTIVE-HQ.{md,zh.md}`）；KB `KindPreference` 与 HQ 检索动作（`communicate`/`prioritize`/`propose`/`escalate`）；`advice` 分主题采纳率与 `<30%` 自动降噪标记；机器强制 `hqSchedule` 静默时段；`stuck·working`、`matter·neglect` 与零变化门控 `horizon·brief` 传感器；`CheckCommanderYield` 实时防冲突门禁；Playbook v80。 | **已落地** |
| **Phase 2：提案闭环、心流断点与 HQ 动态推送** | `Proposal` 一等提案卡片（CLI `gtmux hq proposals` + HTTP `/api/hq/proposals` + macOS/iOS/Web 一键闭环并回流 `advice` 与 KB `RecordPreference`）；无 CGO 的 macOS HID + tmux 心流/断点估算（`DeepFocus`/`Breakpoint`/`Available`/`Away`）；`gtmux hq notify` 实现 HQ 动态总结手机推送（`hq-highlight`，受静默时段、`deep_focus`、小时频控与去重门控）；仓库/分支单飞动作锁并接入 `CheckCommanderYield`；Playbook v81。 | **已落地** |
| **Phase 3：窗格外盲区雷达与条件驱动 Hold** | 默认开启的离线只读本地 `git` 卫生与双窗格同分支冲突探针（`gitwatch.go`，`git·hygiene`）；显式开启的 `gh` PR/CI 缓存探针（`prwatch.go`，`pr·watch`）；事件条件驱动 `GoalHold`（`on_pane_done`、`on_pr_ci`、`on_user_return`、`on_resource_ok` 与空闲零写盘 `EvaluateHoldTriggers`）；Playbook v82。 | **已落地** |
| **Phase 4：隐式品味学习与信任自校准** | `internal/mine` 正向偏好（`KindApproval`）与项目热度（`TopProjects`）挖掘及待蒸馏路由（`best-practices/pref-mined-*`）；`advice.AboutStats.EligibleForL3`（有效样本 ≥5 且采纳率 ≥85%）与 `CalibrationSummary` 接入 `gtmux advice --tally [--json]` 及受零变化门控保护的 `distillSensor` 校准提示；`knowledge dream` 同范围重叠及 >90 天未命中偏好漂移检测；Playbook v83 与 `PBT-027`。 | **已落地** |
| **Phase 5：SilentEvo 自演进校准** | 可预防伤害分级（`low=1`、`medium=3`、`high=10`）贯通 `advice`、按伤害权重优先排序的 `OpenProposals`（Web/Mobile/macOS 高影响提案显示「高影响」标签）与 `EvaluateHQNotifyGate` 小时末槽预留（`harm-budget-reserved`）；静默漏报审计（`gtmux advice --omission`）驱动被降频类别自动恢复（`ThrottleRecovered`）与短长双窗口防抖门控（`StatsByAboutAt`，高影响保守降频底线）；确定性 VoI 评估（`EvaluateVoI`）、按日有界静默抽检（`SelectSilentSpotChecks` 接入到期自检提示）与被动漏报检测（`DetectPassiveOmissions`）；Playbook v84 与 `PBT-030`。 | **已落地** |
| **统一决策与调教校准** | Web/macOS/Mobile/iPad 全端一致的阻塞优先两层决策结构（`Overview.decisions`）与忽略内联短原因；7 天 `advice.ExpireStale` 自动过期与提案过期回写；`<HQHome>/calibration-overrides.json`（`auto`/`normal`/`quiet`）贯通 `StatsByAboutAt`、`distill`、`selfcheck`、`gtmux advice --tally`；`gtmux hq calibration [status\|override\|omission]` 与 owner 专属 `/api/hq/calibration*` 驱动全端「知识库 / HQ 调教」子视图；详见 [UNIFIED-DECISIONS-AND-CALIBRATION.zh.md](UNIFIED-DECISIONS-AND-CALIBRATION.zh.md)。 | **已落地** |

### 核心验收指标
- **建议/提案采纳率**：整体 **≥ 60%**；普通类别有效样本 ≥5 且低于 **30%** 时自动降权熔断（高影响类别需 ≥8 且 <20%，并支持核实漏报自动恢复）。
- **深度心流期误打扰率**：非 L3 紧急事件 **→ 0%**（由 `deep_focus` 门控与 `EvaluateVoI` 聚焦跳过双重兜底）。
- **L2 人机冲突率**：**0 次**与用户同时在同一窗口/仓库打架（通过 `gtmux:audit:yielded` / `yielded-to-user` 拦截记录与用户纠正数跟踪）。
- **零变化静默纪律**：无新事项/无漂移时 `horizon·brief`、`matter·neglect`、`distillSensor` 与 `selfCheckSensor` **100% 静默跳过**。

---

## 五、参考论文与理论溯源

Phase 5 的自演进校准机制直接借鉴并适配了以下论文的核心决策论思想：

- **Xin Heng (Tote AI), *"SilentEvo: How Proactive Agents Learn What to Check, Keep, and Change"*, 2026 年 11 月。**
  - **选择性标签偏差（Selective Labels）与静默漏报审计**：针对被降频类别不再产生新反馈导致的永久失明，引入核实漏报记录（`gtmux advice --omission`、`ThrottleRecovered` 自动解除降频）、按日有界静默后台抽检（`SelectSilentSpotChecks` 挂载于到期 `selfCheckSensor`）以及零打扰被动漏报检测（`ExtractSuppressedAlerts` + `DetectPassiveOmissions`）。
  - **可预防伤害加权（$h_i = L(\text{let go}) - L(\text{act})$）**：用 `low=1` / `medium=3` / `high=10` 取代平权计数，贯通建议校准、高影响优先的 `OpenProposals` 排序以及 `EvaluateHQNotifyGate` 小时末槽预留（`harm-budget-reserved`）。
  - **学会“按兵不动”（Learning When to Hold）**：引入短长双窗口防抖门控（`StatsByAboutAt` 对比 7 天短窗与长窗），在短期波动与长期趋势冲突时保持现行策略，避免降频/升档来回震荡。
  - **VoI 信息价值分层门控**：将论文的 `certify_act / unresolved_inspect / certify_skip` 转化为确定性 `EvaluateVoI` 并接入 `POST /api/hq/notify`，当用户正聚焦目标窗格（`<60s`）或已在自行处置时零成本判定可预防伤害为 0 并跳过打扰。
  - *gtmux 工程取舍*：不同于论文中的在线 Bandit 与 LLM Judge 循环，gtmux 将全部感知、门控、VoI 评分与静默抽检保持在 `gtmux serve` 内零 Token、无 CGO 的纯确定性 Go 代码中，仅将 LLM 算力留给 HQ 有界的参谋长裁决。

Phase 1–4 的核心理论参考还包括：
- Eric Horvitz, *"Principles of Mixed-Initiative User Interfaces"* (CHI 1999) —— 混合主动期望效用门控。
- Manuela Züger & Thomas Fritz, *FlowLight* (CHI 2015 / 2017) —— 开发者心流保护与认知断点。
- *Inner Thoughts* (CHI 2025) —— 隐式状态追踪与显式发言分离。
- *Collaborative Gym* (2025) —— 人机共享工作台与非阻塞提案交互。
- *ProactiveBench* / *ProAgentBench* / *PROEVENT* (2024–2026) —— 前沿大模型过度行动偏差实证基准。
