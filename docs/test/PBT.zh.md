# 属性测试（Property-Based Testing，PBT）设计与业务属性目录

[English](PBT.md) · [测试体系](TEST-PLAN.zh.md) · [设计工作流](DESIGN-WORKFLOW.zh.md) · [用例目录](CASES.zh.md)

属性测试（PBT）是 `gtmux` 测试体系的一等公民，与样例单测互补，主要加固 **L1**（纯逻辑、解析器、代数性质、Fuzz）与 **L2**（基于参考模型的状态机测试），并以稳定的 `PBT-xxx` 编号纳入 `docs/test/designs/` 封印评审与 `docs/test/implementations.json` 映射。

本目录对每一条 `PBT-xxx` 都同时记录**两层视角**：
- **业务保障（白话承诺）**：用产品与业务语言写清楚「绝不允许发生什么用户可感知的事故」，产品、测试与研发无需读源码即可直接评审测试意图。
- **技术不变量（Oracle）与生成器**：面向随机/对抗输入的代数定律或参考状态机判据。

---

## 1. 为什么做 PBT & 分层准入规则（何时写 PBT vs 样例测试）

对 `main` 历史 763 个真实 `fix` 提交的统计表明：**全量历史 54.4%、近 100 个缺陷中高达 79.0%** 属于有状态生命周期/身份/竞态不变量（Tier A）或解析器/代数/脱敏不变量（Tier B）。正确做法不是给每个旧 commit 补一条脆弱单测，而是按三层分流，把整类缺陷家族收敛为高密度不变量：

| 分层 | 缺陷类别 | 是否写 PBT | 技术手段与栈 |
|---|---|---|---|
| **Tier A — 有状态 / 生命周期 / 竞态** | 窗格身份与跨 Agent 复用、并行子代理 `bg` 守恒、wake 队列与卡住修复、水印与缺口读取、分享权限/epoch/撤销、Direct 隧道注册表 ACL、会话分页与乐观回声 | **必写（最高 ROI）** | 基于模型的状态机测试（Go `rapid.StateMachine`；TS `fast-check` / 确定性种子动作序列） |
| **Tier B — 纯逻辑 / 解析器 / 代数 / 安全** | 终端折行可逆性、ANSI/SGR 解析、审批菜单/启动门禁消歧、配额路由优先级、主动 HQ 退让守卫、凭证脱敏与密库加密、Markdown 实体绕过、IPv6 限流归桶、tmux 布局同构 | **必写** | 通用代数属性（`pgregory.net/rapid`、`fast-check`、Vitest/Node/Swift 种子 PBT）+ 覆盖率引导 Fuzz（Go `testing.F`） |
| **Tier C — 视觉 / 原生平台 / 基础设施** | SwiftUI/RN 视觉排版、Dynamic Type、iOS 原生手势、Xcode 签名/公证、CI YAML、文案润色 | **不强写** | 保留针对性的 L2/L3/L4/M 校验，不为视觉感知硬造低信噪比 PBT |

---

## 2. 必填的 5 要素 PBT 测试设计规范

任何新增或扩展的 `PBT-*` 用例，写测试代码前必须先按[设计工作流](DESIGN-WORKFLOW.zh.md)在 `docs/test/designs/<change>.json` 完成封印提交，并在本文目录写清 5 个要素：

1. **业务保障（白话承诺）**：这条属性守住哪条用户可感知的底线（「绝对不能出什么事」）。
2. **Bug 家族与历史锚点**：覆盖哪一类真实缺陷及代表性 commit/PR。
3. **通用不变量（Oracle）**：对所有合法或对抗输入/序列都成立的精确断言（禁止把被测实现抄一遍当 Oracle）。
4. **生成器与自动最小化策略**：覆盖哪些边界域（空串、Unicode/中文、ANSI 转义、极窄/极宽列数、环路、跨 Agent 复用、精确平局、极端时间戳）以及如何 shrink 出最小反例。
5. **反例固化**：凡通过 PBT 抓到的真实缺陷，修复生产代码后必须把最小反例或触发边界永久固化进回归语料或生成器池。

---

## 3. 面向业务可读的全量属性目录（`PBT-001`–`PBT-033`）

全部 34 项 PBT 目录条目（`PBT-001`–`PBT-033`，其中 `PBT-024` 分为 macOS 与 Workers 两套）按 **7 个业务域**组织，方便直接从业务视角核对 `gtmux` 的质量底线。

### 业务域 1 · 终端控制、草稿防覆盖与会话恢复

| ID | 层级 · 文件 | 业务保障（绝对不能出什么事） | 技术不变量（Oracle）与生成器 |
|---|---|---|---|
| **PBT-001** | L1 · `internal/dispatch/pbt_test.go` | **绝不覆盖或误提交用户正在输入框里打的半截草稿。** 无论终端多宽、折成几行，自动派发或 HQ 唤醒都能精确识别自己的载荷；只要用户多打了一个字就拒绝粘贴；淡色补全提示（ghost text）绝不会被误当成用户输入。 | (a) 全宽度往返可逆：`W ∈ [20..240]` 经框线包装再提取必满足 `DraftIsExactly == true`；(b) 任意非空白/非行边字符增删改返回 `false`；(c) 框内 SGR-2 淡色文本在 `DraftOfColored` 下等价空串，正常亮度输入完整保留。生成器：多行载荷、框线字符（`│`/`┃`/`❯`/`›`/`>`/`▌`）、列宽 `20..240`、SGR-2 片段与单字符扰动（#1297, #1294, #733, #488, #1979）。 |
| **PBT-002** | L1 · `internal/prompt/pbt_test.go` | **历史聊天里引用的选项列表绝不误弹审批卡片，且任意乱码输出绝不让解析器崩溃。** 上文滚屏里出现编号选项或 `"Do you trust"` 文案、而底部输入框干净时，绝不误判为待审批门禁。 | (a) 任意随机字节/ANSI/Unicode 截屏零 panic；(b) `ParseOptions` 返回严格连续的 `1..N` 且零残余 ANSI 转义；(c) `PromptHeadline` 不超过 120 字符；(d) 历史中引用的编号列表或信任文案绝不误触发。生成器：`FuzzParseOptions`、`FuzzIsStartupGate` 与结构化历史+输入框生成器（#1346, #1341, #2028）。 |
| **PBT-020** | L1 · `internal/ansi/pbt_test.go` | **彩色终端输出绝不打乱行号，也不误伤草稿检测。** 去除 ANSI 转义或过滤淡色占位文本后，行数必须严格不变；256 色/真彩色里碰巧含数字 `"2"` 的参数绝不会误开淡色模式；各种 ECMA-48 重置序列都能可靠关闭淡色。 | (a) 零 panic、零残余 ESC 字节；(b) `Strip` 与 `StripDroppingFaint` 幂等；(c) `StripDroppingFaint` 严格保持 `\n` 数量不变；(d) `38;5;2` / `38;2;r;g;b` / `38:2::r:g:b` 绝不误切淡色态；(e) `ESC[2;m`、`ESC[00m`、`ESC[022m` 必清淡色。生成器：`rapid` 混合扩展色/多行淡色流 + `FuzzStripDroppingFaint`。 |
| **PBT-022** | L1 · `internal/app/restore_pbt_test.go` | **跨 tmux 3.7/3.8 升级恢复会话绝不误报「布局漂移」，且绝不把空闲 Shell 误当 Agent 自动续跑。** 同一份分屏几何结构无论新旧格式都比较一致；窗口标题以 `:` 开头的空闲 Shell 不会被错认成移位不明窗格。 | (a) 随机嵌套横/纵分屏树分别编码为 tmux `<=3.7` 校验和格式与 `3.8+` V2 JSON 后，`normalizeLayout` 结果完全一致、`layoutDrift` 为 0，且二次归一化严格幂等；(b) 未移位的 `:` 标题 Shell 正确识别为空闲 Shell 并拒绝自动 resume；截断的 9 列 `:` 标题行直接拒收而不误判为移位行。 |

### 业务域 2 · 多 Agent 会话身份、指令归因与配额路由

| ID | 层级 · 文件 | 业务保障（绝对不能出什么事） | 技术不变量（Oracle）与生成器 |
|---|---|---|---|
| **PBT-003** | L1 · `internal/events/pbt_test.go` | **绝不张冠李戴是谁发了指令。** 就算审计日志乱序到达，每条 send 最多认领一条 prompt，失败/拒发的 send 认领数为 0，遇到对称平局宁可留空也不乱猜。 | (a) 排列不变性：`AuthorOf(perm(recs)) == AuthorOf(recs)`；(b) 严格一对一双射；(c) refused/failed send 认领数为 0；(d) 对称精确平局返回空。生成器：多 pane 乱序日志与强制对称平局（#1504, #1156）。 |
| **PBT-006** | L2 · `internal/state/pbt_test.go` | **同一窗格换跑另一个 Agent 时，绝不串出前任的后台任务、报错或历史绑定。** 跨 Agent 复用窗格自动清空前任残留，并行子代理数量精确守恒，不同窗格彼此彻底隔离。 | `rapid.StateMachine` 逐步对照最小参考模型：(a) 跨 Agent 复用清空前任 `bg`、`turn-error` 与失配 `resume`；(b) `bg` 计数守恒（`count > 0 <=> HasBg`）；(c) 不同 `%N` 窗格完全隔离（#1990, #2054, #2055）。 |
| **PBT-018** | L1 · `internal/routing/pbt_test.go` | **绝不在还有可用额度的时候把任务派给已经耗尽配额的模型。** 路由严格遵守「健康/未知 > 吃紧 > 耗尽」层级，不被已过期配额快照误导，且报错详情与真实耗尽窗口一致。 | (a) 层级支配：`pickCandidate` 绝不让数值 `pct` 更低的 `QuotaExhausted` 候选覆盖可用的 `QuotaTight` 候选；(b) `QuotaStatus` 对窗口排列顺序不变，且 `detail` 始终匹配最差层级窗口；(c) 过期窗口（`>2h`）绝不触发降级切换。 |

### 业务域 3 · HQ 中控监督、主动管家安全与主机资源告警

| ID | 层级 · 文件 | 业务保障（绝对不能出什么事） | 技术不变量（Oracle）与生成器 |
|---|---|---|---|
| **PBT-005** | L1 · `internal/resource/pbt_test.go` | **磁盘快满或低电量快关机绝不漏报，探针缺失时也绝不乱报正常。** 资源越紧告警只升不降，剩余 0 GB 磁盘或 0% 放电电池恒为红灯，插电状态不报电池告警，缺测探针明确标记未完整。 | (a) 告警随剩余磁盘/电量单调不增、随负载单调不减；(b) 有效 0 GB 剩余（`DiskUsePct > 0`）与 0% 放电（`Present && !OnAC`）恒为 `TierRed`；(c) 插电或无电池恒为 `TierNormal`；(d) 缺测必 `Complete() == false`（#1460, #1456, #1462）。 |
| **PBT-011** | L2 · `internal/hqnudge/pbt_test.go` | **HQ 唤醒消息绝不静默丢失，也绝不和用户在 HQ 里敲的内容撞车。** 用户有草稿或在 copy-mode 时暂缓粘贴；吞回车时只补发 Enter 绝不重复粘贴；恢复可投递后队列最终清空。 | `rapid.StateMachine`：(a) 零草稿污染；(b) copy-mode 期间 0 粘贴；(c) `.stuck` 恢复仅补发 Enter（0 新增 paste）；(d) 可达且空框后队列全部送达清空（#1294, #647）。 |
| **PBT-012** | L2 · `internal/hqwake/pbt_test.go` | **HQ 的事件阅读进度绝不向前跳过未读事件，也绝不倒退。** 只有连续消费才推进水印，跳读拒推，文件损坏安全回落而不陷入死循环。 | `rapid.StateMachine` 对照参考模型：(a) 严格单调不倒退；(b) `from > wm` 跳读绝不推进；(c) 从 `WatermarkUnset` 正常引导；(d) 损坏/负值文件安全读作 `0`（`hq-watermark-wakes`）。 |
| **PBT-015** | L2 · `internal/hqworkspace/pbt_test.go` | **HQ 工作区快照绝不无限膨胀、空闲时不白白写盘、已归档的 Relay 绝不诈尸回灌。** 压缩后保留全部活跃事项与意图尝试，统计总数守恒，空闲巡检 0 写盘。 | `rapid.StateMachine`：(a) `HasPendingMessages` 与直读一致且稳态 0 解码；(b) 已归档 relay 重扫磁盘永不重入 `Reconciliations` 且 0 写盘；(c) `Compact` 限制热态 `Changes` 上界、保留活跃/非终态/`IntentAttempts` 且 `manifest.json` 总数守恒；(d) 空闲 `ScanGoals` 0 写盘（#2107, #2109）。 |
| **PBT-019** | L1 · `internal/hq/proactive_pbt_test.go`, `internal/hqsurface/pbt_test.go`, `internal/advice/pbt_test.go` | **主动式 HQ 绝不和正在操作终端的用户抢控制权、绝不在免打扰时段发通知、跨午夜日报绝不漏发或重发、低采纳率建议必须自动降频。** 只要任一 tmux 客户端近期活跃、或窗格存在草稿/人类指令风险，HQ 一律保守退让（fail-closed）。 | (a) 退让单调性：任一风险（近期人类指令、非空草稿、焦点空闲 `<30s`、多客户端中任意一个活跃——即使 `paneID == ""`）均强制 `Yield == true`，多客户端取最小空闲时间；(b) `ParseClockMinute` 严拒带符号字符串（`"+1:00"`、`"-0:05"`），`InQuietHours` 跨午夜时长恒等于 `(end-start) mod 1440`；(c) `horizonSlotDue` 跨午夜安全去重且不阻断第二个到期槽位；(d) 建议台账总数守恒（`Total == Pending + Taken + Declined + Moot`）且仅在 `decided >= 5 && takenRate < 0.30` 时限流。 |
| **PBT-025** | L2 · `internal/hq/proactive_p2_pbt_test.go`, `internal/hqworkspace/proposals_pbt_test.go`, `internal/server/hq_proactive_test.go` | **绝不对不可逆或 L3/L4 提案放开「以后自动执行」，过期或延后的提案绝不混入当前提案托盘，静默时段或深度心流期绝不发非紧急 HQ 动态推送且绝不突破每小时上限，在席状态估算永不产出非法状态。** | (a) 提案状态机：不可逆或 L3/L4 提案绝不进入 `always_allowed`，`OpenProposals` 严格剔除终态、已过期及尚未到期的延后提案；(b) `EstimatePresence` 始终返回合法四态，且有效空闲 `>= AwaySec` 时单调落入 `Away`；(c) `EvaluateHQNotifyGate` 在静默时段、`deep_focus` 或达到滚动小时上限时绝不放行非紧急推送；(d) `CanonicalActionLeaseKey` 路径规范、动作名大小写无关且确定无冲突。 |
| **PBT-026** | L2 · `internal/hq/proactive_p3_pbt_test.go`, `internal/hqworkspace/hold_trigger_pbt_test.go` | **Git 卫生巡检绝不因窗格顺序不同出现重复或漂移告警，已有活跃执行者跟进的 PR 绝不误报「孤儿失败」，条件驱动的 `GoalHold` 在条件未满足时绝不白写磁盘、触发后单调立即唤醒且不重复触发。** | (a) `AnalyzeGitHygiene` 在任意乱序多窗格快照下严格排列不变且告警键唯一；(b) `AnalyzePRSnapshots` 在 PR 分支已有活跃执行者时严格抑制 `ci-failed-orphan` 与 `review-pending`；(c) `EvaluateHoldTriggers` 未满足时 0 写盘，触发后单调转为 `owes-hq` 且绝不重复触发。 |
| **PBT-027** | L1 · `internal/mine/approval_pbt_test.go`, `internal/advice/calibration_pbt_test.go`, `internal/knowledge/dream_preference_pbt_test.go` | **普通的「好的 / ok / thanks」绝不能被误挖成用户长期偏好，包含纠正语气的句子绝不能被当成表扬，同一个建议类别绝不能同时触发降频与升档，偏好漂移复审绝不能触碰敏感条目或依赖台账顺序。** | (a) 通用短应答永不命中 `isApprovalShaped`，混合纠正+偏好语句恒保持 `KindCorrection` 优先；(b) `StatsByAbout` 严格守恒全部计数、保证 `!(ShouldThrottle && EligibleForL3)` 互斥，且追加 `Taken` / `Declined` 满足单调性；(c) `preferenceDriftSignals` 严格排列不变、永不标记 `Sensitive`/`accounts` 条目，且不误标活跃无重叠偏好。 |
| **PBT-028** | L1 · `internal/hq/boardparse_pbt_test.go` | **畸形 Markdown 态势板绝不会让解析崩溃，在线 Agent 窗格绝不会在「已入板」与「未入板漂移」之间遗漏或重复计数，HQ 头部新增每日交接日志时绝不会导致历史折叠状态串位。** | (a) 任意随机 Markdown/管道符/代码块输入下 `ParseBoard` 零 panic 且 KPI 非负；(b) 每个在线非 Shell Agent 窗格严格归入已追踪 `Panes` 或 `UntrackedPanes` 之一（绝不同时出现）；(c) 对 `live.Panes` 排列顺序严格不变；(d) 头部插入新日期交接组时既有分组 ID 恒定不变。 |
| **PBT-030** | L1 · `internal/advice/silentevo_pbt_test.go`, `internal/hq/silentevo_pbt_test.go`, `internal/server/hq_proactive_harm_test.go` | **高影响漏报发生后绝不能继续把该类别锁死在降频盲区，用户正在聚焦或已介入处理时绝不能多嘴打扰，每日静默抽检绝不突破预算或选到 HQ 自身，低影响闲聊绝不能吃掉每小时最后一条高影响推送配额。** | (a) `StatsByAboutAt` 守恒含 `Omission` 在内的全部结果计数，保证 `ShouldThrottle`/`EligibleForL3`/`ThrottleRecovered` 互斥，且近期高影响漏报必清除 `ShouldThrottle` 并阻断 `EligibleForL3`；(b) `EvaluateVoI` 在 `AlreadyMitigating` 或聚焦空闲 `<60s` 时恒输出 `PreventableHarm == 0` 与 `certify_skip`，且伤害值随 `HarmWeight` 严格单调递增；(c) `SelectSilentSpotChecks` 严格遵守 `[0,3]` 上界、恒设 `Silent == true`、排除 HQ 窗格且同 UTC 日确定一致；(d) `EvaluateHQNotifyGate` 在 `MaxPerHour >= 2` 时绝不让 `low` 影响推送消耗最后一条小时槽位。 |
| **PBT-032** | L2 · `internal/advice/overrides_pbt_test.go`, `internal/hqworkspace/decisions_pbt_test.go` | **待处理建议绝不误过期或重复过期，用户手动设定的主动度覆写（`quiet`/`normal`/`auto`）优先级绝不失效，统一决策中心（Decision Center）的阻塞项与建议项汇总数绝不漏算或重算。** | (a) `ExpireStale` 仅对 `a.At <= now-ttlSec` 的开放建议标为过期、绝不改写已终结或未到期条目，且立即复跑严格幂等；(b) `ApplyOverrides` 严格保持覆写优先级（`quiet` 强制 `ShouldThrottle=true`/`EffectiveMode=quiet`，`normal` 强制 `ShouldThrottle=false`/`EffectiveMode=normal`，`auto` 保留 SilentEvo 计算结果）及三态互斥；(c) `Overview.Decisions` 恒守恒 `BlockingCount == 未答复阻塞事项数`、`SuggestionsCount == len(OpenProposals(db, now))` 及 `TotalCount == BlockingCount + SuggestionsCount`。 |

### 业务域 4 · 知识密库、信息安全与凭证脱敏

| ID | 层级 · 文件 | 业务保障（绝对不能出什么事） | 技术不变量（Oracle）与生成器 |
|---|---|---|---|
| **PBT-004** | L1 · `internal/diag/pbt_test.go` | **配对码、Bearer Token 和已注册密钥绝不泄漏进 Go 日志或诊断 URL。** 任意 `>=8` 字符密钥脱敏彻底且幂等，同时保留非敏感排障键名。 | (a) `#c=`/`#code=`/`#g=`/`#t=`/`&code=`/`Bearer`/`Authorization` 及已注册密钥零泄漏；(b) 保留非敏感键名；(c) `Redact(Redact(s)) == Redact(s)`（#1444, #1120）。 |
| **PBT-007** | L1 · `internal/knowledge/pbt_test.go` | **知识条目互相替代成环绝不会把程序卡死，同一组知识每次渲染结果完全稳定。** 输入乱序不影响折叠和输出文件字节内容，Slug 始终安全合法。 | (a) 含 `supersedes` 环路的任意图必终止；(b) 折叠与渲染排列不变、字节级确定；(c) 非空标题的 `Slug` 确定、ASCII 安全且非空（#1212, #1174, #1166）。 |
| **PBT-008** | L1 · `mobileapp/src/diag/pbt.test.ts` | **手机/平板端诊断日志同样绝不泄漏凭证（与 Go 端完全同口径）。** | 与 `PBT-004` 同构：任意 `>=8` 字符随机密钥经 URL/Header/JSON 或 `Diag.secret` 注册后绝不出现在诊断记录中，且脱敏幂等（#1444）。 |
| **PBT-021** | L2 · `internal/knowledge/vault_pbt_test.go` | **敏感账号/密钥绝不以明文落盘，也绝不自动喂给 AI 上下文。** 加密密库同时清除正文、摘要记忆和原始来源中的明文；`Consult` 对所有角色默认隔离敏感条目；缺密钥时 fail-closed；带换行符标题的 Obsidian 笔记也能无损往返解析。 | (a) `age` X25519 加解密无损往返，错误私钥必失败；(b) `EncryptSensitiveLedger` 后 `.ledger.jsonl`（含 `Body`/`Alt`/`Memory.Summary`/`Memory.Exceptions`/`Sources.Lesson`）与 `accounts.md` 零明文子串；(c) `consultEntries` 对 `hq`/`worker` 均不返回敏感/`accounts` 条目，且遵守 `EstimatedTokens <= budget` 与 `len(Items) <= 6`；(d) `revealEntry` 精确还原正文，删去 `.vault.key` 后必返回 `ErrVaultKeyUnavailable`；(e) `renderVaultEntry` + `parseVaultNote` 对含 `\r`/`\n` 标题无损往返。 |

### 业务域 5 · 用量核算与后台缓存一致性

| ID | 层级 · 文件 | 业务保障（绝对不能出什么事） | 技术不变量（Oracle）与生成器 |
|---|---|---|---|
| **PBT-014** | L1 · `internal/usage/pbt_test.go` | **电脑休眠唤醒或日志分段写入绝不会导致 Token 用量重复统计或漏算。** 无论怎么切片增量扫描，各日用量总和与从头全量重算完全一致。 | 任意字节切块增量 `updateDaily`（含半截行与 >8 天休眠跨日跳变），各日 `In`/`Out` 累加结果与从 0 字节单次全量扫描比特级相等。 |
| **PBT-016** | L2 · `internal/state/pbt_test.go` | **后台帧/CPU 缓存既不与磁盘状态漂移，也不在空闲轮询时疯狂读写磁盘。** 外部改文件或删文件时保持同步，3 秒节流窗内静默轮询零磁盘 IO。 | `rapid.StateMachine`：(a) 带缓存的 `PaneFrameWorking`/`PaneCPUWorking` 与纯参考模型 100% 等价；(b) 3s 节流窗内未变更轮询 0 磁盘读写；(c) 突变立即落盘（#2108）。 |
| **PBT-017** | L1 · `internal/transcript/pbt_test.go` | **会话标题/报错既不显示过时缓存，也不反复重读 256 KiB 日志尾部拉高 CPU。** 文件改写、追加、截断后带缓存读与直读完全一致，未变更重读 0 缓存穿透。 | `rapid.StateMachine`：(a) `AgySessionTitle`/`agyLastMessageError`/`lastMessageTimeInFile`/`codexLastTurnEventIn` 带缓存读与直读一致；(b) 未变更重读 `PerfFileReadMisses` 增量为 0（#2108）。 |
| **PBT-031** | L1 · `internal/insights/pbt_test.go` | **会话洞察增量扫描绝不重复计数、漏算或产生越界比率。** 按任意切分点增量同步的结果与冷启动全量重建完全一致，所有命中率/纠偏率/高摩擦率严格落在 `[0, 1]` 区间内。 | (a) 任意字节切分增量 `Sync` 与全新冷重建在会话数、Prompt 数、轮次、Token、纠偏与高摩擦计数上完全相等；(b) `cache_hit_rate`、`correction_rate`、`high_friction_rate` 及各分桶比率恒有限且位于 `[0, 1]`。 |

### 业务域 6 · 手机、Web 与 macOS 端渲染与历史完整性

| ID | 层级 · 文件 | 业务保障（绝对不能出什么事） | 技术不变量（Oracle）与生成器 |
|---|---|---|---|
| **PBT-009** | L1 · `mobileapp/src/screens/pendingChatEcho.pbt.test.ts` | **发一条和以前相同的话时，绝不把旧消息误当成「刚刚已送达」。** 乐观回声只认真正新增的轮次、只确认一次，重复回执不延长超时，排队中的发送不提前判超时。 | (a) 既有同名旧轮次绝不误确认新发送；(b) 新增匹配 turn 无论夹杂多少轮次只确认一次；(c) 重复回执不续期 `receiptExpiresAt`；(d) `queued` 投递不提前启动短倒计时（#1bfc97424, #80c92f03f）。 |
| **PBT-010** | L1 · `mobileapp/src/ui/ansi.pbt.test.ts` | **乱码 ANSI 绝不让 App 闪退，灵动岛（Live Activity）状态摘要绝不超 4 KB 推送上限。** 可打印文字按序完整保留且零残余控制符，摘要条目与标题长度始终有界。 | (a) `parseAnsi` 不抛异常、零残余 ESC、按序保留可打印文本；(b) `summarizeActivityTally` 恒满足 `waitingTitle <= 120`、`waitingSession <= 64`、`items.length <= 4`、`item.title <= 96` 且 `items.length + more == activeNonIdleCount`（#95fb0179c, #2057）。 |
| **PBT-023** | L1 · `mobileapp/src/ui/markdown_security.pbt.test.ts`, `mobileapp/src/ui/term.pbt.test.ts`, `mobileapp/src/trace/mergeHistory.pbt.test.ts` | **Markdown 绝不能被 HTML 实体编码绕过变成危险本地 `file:` 链接、代码块里的 HTML 注释绝不能被误删、窄屏终端折行与选区绝不越界错行、迟到的旧网络轮询绝不能把最新聊天记录截断或拼重。** | (a) `parseInline` 拦截 `javascript:`/`data:`/`vbscript:` 与实体伪装的 `file:`/`gtmux-file:`/本地路径（如 `&#102;ile:///...`），同时保留合法字面本地路径与外链；`stripComments` 保护 `` ``` `` 与 `~~~` 代码块中的 `<!-- -->`；(b) `wrapLine` 保证显示宽度 `<= cols` 且不撕裂 UTF-16 代理对，`flattenGrid` 保证 `text.split('\n').length === rows.length` 且键空间无冲突，`linkify`/`annotateUrls` 不产出空主机 `https://` 裸链；(c) `mergeHistory`（同时覆盖 RN 与编译产物 Web `trace-model.js`）绝不重复轮次、旧轮询绝不截断新消息，并准确标记分叉与缺口。 |
| **PBT-024（macOS）** | L1 · `macapp/Tests/GtmuxBarTests/UsageTimelinePBTTests.swift` | **异常用量或时间线数据绝不能让 macOS 菜单栏崩溃、卡死或算错合计。** 重复的 `agentKey` 安全合并而不闪退，损坏/极端年份日期不触发无限循环，极大时间戳不发生 `Int64` 溢出，拆选 Agent 筛选结果严格满足可加守恒。 | (a) `hqBuildAgentComparison` 对重复 `agentKey` 安全合并且对 `NaN`/`Infinity` 百分比做有界保护；(b) `hqFilterUsageReport` 校验规范 `yyyy-MM-dd`、循环限制 `<= 400` 天并累加合并重复日期，满足 `filter(A) + filter(B) == filter(A ∪ B)`；(c) `HQActivityTimeline.days` 使用溢出安全减法与 `<= 9999-12-31` 守卫且不误合并倒序时间戳；(d) `DesktopChatStep.action` 补齐 `websearch`/`search_web`/`web.run` 与 Go/Web/Mobile 对齐。 |
| **PBT-029（macOS）** | L1 · `macapp/Tests/GtmuxScreenshotTests/ScreenshotPBTTests.swift` | **垂直滚动长截图绝不突破高度上限或被重复帧无限拉长，移动标注或裁剪截图时坐标绝不越界且实心脱敏像素始终严格覆盖。** | (a) `ScrollStitcher` 对任意随机滚动序列零崩溃、高度单调且恒 `<= maxHeight`、重复帧增量严格为 0，且同序列拼接结果完全确定；(b) `ScreenshotDocument.move` 保持坐标有限且在画布内、撤销严格还原原值，`setCrop` 恒钳制在画布内（`>= 16pt`），且任意裁剪下 `AnnotationRenderer.flatten` 完整保留不透明 `.redact` 覆盖。 |

### 业务域 7 · 访客分享、隧道分配与推送中继

| ID | 层级 · 文件 | 业务保障（绝对不能出什么事） | 技术不变量（Oracle）与生成器 |
|---|---|---|---|
| **PBT-013** | L2 · `internal/server/share_pbt_test.go` | **只读访客绝不能向窗格输入指令，tmux 重启后旧分享授权绝不能串到同名新窗格上。** 输入权限恒为查看权限的子集，tmux epoch 一变旧授权立即 fail-closed 失效。 | `rapid.StateMachine`：(a) 每步恒满足 `input_panes ⊆ view_panes`；(b) `Panes`/`ViewPanes` 严格有序、去重、非空；(c) 仅窗格列表变化时广播；(d) `curEpoch != "" && curEpoch != stampedEpoch` 时 `GrantsStale()` 必返回 `true`。 |
| **PBT-024（Workers）** | L2 · `tunnel-worker/test/pbt.spec.ts`, `relay-worker/test/pbt.spec.ts` | **设备切换授权码后绝不能继续赖在无权访问的专用隧道节点上、端口绝不冲突、方括号 IPv6 绝不能绕过 `/64` 限流、限流表打满 4096 个 IP 时绝不能把正在高频刷接口的攻击者清零放行。** | (a) Direct 注册表随机操作序列恒满足全局端口唯一、`authfile` 每设备至多 1 台节点、换码时重验 `mayUse(server, code)`（自动迁移或 404 fail-closed）、拒绝给新设备/迁移分配已排空（`accepting: false`）节点；(b) `normalizeClientIP` 与 `normalizeRelayClientIP` 100% 同口径，完整/压缩/方括号/带端口/带 zone 的 IPv6 一律归并到 `/64`、解包 IPv4-mapped IPv6 且严格幂等；(c) `allowIPRequest` 在放行与拦截两条路径均刷新 LRU 顺序，4096 上限淘汰时永不重置活跃限流者。 |
| **PBT-033** | L1 · `internal/codexrpc/wire_pbt_test.go`, `internal/server/push_pbt_test.go`, `internal/connect/target_pbt_test.go` | **高频通知流或字符串服务端请求 ID 绝不能提前截断有效的 Codex RPC 响应，并发落盘的旧快照绝不能把已撤销的推送令牌写回磁盘，且纯 URL 配 `--code` 绝不能被误判为显式访客分享链接。** | (a) `codexrpc` 按帧读流可无损排空任意 `>64` 条交错通知、字符串 ID 服务端请求及 `>2 MiB` 多帧总流并准确返回目标整型响应，同时对任意单帧 `>2 MiB` 干净拒绝；(b) 并发交错的 `PushManager` 注册/注销/遗忘/灵动岛启动令牌操作在任意落盘调度下恒单调收敛至最终内存集合；(c) `connect.ParseTarget` 仅在 `#code=`/`#g=`/`#t=` 片段存在时置 `ExplicitGuestLink == true`，对纯 URL + `codeArg` 或 `#c=` 配对链接恒为 `false`。 |

---

## 4. Wave 3 质量加固记录（PBT 实测抓出的 18 处真实缺陷）

本轮全仓 PBT 扫描与属性实测共发现并加固了 **18 处真实缺陷**，全部配有最小反例回归：

| 端侧 / 模块 | 对应套件 | 发现的真实缺陷 | 已落地加固 |
|---|---|---|---|
| Go 配额路由 | `PBT-018` | 饱和兜底阶段 `pickCandidate` 允许数值 `pct` 更低的已耗尽候选覆盖仍可用的吃紧候选；`QuotaStatus` 在特定窗口顺序下 `detail` 与最差层级错配。 | 强化 `pickCandidate` 层级支配，确保 `QuotaStatus` 排列不变且 `detail` 与最差层级严格绑定（`internal/routing/routing.go`）。 |
| Go 主动 HQ | `PBT-019` | `ParseClockMinute` 误放行带符号字符串（`"+1:00"`、`"-0:05"`）；`horizonSlotDue` 跨午夜异常且 `return` 阻断第二个重叠槽位；`CheckCommanderYield` 仅查首个客户端且 `paneID == ""` 时跳过焦点检查。 | 严格 ASCII 数字校验（`internal/hqsurface/config.go`）、mod-1440 跨午夜归属与 `continue`（`internal/hq/horizon.go`）、多客户端取最小空闲且会话级动作同样 fail-closed（`internal/hq/yieldguard.go`）。 |
| Go ANSI | `PBT-020` | `StripDroppingFaint` 未处理 ECMA-48 空参数（`ESC[2;m`）、前导零参数（`ESC[02m`/`00m`/`022m`）以及冒号分隔扩展色（`38:2::r:g:b`）。 | 新增 `normSGRParam` 与冒号扩展色跳过（`internal/ansi/ansi.go`）。 |
| Go 知识密库 | `PBT-021` | `EncryptSensitiveLedger` 未擦除 `Memory`（`Summary`/`Exceptions`）与 `Sources`（`Candidate.Lesson`）中的敏感明文；标题含换行时 `renderVaultEntry` 破坏 YAML frontmatter。 | 加密时同步擦除 `Memory` 与 `Sources`（`internal/knowledge/secretvault.go`），渲染标题展平 `\r`/`\n`（`internal/knowledge/vault.go`）。 |
| Go 会话恢复 | `PBT-022` | 截断的 `:` 标题未移位行会被误判为移位不明窗格；`normalizeLayout` 二次调用时 `layoutLeafRe` 会吞掉相邻窗格宽度（不幂等）。 | 移位分支要求 `f[7] ∈ {"0","1"}`（`internal/app/restoresave.go`），`layoutLeafRe` 强制匹配尾部分隔符 `([,}\]]|$)`（`internal/app/restorecheck.go`）。 |
| Mobile & Web | `PBT-023` | (1) HTML 实体绕过（`&#102;ile:///etc/passwd`）变成可点击本地链接；(2) `stripComments` 误删围栏代码块里的 `<!-- -->`；(3) `linkify`/`annotateUrls` 产出裸 `https://` 链接；(4) `flattenGrid` 遇内嵌 `\n` 行数错位且 `\u0000` 键命名冲突；(5) `mergeHistory` 在旧轮询到达时截断新消息、且接受中段夹杂外来前缀或分叉。 | 加固 `mobileapp/src/ui/markdown.ts`、`mobileapp/src/ui/term.ts`、`mobileapp/src/trace/model.ts` 并重新生成 `internal/server/web/trace-model.js`。 |
| Workers | `PBT-024` | (1) `direct.ts` 换码未重验旧节点 ACL 且允许分配已排空（`accepting: false`）节点；(2) 双 Worker 均未处理方括号 IPv6（`[2001:db8::1]:443`）；(3) `relay-worker` `allowIPRequest` 原地更新 `Map` 未刷新 LRU，4096 饱和时重置活跃刷屏 IP。 | 加固 `tunnel-worker/src/{direct,index}.ts` 与 `relay-worker/src/index.ts`。 |
| macOS Swift | `PBT-024` | (1) 重复 `agentKey` 触发 `Dictionary` 崩溃、非有限百分比强转风险；(2) 异常日期（`"0001-01-01"`/`"zzzz"`）卡死筛选循环，重复日期互相覆盖破坏可加守恒；(3) `HQActivityTimeline` 存在 `Int64` 减法溢出和倒序误合并；(4) `DesktopChatStep.action` 漏判 `websearch`/`search_web`/`web.run`。 | 加固 `macapp/Sources/GtmuxBar/{HQUsagePresentation,HQActivityTimeline,DesktopChatPresentation}.swift`。 |

---

## 5. 本地与 CI 运行方式

| 命令 | 覆盖范围与预算 | 使用场景 |
|---|---|---|
| `go test -race ./...` | 运行全部 Go `PBT-*` 属性（`rapid` 默认 100 次/属性）与 `testing.F` 种子语料 | 每次 PR 与 `make check` |
| `cd mobileapp && npm run check` | 在 `jest --ci` 中运行全部 Mobile/Web `fast-check` 属性（默认 `numRuns: 100`） | 每次 Mobile/Web PR |
| `cd tunnel-worker && npm test` | 在 Cloudflare Vitest 运行时中执行 `tunnel-worker/test/pbt.spec.ts` | 每次 Tunnel Worker PR |
| `cd relay-worker && npm test` | 通过 Node test runner 执行 `relay-worker/test/pbt.spec.ts` | 每次 Relay Worker PR |
| `cd macapp && swift test --filter "UsageTimelinePBTTests|ScreenshotPBTTests"` | 运行 macOS 用量/时间线/聊天与模块化截图 PBT 套件 | 每次 macOS PR |
| `make test-pbt` | 本地快速跑全量 Go + Mobile + Worker PBT 套件 | 修改不变量后快速自检 |
| `make test-pbt-deep` | 加长预算（`-rapid.checks=2000`、`go test -fuzz=... -fuzztime=15s`、`FAST_CHECK_NUM_RUNS=500`，含 Worker PBT 套件） | 发版前 / 深度探索压测 |

### 复现与固化最小反例

- **Go（`rapid`）**：使用输出里的 `-rapid.seed=<N>` 精确复现（`go test ./internal/<pkg> -run <TestName> -rapid.seed=<N>`）。修复后将最小反例沉淀进确定性回归样本或生成器边界池。
- **Go（`testing.F`）**：失败语料会自动写入 `testdata/fuzz/<FuzzName>/`，清洗为合成样本入库，后续每次 `go test` 自动回放。
- **Mobile（`fast-check`）**：使用 `FAST_CHECK_SEED=<seed> npx jest <file>` 精确复现。
- **Workers 与 Swift**：报错均打印确定性 seed 与轮次号，修复后直接作为回归样例固化进套件。

---

## 6. 持续迭代机制（「修 Bug → 升不变量 → 沉淀语料」）

后续每修复一个 Tier A 或 Tier B 缺陷时，按以下闭环演进：

1. **先写业务保障**：「这个 bug 打破了哪条用户可感知的底线？」
2. **再问不变量问题**：「哪条通用性质和什么样的随机输入/动作交错本应自动抓到它？」
3. **优先扩展既有家族，其次新增家族**：
   - 若既有 `PBT-*` 家族覆盖该域：**扩展其生成器或状态机动作集合**，更新并封印设计；
   - 若出现新缺陷家族：**分配下一个 `PBT-xxx` ID**，补齐 5 要素设计并纳入上方业务域目录。
4. **固化最小反例**：不依赖随机种子碰运气，把 shrink 出的最小反例或 seed 永久固化进回归语料。

### 后续高价值演进清单

| 优先级 | 状态 | 目标模块 / 端侧 | 规划业务保障与不变量 |
|---|---|---|---|
| **W4-1** | 待落地 | `internal/radar` + `internal/hook` | 完整窗格绑定 / tmux epoch / 子代理 hook 乱序竞态 / idle 告警重绘防闪烁状态机（`rapid.StateMachine`）。 |
| **W4-2** | 待落地 | `mobileapp/src/state` & `internal/server/web` | 多机切换与旧服 in-flight HTTP/SSE 响应淘汰状态机（`fast-check`）。 |
