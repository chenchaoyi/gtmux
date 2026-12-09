# 属性测试（Property-Based Testing，PBT）设计与持续演进规范

[English](PBT.md) · [测试体系](TEST-PLAN.zh.md) · [设计工作流](DESIGN-WORKFLOW.zh.md) · [用例目录](CASES.zh.md)

属性测试（PBT）是 `gtmux` 测试体系的一等公民，与基于样例的单测互补，主要加固 **L1**（纯逻辑、解析器、代数性质、Fuzz）与 **L2**（基于参考模型的状态机测试），并以稳定的 `PBT-xxx` 用例 ID 纳入 `docs/test/designs/` 封印评审与 `docs/test/implementations.json` 映射。

---

## 1. 为什么做 PBT & 分层准入规则（何时写 PBT vs 样例测试）

对 `main` 历史 763 个真实 `fix` 提交的统计表明：**全量历史 54.4%、近 100 个 bug 中高达 79.0%** 属于有状态生命周期/身份/竞态不变量（Tier A）或解析器/代数/脱敏不变量（Tier B）。正确做法不是机械地「每个旧 commit 补一条脆弱单测」，而是按三层分流，把整类 bug 家族收敛为高密度不变量：

| 分层 | 缺陷类别 | 是否写 PBT | 技术手段与栈 |
|---|---|---|---|
| **Tier A — 有状态 / 生命周期 / 竞态** | 窗格身份与跨 Agent 复用、并行子代理 `bg` 守恒、wake 队列与卡住修复、水印与缺口读取、分享权限/epoch/撤销、多机缓存与乐观回声 | **必写（最高 ROI）** | 基于模型的状态机测试（Go `rapid.StateMachine`；Mobile `fast-check` 序列/命令生成器） |
| **Tier B — 纯逻辑 / 解析器 / 代数 / 安全** | 终端全宽度折行可逆性、ANSI/SGR 解析、审批菜单/启动门禁消歧、二分图归因（`AuthorOf`）、凭证脱敏、知识图谱折叠、资源告警单调性 | **必写** | 通用代数属性（`pgregory.net/rapid`、`fast-check`）+ 覆盖率引导 Fuzz（Go `testing.F`） |
| **Tier C — 视觉 / 原生平台 / 基础设施** | SwiftUI/RN 视觉排版、Dynamic Type、iOS 原生手势、Xcode 签名/公证、CI YAML、文案润色 | **不强写** | 保留针对性的 L2/L3/L4/M 校验，不为视觉感知硬造低信噪比 PBT |

---

## 2. 必填的 4 要素 PBT 测试设计规范

任何新增或扩展的 `PBT-*` 用例，在写测试代码之前必须先按[设计工作流](DESIGN-WORKFLOW.zh.md)在 `docs/test/designs/<change>.json` 中完成封印提交，并在本文目录写清 4 个要素：

1. **Bug 家族与历史锚点**：该属性覆盖哪一类真实缺陷及代表性 commit/PR。
2. **通用不变量（Property / Invariant）**：对**所有**合法或对抗性输入/动作序列都必须成立的精确断言（禁止把被测实现抄一遍当 Oracle 的同义反复）。
3. **生成器与自动最小化策略（Generator & Shrinking）**：生成哪些输入域/动作字母表，如何对边界值（空串、Unicode/中文、ANSI 转义、极窄/极宽列数、环路、跨 Agent 复用、精确平局）加权，以及如何自动 shrink 出最小反例。
4. **判据（Oracle）与反例固化**：独立参考模型（状态机）或代数定律（往返可逆、幂等、单调、排列不变、零泄漏），以及如何将 shrink 出的失败反例/seed 永久固化进回归语料。

---

## 3. 本地与 CI 运行方式

| 命令 | 覆盖范围与预算 | 使用场景 |
|---|---|---|
| `go test -race ./...` | 运行全部 Go `PBT-*` 属性（`rapid` 默认 100 次/属性）与 `testing.F` 种子语料 | 每次 PR 与 `make check`（增量耗时 <2s） |
| `cd mobileapp && npm run check` | 在 `jest --ci` 中运行全部 Mobile `fast-check` 属性（默认 `numRuns: 100`） | 每次 Mobile PR（增量耗时 <1.5s） |
| `make test-pbt` | 仅运行 Go + Mobile PBT 套件（标准预算） | 本地快速验证不变量改动 |
| `make test-pbt-deep` | 加长预算（`-rapid.checks=2000`、`go test -fuzz=... -fuzztime=15s`、`FAST_CHECK_NUM_RUNS=500`） | 发版前 / 夜间深度探索压测 |

### 复现与固化最小反例

- **Go（`rapid`）**：使用报错输出里的 `-rapid.seed=<N>` 精确复现（`go test ./internal/<pkg> -run <TestName> -rapid.seed=<N>`）。修复后将最小反例加入确定性回归样本或扩展生成器边界池。
- **Go（`testing.F`）**：失败语料会自动落盘至 `testdata/fuzz/<FuzzName>/`，清洗为合成样本后入库，后续每次 `go test` 自动回放。
- **Mobile（`fast-check`）**：使用 `FAST_CHECK_SEED=<seed> npx jest <file>` 精确复现。

---

## 4. Wave 1 已落地 PBT 目录（`PBT-001`–`PBT-010`）

| ID | 层级 | 技术栈与文件 | 覆盖 Bug 家族与历史锚点 | 通用不变量（Oracle） | 生成器 / 模型 |
|---|---|---|---|---|---|
| **PBT-001** | L1 | Go (`rapid`) · `internal/dispatch/pbt_test.go` | 草稿保护、全宽度折行外壳与 SGR-2 淡色占位（#1297, #1294, #733, #488, #1979） | (a) 全宽度往返可逆：`W ∈ [20..240]` 经框线包装再提取必满足 `DraftIsExactly == true`；(b) 任意非空白/非行边字符增删改必返回 `false`；(c) 框内 SGR-2 淡色文本在 `DraftOfColored` 下等价空串，正常亮度用户输入完整保留。 | 随机多行 wake/task 负载、框线字符（`│`/`┃`/`❯`/`›`/`>`/`▌`）、列宽 `20..240`、SGR-2/正常片段及单字符扰动。 |
| **PBT-002** | L1 | Go (`rapid` + `testing.F`) · `internal/prompt/pbt_test.go` | 审批菜单解析与启动门禁消歧（#1346, #1341, #2028） | (a) 任意随机字节/ANSI/Unicode 截屏零 panic；(b) `ParseOptions` 返回严格连续的 `1..N` 且标签不含残余 ANSI 转义；(c) `PromptHeadline` 不超过 120 字符；(d) 滚动历史中引用的编号列表或 `"Do you trust"` 绝不误触发。 | `FuzzParseOptions`、`FuzzIsStartupGate`，外加 `rapid` 结构化历史+输入框生成器。 |
| **PBT-003** | L1 | Go (`rapid`) · `internal/events/pbt_test.go` | 二分图 Prompt 归因（#1504, #1156） | (a) 排列不变性：`AuthorOf(perm(recs)) == AuthorOf(recs)`；(b) 严格一对一双射（每条 send 至多认领 1 条 prompt，每条 prompt 至多归属 1 条 send）；(c) refused/failed send 认领数为 0；(d) 对称精确平局一律留空不乱猜。 | 多 pane 的 `UserPromptSubmit` + `gtmux:audit:send` 日志，覆盖随机排列、状态、时间差与强制构造的对称平局。 |
| **PBT-004** | L1 | Go (`rapid`) · `internal/diag/pbt_test.go` | 日志与 URL 凭证脱敏（#1444, #1120） | (a) 零泄漏：任意长度 `>= 8` 的随机密钥经 `#c=`/`#code=`/`#g=`/`#t=`/`&code=`/`Bearer`/`Authorization` 或注册密钥后，绝不作为子串出现在 `Redact(s)` 中；(b) 保留非敏感键名；(c) 幂等性 `Redact(Redact(s)) == Redact(s)`。 | 随机 URL/JSON/日志模板嵌入随机凭证与已注册 secret。 |
| **PBT-005** | L1 | Go (`rapid`) · `internal/resource/pbt_test.go` | 磁盘/电量/负载分级与缺测保护（#1460, #1456, #1462） | (a) 告警级别随剩余磁盘/电量单调不增、随负载单调不减；(b) 有效 0 GB 剩余（`DiskUsePct > 0`）与有效 0% 放电电量（`Present && !OnAC`）恒为 `TierRed`；(c) 插电或无电池恒为 `TierNormal`；(d) 任一探针缺测必满足 `Complete() == false`。 | 随机 `Machine` 快照与阈值配置（覆盖 0、阈值 ±1、AC/电池切换与部分缺测）。 |
| **PBT-006** | L2 | Go (`rapid.StateMachine`) · `internal/state/pbt_test.go` | 窗格绑定、跨 Agent 隔离与并行子代理 `bg` 守恒（#1990, #2054, #2055） | 每步与最小参考模型严格等价：(a) 跨 Agent 复用窗格绝不残留前任 `bg`、`turn-error` 或失配 `resume` 绑定；(b) `bg` 计数守恒（`count > 0 <=> HasBg`）；(c) 不同 `%N` 窗格完全隔离。 | `rapid.StateMachine` 随机交错 `BindResume`、`ReuseOtherAgent`、`SetBg`、`ClearBg`、`SetTurnOutcome`、`ClearPaneLifecycle`、`MarkActive/Waiting/Finished`。 |
| **PBT-007** | L1 | Go (`rapid`) · `internal/knowledge/pbt_test.go` | 知识图谱确定性与 `supersedes` 环路终止（#1212, #1174, #1166） | (a) 含 `supersedes` 环路的任意知识条目集合必能终止不死循环；(b) 渲染/折叠输出与输入顺序无关，字节级确定；(c) 非空标题的 `Slug` 确定、ASCII 安全且非空。 | 随机知识条目图（含乱序、Unicode 标题、`[[links]]` 及故意构造的 `supersedes` 链与环）。 |
| **PBT-008** | L1 | Mobile (`fast-check`) · `mobileapp/src/diag/pbt.test.ts` | 三端凭证脱敏口径一致（#1444） | 与 Go `PBT-004` 同构：任意 `>= 8` 字节随机密钥在 `#c=`/`#code=`/`#g=`/`#t=`/`Bearer`/`Authorization` 或 `Diag.secret` 注册后绝不泄漏进诊断记录，且脱敏幂等。 | `fast-check` 随机密钥 + URL/请求头/JSON 组合。 |
| **PBT-009** | L1 | Mobile (`fast-check`) · `mobileapp/src/screens/pendingChatEcho.pbt.test.ts` | 会话乐观回声对账（#1bfc97424, #80c92f03f） | (a) 既有同名旧消息绝不误确认新发送；(b) 新增匹配 turn 无论夹杂多少其他轮次都精确确认一次；(c) 重复回执绝不续期 `receiptExpiresAt`；(d) `queued` 投递绝不提前启动短过期倒计时。 | `fast-check` 随机历史 turn（含无时间戳/重复文案）+ 交错新消息与回执。 |
| **PBT-010** | L1 | Mobile (`fast-check`) · `mobileapp/src/ui/ansi.pbt.test.ts` | ANSI 解析安全与 Live Activity 4KB 载荷有界（#95fb0179c, #2057） | (a) `parseAnsi` 对任意 SGR/OSC8/控制序列不抛异常、输出零残余 ESC 转义、按序保留全部可打印字符；(b) `summarizeActivityTally` 恒满足 `waitingTitle <= 120`、`waitingSession <= 64`、`items.length <= 4`、单条 `title <= 96` 且 `items.length + more == 非空闲活跃数`。 | `fast-check` 随机 ANSI/Unicode 文本 + 含超长标题的随机多状态队列。 |
| **PBT-011** | L2 | Go (`rapid.StateMachine`) · `internal/hqnudge/pbt_test.go` | HQ 唤醒队列投递、草稿保护与吞回车修复（#1294, #647） | (a) 零草稿污染：用户草稿绝不与唤醒载荷合并提交；(b) copy-mode 期间绝不粘贴；(c) 吞回车 `.stuck` 恢复仅补发 Enter（零新增 paste）；(d) 恢复可达且空框后全部排队唤醒最终投递清空。 | `rapid.StateMachine` 随机交错多级入队、用户编辑/清空草稿、copy-mode 切换、吞回车注入与 `drain`。 |
| **PBT-012** | L2 | Go (`rapid.StateMachine`) · `internal/hqwake/pbt_test.go` | HQ 消费水印单调性与跳读拒推（`hq-watermark-wakes`） | (a) 严格单调（乱序/较小 seq 永不倒退）；(b) 跳读 `ConsumeRead(from, to)`（`from > wm`）绝不推进水印；(c) 从 `WatermarkUnset` 首次引导正确；(d) 损坏/负值文件安全回落为 `0` 而非 `WatermarkUnset`。 | `rapid.StateMachine` 交错 `Consume`、连续/跳读 `ConsumeRead`、负值与文件损坏，对照最小参考模型。 |
| **PBT-013** | L2 | Go (`rapid.StateMachine`) · `internal/server/share_pbt_test.go` | 访客分享权限偏序与 `pane_epoch` 失配保护 | (a) 每步恒满足 `input_panes ⊆ view_panes`；(b) `Panes`/`ViewPanes` 严格有序、去重且无空项；(c) 仅当窗格列表变化时触发广播且参数一致；(d) `curEpoch != "" && curEpoch != stampedEpoch` 时 `GrantsStale()` 严格 fail-closed。 | `rapid.StateMachine` 交错部分 `SetConfig` 更新、tmux epoch 变更与 `StampEpoch`。 |
| **PBT-014** | L1 | Go (`rapid`) · `internal/usage/pbt_test.go` | 用量按日台账增量读取代数守恒（%12 跨休眠重复计数） | 任意随机字节切分增量追加（含半截行、跨 >8 天时钟休眠后再续写）经多次 `updateDaily` 累加的各日 `In`/`Out` 总量，与从 0 字节单次全量读取严格相等。 | `rapid` 多日 Claude 逐轮与 Codex 累积 JSONL 生成器 + 随机切块与休眠跨日跳变。 |
| **PBT-015** | L2 | Go (`rapid.StateMachine`) · `internal/hqworkspace/pbt_test.go` | HQ 工作区膨胀、空转重写与归档后 relay 回灌（#2107, #2109） | (a) `HasPendingMessages` 恒等于新鲜 `Read` 且重复稳态检查 0 解码；(b) 已归档 relay 重扫磁盘永不重新进入 `Reconciliations` 且 0 写盘；(c) `Compact` 严格约束热态 `Changes` 上界、保留活跃/非终态/`IntentAttempts` 记录且 `manifest.json` 总数守恒；(d) 空闲 `ScanGoals` 0 写盘。 | `rapid.StateMachine` 随机交错事项/消息变更、事件摄取、滞留磁盘 relay 重扫、认领核销、绑定意图、目标扫描、跨天/跨月时钟跳变与归档压缩。 |
| **PBT-016** | L2 | Go (`rapid.StateMachine`) · `internal/state/pbt_test.go` | 帧/CPU 磁盘截断风暴与跨进程缓存漂移（#2108） | (a) 带缓存的 `PaneFrameWorking`/`PaneCPUWorking` 在随机轮询、时钟跳变、外部改盘和删文件下与纯参考模型 100% 等价；(b) 3s 节流窗内静默轮询 0 磁盘读写；(c) 内容或 CPU 突变立即落盘。 | `rapid.StateMachine` 随机交错 `PollFrame`、`PollCPU`、`AdvanceClock(0..8s)`、`ExternalWriteFrame` 与 `RemoveFiles`。 |
| **PBT-017** | L1 | Go (`rapid.StateMachine`) · `internal/transcript/pbt_test.go` | Transcript `stat` 缓存一致性与 256 KiB 尾部重读风暴（#2108） | (a) `AgySessionTitle`、`agyLastMessageError`、`lastMessageTimeInFile`、`codexLastTurnEventIn` 经任意文件修改后带缓存读与无缓存直读字节级一致；(b) 连续未变更重读 `PerfFileReadMisses` 增量恒为 0。 | `rapid.StateMachine` 随机交错 `ReadAll`、`RewriteTitle`、`AppendAgyLine`、`AppendCodexTurn` 与 `TruncateOrDelete`。 |

---

## 5. 持续迭代机制（「修 Bug → 升不变量 → 沉淀语料」）

后续每修复一个 Tier A 或 Tier B 缺陷时，按以下闭环持续演进高价值 PBT：

1. **先问不变量问题**：「这个 bug 打破了哪条全局不变量？什么样的输入或动作交错组合本应自动发现它？」
2. **优先扩展既有家族，其次新增家族**：
   - 若既有 `PBT-*` 家族覆盖该域：**扩展其生成器或状态机动作集合**，更新并封印设计；
   - 若出现新缺陷家族：**分配下一个 `PBT-xxx` ID**，补齐 4 要素设计并纳入本文目录。
3. **固化最小反例**：不依赖随机种子撞大运，将 shrink 出的最小反例或 seed 永久保留在确定性回归用例或 fuzz 语料中。

### Wave 2 优先演进清单（落地进度与后续规划）

| 优先级 | 状态 | 目标模块 / 端侧 | 规划不变量家族 |
|---|---|---|---|
| **W2-1** | 已落地（`PBT-011`） | `internal/hqnudge` | `rapid.StateMachine` 覆盖 wake 队列投递、草稿保护、copy-mode 暂缓与吞回车 `.stuck` 仅补发 Enter 修复。 |
| **W2-2** | 已落地（`PBT-012`） | `internal/hqwake` | `rapid.StateMachine` 覆盖 HQ 水印单调性、首次引导、损坏文件保护与跳读不推进水印。 |
| **W2-3** | 已落地（`PBT-013`） | `internal/server` | `rapid.StateMachine` 覆盖分享权限偏序（`input_panes ⊆ view_panes`）、广播一致与 `pane_epoch` 失配 fail-closed。 |
| **W2-4** | 待落地 | `internal/radar` + `internal/hook` | `rapid.StateMachine` 覆盖完整窗格绑定 / tmux epoch / 子代理 hook 乱序竞态 / idle 告警重绘防闪烁。 |
| **W2-5** | 已落地（`PBT-014`） | `internal/usage` | 代数守恒属性：任意切分多段增量读取（含 >8 天休眠缺口与半截行）与从 0 字节单次全量读取总和完全相等。 |
| **W2-6** | 待落地 | `mobileapp/src/state` & `internal/server/web` | `fast-check` 多机切换与旧服 in-flight 响应淘汰状态机 + CJK/Emoji 终端折行宽度 `<= cols` 不变量。 |
