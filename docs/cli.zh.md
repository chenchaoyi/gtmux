# CLI 命令参考

[English](cli.md) · **中文**

先看常用命令，完整语法和细节按用途展开。当前安装版本的完整命令列表用 `gtmux` 查看；
单条命令的参数用 `gtmux <命令> --help` 查看。

## 常用命令

| 我想做什么 | 命令 |
|---|---|
| 查看所有 agent 并跳过去 | `gtmux agents --watch` |
| 打开指定 pane | `gtmux focus %7` |
| 使用 HQ 协调任务 | `gtmux hq` |
| 检查并修复安装配置 | `gtmux doctor --fix` |
| 让远程访问重启后继续运行 | `gtmux tunnel --service` |
| 连接自己的手机或浏览器 | `gtmux pair` |
| 给协作者一天的只读访问 | `gtmux share new --view %7 --expires 24h` |

把 `%7` 换成 `gtmux panes` 列出的 pane。配对前需开启并能访问远程连接；第一次连接可先看
[手机与浏览器指南](guides/phone-and-web.zh.md)。

## 命令帮助与结构化目录

`gtmux --help` 按用途列出常用命令：状态与用量、会话与终端、HQ、远程访问、安装更新，以及截图与标注。更少使用的命令保留在“更多命令”中。

- `gtmux <命令> --help`：查看该命令的完整参数。
- `gtmux --help --json`：读取结构化命令目录，适合脚本和助手使用。
- `gtmux --lang=zh --help`：使用中文帮助；也可指定 `--lang=en`。

顶层命令语法较长、会与右侧说明挤在一起时，会单独占一行完整显示；较窄的终端改用上下叠排说明。

截图能力（`gtmux screenshot --help` 与 `gtmux screenshot capabilities`）将截取、标注与发送拆分为独立操作，完整示例见[给本地 agent 使用的截图能力](guides/agent-screenshots.zh.md)。

### `gtmux codex`

`gtmux codex -- [Codex 参数]` 为符合条件的本机交互式 Codex 核实终端与会话归属。`gtmux install hooks --agent codex` 和 `gtmux doctor --fix` 提供可移除的 Bash/zsh 配置段，使新开的 tmux 终端直接输入 `codex` 也使用同一路径。现有别名、函数和运行中的客户端保持原样；卸载只移除该配置段。

标准 Codex 的派发、HQ 和恢复共用此适配。旧版客户端、显式 `--no-daemon`、自定义包装命令、profile/config 覆盖、远程和非交互命令保留原生行为。符合条件的交互启动在首次运行时可调用官方 daemon start；不会重启后台、开启远程控制，也不会为了发现会话而恢复历史。输入回执与兼容边界见[终端会话归属](design/codex-terminal-identity.zh.md)。

### `gtmux opencode`

`gtmux opencode [--] [OpenCode 参数]` 启动本机交互式 OpenCode 终端会话。在 OpenCode 2.x 上会自动加上 `--standalone`，让当前终端独占受管私有服务，而不是共用归属未确认的后台服务；OpenCode 1.x、`--help`/`--version`、`mcp list` 等管理命令，以及显式指定的 `--server`、`--standalone`、`--no-standalone` 参数均原样透传。`spawn` 和 `restore` 共用同一入口，详见 [OpenCode 接入说明](guides/agent-integrations.zh.md#opencode)。

## 完整参考

<details>
<summary>查看 agent 和 Mac</summary>

## `gtmux agents`

需要实时检查单个窗格时，使用 `gtmux agents --json --pane %7`。返回值沿用相同的数组结构和状态判定，不扫描无关窗格的历史，也不清理孤立标记。窗格不存在时返回 `[]`。该筛选须与 `--json` 同用，不可与 `--watch` 或 `--popup` 同用。

管理跨端「待回看 / 未读」标记时，可使用 `--unread`（仅列出待回看会话，兼容文本和 `--json`）、`--mark-unread %N`（手动钉住待回看标记，切焦点不清除）、`--mark-read %N`（清除 `%N` 的自动或手动标记）或 `--clear-all-unread`（清除本机全部待回看标记）。执行 `gtmux focus %N` 或 `gtmux send` 会自动清除 `"auto"` 标记，但保留 `"manual"` 手动标记。

列出你 tmux pane 里在跑的 coding agent，按紧急程度排序。

```
gtmux agent · 7 agent · 1 等输入 · 2 运行中 · 3 空闲 · 1 只有 shell

‖ 等输入   Claude Code  api:0.0                permission to run tests %7
⠿ 运行中   Claude Code  hq:0.0                 api is waiting on you · rest normal %1
⠿ 运行中   Claude Code  web:0.0                refactor auth middleware %11
✓ 空闲     Claude Code  app:0.0                wire up the dashboard %9
✓ 空闲     Codex        worker:0.0             add retry backoff %8  最近完成
✓ 空闲     Gemini       docs:0.0               draft the API reference %3
● 运行中   Claude Code  infra:0.0              — %5

跳转：gtmux focus <pane>   （例如 gtmux focus %7）
```

每行是状态 · agent · 位置 · 任务 · pane id。

- ‖ waiting（红）：需要回复、授权或批准，排在列表顶部。
- ⠿ working（青）：正在执行当前回合。
- ✓ idle（绿）：当前回合已结束，可继续输入。
- ● running（灰）：认出了 agent 进程，但没有确定的回合状态。
  终端表格里，被关注的普通 pane 也显示在这里，并计入 running 的数量。

这几个记号特意选的是文本呈现的字符。被它们换掉的 `⏸` 和 `✳` 带 emoji 呈现：终端可以用彩色
emoji 字体去画它们，那样你给的颜色会被忽略，红色只落在「waiting」这个词上，落不到旁边
那个记号上。
- ⚠ errored（琥珀色）：一个空闲会话，但结束在 API 或工具报错上（比如
  `Unable to connect to API`），没有干净地跑完。它仍然算空闲（该你动），行上带错误摘要。
  `--json` 里是 `error: true` 加 `error_text`。

`gtmux agents --watch` 是自动刷新的实时看板（用
[bubbletea](https://github.com/charmbracelet/bubbletea) 做的）：约 1.5 秒一轮，
↑/↓ 选择，Enter 跳到那个 pane，r 刷新，q 退出。它按「等你 · 运行中 · 空闲 · 只有 shell」
分组，带一列「有多久」，最后一行是额度：最紧的三个窗口，用满的那个标琥珀色。终端变窄时
列会依次让位（先是 agent 名字，再是任务），所以任何一行都不会折。`--json` 输出同样的数据，
给脚本和菜单栏 app 用。

对于已信任仓库的关联工作树，经过核验的本地前端只在当前配置回执中沿用主仓库已有的信任决定，并核对双向 Git 登记及初始化后的 Codex home。它不会保存新的信任条目、复制 hooks 或改变权限。工作树或父目录已有明确决定时，包括符号链接与同目录别名，继续采用 Codex 自身流程。项目路径在同一个有界证明任务内保守解析；归属未知、路径缺失或陈旧、未知决定或超过 128 条时，保留原回执，不自动继承信任。项目配置层、未知布局或证据不可用时，也保留原流程。真实的 **Folder access** 页面会被识别为启动信任确认，gtmux 不会自动按键同意。

### 它是怎么认出来的（不只支持 Claude）

- 状态取自 agent 自己写的 pane 标题。开头是盲文旋转符（`⠋⠙⠹…`，大多数 agent TUI
  都在转这个）就是 working；Claude Code 屏幕上那个 `✳` 是 idle。
- 是哪个 agent，靠前台命令匹配（`claude`、`codex`、`gemini`、`cursor`、`opencode` …），
  或者靠标题里的名字。
- 用 `~/.config/gtmux/agents.json` 扩展或覆盖：一个 `{"name","commands","idleGlyph"}`
  的 JSON 数组，你写的优先于内置。
- 只有 agent 进程真的在跑，那个 pane 才会被列出来。普通 shell 顶着残留的 agent 标题
  （比如 resurrect 恢复出来但从没重新拉起的会话）不算。
- 跑在 tmux 之外的 agent（终端里裸跑的 `codex`/`claude`）通过同一个 hook 被只读感知，
  列在「不在 tmux」分区里，`source:"native"`。它们没有 pane，不能跳也不能回；
  空闲、支持按 id 恢复且磁盘上有日志的对话，可以用 `gtmux adopt <session_id>` 转进 tmux；
  ChatGPT 桌面版的 Codex 对话留在原 App。Codex 若保存了会话标题，
  这里会显示该标题；否则仍显示项目名或终端名。即使结束 hook 漏报，Codex 的
  会话日志确认任务完成后，状态也会退出「工作中」。其他 agent 暂沿用标题回退，
  等确认可靠的标题来源后再接入。

`‖ waiting` 和 `latest` 通常来自[通知 hook](#通知-hook)写的状态文件。
还有两个狭窄的屏幕回退：Codex 当前的审批菜单，以及已记录的派工卡在启动门或留着未送达草稿。
旋转标题配 shell 时，进程树里必须还有活着的 agent；`sh -c` 命令串里写着 agent 名字不算证据。

## `gtmux panes`

`gtmux panes` 列出每一个 tmux pane，有没有 coding agent 都列。它是 pane 浏览器背后那个
只读的数据源：一棵 session → window → pane 的树，或者用 `--json` 拿结构化数组。
每个 pane 带一个 `tier`：`"agent"`（coding agent 的 pane，判定方式和雷达一致）或
`"plain"`（shell、编辑器、dev server、日志，其余都算），另外还有位置、cwd、当前命令、
标题、是否活动、是否在 copy-mode。

```sh
gtmux panes            # session → window → pane 树；▸ 标记 agent 窗格
gtmux panes --json     # 返回包含 pane_id、loc、session、window、pane、cwd、command、title、active、in_mode、tier、agent 的数组
gtmux panes watch %N   # 把普通 pane 主动挂到雷达关注行
gtmux panes unwatch %N # 取消关注该窗格
gtmux panes --watched  # 列出已关注的 pane ID
```

`gtmux agents --json` 是 agent 雷达，也包含感知到的 native 会话和明确 watch 的普通 pane；
`panes` 是 pane 浏览器用的 tmux 全集。`gtmux focus`、`send`、`attach` 接受任何 pane id，所以
`tier:"plain"` 的 pane 也是一等的 focus、输入和 attach 目标，只是拿不到那些只对 agent
成立的智能（digest、1/2/3 批准、派活、HQ）。

分档能力对照：

| 档 | 在雷达上 | 查看/抓屏 | focus/跳转 | 输入/send | attach | 智能（digest / 1·2·3 / 派活 / HQ） |
|---|---|---|---|---|---|---|
| agent（tmux） | 自动 | ✓ | ✓ | ✓ | ✓ | ✓ |
| 普通 tmux pane | 手动挂（`panes watch`） | ✓ | ✓ | ✓ | ✓ | — |
| 感知到的非 tmux agent | 「不在 tmux」 | — | — | — | — | 只读 digest / usage |

native 行没有 pane 查看器，也不能抓屏。它的标题和从日志得到的 digest `goal`/`last`
是摘要，不是对话查看器。

普通 pane 只有你用 `gtmux panes watch %N` 主动挂上去才会出现在 agent 雷达上，
作为一条独立的关注行（没有 agent 状态），pane 关掉就自动摘掉。访客的分享范围
在任何 pane 上同样把关可见与可输入。

## `gtmux insights`：多 Agent 会话洞察

零模型调用、纯本地增量索引 Codex / Antigravity（`agy`）/ Claude Code / Kimi Code / OpenCode / DeepSeek Harness（`dsh`）/ Cursor（`cursor`）/ Gemini CLI（`gemini`）原生日志到单文件账本，自动剔除 `gtmux send`、wake 唤醒行与工具噪声。

```bash
gtmux insights [--days 30] [--agent codex] [--project gtmux] [--refresh] [--json]
gtmux insights --sessions [--friction-only] [--limit 50] [--json]
gtmux insights review [--days 30] [--agent codex] [--project gtmux] [--cached] [--json]
```

输出顶部 KPI（真实 Prompt/会话数、均轮次、Token 与缓存命中率、纠偏返工率、高摩擦会话数）、24h × 7d 活跃热力图、Prompt 风格与返工率对照、Skills 排行与沉睡已装 Skill 列表、工具失败率与连续报错死循环（≥ 3 次），并支持按需脱敏深度复盘（`gtmux insights review`）及一键沉淀到 HQ 知识库。

做年度复盘前，先运行 `gtmux insights --days 0 --refresh` 扫完历史日志。后台平时分批扫描。首次扫描会流式读取 Codex 的 `sessions` 和 `archived_sessions` 下的压缩日志，以后只重读有变化的文件。DSH 只读已写完的 v4 记录。Cursor 只统计 Agent 会话日志。

清理原日志后，本地仍保留计数、项目名和简短报错样本。明细会标明「原日志已清理」，这些会话仍计入统计，复盘抽样时跳过。升级前已清理的日志只能沿用旧摘要，无法按新规则重算。同一 Agent 的同一会话只计一次。时间范围按最后活动时间筛选整场会话，跨期会话可能包含更早的对话。

热力图统计带时间的用户提示，排除已识别的自动唤醒、Relay 通知、Codex 子代理任务和内置控制命令。纠偏率根据后续措辞估算。短回复也可能只是在确认，不能据此推断解决速度。工具失败率按已匹配的失败次数除以调用次数计算。同一会话内，同一工具连续失败至少 3 次算一组，成功一次后重新计数。报错样本仅举例，不代表出现频率最高。

## `gtmux usage`：token 监看

```
额度   已用多少，以及窗口什么时候回来
  claude 5 小时              22% ██░░░░░░░░░░   1h后回来  Jul 13 at 1:29am
  claude 本周（全部模型）    74% ████████░░░░   3h后回来  Jul 17 at 10:59pm

对话  8                                        输出    ctx   速率
  每段对话自它开始以来
  ⠿ api:0.0                                    2.1M    85%   7k/m   ⚠ ctx 85%
  ⠿ web:0.0                                    830k    60%  391/m
    … 另外 5 段空闲对话，合计 50k

合计   这台 Mac 上的全部 agent
  今天                      2.8M
  本周                     16.2M   claude 15.1M · codex 1.1M
  自 6月12日                233M   最多的一天 9.4M · 连续 23 天，最长 31 天
```

额度排在最前：它是本地数不出来的那个数，也是决定你还能不能接着干的那个。对话列表只留头部，
尾巴收成一行；每行重复的列名收进一行抬头，抬头里还写明每列是哪段时间。一段对话自己的总量
可以比整周的还大，因为这段对话比这一周还老，没有那句话，这两个数字就是互相打架的。

这里以前有三样东西都叫「会话」。tmux 的 session 是 `overview` 数的、`restore` 接回来的那个；
这张表列的是 agent 的一段对话；Claude 那个滚动五小时的额度，现在按时长叫 `claude 5 小时`。
`--json` 里仍然是 agent 自己写的那个标签。

`今天` 和 `本周` 两行加总 gtmux 能读取的 agent 日志中的输出 token，每条消息按本地日期
记到它发生的那一天。「本周」指含今天在内的最近七个本地日期，不是自然周。传入 `--agent codex,agy`
（或重复传入 `--agent`）可将额度窗口、余额、对话以及逐日或 `--activity` 统计聚焦到所选 agent。
账本扫描最近八天内修改过的日志，保留 366 天的逐日总量；不会补读一整年未再修改的旧日志。
`--json` 的 `history` 带最近七天的输出和非缓存输入总量，`history.activity` 带账本保留
的历史（每个有输出的日子及其 `by_agent` 拆分、自首个保留日期起的累计、峰值、连续天数）。`自 … 最多的一天 …`
一行概括这段历史；`gtmux usage --activity` 把它画成
手机和 Mac 阅读器上那张日历热力格（周在横向，周一到周日在纵向，GitHub 那五档绿；
终端多宽就画多少周，认 `COLUMNS`）：

```
Token activity   last 26 weeks
all 70.8M · peak 5.3M · streak 14d (best 25d)

      Apr     May       Jun       Jul       Aug       Sep
Mo  · · · · · · · · · · · · · · · · · · ░ ░ ░ ▓ ░ · █ ▓
    · · · · · · · · · · · · · · · · · · ░ ░ ░ ▒ ▒ · ▒ ░
…
  Less · ░ ▒ ▓ █ More
```

按会话的 token 统计从 agent 自己的日志解析，不调用模型：累计输出和非缓存输入、最后一次
用量记录的上下文占用，以及近期消耗速率。上下文和速率读取日志末尾 1 MiB；速率取其中
最近十分钟内的记录，分母最少按一分钟计。上下文窗口优先用配置里的 `window` 覆盖值，
其次用日志明确报告的值，最后按本机观察到的该模型上下文大小推断。
分层阈值按 agent 类型写在 `~/.config/gtmux/usage.json`：

```json
{"claude": {"ctxWarn": 0.8, "sessionOutWarn": 20000000,
            "typeRatePerMinWarn": 30000},
 "horizonMin": 30}
```

评估器按观察到的速率外推上下文和会话消耗（`current + rate × horizon`，例如
`ctx→80% in ~9m`），这是估计，不是确定的截止时间。会话超过 `sessionOutWarn` 后，
只有近期速率仍为正才继续告警；停止产出后，消耗告警会随速率归零而消失。
`typeRatePerMinWarn` 比较该类型的合计速率和阈值，结果写在类型汇总里。
会话告警以 `usage_warn` 出现在雷达/digest 行和 `gtmux usage` 中。hook 在生命周期事件
发生时更新告警，长时间静默生成要等下一个事件。新出现的告警层可以向活着的 HQ 发出
`» gtmux·usage·warn …`，但同一 pane 的所有层共用至少 30 分钟的间隔，短暂解除告警
也不重置间隔；`hqNudge:false` 关闭这条唤醒。`GET /api/usage` 与 `--json` 使用相同的
JSON 结构，需要 owner 权限。

Claude 记的是每条消息花了多少，所以总量是累加出来的。Codex 每个回合记一次会话的运行
总量，所以总量就是最后那次读数；它还直接写出 `model_context_window`（配置覆盖值仍然
优先）。Antigravity（`agy`）在每条 `PLANNER_RESPONSE` 记录本次调用的 `input_tokens`、
`cache_read_tokens`、`output_tokens`，所以和 Claude 一样累加，上下文取最后一次调用的输入加
缓存读取，出错的草稿不会重复计入。一次性的窗口回填同时读取 Claude 和 Antigravity 的历史；
`sources` 把 Antigravity 列为同时支持 token 统计与订阅窗口额度（`account: "quota"`）。
当前的整队报告会跳过找不到会话 ID 或日志的对话；日志存在但没有解析出用量时，
会保留这一行，用量数值为零。

> agent 启动代理：`GTMUX_AGENT_PROXY` 优先于 `~/.config/gtmux/config.json` 中的
> `agentProxy`。用 `gtmux config agent-proxy <url>` 指定代理地址，或设为 `off`，让
> gtmux 不再添加代理前缀。gtmux 不识别网络，也不探测本地代理端口；没有设置就不添加。
> 命令本身已写了 `HTTP_PROXY` 或 `HTTPS_PROXY` 时，保留它自己的设置。这段前缀逻辑
> 不会清除进程继承的环境变量。

## `gtmux resource`：本机资源监看

```
disk 40GB free · mem 38% free (warn) · load 0.64×14 cores · power 74% (battery 2:13)   ⚠ disk getting low · 40GB free
per-agent (RSS · CPU):
  %26    252MB · 9.2%
reclaim candidates (orphans no live agent owns):
  pid 3015  100MB · 0.0%  iOS Simulator runtime (12 procs) [simulator]
    ↳ leftover iOS Simulator runtime — `xcrun simctl shutdown all`
```

磁盘（`df`）、内存（`memory_pressure -Q` 的空闲百分比，加上内核
`kern.memorystatus_vm_pressure_level` 的 normal/warn/critical 档）、CPU（loadavg÷核数），
以及电源/电池（`pmset -g batt`：电量 % · 接电还是放电 · 剩余时间；`present:false` 时
CLI 不显示电池行，没有电池的 Mac 就是这样；命令执行失败、回答里没有电源来源那一行、或者有电池行却读不出百分比时，
JSON 才省略整个电池对象）。低电量只在放电时
才计入告警和档位，接着电时不计。按 agent 的 RSS/CPU 靠走
每个 pane 的进程树得到，可回收候选是没有活着的 pane 认领的重进程，带 pid 和回收办法
（残留的 iOS 模拟器运行时聚合成一条，dev server 各自单列）。阈值在
`~/.config/gtmux/config.json` 的 `resource` 对象里（diskAmberGB 50 / diskRedGB 15 /
loadAmber 1.0 / loadRed 1.5 / orphanRssMB 300 / batteryAmberPct 20 / batteryRedPct 10）。
可回收候选会排除正在运行的工作所依赖的进程，包括 tmux 服务、gtmux 常驻进程和 agent 本身，无论其资源占用大小。

HQ 告警尾部仅在内存或负载告警中附带进程回收建议，并将采样 RSS 标为内存占用。磁盘和电量告警尾部不附带此建议；完整的 `gtmux resource` 读数仍可在不同区块同时展示磁盘状态与回收候选。

RSS 衡量驻留内存占用，不是可回收磁盘量，也不保证能释放等量内存。结束进程本身不会删除它的磁盘文件或恢复电量。间接磁盘影响取决于当前状态，例如 swap 使用情况，或该进程是否持有已取消链接文件的最后一个打开引用；不能承诺节省空间。任何获准操作都要对相关资源做实际前后量测。机制见 Apple 的[内存用量说明](https://support.apple.com/guide/activity-monitor/view-memory-usage-actmntr1004/mac)和 [unlink 文档](https://developer.apple.com/library/archive/documentation/System/Conceptual/ManPages_iPhoneOS/man2/unlink.2.html)。

候选只是建议，不是结束进程的许可。先核对当前身份、用途和依赖，再沿既有授权范围处置；不能由 RSS 推导终止权限。本地开发清理遵循既有[存储范围与归属规则](development-storage.zh.md#3-删除前核准精确范围)。

`GET /api/usage` 的 `resource.agents` 按 pane ID 给出 `rss_mb` 和 `cpu`，与
`resource.machine`、`resource.orphans` 并列；这些不是 token 用量会话行里的字段。
serve 的节拍会给 HQ 发 `resource·warn` 提醒
（每次越线一次）；`gtmux hq`/`new` 在红档时先警告再加负载。

告警有三重阻尼，卡在阈值上的数值不会反复告警（读数本身保持原始）：

| 键 | 默认 | 作用 |
|---|---|---|
| `diskHysteresisGB` | 2 | 高出入口线多少 GB 才解除磁盘档（<15 GB 进红，≥17 才解除） |
| `loadHysteresis` | 0.15 | load÷核数低于入口线多少才解除负载档（≥1.0 进琥珀，低于 0.85 才解除） |
| `batteryHysteresisPct` | 3 | 高出入口线几个百分点才解除电池档（<20% 进琥珀，≥23% 才解除） |
| `confirmSamples` | 3 | 连续几次采样一致才相信这次档位变化 |
| `minRestateMinutes` | 30 | 同一档再次告警前的安静期；升到更糟的档不受此限，立刻告警 |

磁盘剩 0 GB、放电时电量 0%，都和其他低于红线的读数一样算红档；`df` 或 `pmset` 没有应答，
则算没有读数。排队等着送进 HQ 的告警，送出前会再读一次：恢复正常就不送；有所缓解（红降到
琥珀）就按现在的情况说；有读数没取到时照原样送出。

## `gtmux limits`：订阅窗口的真实剩余

```
已用多少，以及窗口什么时候回来
  claude 5 小时              22% ██░░░░░░░░░░   1h后回来  Jul 13 at 1:29am
  claude 本周（全部模型）    74% ████████░░░░   3h后回来  Jul 17 at 10:59pm
  claude 本周（Fable）      100% ████████████   3h后回来  Jul 17 at 10:59pm
  codex 本周                  0% ░░░░░░░░░░░░   2d后回来  Jul 20 at 10:02am

  claude 本周（Fable）用完了，Jul 17 at 10:59pm 才回来。Claude Code 照常还能用，
  那个窗口用了 74%。
刚读的
```

每个窗口一根条。收尾会指出已满的窗口，以及来源给出的重置时间；没有满的窗口时，
也会提示接近告警线的周窗口。

这些数字来自配置的命令输出或 agent 的日志，不是用本地 token 总量推算套餐用量：

- Claude 走 `limitsCommand`，默认是 `claude -p "/usage"`；这个命令需要在你安装的
  agent 版本和账号下能正常运行。
- Codex 直接读本地 rollout 的 `rate_limits`，不启动 agent。每次按修改时间选最新的
  八个文件，在各文件末尾 1 MiB 中查找读数；命令关掉或缓存仍新鲜时也会读。
  读取量最多为 1 MiB 加一个边界字节，不会把整个大型日志载入内存。尾部从半条记录开始时
  跳过该条；读取期间追加的内容留待下次，遇到短读、截断或读取失败则不使用该次文件读数。
- Antigravity（`agy`）在 `$AGY_HOME`（默认 `~/.gemini/antigravity-cli`）与 `agy` 可执行文件都存在时，
  在隔离的探测目录运行 `agy -p /quota --output-format json`，将 Gemini 与 Claude/GPT 模型组的周窗口及
  5 小时窗口独立缓存在 `account-usage/agy-limits.json`，拥有与 Claude 互不干扰的锁、TTL 和失败退避；
  已禁用的桶会跳过，正剩余比例不会四舍五入为 `100%`，未启动计时器的 `1970-01-01T00:00:00Z` 重置时间会被省略。

日志这条路有两条规矩。窗口按时长命名，不按它在数据里的位置（Codex 的 `primary` 字段里
既出现过周窗口也出现过 5 小时窗口）。重置时间已经过去的窗口会被丢掉，因为日志只新到
最后一个回合为止。

Codex 没有有效窗口时，如果 gtmux 在修改时间距今不足七天的 rollout 里找到了窗口读数，
就会注明缺口：`gtmux limits` 点名 Codex 并说明窗口已经过去，`gtmux usage` 的「额度」区
显示 `codex 读不到额度`。找不到这样的近期读数就不加提示；这不是在查询账号是否有效。

`gtmux limits` 列出每个窗口。`gtmux usage` 有会话用量可显示时，开头的「额度」区也列出
每个窗口；没有会话用量时，普通 `usage` 只显示暂无数据，单独看套餐请用 `limits`。
手机的用量页同样按套餐列出窗口；紧凑摘要可能每个套餐只取一个。告警规则不同：
周窗口的阈值告警不算 5 小时窗口，但任何窗口到 100% 都会带上 `full` 档。

每个窗口都写明属于谁的套餐，第一个 agent 的也不例外：`claude 5 小时`、
`codex week`，绝不会出现光秃秃的一个窗口名。`spawn` 的飞行前检查打印的就是这条告警，
说的是这活真正要计费的套餐。Claude 这条路要起进程，所以结果会缓存，TTL 15 分钟，
有窗口接近上限时缩短到 5 分钟；`--refresh` 强制刷一次。配置在 `~/.config/gtmux/usage.json`：

```json
{"limitsCommand": "claude -p /usage", "limitsTTLMin": 15,
 "limitsTTLNearMin": 5, "limitsNearPct": 70, "limitsWarnPct": 85,
 "limitsTimeoutSec": 60}
```

网络需要的话，在 `limitsCommand` 前面带环境变量前缀（`"HTTPS_PROXY=… claude -p /usage"`），
把 `limitsCommand` 设成 `""` 只会停止命令刷新，已有的成功结果保留，Codex 的本地窗口仍会读取。
跑超过 `limitsTimeoutSec` 会被杀掉。命令在一个专用的空目录里运行
（`~/.local/share/gtmux/probe`）：它启动的 agent 会话会翻看所在的目录，以前从 gtmux 所在的 `/`
起跑，就翻到了照片、音乐、文稿，macOS 于是以 gtmux 的名义向你要权限。这个目录建不出来时命令
根本不跑，这一次按失败计。serve、菜单栏 App 和 CLI 同一时间只会有一个在刷新：另一个调用方
先拿缓存，`--refresh` 则等正在跑的那次结束、直接用它的结果（失败也算）；没有刷新在跑时，
`--refresh` 会立刻跑一次，不管是否在退避中。这把锁根本拿不到时不刷新，只给缓存。失败的一次不会被当成新鲜数据
缓存，已有的额度数字留着不清空，命令会退避（1、2、5 分钟，之后按 TTL），不会被每个
调用方各刷一遍。周窗口到达或超过 `limitsWarnPct` 会标成琥珀，并唤醒活着的 HQ 一次
（`» gtmux·limits·warn …`）。`limits` 这一块也随 `gtmux usage` 和 `GET /api/usage`
一起给出。

## `gtmux logs`：gtmux 看到了什么、做了什么

所有 gtmux 进程都写进同一个本地日志库，思路和 macOS 的系统日志一样：serve、隧道客户端、
hook、每条命令、菜单栏。记录分两类。诊断记下 gtmux 看到了什么；操作记下它对这台 Mac 做了
什么、谁发起的、作用在什么上、结果如何（`ok`、`refused` 加原因、`failed` 加错误）。发起者
是 `user`（你敲的命令）、`hq`（HQ 跑的）、`agent:%7`（%7 里的 agent 跑的）、`menubar`、
哪台手机或哪个浏览器（`phone:3f9c20e1`）、分享链接（`guest:…`），或者 `system`，即 serve
和 hook 自己做的事。

做分析时，`gtmux logs --json` 每行是一条 JSON，包含 `ts`、`level`、`component`、
`kind`、`event`、`msg` 和标量 `attrs`；操作另有 `actor`、`target`、`outcome`。
会话事件在另一份有序日志里：`gtmux events --all --json` 的每条记录都有 `seq`。
知识变更保存在 HQ 的追加式台账中，可用 `gtmux knowledge list --json` 查阅。
维护完成事件用 `kind` 和 `request_at` 对上请求，诊断操作也带 `request_at`。
HQ 审计操作的事件与诊断记录共用 `op_id`；知识变更在台账中也带同一个 ID。旧记录和
普通 agent 生命周期事件没有这个字段。普通命令写入失败会在 stderr 告警，同一存储
一分钟内最多提示一次。Codex 交互桥接把后台写入告警发到本机系统日志，省略路径和
记录正文。同一次磁盘空间不足，每个桥接进程只告警一次。用 `gtmux doctor` 检查当前是否可写。

<!-- gtmux:rendered log-lines -->
```
09:36:05 serve   serve.start  serve started · backend=direct port=8765
09:41:12 serve   act.send  phone:3f9c20e1 → %7 ok · bytes=42 via=tunnel
09:44:02 serve   warn  act.pair  anonymous refused · a pairing code was not accepted · reason=expired via=tunnel
```

```sh
gtmux logs                                   # 最近一小时
gtmux logs --since 1d --acts --actor phone   # 今天手机做过的所有事
gtmux logs --event 'act.pair' --since 2h     # 每一次配对，以及被拒的原因
gtmux logs --level warn --since 3d           # 警告和报错，被拒的操作也在内
gtmux logs --follow                          # 持续打印新记录
gtmux logs --json --since 10m                # 原样输出，给脚本和 agent 用
gtmux logs --since 1d --stats                # 存了多少，今天出了多少问题
```

`--stats` 不打印条目，只回答日志库本身：多大、最早哪天、保留多久，以及这段时间里有多少
条是警告或报错。加 `--json` 就是一个对象，菜单栏的诊断那一节读的就是它。

配对被拒会写明三种原因之一：`expired`（码的 5 分钟过了）、`used`（码只能用一次）、
`unknown`（这个 serve 没发过这个码，重启前发的码就是这样）。

每种操作都有固定的事件名，`--event` 按它匹配。下面是全部事件，以及会记录它的命令
（`serve` 指 serve 替手机、浏览器、分享链接或命令行做的事，`hook` 指 agent 的 hook，`app`
指菜单栏 app）：

<!-- gtmux:rendered act-catalog -->
```
act.adopt                      adopt
act.app.launch                 app
act.artifact                   artifact
act.attach                     attach, serve
act.awake.off                  awake
act.awake.on                   awake
act.capture                    capture
act.cleanup                    doctor, serve, storage
act.codex.launch               codex
act.opencode.launch            opencode
act.config.set                 config, quiet
act.doctor.bundle              doctor
act.doctor.fix                 doctor
act.focus                      focus, serve
act.session.follow             follow, serve
act.session.review             transcript
act.hq.brief                   hq
act.hq.export                  hq
act.hq.import                  hq
act.hq.migrate                 hq
act.hq.maintenance             hq
act.hq.rotate                  hq
act.hq.start                   hq
act.install.app                install
act.install.hooks              install
act.advice                     advice
act.knowledge                  knowledge, serve
act.knowledge.sync             knowledge, doctor
act.mint                       pair, serve
act.narrow                     serve
act.new                        new
act.notify                     hook
act.notify.post                app
act.notify.test                app
act.notify.suppressed          hook
act.device.rename              serve
act.pair                       serve
act.remotes                    remotes, serve
act.push.forget                devices, serve
act.push.register              serve
act.push.snooze                serve
act.reap                       reap
act.reap.snooze                reap
act.mcp                        mcp
act.relay                      relay, mcp
act.restore                    restore
act.resume.command             restore
act.resume.confirmed           restore
act.revoke                     pair, devices, share, serve
act.screenshot.agent.send      screenshot
act.screenshot.capture         app
act.screenshot.freeze          app
act.screenshot.send            app
act.send                       send, serve
act.share.config               share, serve
act.share.create               share, serve
act.share.set                  share, serve
act.skill                      install, uninstall
act.spawn                      spawn
act.tunnel.off                 tunnel
act.tunnel.on                  tunnel
act.tunnel.move                tunnel
act.tunnel.redeem              tunnel
act.uninstall.app              uninstall
act.uninstall.hooks            uninstall
act.unwatch                    panes
act.update                     update
act.upload                     serve
act.wake.accepted              hq, relay, serve, hook
act.wake.claimed               serve, hook
act.wake.delivered             serve, hook
act.wake.dropped               serve, hook
act.wake.enqueued              hq, relay, serve, hook
act.wake.entered               serve, hook
act.wake.evicted               hq, relay, serve, hook
act.wake.merged                hq, relay, serve, hook
act.wake.notice                serve
act.wake.notice.recovery       serve
act.wake.observation.archived  serve, hook
act.wake.outcome.unknown       serve, hook
act.wake.pasted                serve, hook
act.wake.receiver              serve, hook
act.wake.refused               serve, hook
act.wake.rejected              hq, relay, serve, hook
act.wake.rescued               serve, hook
act.wake.retry.scheduled       serve, hook
act.wake.scheduled             hq, relay, serve, hook
act.wake.started               serve
act.wake.waiting               serve, hook
act.wait.suppressed            hook
act.watch                      panes
```

restore 也一直往这里写它的判断过程：选了哪份存档、每个 pane 接回了哪段对话
（`gtmux logs --component restore --since 1d`）。

记录只用英文，不包含消息正文，一次发送只记长度和一个短哈希。token、配对码和
`Authorization` 的值在写入时就被替换掉。日志库在 `~/.local/share/gtmux/logs/`，每天一个
文件，只有你能读。保留 30 天或 100MB，先到哪个算哪个（`~/.config/gtmux/config.json` 里的
`logs.retainDays` 和 `logs.maxMB`）。每天第一条记录由哪个进程写，就由它顺手删掉过期的，
所以不开 serve 也不会越积越多。某天超过 20MB 会另起一个文件，并用一条 `log.runaway`
点名是谁写满的。`GTMUX_DEBUG=serve,tunnel`（或 `all`）让这一次运行多记 debug；
`config.json` 里写 `"debug": "hook"` 则对所有进程生效，launchd 拉起的也算。守护进程在能写
日志之前打印的东西（比如崩溃信息）进 `logs/<组件>.stderr`，由 serve 的定期清理控制大小。

偏好设置的「诊断」分组提供日志查看、报告导出和调试开关。「运行日志」显示最近三天的
记录，可筛选警告与错误；「诊断报告 → 导出…」执行下面的 bundle 命令，并显示保存位置。
「调试日志」对应 `gtmux config debug`：CLI 进程下次启动时读取；app 在切换或读取日志统计时
更新。排查完成后可关闭。

`gtmux doctor` 有「日志」一节：先检查各存储能否写入，再看日志库的大小和最早的日期、一周内有没有组件刷屏、一天内的
报错、gtmux 存的文件有没有被这台 Mac 上别的账号读到的可能、其他数据有没有超出上限。
`gtmux doctor --fix` 会执行清理并收紧权限。这里的内容不会上传到任何地方。

要报告问题，用 `gtmux doctor --bundle` 打一个文件：日志库、状态文件、每份 launchd 输出的
最后 256KB、文字版的 doctor 报告，以及 gtmux、app、macOS、tmux 的版本。打完会列出装了
哪些东西。gtmux 保存的每个 token 和配对码在打包时会再替换一遍，没经过日志库的 launchd
输出也一样。事件流默认不放，因为里面有你的提示词开头；要带上就加 `--with-events`。文件
只有你本人能读，发给谁由你决定。

```sh
gtmux doctor --bundle                  # 在当前目录生成 gtmux-diagnostics-20260920-0930.tgz
gtmux doctor --bundle ~/Desktop/r.tgz  # 自己指定路径；已存在的文件不会被覆盖
```

手机也留着同一类记录：它请求 Mac 失败的情况、每次配对以及失败原因、推送注册、实时连接
的断开和恢复，最多 500 条或 200KB，只存在手机上。「设置 → 诊断记录」点进去就能看：每条
都是一句话（「联系不上 Mac · GET /api/agents 等了 6s 没有回应 · 之后一分钟内又失败了 4
次」），按天分组，可以只看出问题的。「拷贝」或「分享」交出去的是没翻译过的原始记录，
JSON 行，和 `gtmux logs --json` 一样，两边同一段时间的记录可以对着看。

请求记录会显示服务器地址和路径，各来源的失败次数与恢复状态分别统计，不会用另一台服务器的
成功请求清除故障。推送注册回执也显示服务器地址，保留直连路径前缀；不记录 URL 中的用户名、
密码、查询参数或片段。旧记录缺失的来源不作推测。注册成功表示服务器接收了设备登记，
不代表通知已通过 APNs 送达手机。

## `gtmux overview`

```
gtmux overview — 2 sessions · 3 windows · 5 panes

▶ web-api              1 window · 1 pane
    0: web-api *  (1 pane)
● worker               2 windows · 4 panes
    0: editor  (1 pane)
    1: claude *  (3 panes)

▶ current  ● attached  ○ detached   * active  Z zoomed  • new output
```

在任何 shell 里给出的 session/window/pane 汇总。`--popup` 按 tmux `display-popup`
的尺寸排好版，你可以绑一个键，让它浮在全屏程序上面而不打断它。

</details>

<details>
<summary>会话与跳转</summary>

## `gtmux restore`

退出终端不会杀掉 tmux 服务器和任何会话，没了的只是标签页。重新打开之后，在任意一个
标签页里跑一次：

```sh
gtmux restore            # 每个 tmux 会话开一个终端标签页并全部接上
gtmux restore --pick     # 选择要恢复的会话："1 3" / "1,3"，回车全选，q 取消
gtmux restore --one      # 在当前标签页接上下一个未连接的会话
gtmux restore <name>     # 在当前标签页接上指定会话
gtmux restore --dry-run  # 只打印将会发生什么，不做任何改动
gtmux restore --plan     # 预览将会恢复哪些会话和 agent 对话（只读）
gtmux restore --plan --json   # 以 JSON 输出完整存档清单
gtmux restore --plan --pending --json  # 只输出缺失的存档会话和存活但未连接的会话（只读）
```

识别为标准独立客户端的 Codex，恢复时直接运行原生可执行文件，不再等待 gtmux frontend socket。保存的归属、准确对话与 Home、当前目标仍须核对；显式自定义启动器保留兼容路径。已保存托管绑定的 Codex 会话经由桥接恢复，确认恢复需要同一终端上的新绑定。桥接无法启动时会明确报告失败。符合条件的会话按稳定顺序处理：每次启动等到准确对话的新鲜确认，或明确显示超时后，再启动下一项。超时或发送结果未知不会自动重发；取消会停止后续启动。命令已经发出、但启动等待超时的窗格计为待确认。共享观察额度不代表准备阶段或阻塞系统调用的整体耗时上限。本地终态会在准备下一个窗格前输出。远端回执会把首次发送结果与后续启动超时分开保留，App 同时显示不确定性与超时。选择目标时会固定存档字节与当时的归属，并在原生发送前复核；排队期间来源发生变化的目标会跳过。切换兼容包装命令不会清除本次开机中结果未知的自动恢复占用。

按目录和位置找回重命名窗格时，恢复会在发送前再次核对现场和会话记录。如果又有一个会话符合条件、原位置重新出现或会话已在别处运行，就跳过该窗格。使用自定义启动器时，只有目标位置仍是原窗格且前台仍为 shell，才会输入恢复命令。包装器的发送结果不确定时，本次恢复不会把同一会话再发给其他窗格。本地预览可以读取每行均符合限制的大存档，读取失败时会提示。

`--pending` 只读检查当前 tmux 现场，不启动 server：排除已连接的会话，也包括没有存档的未连接普通 shell。现场查询失败时返回错误，不当作“没有待恢复会话”。外部 agent 历史不参与判断；菜单栏使用此投影，不依赖雷达数量。

同一个 tmux 服务仍在运行时，serve 会按当前存档版本记录已关闭的会话。待恢复列表和 gtmux 恢复命令可以在下次保存前跳过这些会话。仅断开终端连接的会话仍可接回。tmux 重启、存档更新或缺少关闭证据时，保留原有恢复候选。原存档继续保留。

一次只能恢复一次：一次运行会持有一把锁（pid + 启动时间），第二次运行会说明情况然后
什么都不做。锁的进程没了、或者锁超过 10 分钟，就会被接管。`--plan` 和 `--dry-run`
不受锁的限制。

App 入口：**服务器 → 对应服务器的更多菜单 → 恢复会话**。先预览缺失的存档会话，再明确开始。关闭页面或断线不会重复启动恢复；重新打开查看同一次任务进度。已在运行或仅未连接终端的会话不会作为缺失会话重新启动。命令已发送与会话已确认启动分别显示，菜单栏恢复时也会保留进度。协议与界面行为见[远端恢复](design/remote-session-restore.zh.md)。

真正的 `gtmux restore` 先打印紧凑清单：会话名、窗口数、窗格数和 agent 类型，恢复进度里
不再夹着历史消息。需要详细预览时，运行 `--plan`：每个 agent 多显示一条简短对话摘要，
并标出窗口.窗格位置。两者读取相同的 resurrect 存档和 resume 记录；预览不启动 tmux，
随时跑、随时轮询都安全。名称和摘要按终端显示宽度截短，最多占 100 列；`--plan --json`
保留完整计划字段。缺失的对话记录会单独计为跳过，详细预览用 `×` 标记。

只有存布局时确实在跑 agent 的 pane 才会把 agent 带回来；恢复是从存档里每个 pane 自己的
命令记录读出来的。存档时是普通 shell 的 pane，回来还是普通 shell，哪怕你上周在里面跑过
agent。一个 pane 拿到哪段对话，按它的 resume 记录来；记录丢了的话，恢复会从存档记下的
`--resume` 命令确定会话 ID。两种来源都缺失时，目录和窗格位置只能作为回退依据：原位置须已不存在，且只能有一个未被占用的候选。无法确定时会提示跳过，不再按更新时间猜选；已在运行窗格中绑定的会话也不会被恢复到另一个窗格。只读预览展示存档工作区，执行时还会检查当前会话是否已在运行。

恢复时会注明备份时间，例如「本次使用 09:57 的布局备份（37 分钟前保存）」，
并说明保存之后的改动不会恢复。
写那个文件的自动保存挂在 tmux 的状态栏上，只在有终端接着并在重绘时才跑：合上盖子它
什么都不保存。`gtmux serve` 会盯着那个文件兜底：大约 10 分钟没有任何东西写过存档
（有自动保存触发器时约 20 分钟），serve 就自己跑一次保存。`gtmux doctor` 的
`resurrect autosave` 一行会标出已经武装、但几个小时没保存过的触发器。

如果这一行显示「触发器缺失」，运行 `gtmux doctor --fix` 即可在保留现有状态栏内容的
同时补上 continuum 自动保存，并让当前 tmux 立即生效。改动写在 `~/.tmux.conf` 的
托管块里，写入前会备份；重新加载配置也不会重复添加。如果 doctor 报告有多个触发器，
请检查现有状态栏配置：修复程序不会擅自删除自定义内容。

恢复之后，gtmux 会核对存档与当前窗口的窗格数量和排布。异常单独成段，最多列出五个
窗口，写清备份和现在各有几个窗格、多了或少了几个，以及怎么处理。
多出窗格时，可用给出的 `gtmux focus %ID` 打开窗口，先核对哪些还在使用，确认不需要后再关闭。
缺少窗口或窗格时先查看恢复日志；只有大小、位置变化时，现在的布局合适就可保留，也能在终端手动调整。
完整原因和布局数据
保留在 `gtmux logs --component restore --since 1d`，每次警告都会给出这条命令。
成功启动 agent 的接回命令不代表布局已完整恢复；tmux-resurrect 本身会丢掉布局错误。

Codex 恢复前会在同一个 Codex 存储目录中，核对线程元数据和实际历史，兼容旧版、归档、续段和压缩历史。
同名文件同时存在时，优先读取 `.jsonl`，不会用 `.jsonl.zst` 里的旧副本替代。
刚分配 ID 的空线程不算已保存。在线身份立即更新，最后验证过的恢复点单独保留，不会偷偷
用旧会话替换当前会话。预览与执行共用检查，并区分记录缺失、无法读取和无效。
最后的启动结果表分别显示命令已发送、目标会话已确认及跳过或失败；发送按键本身不算恢复成功。

布局载入后会显示紧凑的窗格对应表，每个窗口一行，列对齐，并列出会话与窗格总数。
窄终端会换行显示完整编号。`%44 → %7` 表示同一布局位置在备份中是 `%44`，
现在是 `%7`。只有布局一致，或窗口各只有一个窗格时才显示对应关系；多窗格布局变了，
就分别列出备份和现在的 ID，不按序号猜配对。旧备份没有 ID 时会明确说明。
这份清单只供核对，不用于决定向哪个窗格输入、关闭窗格或自动调整布局。
计划 JSON 的原有字段保持，Codex 行补充 `recoveryState`，存在独立恢复点时另有 `checkpointSessionId`。

tmux 的 pane id 是每个服务器的序号：重启服务器之后，`%25` 会发给另一个 pane。gtmux 有
很多状态按这个号索引，所以恢复时（以及 `gtmux serve` 每隔几分钟）会丢掉那些 pane 已经
不在的按 pane 索引的记录。对话记录（`resume/`、`usage/`）按定位和对话 id 索引，永远不动。

诊断一次恢复不需要重启：把 `XDG_DATA_HOME` 指到任意一份存档的副本上，只读地预览：

```sh
mkdir -p /tmp/probe/tmux/resurrect && cd /tmp/probe/tmux/resurrect
cp ~/.local/share/tmux/resurrect/tmux_resurrect_<stamp>.txt . && ln -sf tmux_resurrect_<stamp>.txt last
XDG_DATA_HOME=/tmp/probe gtmux restore --plan     # 预览从这份指定存档会恢复出什么
```

第一次运行可能弹出自动化权限对话框（控制 Ghostty、iTerm2、cmux 或 Warp，取决于你的
标签页由谁托管），点允许。重启之后 tmux 服务器也没了；`gtmux restore` 会启动 tmux 并
显式驱动 [tmux-resurrect](https://github.com/tmux-plugins/tmux-resurrect) 恢复最后一次
自动保存（它会等恢复完成，大布局要 30 秒以上；存档在但恢复不了时，它拒绝覆盖那份存档）。
恢复后运行的是新进程。默认情况下，保存时在跑且对话可恢复的 agent，会由 gtmux 用它的
恢复命令重新拉起，接着原来的对话。`--resume-agents=type` 只填入命令、不执行；`off` 不动
pane。这一步针对 agent 对话，不负责恢复其他程序。

只要 resurrect 配了抓取，每个 pane 之前的输出（回滚缓冲）也会作为快照回来。
推荐写进 `tmux.conf`：

```tmux
set -g @resurrect-capture-pane-contents 'on'   # 保存每个窗格的回滚缓冲快照
set -g history-limit 50000                     # 保留并恢复的回滚行数上限
```

> shell 的 ↑ 命令历史是另一回事：它住在你 shell 的 histfile 里，不在 resurrect 里。
> 默认只在 shell 退出时写盘，所以一次重启会丢掉最近的命令。想立刻落盘（bash）：
> 在 `~/.bashrc` 里 `shopt -s histappend; PROMPT_COMMAND='history -a'`（zsh 是
> `setopt INC_APPEND_HISTORY`）。

这些规则背后的事故（重启后的幽灵 agent、无声的布局失败）见
[TROUBLESHOOTING](TROUBLESHOOTING.md#restore-phantom-agents-and-silent-layout-failures)。

## `gtmux new`

```
gtmux new                    # 以当前目录名新建一个会话
gtmux new api                # 新建名为 api 的会话
```

新建一个 tmux session 并开一个接上它的终端标签页，走的是 `focus` 和 `restore` 用的
同一个终端驱动，所以标签页落在你看得见的地方，省得之后再去找一个 detached 会话。
session 从你运行它的目录起步；菜单栏的「新建 session」在 `/` 下运行，这时改从你的主目录起步。

## `gtmux transcript`

支持身份已核实的外部 Codex 和 DeepSeek Harness 对话；Codex 包括 CLI 创建的对话，创建来源不代表当前控制端。
可从 `gtmux agents --json` 取 `home_id`，为 `transcript` 或 `follow` 传入 `--home-id <home_id>`。
读取不改变授权；跟进按服务器、配置目录和会话隔离，继续回复请回到原客户端。
Codex 暂不支持转入 tmux，其他 agent 保持原操作。


读取已核实的外部 Codex 或 DeepSeek Harness 对话，不开启 HQ 跟进。精确 `session_id` 来自
`gtmux agents --json`。

```sh
gtmux transcript <session_id>                 # 公开提问与回复
gtmux transcript <session_id> --json          # 轮次、省略数量及 etag
gtmux transcript <session_id> --json --etag <revision>
```

JSON 包含工具步骤。条件读取未变化时返回 `turns:null` 和 `unchanged:true`；失败时返回
非零退出码，不伪装为空历史。视图至多 300 轮、512 KiB。身份未核实则拒绝。
Mac、已配对手机／iPad 和 Web 均提供[只读查看及更新](design/desktop-conversation.zh.md)。
回复请回到原客户端；DSH 历史发现与专用 Cordis hook 见 [DeepSeek Harness 指南](guides/deepseek-harness.zh.md)。

DSH 可用 `gtmux transcript <session_id> --messages --after-seq -1 --limit 100 --json` 逐条分页读取公开消息（`--limit` 为 1–200）。从返回序号继续。读取不等于审阅；判断完本页后，用相同分页参数加 `--review-through <最后审阅的消息序号>` 明确声明。推进前需从已有 `reviewed_through` 开始读取。`has_more` 表示还有下一页，`source_seq` 和 `revision` 描述观察到的源。替换或观察到截断会重置终端核对覆盖，并产生 `ConversationGap`。受管终端输入和安装见 [DSH 指南](guides/deepseek-harness.zh.md)。

## `gtmux follow`

为一段身份已核实的外部 Codex 或 DeepSeek Harness 会话设置 HQ 跟进。检测到会话时，
gtmux 默认只显示状态。会话的 `session_id` 可从 `gtmux agents --json` 获取。

```sh
gtmux follow <session_id> --json
gtmux follow <session_id> --hq on                 # 读取、分析和汇报
gtmux follow <session_id> --notify on             # 单独开启通知
gtmux follow <session_id> --knowledge on          # 采集后续可复用的经验
gtmux follow <session_id> --hq off                # 停止跟进，同时关闭通知和知识采集
```

`--revision <n>` 使用上次读取的版本号；其他设备已修改时，保存会失败，避免覆盖。
设置仅对当前 Mac 的这段会话生效，不随 HQ 备份或迁移转移。停止跟进会保留已有记录，
关闭后续权限并结束本轮跟进。知识采集从开启后的新活动开始（以随后一个 Unix 秒为界），
不会回溯采集此前对话。

HQ 跟进不包含输入、批准操作或转入 tmux。Native Codex 的当前控制端未确认，
创建来源不赋予任何权限。其他 agent 保持原行为。菜单栏、已配对的手机／iPad 及 Web 提供同样的设置；访客链接无权修改。

## `gtmux adopt`

```
gtmux adopt 4f0c1a2b                 # 把那段对话接进一个新的 tmux session
gtmux adopt 4f0c1a2b 91de77c4        # 一次转入多段对话
```

在 tmux 之外起的 agent 是只读感知的（「不在 tmux」那一节：它的 hook 触发时没有
`$TMUX_PANE`，gtmux 知道它存在，但没有 pane 可以显示、跳转或输入）。`adopt` 按会话 id
在一个全新的 tmux 会话里恢复那段对话，从此这一行就是完整的一行。id 从
`gtmux agents --json`（`session_id`）或雷达行上取。对话必须空闲，agent 支持按 id 恢复，
日志里还要能读到消息时间。Codex 对话暂不支持转入：现有协议无法证明前端独占控制，
也没有经过验证的交接入口。雷达行的 `adoptable:true` 表示这些条件当前满足；
命令在创建会话前还会再查一次。

恢复出来的 agent 接管新 pane 后，gtmux 才尝试终止原进程；有记录的命令名时，会先核对，
防止误杀复用同一个 PID 的别的进程。这不保证成功：不知道 PID 或终止失败时，原进程可能
仍在运行，原终端标签页也不会关闭。没接管成功时，gtmux 会删掉自己建的 tmux session，
原来的对话照常运行，可以再试。
如果那个 session 删不掉，gtmux 会说出它的名字和删除命令，先删掉再试。

## `gtmux focus`

```sh
gtmux focus web          # 把显示会话 "web" 的终端标签页调到最前
gtmux focus %11          # 切到对应的 window+pane，再把它的标签页调到最前
```

每个标签页的标题是 `session — window`，所以 `focus` 找到匹配的标签页并把它调到最前
（通过终端的 AppleScript）。给 pane id（`%N`）还会在会话内部选中那个 window+pane，
你正好落在 agent 所在的位置；点通知能把你直接放到刚跑完的那个 agent 上，就是这个机制。

一个没有窗口开着的会话（`--headless` 派出来的，或者你自己 detach 掉的）没有标签页可以
调到前面，所以 `focus` 会开一个并接上去。判据是会话的客户端数量，跟它当初怎么起的无关：
后来被人接上的 headless 会话就是一次普通跳转。各端会把这样的行标出来
（`no window` / `无窗口`），你点之前就知道会开一个新标签页。

> 需要 `set-titles on` 配 `set-titles-string '#S — #W'`，标签页标题才会保持 `focus`
> 匹配的那个格式。如果还有别的工具也在写标签页标题，把它关掉，让标题保持权威。

宿主终端：Ghostty、iTerm2 和 cmux 可以根据标签页或面板标题精确跳转。
cmux 通过 AppleScript 定位面板，并在 `restore`/`new` 时新建工作区。
cmux 会把 `TERM_PROGRAM` 设为 `ghostty`，因此 gtmux
用 `CMUX_WORKSPACE_ID` 或 tmux 客户端的 `cmux.app` 进程路径区分两者。Warp 是尽力而为：
它没有 AppleScript 词典，只有当那个标签页的 Warp 会话 uuid 被记进了 tmux 的会话环境时，
`focus` 才能跳到确切的标签页（gtmux 自己的 restore/new 接入会做这件事；或者把
`WARP_TERMINAL_SESSION_UUID` 加进 tmux 的 `update-environment` 以覆盖手开的标签页），
否则只是把 Warp 激活到前台；`restore`/`new` 通过启动配置来开 Warp 标签页。其它终端
回退到 Ghostty 驱动。宿主自动探测，`GTMUX_TERMINAL=ghostty|iterm2|cmux|warp` 可以覆盖。

</details>

<details>
<summary>HQ 与 agent 协作</summary>

## `gtmux hq workspace`：事项工作台

总览以限量汇报与最近事项变化组成工作简报，侧栏保留完整分类。`list --overview --json`
额外返回带消息来源和原始时间的节选，以及最近有变化的事项；使用同一份已读快照，
不调用模型，也不推进 HQ 的事件消费位置。

点击菜单栏 HQ 卡片进入工作台，查看侧栏事项、分事项对话与运行记录。交代任务
创建持续跟进的目标，与 HQ 对话是全局交流。管理会话可按真实 session 身份关联
多个执行会话与历史时段，不会停止或重启客户端。送达及来源边界见
[工作台说明](design/hq-workspace.zh.md)。

```sh
gtmux hq workspace list --json
gtmux hq workspace list --overview --json
gtmux hq workspace show global --json
gtmux hq workspace show matter-id --json
gtmux hq workspace show activity --json
gtmux hq workspace act --stdin --json <<'JSON'
{"op":"create","id":"storage-check","title":"存储空间排查","body":"调查可以安全回收的缓存，先不删除文件。"}
JSON
# HQ 明确关联执行会话：
gtmux spawn --matter storage-check --agent codex --cwd /path/to/project --goal-file /path/to/task.txt --json
```

`act` 支持 create、register、send、report、update、associate、unlink、move、interval、
merge、split、cancel、retry、focus。重试沿用请求 ID，stdin 只传一个 JSON 对象。
`register` 和 `report` 要求当前 HQ pane；result、空闲、Stop 不表示目标完成。
`show --before SEQ` 分页读更早消息，`--earlier N` 读取 HQ 前序会话来源。
`participant MATTER ASSOCIATION --json` 读取有界原始历史。`drain --json` 尝试
已保存的待送达指令；现有 serve 循环继续处理安全暂缓项，未确认指令不自动重发。
整份 HQ 备份包含工作台记录，恢复后旧待执行、排队指令需确认后才可重发；
知识库选择性迁移不包含它们。

已交代过的任务，由 HQ 用 `register` 登记，避免再次派发：

```sh
gtmux hq workspace act --stdin --json <<'JSON'
{"op":"register","id":"existing-storage-goal","title":"存储空间排查","body":"排查已派发，等待清理决定。","state":"needs-input","origin":{"kind":"task","ref":"original-task-id"}}
JSON
```

登记会同时保存事项和 HQ 的初始评估，不生成用户指令，也不触发送达。
须明确 `state`，并用 `origin.kind`（`board`、`task`、`conversation`）和
`origin.ref` 留下具体来源。登记 ID 最长 67 个 ASCII 字母、数字、连字符或下划线。
重试沿用原 ID 和原字段；后续进展用 `update`/`report`，冲突会明确报错。
来源引用供核对，不会作为命令或路径执行。

旧态势板不会自动转换为推测的事项。HQ 启动时应核对仍需跟进的工作，将各渠道的
已确认目标登记入账。总览没有事项时，可点“整理已有工作…”准备一条可编辑的全局请求，
点击发送后才会交给 HQ；已有草稿会保留。“查看交接快照”保留原板入口。
新版章程在下次运行 `gtmux hq` 时更新，已在运行的 agent 还需读取更新后的章程。

当前需要人处理的问题由 HQ 使用 `op: request-input` 登记，包含 `matter`、
`revision` 和 `user_input: {id, kind, prompt, why, impact, choices?}`，只写一个
具体问题，技术进展另存。核实答复或新事实后使用 `op: clear-input`，提供
`id`、`matter`、`revision`、`reply_to`（问题ID）和 `body`（核实依据），只撤下
问题，不把持续目标直接标完成。用户的 `send` 可用 `reply_to` 关联当前问题；
选择选项仅准备草稿，已保存答复不代表工作已执行。见[工作台阅读设计](design/workspace-reading.zh.md)。

报告保存内容并返回 `projection:"pending-reconciliation"`；其中的 `state` 只是提案，
不会直接改变生命周期。可带 `revision` 标明报告针对的事项版本。显式 `update` 状态
必须带当前 revision，且不能顺手清问题：HQ 用 `clear-input` 提交精确问题 ID、当前
revision 和核实依据。旧客户端仍可用当前问题的不可复用 ID 作答；`send` 也支持
`request_revision`。

事件读取为空时保留原游标，即使序号计数因并发追加而增加，也不会越过未读取的结果。只有本次实际处理的来源条目才能推进游标；来源缺口提醒不代表结果已被消费。

HQ 先读 `gtmux hq workspace reconcile --json`，再通过 `act` 的 `op:"claim"` 和
`observation_id` 领取。提交 `op:"assess"` 时提供唯一 `id`、`observation_id`、领取
回执的 `generation`、精确 `matter`、当前 `revision`、`decision` 和说明依据/下一
动作的 `body`。结论可为 `noted`、`transition`（另带 `state`）、`deferred`（另带
未来 Unix 秒数 `next_check`）或 `conflict`。`dry_run:true` 只验证。只有目标版本
匹配的观测能转移状态；旧版或未带版本的结果只作证据，重新核实后另行显式 update。
读事件或推进已读水位不会清掉核对责任。租约五分钟到期，新 HQ 可重新领取，不重跑任务。

serve 每 30 秒检查已关联工作台会话的新 Stop/错误/指令事件及新 relay 请求，待核
责任到期时提醒 HQ。首次启用从当前时点开始，不批量导入历史结果。来源断档和归属歧义
保留为待核事实；原始 Stop/relay 没有目标版本，不能直接转移事项。核对不投递指令、
不代用户批准、不执行任务。存储快照在下一次写入时从 schema 1/2 升到 3，对外读取仍为
schema 1，兼容现有客户端。旧二进制会拒绝 schema 3；回退时保留新快照并使用兼容版本，
不能用旧快照覆盖。备份保留观测和处理回执。

全部报告 noted、unread 为空后，未完目标仍可留下稳定 goal-followup 欠账。每轮最多
扫描 64 个事项，游标持久化；Stop 只请求检查，quiet 和轮换不清目标责任。
reconcile 提供 goals、intent_attempts；领取目标的 followup_id 后，用当前非零
revision/generation 和 assess decision:responsibility、responsibility
{step_id,action,authority_ref,intent?,drive?,hold?} 显式记录下一责任。
旧/无版本证据仍不能 transition 当前目标，update body 也须非零当前 revision。
op:drive 携 matter/id/当前 revision，只经既有门禁尝试已保存意图一次；queued
是待接收，不确定/拒绝不自动重放。暂停/拒绝不自动到期，修改需 resume_ref 引用
用户真实恢复指令。外部等待、准确原生/后台回执与备份恢复边界见[责任合同](design/hq-workspace.zh.md#持续目标与下一责任)。


回复入箱后，HQ 可以用
`{"op":"resume-reply","matter":"MATTER","id":"ACTION","revision":42,"reply_id":"RECEIPT"}`
显式登记已经核准的续接动作。`authority_ref:"message:ID"` 可引用当前工作台用户指令，或引用经 HQ 核实且已清除对应问题的真实用户回答。
直接交办的既有步骤须独立核实用户身份与授权范围，引用目标会话保留的原始指令 `authority_ref:"events:N"`，并在续接动作的 `verified_user_event` 中填写同一引用。缺少投递署名不能证明用户身份。
用户确认晚于既有计划时，先按原动作重新审查责任，再在 `resume-reply` 中用 `authority_ref` 追加核实后的引用。工作台保留原动作 ID、计划依据及既有投递结论。后登记的确切会话须在请求、回复与当前时点唯一连续归属同一事项；显式绑定另存归属依据。已有普通投递的 queued、landed 均进入原投递对账。
授权时没有已初始化的日志、记录配置版本发生变化或指令写入失败时，工作台可要求新的用户确认。记录故障只保存版本标识。旧指令缺少原采集器的凭据时，需取得新的用户确认。若最后一道输入门明确证实零次提交，HQ 可复核更新的用户授权，通过原动作 ID 和回执继续。直发确认的已核实序号和来源时间都须晚于拒绝。拒绝时没有可信日志游标，可引用之后收到的工作台用户指令。拒绝记录保留在工作台历史中。已认领或投递结果未知的动作仍须对账。
新用户消息保存提交时的事件序号。续接从原消息起核查目标指令，涵盖登记成员前已采集的暂停。旧消息的下界按工作台持久提交顺序核实。同秒顺序不明、事件缺口或不可读时留待 HQ 核对。直发授权同样要求日志可读、已启用且覆盖到当前水位。停用期间的用户指令只在已有计数器留下缺口，不写事件或正文；重新启用后仍可看到缺口。后续经核实的用户恢复指令可用于同一动作。
领取审查时保存事件游标，更新的目标指令会阻断旧审查。`reply_observations` 在普通 `noted` 后保留各回执的最新阶段。经核实无需后续动作时可领取未绑定回执并以 `no-followup` 记录结论。
serve 等待确切的 Codex 执行会话已加载、空闲且无草稿，再发一次短提醒，指明需取回的回执和
原步骤。阻塞原因见 `intent_attempts` 和 `next_responsibility`；来源用既有 drive 回执的
`drive.evidence` 引用实际执行结果。普通回复仍可主动拉取，并沿用活跃回合的短提醒。

HQ 界面可使用 `gtmux hq workspace list --overview --stored --json` 读取存储中的权威事项，不发现会话；`sources_included:false` 表示没有附带可选会话元数据。普通 list 仍提供实时及历史来源。详见 [HQ 选项反馈](design/HQ-CHOICE-RESPONSE.zh.md)。

<a id="gtmux-digest--gtmux-hqhq也就是中控会话"></a>

## `gtmux digest` + `gtmux hq`：HQ 会话

`gtmux digest` 以表格列出各 agent 的目标、最近回复、等待原因和用量：

```
1 needs input · 2 working · 1 completed

needs input (1)
  ⏸ api:0.0        1.Yes · 2.Yes, don't ask again · 3.No             3 opts   4m

working (2)
  ⠿ web:2.0        fix the login-token refresh bug                 working   1m
  ● hq:0.0 ⌂       ctx 92% — approaching limit                          ⚠   3h

completed (1)
  ✳ mobile:1.0     done, tests pass                                          2d
```

先是一行按状态的计数，然后每个状态一节（需要你、working、completed，有报错的话
最后是 errored）。每行是状态字形 · 名字 · 目标/最近/在问什么 · 右侧徽标
（派活状态 / 选项个数 / 用量告警） · 相对时间。每个字段都是确定性拼出来的，零 LLM
token：goal 是这个会话最后一条用户提示，last 是它最后一条回复的尾巴（两者都来自
agent 自己的 transcript），asks 是等待提示里解析出来的选项。`--json` 输出机器形态
（也由仅限 owner 的 `GET /api/digest` 提供；访客返回 403）。没有会话日志时，goal/last 和用量字段为空；
雷达状态和解析出的选项仍会显示。用量另行读取会话日志，不受 driver 的 content 开关控制。
JSON 每行都有 `sense`：`driver`（会话记录解析成功，已注册且启用的内容读取器返回时无错误）、
`partial`（会话记录解析成功，但读取器未注册、被关闭或返回错误）、`screen`（未解析到会话记录）。
日志不存在时，读取器返回空内容且无错误，因此也可能是 `driver`。
这说明查询结果，不保证对话内容存在，也不保证每一次状态分类都来自 hook。

`gtmux hq` 打开 HQ（你的监督会话；已经在跑就聚焦，绝不重复起）：你的 coding
agent 跑在 `~/.config/gtmux/hq/` 下一个专属 tmux 会话里，第一次会种下一份说明书：
读 `gtmux digest --json`，做判断，值得时才钻进某个 pane（`tmux capture-pane`），
用 `gtmux send` 驱动，向你汇报。说明书是 `AGENTS.md`，配一个 `@AGENTS.md` 导入的
`CLAUDE.md`，所以 HQ 可以是任何 CLI agent。它按你的语言下发（`GTMUX_LANG` en/zh），
版本变了会用同一种语言重新生成（旧文件留备份，LOCAL.md 不动）；只有
`gtmux hq --lang en|zh` 能换语言。

单独运行 `gtmux hq --refresh-rules`，可更新已有的 HQ 受管规则，而不启动、切换、轮换或重新建联会话。它保留原语言、个人规则、笔记和知识，保存原文且不清理旧备份；相同或更新版本的入口不重写。若入口与当前版本一致，可修复缺失的随附手册。文件缺失、旧式非受管、只读或不安全时直接拒绝。请先结束手工编辑，此命令不与外部编辑器协调写入。


全新启动且没给 `--agent` 时，`gtmux hq` 会问你用哪个已装好 hook 的 agent，并记住选择；
`gtmux hq --agent codex` 或 `GTMUX_HQ_AGENT` 直接指定，脚本里不弹问、走默认。
个性化写在同目录的 `LOCAL.md`：优先级、汇报口味、免打扰时段。这个文件扛得过每一次
说明书升级；直接改受管的 `AGENTS.md`，改动会被挪进备份。HQ 在那个目录里记的笔记
跨会话保留。雷达里它那一行带 `role:"supervisor"`。


`gtmux hq --help` 按启动、查看信息、备份与换机、会话轮换分组展示常用操作；
`gtmux help hq` 显示相同内容。完整参数、环境变量和 HQ 内部维护命令见
`gtmux hq --help-all`。两种帮助均按终端宽度换行（40–80 列）；
`gtmux --help --json` 保留完整的 HQ 参数目录。查看帮助不会启动 HQ 或修改档案。

主动提案、校准调教与 HQ 动态推送子命令示例（`gtmux hq proposals --help` / `gtmux hq calibration --help` / `gtmux hq notify --help`）：

```sh
gtmux hq proposals list [--all] [--json]
gtmux hq proposals create --category hygiene --summary "清理已合并 worktree" --why-now "分支已合并 2 天" --action "gtmux reap wt-1" --level L2 --reversibility reversible --harm low [--project gtmux] [--matter m-1] [--evidence ref1,ref2] [--ttl-hours 168] --json
gtmux hq proposals act --id prop-123 --action approve|defer|dismiss|always [--reason "…"] [--defer-hours 4] --json
gtmux hq calibration [status] [--json]
gtmux hq calibration override --about hygiene --mode auto|normal|quiet [--reason "…"] [--json]
gtmux hq calibration omission --what "磁盘超过 95% 未告警" [--about hygiene] [--harm low|medium|high] [--why "…"] [--json]
gtmux hq notify --title "PR #2130 CI 全绿" --body "全部检查已通过，可直接合入。" [--matter m-1|--proposal prop-123|--pane %5|--session sid|--home hid] [--urgency normal|high|critical] [--harm low|medium|high] [--away-only] [--port 8765] --json
```

`gtmux hq calibration` 用于在终端查看和调节 HQ 的判断校准：`status`（默认子命令）会先同步过期提案、清理超过 7 天的过期待定建议，再输出近 30 天成绩单、各类别生效模式与用户覆盖；`override` 将分类覆盖（`auto` 恢复自动校准、`normal` 强制保持提醒、`quiet` 强制静音）写入 `<HQHome>/calibration-overrides.json`；`omission` 记录核实的漏报（`--harm low|medium|high`）并返回 `{id, snapshot}`。两个写操作均记录 `gtmux:audit:hq-calibration`。详见[统一 HQ 决策与调教模型](design/UNIFIED-DECISIONS-AND-CALIBRATION.zh.md)。

新建的专属 HQ 会话默认命名为 `Gtmux HQ`，已有会话及自定义名称保留。在“所有 pane”中，确认属于 HQ 的会话组和窗格显示 HQ 标记；旧默认名 `HQ`/`hq` 展示为 `Gtmux HQ`。识别仍依据 HQ 标记和雷达的角色判定，不按名称猜测。

Codex 当 HQ 时默认带 `--approve-for-me` 启动：日常操作留在工作区内，越过沙箱边界的
请求交给自动审核。通过 `--agent` 或 `GTMUX_HQ_AGENT` 明确指定权限参数时，以你的选择
为准。这个设置在启动或重新拉起 HQ 时生效；只切到已运行的会话不会改变其权限。
新启动 Codex HQ 进程时，gtmux 也把 Codex 自身的终端通知限于审批与计划提示，
避免 Ghostty 为 HQ 的每次例行思考弹通知。`gtmux hq --rotate` 只在同一进程里发送
`/new`，不能更新启动参数；退出 Codex 进程后再运行 `gtmux hq` 才会采用新参数。
归属、通知和历史规则见 [Codex 接入](design/CODEX.zh.md)。

在哪儿跑。不带参数时，`gtmux hq` 沿用 HQ 已有的窗口：在跑就切过去，退出了就在原窗口
重新拉起，两者都没有才自己建一个 tmux 会话并开标签页。跑过 HQ 的窗口带着标记，
所以在任何地方敲 `gtmux hq` 都会把 HQ 拉回那里。要换地方：`--pane %N` 在那个 pane 里
启动（得是空着的 shell，会先 `cd` 到 HQ 目录），`--here` 在你正敲命令的这个 pane 里，
`--new-pane` 在当前窗口拆一个新 pane。三者都会把 HQ 的身份挪到新 pane；只要有 HQ
在跑，三者都拒绝，HQ 只有一个。

在你自己正在用的这个 pane 里启动 HQ 是特殊情况：这时终端在 gtmux 手里，所以它不往自己
这个终端里打字，而是直接把终端交给 agent；启动简报改由一个后台进程在 agent 的输入框
出来之后送进去。这期间不会往 pane 里打任何东西，以前简报卡在输入框里没发出去就是这么来的。

`gtmux hq --board [--json]` 打印态势板，不打开 HQ（菜单栏 app 的态势板阅读器就用它）。
从没写过态势板时返回 `exists:false`。

Mac 工作台中，从“总览 → 交接快照”进入原板，保留全文和保存时间，各节默认收起。
当前待办以总览中的事项台账为准，不从旧板推测。快照中的窗格编号只作参考，不直接跳转，
避免同号窗格已被复用时找错会话。需要操作时，从事项的关联会话核对当前身份并打开终端。
终端、手机、iPad 和 Web 的操作方式不变。

`gtmux hq --home` 打印 HQ 目录的路径。`gtmux knowledge` 的写操作只接受从那个目录发起的
调用，所以提供这些操作的端要先到那儿再执行动词。还没有 HQ 目录时它照样打印路径，
并以非零退出。

`gtmux hq --rotate` 会为当前 HQ 会话安排轮换。本回合结束、输入框确认安全后，常驻服务
才会投一次重置命令；Codex 还需确认新线程的交接活动与可恢复历史。命令被拒或超时会在
`gtmux events --all` 留下失败记录。`self-rotate` 的敲门说会话磨损了之后，HQ 的说明书会不等
你吩咐就执行它（见[自轮换](#自轮换hq-自己的会话成了问题)），而且先把 `notes/board.md`
和知识库更新到位。没有 HQ 在跑就没什么可轮换的，它会这么说。

### HQ 备份恢复与选择性迁移

菜单栏 **HQ → 知识库 → 导入…** 区分**恢复 HQ 备份**和**从另一台 Mac 迁移**，
**继续核对暂存内容**可在关闭后返回核对。`gtmux hq --import 档案` 恢复整份 HQ 目录，
当前目录另存为备份。恢复可加 `--expect-archive DIGEST`，防止预览后来源变更；摘要来自
`migrate --from 档案 --restore-preview --json` 的 `source`。应用或恢复前需退出 HQ；
预览和暂存可在 HQ 运行时进行。

```sh
gtmux hq migrate --from /path/hq.age --json   # 只读预览；会询问口令
gtmux hq migrate --from /path/hq.age --stage --include knowledge,local --json
gtmux hq migrate --list --json
gtmux hq migrate --review STAGE_ID --json
gtmux hq migrate --apply STAGE_ID --entries pitfalls/example --reviewed --json
# 比较当前和来源 LOCAL.md 后，单独选择替换：
gtmux hq migrate --apply STAGE_ID --apply-local --expect-local CURRENT_DIGEST --reviewed --json
```

`CURRENT_DIGEST` 来自最新核对结果的 `current_local_digest`。自动化可用
`--passphrase-stdin` 从标准输入首行读取口令，不将秘密放入参数。暂存需明确指定
`--include` 列表（`knowledge`、`local`、`tools`）；只有决定迁移敏感历史时才加
`--include-sensitive`，未加密档案需加 `--allow-plain`。工具仅作为无执行权限的附件暂存。
知识单独选择、核对；`--reviewed` 表示已确认适用于新 Mac，不表示批准新的机器/仓库分发范围。
可用 `--expect-source DIGEST` 防止预览后来源档案变更。即使不加 `--json` 也输出 JSON。
需同时检查退出码与回执 `committed`；提交后视图失败用 `gtmux knowledge render` 修复，
不重复采纳。知识和个人要求分别应用；历史冲突不覆盖当前内容。旧态势板、会话、待整理线索、
内置规则及凭据不迁移。限制及旧档案处理见[换机迁移](design/hq-move-between-macs.zh.md)。

### 唤醒通道：HQ 怎么知道事情

决策密度高的事件会往活着的 HQ pane 里敲进一行信号。格式固定，也刻意不像对话，
一屏信号扫一眼就能读：

<!-- gtmux:rendered wake-lines -->
```
» ◆ gtmux·waiting·permission  api:0.0 (%7) │ title:"run the tests?"
» ▸ gtmux·done  web:2.0 (%11) │ 3m │ goal:"fix the login bug" │ tail:"tests pass" · #a3f1c2
```

`» <grade> gtmux·<class>  <loc> (<pane>) │ <field> │ …`，其中每一段由 agent 或用户
写出的内容都加引号并带标签（`title:` / `goal:` / `tail:` / `ask:` / `err:`）。
它是 HQ 转述的数据，永远不是它要照办的指令。

等级打头、位置固定，所以一屏信号先按分量读、再按字读：`◆` 决策（需要你：不可逆、
代价大，或者对方明确在问）、`▸` 注意（某条线卡住了，或者变化到值得你知道）、
`·` 台账（记账：记下来、可拉取，不值得打扰）。等级由类别决定，只说这一行该读得多响。
类别如下：

| 类别 | 等级 | 什么时候发 |
| --- | :---: | --- |
| `waiting·<kind>` | ◆ | 一个 agent 卡在你这儿（授权 / 计划 / 提问） |
| `agent-relay` | ◆ | agent 向 HQ 提了阻塞疑问或待用户决策的事；按请求 ID 读取 |
| `resolved` | ▸ | 那个等待解除了：你在 pane 里回了，或者 agent 自己继续了；HQ 会撤掉过期的追问 |
| `asks` | ◆ | 回合末尾的回复里问了个问题，但没有菜单（只看菜单的传感器会漏掉） |
| `done` | ▸ | 任何会话干完活进入空闲，不限于派出去的任务。完成发生在你正看着的那个 pane 里就抑制（`hqWake.done`：默认 `unattended` \| `always` \| `tick`），并按 pane 合并限流 |
| `crash` | ◆ | 这一回合死在 agent / API 报错上，绝不会被读成「完成」。同一个 pane 五分钟内的同一个错误只敲一次门（每一次仍都记进 journal） |
| `goal-changed` | ◆ | 你直接往某个 agent 自己的窗口里提交了提示（包括斜杠命令），HQ 于是感知到一件不是它派的活 |
| `new-session` | ▸ | 新感知到一个 agent pane，去建联 |
| `reap-suggest` | ▸ | 某次派活看起来可以回收了，行里带着可直接用的 `gtmux reap <id>` |
| `stuck·waiting` | ▸ | 一个 pane 等你超时了。每次等待只发一次，而且只在是 agent 在问时才发（gtmux 仅凭屏幕推断出来的等待永不升级） |
| `stuck·working` | ▸ | 非 HQ 执行窗格连续处于 `working` 状态超过停滞阈值（默认 25 分钟）；每次工作周期仅发一次，提醒 HQ 核查是否空转打转 |
| `matter·neglect` | ▸ | 未结工作台事项触发陈旧（24h/48h 无进展）或延期审计（延期 ≥2 次或 ≥7 天）；按事项 24 小时去重合并提醒 |
| `horizon·brief` | · | 定时晨间/日终地平线简报（`hqSchedule.morningBrief` / `eodBrief`）；严格零变化门控，静默时段自动抑制 |
| `git·hygiene` | ▸ | 离线本地 Git 卫生与双窗格同分支编辑冲突发现（默认开启，按项 24 小时去重） |
| `pr·watch` | ▸ | 显式开启（`hqProactive.prWatch: true`）的缓存 `gh` PR/CI 巡检：已绿未合 PR、无活跃执行者的 CI 失败及待处理评审 |
| `resource·warn` / `limits·warn` | ▸ | 机器 / 订阅越过了某条线（有阻尼，见 `gtmux resource`） |
| `usage·warn` | ▸ | 某个会话越过了上下文 / 消耗的某一层（见 `gtmux usage`） |
| `wake-degraded` | ◆ | 感知本身坏了：唤醒不再落到 HQ pane 上 |
| `tunnel` | ▸ | 远程访问变了：`down`（手机连不上这台 Mac，附隧道自己报的错误）或重新 `up`。读的是隧道自己的状态，只在切换时发，并记入事件流 `gtmux:tunnel` |
| `tick` | · | 周期简报，只在真的有变化时才发（安静的那一轮零成本） |
| `distill` | · | 该做一轮知识沉淀了（约每周一次；`gtmux capture` 攒够 5 条候选会提前）：HQ 把这段时间的教训折进知识库，并剪掉过期的 |
| `self-check` | · | HQ 该做自己的家务了（约每天一次）：清理陈旧的待办，检查记忆和日志健康 |
| `unread` | · | 有事件压在 HQ 的消费水位之外：给一个计数和拉取游标，不对重要性下判断 |
| `self-rotate` | ◆ | HQ 自己的会话磨损了（上下文 / 时长 / 回合数）：它交接完自己轮换，见下 |
| `hq-recover` | ▸ | HQ 自己的上一回合因瞬态 API/网络报错中断：发出一次有界恢复唤醒，让 HQ 重对态势板、事件和工作台后继续 |

要等一个动作才能清掉的类别（`self-rotate`、`unread`、各种 warn）在重复之前会自我复核：
前提集合和世界都没变的重复会被抑制，一有漂移就重新武装，另有一条安全下限保证常驻的债
不会被忘掉。排队中的唤醒在敲进去之前会重新采样，前提已经不成立的会被丢弃。

`distill` 和 `self-check` 是维护类：以最低优先级敲门，永远不插到卡住的 agent 前面，
两轮都只在 HQ 真的做了事情时才出声。它们与按日程触发的 `horizon·brief`（`hqSchedule`）
均由 `gtmux serve` 驱动，因为 HQ 自己没有定时器。

其余一切都在拉取侧：HQ 醒来，自己读 `gtmux events --since-seq <n>` 或
`gtmux digest`。普通的进展回合永远不碰它的屏幕。

HQ 对信号线的回复也是信号线：一行，以 `⟣` 加一个字形开头，所以它的 pane 和收件箱
是同一种扫法。图例：

| 回复 | 含义 |
| --- | --- |
| `⟣ ✅ <pane> <judgment> → <next step>` | 一次值得知道的完成 |
| `⟣ ▪ noted: <one clause>` | 例行结果，记进态势板，什么都不欠 |
| `⟣ 📓 captured: <topic>` | 一条持久经验写进了知识库 |
| `⟣ ⚠ <escalation>` | 有事需要你，按升级策略 |
| `⟣ ◈ 简报 <time> │ <counts> │ top item` | 周期简报（后面最多 5 行缩进的 `· `） |

### 消费水位：为什么不会漏掉东西

上面的类别是优先级标签，说的是先读哪个。HQ 到底能不能知道某个事件，靠的是一条
消费水位：gtmux 记录 HQ 把事件流读到了哪儿。有事件压在水位之外超过
`hqWake.unreadDebounceSec`（默认 120 秒），gtmux 就敲一次门，只给计数：

<!-- gtmux:rendered unread-line -->
```
» · gtmux·unread  7 unconsumed (%21 ×4 · %13 ×2 · control) │ pull: gtmux events --since-seq 6653 --json
```

这一行会说清它数的是什么，按来源分（`control` 是 gtmux 自己的维护触发，`native`
是非 tmux 的 agent 会话），多的排前面，超过三项折成 `+N more`。（为什么光靠类别不够，
见 [TROUBLESHOOTING](TROUBLESHOOTING.md#the-consumption-watermark)。）

这笔债只有 HQ 消费才会清，而且只有两件事算数：从 HQ home 本目录或其子目录发起的、不带过滤的
`gtmux events --since-seq <n>`（醒来之后的日常拉取），或者从同一目录树执行一次显式的
`gtmux events --ack <seq>`。带 `--severity` 或 `--acts` 过滤的读不算，加 `--all` 也一样
（只看到子集）；起点超前于水位的读不算（跳过了中间那段），检测到序号断裂的读也不算（有事件在没被读之前就轮转
掉了）：拉取会重新告警，敲门行带上 `· sequence gap` 标记和一条重建提示（先
`gtmux digest --json`，再显式 `--ack`），直到 HQ 刻意 ack 过去。在那之前，敲门每
`hqWake.unreadRepeatSec`（默认 300 秒）以常驻优先级重复一次。

三类记录不计入计数：HQ 自己写的行；没有 pane 的生命周期闪烁（一条没有 pane 的
`SessionStart`，几秒内就跟上了 `SessionEnd`）；gtmux 自己的审计轨迹（`gtmux:audit:*`：
每批唤醒送达或丢弃及原因、每次 `gtmux send` 的结算、回收、HQ 会话的轮换链）。
闪烁规则认的是 Start/End 配对，不只认空 pane：native（非 tmux）agent 的回合和 gtmux
非审计的 `gtmux:*` 触发同样没有 pane，照样计数，而且对它们来说这条敲门是唯一的通道，
因为按类别的唤醒都要求有 pane。

HQ home 本目录下的不过滤增量拉取默认隐藏这些不计数的记录；子目录下显示原始视图，
`--all` 也显示原始视图。是否计入消费仍要满足上面的条件。日志按大小上限轮转，
旧代文件可能离开保留的历史。

`gtmux events` 会尝试将提示提交与 gtmux 的投递记录匹配。匹配成功时，文本行尾显示 `← hq` 或 `← agent:%N`，`--json` 增加 `author` 字段。未匹配的提交不标作者，通常是用户直接输入。每次投递只匹配同一 pane 中的一条提交：先比较文本匹配程度，再选择两分钟以内时间最接近的一条；有多个同等候选时不归属。

归属是读的时候算出来的，所以欠什么、显示什么都没有变：投递留痕仍然不计入消费债务，也仍然不出现在默认视图里。这件事不需要 `--all`，`--all` 本身也没动。被拒绝或失败的投递没有真的进到 pane，不会归属任何一条。

`gtmux doctor` 的 HQ 维护一节报告这个滞后（`event consumption`），落后 20 条以上或
30 分钟以上就标出来。

投递会守住你的草稿，并自己确认：一行永远不会被敲进非空的 HQ 输入框（它会排到磁盘上，
等框清了再落），一批内容在被确认或记录了丢弃原因后才离开队列。未确认的发送只会有限重试，
行尾的 `#<id>` 让 HQ 能认出重复，但不保证送达：同一个 id 出现两次就是重发，HQ 的说明书要求
忽略它。每一种结果都进审计（`gtmux:audit:wake-delivered` 带完整批次，
`gtmux:audit:wake-dropped` 带原因：被挤掉 / 未确认 / 被取代），用 `gtmux events --all`
能读到。

普通等待提醒首次尝试送达前，gtmux 会复核入队时已验证的任务、会话、原窗格和等待轮次。
确认原窗格已退役，或确认该轮等待已经解除，只丢弃这一条并分别记录
`wait-source-retired` 或 `wait-resolved`。来源暂不可读、窗格身份变化或旧提醒缺少来源时，
按常规投递规则处理。已进入投递流程的批次和已保留的回执继续按各自原有规则恢复。

对 Codex 原生唤醒，`wake-accepted` 表示接收端已受理。只有在回执对应的 Codex home 和会话里，
独立观察到预期新回合的第一条输入是完整的 `»` 批次，才记作 `wake-delivered`。
普通用户提示历史仍过滤唤醒回显。

### 自轮换：HQ 自己的会话成了问题

`self-rotate` 说的是 HQ 本身：在一个又长又接近满的会话里，HQ 会开始把自己的产出读成
来自外部的输入，而它从里面察觉不到这一点。所以由 `gtmux serve` 从外面盯着并敲门：

```
» ◆ gtmux·self-rotate  ctx 82% · 14h · 380 turns │ over: ctx 82% ≥ 75% │ board+KB current → hand off → gtmux hq --rotate
```

三个事实被感知，任意一个越线就算越界：

| `hqWake` 键 | 默认 | 量的是什么 |
| --- | --- | --- |
| `selfRotateCtx` | 0.75 | 实时上下文占比，和 `gtmux digest` 报的 `ctx` 是同一个 |
| `selfRotateHours` | 12 | 会话年龄，从 transcript 的第一条消息算起（`serve` 重启也归不了零） |
| `selfRotateTurns` | 300 | 会话开始以来 HQ pane 上的提示提交次数 |

任意一项设成 0 就单独关掉那条判据，另外两条照常。`selfRotateRepeatSec`（默认 1800 秒）
控制重敲的节奏，`selfRotateCheckSec`（默认 300 秒）控制评估的节奏。

这笔债只有会话真的轮换了才清。Codex 还要确认新会话已有持久历史、首轮已经接棒，
仅分配了新 ID 不算完成。安全切换后，沿现有启动简报通道接续一次；
`GTMUX_HQ_BRIEF=off` 仍可关闭。不会覆盖草稿，轮换程序不会重复排入交接或再发重置命令；
原唤醒通道的确认与固定 ID 重试规则保持。
已切换与已确认可恢复分别记账，把唤醒送到不算完成。
过了 `hqWake.selfRotateRepeatSec` 之后，只有超限项或会话列表变化才会再敲，
`hqWake.selfRotateFloorSec`（12 小时）是什么都没变时它能沉默的上限。HQ 的说明书要求它
按顺序做三件事，不先问你：把 `notes/board.md` 和知识库更新到位，记下交接，然后跑
`gtmux hq --rotate`。常驻服务等当前回合结束后再投重置命令（Claude Code / Antigravity `agy`
为 `/clear`，Codex / DeepSeek Harness `dsh` 为 `/new`）。
轮换之后又收到 `self-rotate`，意思是那次轮换没成。`gtmux doctor` 的
HQ 对话健康一行给的是同一组数字。（这个类别背后的事故见
[TROUBLESHOOTING](TROUBLESHOOTING.md#self-rotation)。）

在 `~/.config/gtmux/config.json` 里写 `"hqNudge": false` 会停掉 hook 发起的唤醒
（waiting、done、asks、goal-changed、usage·warn 等 hook 信号）。serve 自己发出的
summary tick、unread、self-rotate、stuck·waiting、stuck·working、matter·neglect、
horizon·brief、git·hygiene、pr·watch、hq-recover、resource/limits 提醒和 self-check 照常；它不会删除
或停止 HQ 会话。唤醒只告知：gtmux 从不替另一个 agent 回答提问，从不往
TUI 里发导航键，默认策略也是让 HQ 把决策交到你面前。

## `gtmux capture`：往 HQ 知识库里丢一条便签

```
gtmux capture "<one-line lesson> @<topic>"   # 主题取自知识库词表：六个内置主题 + HQ 声明的自定义主题
gtmux capture --list                         # 查看待沉淀队列
gtmux capture --list --json                  # 以 JSON 输出同一队列，包含每行的去重键
```

```
蒸馏已请求 3d 前；等待 HQ 完成
2 pending-distill candidate(s):
  [pitfalls] wrangler TLS-resets from the office network — retry
```

任何 worker（不只是 HQ）都可以把一条一行的候选丢进待沉淀池
（`~/.config/gtmux/hq/knowledge/.pending-distill.jsonl`）。每行带这条经验、主题标签、
一个去重键（`<topic>/<lesson-slug>`，沉淀轮会把同键的候选合并），以及自动采集的上下文
（当前 pane、事件水位、时间戳，调用方是被跟踪的派活时还有 `$GTMUX_TASK_ID`）。
候选不等于知识库条目：HQ 的沉淀轮判断什么算持久、归到哪个主题、剪掉什么。

`--list` 开头先说队列上次什么时候被清空。攒够五条候选会把下一次沉淀提前，一条捕获到的
经验一天之内就归档，不用等满一周。`--list --json` 是同一个队列，一个数组（绝不会是
`null`），每行带主题、时间戳、来源和去重键，也就是
`gtmux knowledge dismiss --capture <key>` 要点的那个名字；驳回一个键会消掉所有共用它的
待处理行。

## `gtmux knowledge mine`：不用模型，把会话日志里的线索投进同一个队列

```
gtmux knowledge mine                 # 跑一轮：读取各 agent 新增日志，将线索排入队列
gtmux knowledge mine --dry-run       # 预览一轮会排入什么，不写入任何内容
gtmux knowledge mine --since all     # 把纠正回溯窗口从 30 天扩到全部存量日志
gtmux knowledge mine --status        # 查看台账：上次运行、来源、已投递数、高频报错
```

```
read 14 file(s), 3.2 MB, 61 human line(s) → 3 candidate(s) queued, 0 already emitted
  [corrections] this is wrong, do it again
      ↳ after: …moved the toggle into the header and shipped it.
  [pitfalls] bash: wrangler: command not found  (×6, 3 sessions)
```

采矿器每天跑一次（`hqWake.mineIntervalHours`，`0` 关掉）。它从上次停下的字节偏移起读
各 coding agent 的会话日志，减掉机器自己写的一切（工具输出、harness 注入块、gtmux 的
唤醒行和对着审计日志核出来的 `gtmux send` 内容、压缩摘要、粘贴），保留三种形状当线索：
人在 agent 回话之后紧接着打的那句纠正，连同那段回话的尾巴；正向长期偏好表达（`KindApproval`，
路由至 `best-practices/pref-mined-*`，过滤“好的 / ok / thanks”等无信息短应答）；以及规范化之后跨会话反复
出现的报错签名，连同次数。同时记录各仓库活跃热度（`--status` 展示 `TopProjects`，90 天 TTL）。
全程不跑模型。HQ 的沉淀轮用 `knowledge add --capture` / `dismiss --capture` 逐条处理这些线索。

`~/.local/share/gtmux/mine/` 下的台账记着每个偏移和每条发过的 id，所以不会重复读、
重复投；已经写进知识库的坑再被踩到时计数照样涨，`--status` 看的就是这个。来源：
Claude Code、Codex、Kimi Code、Antigravity（`agy`），以及 gtmux 替 opencode 写的记录。
只有 Claude Code 和 Codex 记了工具输出，所以报错线索来自这两种，纠正线索五种都有。

## `gtmux quiet`：HQ 可以说多少

```
gtmux quiet on       # 只呈现 CRITICAL，最安静的设置
gtmux quiet off      # 清掉 quiet；配置和进程环境的覆盖仍生效
gtmux quiet status   # 查看当前真正生效的阈值
```

这条命令设置 HQ 汇报指令里的呈现下限。`quiet on` 设置 `quiet` 开关，`quiet off` 清掉它。
关掉后，`config.json` 中配置的 `hqSchedule` 静默时段与 `surfaceTier` 仍然生效；都没有配置时才是默认的 NORMAL 及以上。
`GTMUX_SURFACE_TIER` / `GTMUX_QUIET` 可以在单个进程里覆盖阈值；`quiet status` 显示最终值及当前生效的静默日程。

`gtmux tasks --pending` 只列通过 `gtmux tasks --await` 标成待你决定的条目。
切换安静模式不会把事件放进这张表。

有一样东西永远不会被安静掉：事件日志里的读取时断裂。那是 HQ 在告诉你它可能漏了东西。

## `gtmux advice`：HQ 提过什么建议，结果怎样

HQ 的其他台账记的是它知道什么、派了什么活、看到了什么。这一本记的是它**提过**什么建议。
只有它能回答另外两本回答不了的问题：HQ 的判断值不值钱，以及它是不是还在开口。
一个没什么可说的 HQ 会话，和一个不说了的 HQ 会话，在别的记录里看起来一模一样。

```
gtmux advice "<你建议了什么>" [--why "<依据>"] [--about "<类别>"] [--harm low|medium|high]
gtmux advice --omission "<漏报了什么>" [--why "<详情>"] [--about "<类别>"] [--harm low|medium|high]
gtmux advice <id> --taken | --declined [--words "<他的原话>"] | --moot | --omission
gtmux advice [--open] [--limit N] [--json]        # 最新的在前
gtmux advice --tally [--since 30d|12h|all] [--json]
gtmux advice --expire-stale [--days 7] [--json]   # 将超过 N 天的过期待定建议标为 moot
```

标结果是追加一条新记录，不是改原来那条，所以反悔这件事本身留得住：周一没采纳、周四采纳了，
显示为采纳，日志里两条都在。算采纳率只看 `--taken` 和 `--declined` 两种。还没结果的，
以及被事情本身解决的（`--moot`），会计数也会报出来，但不进分母 —— 它们都不是对那条判断
的裁决。`--harm low|medium|high` 标记可预防伤害权重（`1`/`3`/`10`，默认 `medium`）；
`--omission` 记录核实后的静默漏报，使已被降频的类别自动恢复监测（`[已恢复监测]`）并阻断过早升档至 L3。

`--expire-stale [--days 7]` 会原子地把超过 `N` 天（默认 `7` 天）仍处于 `open` 的独立建议标为
`moot`（备注 `auto-expired after Nd`），重复执行幂等；HQ 到期自检与 `gtmux hq calibration` 也会自动执行该 7 天清理。

`--tally` 输出按类别统计，自动叠加 `<HQHome>/calibration-overrides.json` 中的用户覆盖（标注 `用户静音` / `用户强制提醒`），并结合双窗口防抖校准状态（`--json` 中含 `byAbout`）：`[降频建议]`
（有效样本 ≥5 且采纳率 <30%；高影响类别需 ≥8 且 <20%）、`[防抖保持:<原因>]`（7 天短窗与长窗方向冲突）、
`[已恢复监测]`（近期核实漏报解除降频）与 `[可提议升档]`（有效样本 ≥5、采纳率 ≥85% 且无近期漏报，用于显式提议 L3 授权）。

写要在 HQ 家目录里跑，规矩和知识库的写入一样；查在哪儿都行，所以你在哪都能看这个数。
你什么都不用记：这是 HQ 给自己记的工作账，让司令来维护它就没意义了。

## `gtmux knowledge`：知识台账（带来源的条目）

[知识审阅指南](guides/knowledge-review.zh.md)：按动作与范围读取 `consult`、本地 Markdown `review export/diff/check/apply`、显式 `usage` 回执，以及由 HQ 选 Codex/Claude CLI 执行的可续跑 `dream` 审阅。动作历史持久保存，修改仍须 review/apply。复用 distill 唤醒，不改 spawn 注入。


```
gtmux knowledge add --topic pitfalls --title "wrangler TLS-resets; retry" [--body-file -] [--capture <key>[,<key>…]] [--seq-range a..b]
gtmux knowledge supersede <id> --title "…" [--body-file -]   # 替换已有条目；旧历史仍保留在台账中
gtmux knowledge retire <id> --why "…"                        # 归档淘汰，并保留原因
gtmux knowledge dismiss --capture <key>[,<key>…] --why "…"   # 驳回候选并留下审计记录
gtmux knowledge receipts [--capture <key>] [--json]         # 采纳/驳回回执与保留的来源
gtmux knowledge promote <id> --why "…" --for <hq|machine|repo:<path>|everyone>   # 指定需要知晓的受众
gtmux knowledge land <id>                                  # 由 gtmux 写入载体：LOCAL.md（自动原地替换被 supersede 的旧段落）/ 各 agent 配置块 / 仓库文件
gtmux knowledge land <id> --ref "<issue url>"              # everyone：填入按简报链接提交的 issue 地址
gtmux knowledge withdraw <id> --why "…"                    # 撤回提升安排，保留知识条目本身
gtmux knowledge sync [--force] [--repo <path>]             # 刷新各 agent 指令文件中的知识区块
gtmux knowledge carriers                                   # 查看各 agent 指令文件及其同步状态
gtmux knowledge lint [--detail] [--json]                   # 体检：问题、待晋升项（escalation-due）、相似复核及 >24 KiB 载体预算告警（默认折叠长尾统计，--detail 展开）
gtmux knowledge vault status|init|backup|restore|encrypt|export-key|import-key   # 敏感条目的跨系统 age 加密、一键异地备份恢复与存量加密
gtmux knowledge compact                                    # 清理 .pending-distill.jsonl 中已处理的候选记录
gtmux knowledge style [--json]                             # 条目该怎么写：每条规则配一组改前改后
gtmux knowledge search "<要找什么>" [--topic 主题] [--kind 种类]  # 用一句话问知识库，中英都行
gtmux knowledge neighbours <id> | --capture <key> | --text "…"   # 查找最相近的有效条目；`add` 写入前会显示，`capture --list` 按此分组
gtmux knowledge kind <id> <facts|howto|pitfalls|judgment|decisions|preference>   # 确认或修正条目的类别
gtmux knowledge hit <id> [--n N] [--why "…"]               # 记录再次命中该经验（计数即反馈）
gtmux knowledge confirm <id>                               # 确认一条假设成立
gtmux knowledge alt <id> --lang <zh|en> --title … [--body-file -]   # 写入或替换条目的另一种语言版本
gtmux knowledge add … --sensitive --confirmed "<their words>"   # 指挥官个人敏感信息：征得同意后写入，只留在本机
gtmux knowledge sensitive <id> [--off] --confirmed "<their words>"   # 为已有条目标记（或取消标记）敏感属性
# add/supersede 还支持 --kind、--tags a,b、--provenance <correction|recurrence|mined|capture|self>、--hypothesis、--scope <project|hq|local|global>、--project <path>、--summary "…"、--actions a,b
gtmux knowledge topic <name> --desc "…"                      # 声明自定义主题（如 clients、datasets 等）
gtmux knowledge land <id> --ref "<pr/spec>"                  # 落地后填入 PR 或规格引用完成闭环
gtmux knowledge promotions [--json]                          # 查看待导出的提升队列
gtmux knowledge list [--topic t] [--summary] [--json]  ·  show <id> [--reveal] [--json]  ·  render [--check]
```

写给使用者的那一份导览（存在哪、一条经验怎么走完、你能改什么）在 [docs/knowledge.zh.md](knowledge.zh.md)。

知识库的权威是一份只追加的台账（`~/.config/gtmux/hq/knowledge/.ledger.jsonl`）；
主题的 `.md` 文件从有效条目渲染出来，归 gtmux 所有、会查漂移（`render --check` 抓手改，
`render` 复原）。每条都带来源：写入时的事件 seq、可选的沉淀区间，以及消费了捕获候选时
那条候选的 pane/seq/task 和键。`add --capture <key>` 把所有同键的待处理候选消费进一条；
`dismiss` 把它们连同一条日志痕迹一起删掉。每一次写操作都往事件流追加一条
`gtmux:audit:knowledge`。

写操作接受从 HQ home 或其任意子目录发起的调用；
worker 用 `gtmux capture` 记候选。`list`/`show`（`list --summary --json` 省略正文与来源，仍保留 `revision`）在哪儿都能用。给指挥官另留了一扇更窄
的门：`gtmux serve` 把知识库暴露给经 owner 认证的客户端（`GET /api/hq/knowledge` 是
不带正文的索引、`GET /api/hq/knowledge/entry?id=`、`POST /api/hq/knowledge/act`），
只接受 `land`、`retire`、`carry` 和 `withdraw` 四个动词。HTTP 的 `land` 必须带 ref；
`carry` 则按选中的 audience 写入载体。两扇门写的是同一条 `gtmux:audit:knowledge` 记录。

内置六个主题（accounts、workflows、best-practices、pitfalls、corrections、environment）；
`gtmux knowledge topic <name> --desc "…"` 声明你自己的，立刻带着描述渲染出来，
`gtmux capture`、每一个 knowledge 动词和派活时的知识回声都认它（自定义主题在那里和
pitfalls/workflows 一起出现；accounts / corrections / environment 不进派活上下文）。
名字是 slug（`a-z 0-9 -`，不超过 40 字节）；内置的、已存在的和保留目录名会报错。
声明目前只能新增。

每条都有语言（`lang`），可以带另一种语言的那一半：`add`/`supersede` 接 `--lang` 与
`--alt-lang --alt-title [--alt-body-file -]`，事后用 `alt <id>` 补。读者拿到的是：
源语言对上用源，否则用另一半，都没有就用源并打 `[zh]`/`[en]` 标。`list`/`show` 随
`GTMUX_LANG`（`--lang` 覆盖），本机文件按台账的多数语言渲染，`everyone` 的简报和
issue 用英文。`lint` 报 `monolingual` 计数；gtmux 自己不翻译，两半都由 HQ 写。

敏感条目是指挥官自己的信息（账号、环境 IP、SSH 密钥路径或个人凭据）。写入必须带
`--confirmed "<their own words>"`，也就是 HQ 把条目给他看过、他点头的记录。写入
`.ledger.jsonl` 时正文（含 `Alt.Body`）会自动以无 cgo 的 `age` X25519 静态加密为 `body_enc`，
渲染的主题 `.md` 文件以 `0600` 权限脱敏保存，`gtmux knowledge show <id>` 默认隐藏正文，加 `--reveal`
才解密。密钥在首次写入敏感条目时自动创建，由平台适配器按系统托管（macOS Keychain、Linux `secret-tool`，
或自动回退 `0600` 密钥文件，也支持 `GTMUX_KB_KEY` 覆盖）。使用 `gtmux knowledge vault backup`
（交互式向导、`--copy` 静默剪贴板并 60 秒自动清空、`--file` 口令加密 `.age` 恢复文件或
`--to 1password|pass`）与 `gtmux knowledge vault restore <文件|--from-clipboard>` 完成跨机备份恢复，
也提供 `status|init|encrypt|export-key|import-key`；`gtmux doctor` 也会报告敏感知识加密库健康状态。
它不进入本机全局或仓库的分发（`promote` 只接受 `hq`，`machine.md`、`consult`、`spawn --inject-kb` 和仓库块均跳过它）。
整个 HQ 的导出仍包含台账和其中的敏感条目，所以要私下保管归档。Mac 和手机上显示一把锁并在机主点开时按需解密。
`lint` 的 `unmarked-sensitive` 报长得像凭据却没打标的条目，且 `accounts` 和敏感条目豁免 `monolingual` 检查。别人的密钥照旧不进库：
只记在哪，不记本身。

`lint` 还核对脚本和条目的配对：`knowledge/tools/` 下没有条目指向的脚本报
`orphan-tool`，条目指向了不存在的 `tools/<script>` 报 `broken-tool`。

每条条目落在三条轴上：`kind`（`facts`、`howto`、`pitfalls`、`judgment`、`decisions`）；
`provenance`（`correction`、`recurrence`、`mined`、`capture`、`self`，计数由
`knowledge hit` 和采矿器往上涨）；`audience`，晋升时填。`topic` 保留为 id 前缀和自由
标签。轴出现之前写的条目读取时按固定表映射、带 `?` 标记，直到
`knowledge kind <id> <kind>` 确认；台账文件永不改写。`--hypothesis` 把没证实的线索搁在
单独一节，不分发，直到 `confirm`。

`promote <id> --why … --for <hq|machine|repo:<path>|everyone>` 在
`knowledge/promotions/` 写一份晋升简报，带教训、理由、读者及其出口、条目的出处。
`hq`、`machine`、`repo` 三种由 gtmux 替你搬：`land <id>` 把条目写到那个读者看的地方
（LOCAL.md · 正本 `~/.config/gtmux/knowledge/machine.md` 加每个 agent 全局指令文件里的
索引块 · 仓库的 `AGENTS.md`，不提交），并以那个路径为 ref 闭环。`everyone` 的简报里带
预填好的 GitHub issue 链接，人开完用 `--ref <issue url>` 落地。`withdraw <id> --why`
撤回晋升，条目留着。`gtmux doctor` 会标出滞留超过两周左右的简报；`everyone` 不计超期。
`knowledge sync` 刷新各 agent 的块，`carriers` 看每家状态，被手改过的块不给 `--force`
不覆盖。

`knowledge lint` 报孤儿、断链、有歧义和过时的 `[[links]]`、疑似重复、超期的猜想和晋升、
待确认的种类，以及两类写法问题：`ai-voice` 是读起来像机器写的条目，
`title-unreadable` 是标题拿字段名占住了本该说清发生了什么的那一行。只报不改，一行摘要随 self-check 的敲门送到。
JSON 的 `severity` 和终端输出区分 `issue`、`review`、`info`。写法提示、待确认种类、
待补翻译、疑似凭据及过时引用也属于 `review`，需先核实。`orphan` 为兼容旧
JSON 保留这个名字，含义是没有进出链接的独立条目；链接不是必填项，这类 `info` 不是
缺陷。self-check 摘要称它为 `standalone entries (info)`。`near-duplicate` 是
`review` 候选，核对事实、出处和适用范围后才能调整台账，不能凭相似度删除。
`[[...]]` 一类示例占位符不算链接；`token=` 后面
只有像凭据的值才触发敏感提醒，普通说明文字不算。
两个主题有同名 slug 时，请写 `[[topic/slug]]`；lint 不会替 `[[slug]]` 猜目标。

`knowledge search "<要找什么>"` 用一句话问知识库。`neighbours <id>` 问的是另一个问题：
跟这一条挨得最近的是哪几条；`add` 写入前也会问一次。三者走同一套检索，全包里只有它
一处决定什么叫「对得上」。它把英文按词切、中文按相邻两字切，所以一句没有空格的中文
也能查；它还按一个词有多罕见来给权重，少数条目才有的词比满库都有的词更算数。拿 720 条里
HQ 亲手连的 904 组 `[[link]]` 量，这个权重把前十条的召回从 36% 提到 55%。不用模型也没有索引：
数一遍、打一遍分，720 条大约 60 毫秒。`capture --list` 把候选池按家族分组，
一次 `add --capture k1,k2,…` 收成一条。

`knowledge style` 就是这些规则本身，lint 的匹配器取自同一张表，所以两边不会各说各的。
每条规则讲清怎么做、为什么，再给一组改前改后，中英各一份。每条还标明是机器判还是人判：
分级借的是 humanizer 的判法，一个毛病算不算数，取决于一个认真写字的人有多罕见会故意这么写。
聊天残留、装饰性的 `⇒`、只有自己人懂的自造词、把猜测当结论、正文第一句重复标题、
标题由标识符拼成，出现一次就算；破折号、粗体、「不是 X，是 Y」要凑够两类才算；
至于一个对比该不该立、一句话有没有说事，没有正则判得了，所以那几条只写出来、不设检查。
代码、表格和引文原样跳过不读。其中两条是为「读者是 agent 而不是人」准备的：
能执行、能核对的东西逐字不动，以及一条条目要说清谁、在哪、发生了什么、该怎么改。

台账出现之前手写的主题文件，在第一次动到那个主题的写操作时被搬到
`knowledge/legacy/<topic>.md`；渲染里链过去，派活时的知识回声仍然查它（细节见
[TROUBLESHOOTING](TROUBLESHOOTING.md#knowledge-base-migration-and-the-phone-door)）。

## `gtmux context`

运行 `gtmux context --json` 查看当前角色、是否检测到 HQ 窗格、能否汇报、是否有未读回复和建议的下一步。检测到窗格不代表 HQ 能马上回复。身份未绑定时，请在原会话中重试，不要复制其他会话的环境变量。

## `gtmux mcp`

本地工具通过标准输入输出通信。将客户端的命令设为 `gtmux`，参数为 `["mcp"]`。默认只提供 `gtmux_context` 和 `gtmux_overview`，后者仅按状态计数，不返回会话名、路径或正文。

只对每个会话独享的进程使用 `["mcp","--hq"]`。在可识别的助手会话中启动后，可用 `gtmux_hq_report` 汇报、`gtmux_hq_ask` 提问、`gtmux_hq_inbox` 查最近 20 个回复 ID、`gtmux_hq_read` 按 ID 读取。每次调用都会重新核对身份。切换会话后重连。多个会话共用的客户端请保持只读。

汇报和提问需要 `id`（3 到 80 位英文字母、数字、下划线或连字符）和 `body`（最多 64 KiB）。重试时保持 ID 和内容不变。需要用户授权的事用原对话或 `gtmux relay ask --for user --body-file <文件>`。HQ 的回复不能代替用户批准。这两种本机模式都不开网络端口。

`gtmux mcp --remote-config FILE` 按指定的 OAuth 授权文件启动独立的本机 HTTP 服务。请用绝对路径，限制文件权限，配好 HTTPS 代理和令牌自省服务。见[远程接入与权限](design/agent-connections.zh.md#4-接入远程助手)。

[本地接入与汇报示例](design/agent-connections.zh.md#接入本地助手)

## `gtmux relay`：agent 向 HQ 汇报和提问

在受 gtmux 管理的 agent pane 中，`gtmux relay report --body-file /tmp/update.txt`
把进展安静记入台账；`gtmux relay ask --body-file /tmp/question.txt` 记录阻塞疑问，
按请求 ID 唤醒 HQ。不阻塞的疑问加 `--nonblocking`；必须由用户决定的事项加
`--for user`；重试时沿用 `--id`。HQ 用 `gtmux relay list --json` / `show <id>`
查看，认领后用 `reply <id> --body-file <file>` 回复，或用 `close <id>` 结案。
回复标注 HQ 来源；Codex 的完整回执保存在原会话的持久收件箱。
在工作自然断点执行 `gtmux relay inbox`；阻塞提问后用
`gtmux relay wait <id> --timeout 30` 等待（1–60 秒），再用 `gtmux relay show <id>`
读取具体回复。收件箱默认按新到旧列出 20 条未读回执，`--limit 1..100` 调整数量，
`--all` 可查看旧回执。

Codex 的同一个准确运行轮次最多收到一次简短收件箱提醒，只针对 15 分钟内保存的回复。
完整回执不再进入待发送队列；空闲、等待审批、未加载或不支持的客户端只保留可主动读取的记录，
不会启动新轮次。提醒回执不明确时不换通道重发。`notice.state=accepted` 只代表提醒被接受；
`fetched_at` 只代表源会话的命令读取了保存数据，不证明模型已阅读或执行。
已有旧队列和已接受回执不清除、不重放；其他 agent 继续使用核验后的 pane 投递。
待用户决策的请求必须由用户在源 pane 回答，HQ 不能代为批准。全部用法见 `gtmux relay --help`。
`gtmux knowledge sync` 会把简短入口写进 Claude、Codex、opencode、Kimi、DSH、Antigravity
的全局指令块，新会话启动时加载。其他类型的 agent 通过 `gtmux spawn` 派发内容得到说明。

## `gtmux route`

查看内置与自定义的模型／推理强度路由预设，并在不启动任何进程的前提下按实时 `gtmux limits` 配额预览最终解析结果：

```sh
gtmux route presets [--json]
gtmux route resolve [--preset <预设>] [--agent <命令>] [--model <模型>] [--effort <强度>] [--for spawn|hq] [--json]
```

内置 4 个预设（`cruise`、`fast`、`standard`、`deep`）零配置开箱即用，不写死具体模型版本号。显式 `--agent`、`--model`、`--effort` 永远优先于预设默认值（`--effort` 按各 CLI 能力严格校验：`claude` 为 `low|medium|high|max`，`codex` 为 `minimal|low|medium|high|xhigh`，`agy` 为 `low|medium|high|xhigh|max`）。

如需进阶定制，可在 `~/.config/gtmux/config.json` 的 `"routing"` 字段覆盖预设或配置跨 Agent 候选退避链：

```json
{
  "routing": {
    "quotaWarnPct": 85,
    "hq": { "preset": "cruise" },
    "presets": {
      "deep": {
        "effort": "high",
        "fallbackEffort": "medium",
        "candidates": [
          { "agent": "claude", "effort": "high" },
          { "agent": "codex", "effort": "high", "extra_args": ["-c", "service_tier=\"fast\""] }
        ]
      }
    }
  }
}
```

同一套路由底座同时驱动 `gtmux spawn --preset <预设> --effort <强度>`（交互式与 `--oneshot`）、`gtmux hq --preset/--model/--effort`，以及 `gtmux hq --rotate --preset/--model/--effort [--temporary | --reset-default] [--reason <说明>]`。详见[模型与推理强度路由设计](design/model-effort-routing.zh.md)。

## `gtmux spawn` / `gtmux send` / `gtmux tasks` / `gtmux reap`：带核验的派活

gtmux 直接启动的 Codex 默认使用 `--no-alt-screen`，覆盖 spawn、HQ 和标准恢复/转入 tmux，保留后续终端滚动历史。显式屏幕设置和自定义启动器保持原样；正在运行的客户端和全局 Codex 配置不会被修改。独立屏幕程序只提供当前终端画面，持久会话内容在对话模式中查看。详见 [Codex 集成](design/CODEX.zh.md#终端历史与画面边界)。

`gtmux spawn <goal>` 把新活派给一个 coding agent，并确认它落进去了：

```
gtmux spawn "add a --dry-run flag to the deploy script"
gtmux spawn --title fix-auth-mw --worktree feat/dry-run --model opus "add a --dry-run flag"
gtmux spawn --cwd ~/src/app --inject-kb "deploy payment migration"   # 附带最多 3 条匹配的非敏感 KB 卡片（<=300 token）
gtmux spawn --pane %14 "keep going, then run the tests"
gtmux spawn --json "…"   # 输出包含 task_id、pane_id、loc、title、session、delivered、state、judged_by、evidence 的 JSON
```

只要比一行短句长，就走 `--goal-file <path>`（`--goal-file -` 读 stdin）；
`gtmux send` 有同一条通道，叫 `--message-file <path|->`：

```
cat > /tmp/goal.txt <<'EOF'
把 `hqPlaybookVersion` 提到 13，并且：
1. 运行 `make check`
2. 别让 shell 碰 $HOME 或 `for f in *; do echo $f; done`
EOF
gtmux spawn --title bump-playbook --cwd ~/src/gtmux --goal-file /tmp/goal.txt
gtmux send %14 --message-file /tmp/reply.txt
```

直接写进双引号命令行参数的目标会先被 shell 解析：反引号包住的会被执行，`$foo` 会被展开；
引号里的换行会保留，没被引用的换行才会结束命令。文件通道上没有 shell：字节从文件 → gtmux → `tmux load-buffer -`
（一个管道）→ agent 的输入框，最多剥掉一个结尾换行（每个 heredoc 都会加一个）。
同时给文件和位置参数是错误。短指令用位置参数没问题（`gtmux spawn --pane %14 "keep going"`）。

重跑一次失败的派活会收敛到一个 worktree、一个会话、一条台账记录：`--worktree` 复用
已经服务于那个分支的 worktree（同一路径挂着另一个分支仍是硬错误）；spawn 会接管自己
上一次的尝试（一条拥有自己会话、目标从没送达、pane 还活着的台账记录）并更新同一条
台账行；某一步失败且没有可续的东西时，这次调用创建的 worktree 或分支会被回滚。

`--worktree` 给的分支还不存在时，新分支从 spawn 运行处（`--cwd`，否则是当前目录；
主签出或另一个 worktree 都可能）当前签出的提交开出，不一定是默认分支。这个提交落后于
默认分支（有远端时是上次 fetch 到的 `origin/main`，没有远端时是本地 `main`），或带着
默认分支上没有的提交时，spawn 会在 stderr 上说明，`--json` 也一样，并给出把新分支挪到
默认分支上的 `git rebase --onto`，先让 agent 停下再运行（它保留分支自己新加的提交，有未提交改动时会拒绝）。想一开始
就从默认分支开，先建好分支（`git branch <分支> origin/main`）：已有的分支会原样使用。

`--title` 命名这个窗口的目的，一个简短的动宾 kebab slug（`fix-auth-mw`、
`review-pr-518`），它会成为 tmux、雷达和 app 里的窗口名和 pane 名。成功时 `spawn`
报出句柄 `<loc> (%pane) · <title>`；`loc` 是实时的 tmux 定位 `session:window.pane`，
每次读时重算，在 `renumber-windows` 下仍然正确。引用派出去的窗口就用
`loc %pane · title`，这样能按号跳过去；HQ 的说明书要求每次派活都给 `--title`，
每次汇报都带这个句柄。

Codex worker 默认带 `--approve-for-me` 启动，和 Codex HQ 一样：日常操作留在工作区内，越过沙箱
边界的请求交给 Codex 的自动审核，不会停下任务等你。agent 命令里自带审批或沙箱参数（`-a`、
`--ask-for-approval`、`--sandbox`、`approval_policy=`……）时，以它为准。

`spawn` 拒绝在 HQ 目录里跑 worker（显式 `--cwd` 指到那儿、没给 `--cwd` 时继承的 cwd
落在那儿、或者 `--pane` 复用一个坐在那儿的 pane）：那个目录的 `AGENTS.md` 是 HQ 的
章程，在那儿起的 worker 会读到它然后冒充 HQ。请传 `--cwd <project dir>`。

`spawn` 拉起 agent（默认是一个全新的 detached 会话，`--pane <id>` 复用一个，
`--worktree <branch>` 跑在隔离的 git worktree 里），配置了代理就带上代理环境，等 agent
起来，然后经 tmux 粘贴缓冲区投递任务并核验它落地。

等 agent 起来是一道真的闸。pane 要满足这些条件才算就绪：输入框已经画出来，没有信任闸
或选择菜单挡着，屏幕上没有启动横幅，而且两次抓屏逐字节相同（或者 agent 的会话启动
事件已经发出）。启动横幅（`Connecting…`、`Loading…`）会挡住这道闸；常驻通知
（如 `⚠ N MCP servers need authentication · run /mcp`）说的是只有你能做的动作，永远
不会自己消失，所以不挡。超时时失败信息是 `✗ 未送达 → <handle>。证据：`，接着是
`agent composer not ready within the ready timeout — blocked by: <the line that said no>`，
后面跟着 pane 的底部区域。

核验是分层的。装了 hook 的 agent（Claude Code、Codex …）以 agent 自己的
`UserPromptSubmit` 事件为回执，不抓屏；其余的用两帧屏幕读取按结构定位输入框。
回执确认过的落地是终局，而且在给出任何 `delivered:false` 之前会再查一次回执，
卡在截止线上才到的确认不会丢。JSON 结果会说明是哪一层判的
（`judged_by: driver|screen`）。在 `~/.config/gtmux/config.json` 里写
`driver.<agent>.receipt: false` 或 `driver.enable: false` 会强制走屏幕读取，
用来隔离事件通道的故障。

粘贴是 bracketed paste，所以多行指令作为一个草稿落下，再由单独的 Enter 提交一次。
唯一算成功的是确认落地：被吞掉的 Enter 会退避重发，粘了一半会重试，超时会带屏幕证据
报 `delivered:false`。重试永远不会重复：重粘只发生在确认为空的输入框里（清除键只清
一行，多行草稿可能扛得住它），只是渲染晚了的粘贴会被放着不动。排队中的提交报为
`state:"queued"`。重发互锁会拒绝在一个时间窗内向同一个 pane 发完全相同的载荷
（重复的 `/compact` 不会连打两下）；`--force` 越过它。启动前会提示当前代理配置、机器资源
警告、缓存的订阅额度警告和匹配的知识条目；这些提示不拦派发，也不测试代理是否可达，
`--json` 模式会跳过。

`--oneshot` 通过 agent 的 headless 模式派一个一次性、非交互的 worker
（`claude -p … --output-format stream-json`、`codex exec --json`）。agent 必须具备且开启
headless 能力，否则拒绝，不会降级成交互式 spawn。runner 把目标作为参数交给 agent，
跳过交互输入框的粘贴和落地核验。spawn 不等 worker 跑完就返回：它的 `landed` 是派发记录，
不是任务完成结果。

运行仍在 tmux pane 里，JSON 流看得见，雷达上有它的行，也能 reap。解析后的结果是错误或进程以
非零码退出，就记录失败；否则记录完成。无法识别的输出会被忽略，因此即使没有识别到结果事件，
退出码 0 也会记录完成。digest 仍按会话记录和 content 读取器来分档，`--oneshot` 不保证
`sense:"driver"`。worker 是非交互的，可以看，不能中途接管。
`--headless` 只是不开终端标签页，派出来的仍是能 attach 进去操纵的交互会话。

### `gtmux send`

**Antigravity 额度恢复（仅 HQ）**。会话因 `Individual quota reached` 中断后，只有新的 Gemini 读数显示 5 小时和本周额度都有剩余，HQ 才会核查仍在开放事项中承担执行工作的空闲 tmux 会话。85% 预警本身不会触发续跑。HQ 还须确认原授权有效、任务未完，没有暂停、新指令或在跑的任务。任务转交后，旧会话不会继续这次中断的工作。要停止跟进，可暂停事项或解除执行关联。

`gtmux send %N --agy-quota-check SID FAILURE_SEQ` 用会话 ID 和最新额度失败事件序号做检查，不发键。HQ 核对后可在 30 秒内用 `gtmux send %N --resume-agy-quota SID FAILURE_SEQ --authorized-unfinished PLAN` 确认。仅当 Gemini Carbon 或 Neon 的指定额度弹窗明确标有 `esc close` 且输入框为空，才发一次 Escape。再核实正常输入框为空后，命令自行发送一次续跑指令，不会选择菜单项或切模型。只有会话记录里新增匹配的输入和模型步骤才返回 `started`。粘贴和提交前分别落盘。粘贴结果未知（`paste-unknown`）、已粘贴未提交（`pasted-not-submitted`）、提交结果未知（`submission-unknown`）、已接收未开工（`landed-work-pending`）都会提醒 HQ。现有慢周期最多复查原尝试五分钟，不再发键。开工未确认前保留告警和草稿。

`gtmux send <pane> <text>` 默认用同一套落地核验（一确认就返回）；`--no-verify` 跳过
核验，`--force` 越过互锁。`--json` 可用于文本提交，包括 `--no-verify`，原有的
`{delivered, state, judged_by, evidence}` 字段继续保留。失败时退出码非零，结果可包含稳定的
`code` 和 `submission`。其中 `not-submitted` 表示已确认未提交，`unknown` 表示结果未确认。
如果在按回车前停下，文字可能还留在输入框。
成功的 `submitted` 表示已按回车，`delivered: false` 表示尚无原生回执。

`gtmux send` 不认识的选项会被拒绝，什么都不发：以前拼错的 `--body-file` 会当成正文进到对方
agent 的输入框。以 `--` 开头的词不管夹在正文哪里都算，`gtmux send %5 make --dry-run` 也会被拒。
这样的文字整段放在单独的 `--` 后面（`gtmux send %5 -- make --dry-run`），或者用 `--message-file`。

`--attach 文件`（可重复，每个不超过 30 MB）像手机一样按路径把文件交给 agent：文件拷进
gtmux 的 uploads 目录（7 天或 200 MB 后清理），路径单独一行接在消息后面；`--json` 用
`attachments` 列出拷贝。带附件时消息可以为空（只发一张截图）。带文件的消息不会打进正在问你话的
agent：雷达显示它在等你，或屏幕上有选项菜单，就拒发（`refused-waiting`）。粘贴前、每次按回车前都会
再查一次，发到一半冒出来的提问不会被按回车，也不会重试；读不到屏幕同样拒发。不带文件的普通
`gtmux send` 照旧可以用来回答菜单。这只是把窗口缩小，没有消除：回车前最后一刻弹出的提问仍可能吃到
这个回车。它也宁可多拒：刚回答完的提问，标记会留到批准的工具跑完；雷达要在 6 秒内两次看到 pane 有变化
或在占 CPU，才认定它在工作而放行。平时菜单栏 app 的轮询会提供前一次观察；没有人在轮询、或者工具运行时
悄无声息，就会被当成还在等你而拒发，稍后再发即可。如果是粘贴之后才拒发，文字可能已经留在 agent 的
输入框里，再发之前先看一眼。拷贝按内容命名，同一个文件加同一条消息发两次就是同一份载荷，互锁会拒掉第二次。路径只在
这台 Mac 上有效。

```
gtmux send %5 --message-file note.txt --attach "Screen Shot.png"
```

**向已知 agent 发送消息时，gtmux 会保护未提交的草稿。** CLI、HQ、`--no-verify` 和手机发送
都会在粘贴前检查当前输入框。彩色抓屏会排除灰色建议。发现草稿或读不清输入框时，
程序会再读一次。操作人可用 `--force` 明确跳过检查。手机的幂等键不会跳过检查。

| 发送端看到的情况 | 处理方式 |
|---|---|
| 普通 shell 或没有已知 agent 输入框的终端 | 沿用普通终端发送方式 |
| 复制模式 | 退出后读取当前输入框 |
| 仍无法识别输入边界 | 停止粘贴 |
| 已有文字，即使与待发消息相同 | 拒绝追加 |
| 重试记录与稳定显示的 Codex 折叠粘贴相符 | 只补回车 |
| 粘贴后内容被改动 | 保留草稿，不按回车 |

已知输入框里的内容稳定后才会按回车。只确认按键成功时，手机任务仍会保留待确认状态。
核实送达需要新的匹配回执或输入框外新增的历史记录。之前就有的排队提示不能确认本次发送。

以 `failed` 收尾的发送可以立刻重试：互锁会丢掉从没落地的尝试记录，重试不会被
`refused-duplicate` 顶回来。`queued` 的发送保留记录，agent 已经收下了。`--no-verify`
和手机端 `POST /api/send` 跳过的只是确认：每一条文本路径都先粘贴、再把 Enter 作为
独立的键发出去，所以不核验的发送同样不会把多行消息拆开。`--key` 仍然是单个按键。
比一行短句长的内容，用 `--message-file <path|->`。

普通终端 pane（进程子树里没有 coding agent，前台是 bash、zsh 这样的裸 shell）是直接
打进去的：文本然后 Enter，没有输入框确认，也没有重发互锁。`--json` 把这种发送报为
`{"delivered":true,"state":"sent"}`。不能证明是普通 shell 的（vim、ssh、进程扫描漏掉的
agent）走的还是 agent 那条管线。

## `gtmux tasks`

`gtmux tasks [--json]` 是派活 / 需要你的账本：每一个你派出去的任务，带实时状态
（undelivered / waiting / done / working / gone），需要你的排最前。`--verbose` 在条目记录了
处置（`disposition`）文本时将其附在行尾。

`undelivered` 排在最前面。台账记的是投递判定，所以目标从没抵达 agent 的记录，无论它的
pane 看起来多空闲，都读作 `✗ undelivered`。`queued` 的投递不算未送达（agent 收下了，
排在当前回合后面）。一条把同一个目标送进同一个 pane 的 `gtmux send` 会把记录标成
已送达；往 pane 里敲一句无关的话不会。

`gtmux tasks --pending` 是待决策的常驻视图，也就是摆在你面前的事：

```
▸ t1kx8p2m9dq3  hq %21                 08-09 14:32  ship v0.48.0 or hold for §4?
▸ t1kx9r4w0aa1  worker-b %8            08-09 09:11  which branch should the migration target?
```

打头的字形是 `▸`（这张表上的条目在等一个决策）。排序是等得最久的在前，然后按 pane，
再按 id。视图只读台账，打的是绝对时间戳，所以对一张没变的表读两次，结果逐字节相同。

条目进出这张表用 `gtmux tasks --await <task_id>` 和
`gtmux tasks --resolve <task_id> [disposition]`（处置记录它是怎么离开的：
`decided` / `withdrawn` / `escalated`；不给就只是清掉）。在表上的判据是
`awaiting-commander` 这个处置，所以任何别的处置同样会把条目拿掉。

## `gtmux reap`

关闭资源失败时不继续删除 worktree/分支；任一步失败都会保留任务台账，便于收尾。
`--json` 的 `resource_closed` 表示 tmux 资源关闭，不代表共享 Codex 后台退出或对话删除。
回执记录任务和结果；精确绑定仍可核实时，才附带对话、绑定和位置 ID。

`gtmux reap <pane|task_id>` 安全地回收一次跑完的派活。先过一道安全闸（worktree 必须
干净、分支必须已合并），过了才关闭该派活创建的会话、删 worktree、删掉已合并的分支；闸没过就精确报告
是什么挡住了，什么都不碰（`--abandon` 强行越过，`--keep-branch` 保留分支）。失败的步骤
连同 git 自己给的原因列在 `⚠ but these steps failed` 下面，命令以非零退出。
`--snooze [--for <dur>]` 对一个你要留着的派活消掉回收建议。被跟踪的派活看起来可以回收时，
活着的 HQ 会收到一条 `» gtmux·reap-suggest … │ gtmux reap <id>` 唤醒。回收永远是
建议 → 批准 → 执行，不会自动发生。

没有派活记录的活 pane 用 `gtmux reap <pane>` 回收时，只关闭该 pane；同窗其他 pane 不受影响。
执行前会重查 pane 进程和 cwd；目标消失或变化即失败。关联的 linked worktree 仍须通过干净、
已合并的安全闸；还有其他 pane 正在使用该 worktree 时不删除它。`--keep-branch` 只保留分支，
不会扩大关闭范围。

但建议不只看「闲了多久」。台账里只有 HQ 派出去的活，你自己直接驱动的会话从来不进台账，
它会一直显示当初那条老 task、标着已完成；以前安静半小时就够让它变成候选，gtmux 曾在同一
分钟里建议回收两个还活着的主力会话。现在只有在记录能证明「这个 pane 自派活以来收到的每一
条指令都是 gtmux 自己投递的」时才会建议。证明不了就不建议：少提一条的代价是一个 pane 多留
一会儿，提错一条的代价是一整份上下文。

</details>

<details>
<summary>远程访问与分享</summary>

## `gtmux serve`

运行手机和网页连接的本地服务，默认端口 8765。局域网内使用 `gtmux serve`；跨网络可用 `gtmux tunnel`。可通过 `--name NAME` 覆盖手机配对时返回的服务器显示名。完整绑定地址、端口和凭据参数用 `gtmux serve --help` 查看。

本机 Go 内存排查可显式使用前台参数 `--memory-diagnostics DIR`，通过私有 Unix socket 读取计数和有界 heap/allocs profile。默认关闭，不增加手机/网页路由。目录权限、采集与限制见[本机内存诊断](memory-diagnostics.zh.md)。

## `gtmux tunnel`

Standard 使用固定的托管地址，`--backend self` 使用 Direct。`--service` 让隧道开机常驻，
`--unservice` 关闭，`--status` 查看已安装的线路。

通常只需打开**配对手机 → 标准 → 恢复连接**。不用判断该修复还是重建：gtmux 尽量保留原地址，
只有确认旧隧道已不存在时才新建。地址变了，窗口会显示新二维码并提示重新扫码。
网络或代理报错不会触发换地址。操作完成后会重新检查地址，连接进程有指标不代表手机已能连上。

终端里对应的恢复命令是：

```sh
gtmux tunnel --backend cloudflare --service --recover
```

维护时若只允许修复原隧道，不允许新建，仍可使用 `--service --force`：

```sh
gtmux tunnel --backend cloudflare --service --force
```

它会重新设置入口、修复代理 CNAME、获取连接 token 并重载服务，保留设备 ID、隧道和配对地址。
需要已有的 Standard 注册，且服务端已支持修复确认。服务商报错或同名 DNS 被其他用途占用时，
命令失败，保留本地服务文件。

`--force` 不能修复被阻断的 Cloudflare 连接。持续出现 TLS 握手失败时，检查防火墙和代理线路；
代理节点不支持隧道流量，即使 DNS 正常，地址仍然可能连不上。

## `gtmux attach`：在另一台机器的终端里进远端会话

`focus` 跳到的是本地标签页；`attach` 把一个远端 pane 开在你当前的终端（Ghostty /
iTerm2 / Terminal）里，作为原始、可交互的透传：本地终端变成那个远端 tmux 会话，
走同一个 `gtmux serve` 面（一个 WebSocket，`GET /api/attach`）。它只给 owner 和 owner
自己配对的设备用。

```sh
# owner —— 用 serve token 获得完整权限：
gtmux attach http://<mac>:8765 --token <serve-token> %12

gtmux attach <target>            # 省略 pane：只有一个时自动接上，多个时弹出选择
gtmux attach <target> --read-only  # 只看不发输入
gtmux attach <target> --predict    # 实验性：打字时隐藏往返延迟
```

分享链接不能打开终端，serve 会拒绝并说明原因。这座桥是把一个 tmux 客户端接到 pane 所在的
整个会话上：拿链接的人会看到主机没分享的 pane，能输入的链接还能借 tmux 切到这台 Mac 的任何
会话。分享链接请用浏览器打开，那里只能碰到主机放行的 pane。用 `--code` 给的
分享码同样会被拒绝，码不会被用掉，这台 host 也不会记下任何东西。

`--predict`（实验性，默认关）是预测性本地回显，把 mosh 的想法搬到 WebSocket 桥上。
慢链路上每一次击键否则都要等一个完整往返才回显（跨洲隧道约 340 ms）。开了 `--predict`，
你自己打的可打印字符和退格立刻出现，带下划线表示尚未确认，权威输出一到就被抹掉；
服务端屏幕永远赢。真实击键原样转发给那个 pane。快链路/局域网上什么都不画，全屏 TUI
里也不画（服务端会告诉客户端这个 pane 进了备用屏幕），任何会改变状态的键（Enter、ESC、
方向键、Ctrl-C、Tab）都会结束这一段预测。客户端的光标位置从服务端学；见
`docs/design/mosh-predictive-echo-research.md`。

- `<target>` 是一个地址加 `--token`（你自己的，或已配对设备的，完全权限）、这台终端已经
  配对过的地址，或者 `gtmux pair` 给的 `…/#c=<码>` 配对链接，它会把这台终端配成你的设备。
  分享链接（`…#code=`）或用 `--code` 给的分享码都会被拒绝，原因见上。
- `%N`（可选）是要 attach 的 tmux pane id，它选中的是那个 pane 所在的会话。不给的话，
  gtmux 从雷达上有 pane 的行里挑（tmux 里的 agent，加上你主动 watch 的普通 pane；原生会话
  没有 pane）：只有一个就直接接；不止一个时，在 TTY 上给一个带编号的菜单，一个 pane 一行，
  所以同一会话里的两个 agent 是两行（每行是会话 · agent · 状态 · 任务；回车取第一行，`q`
  取消）。被管道接走或在脚本里跑（stdin 不是 TTY）时，它打印列表并以 2 退出。一个都没有时，
  报「没有可附着的会话」。
- 退出用 tmux 自己的 `<prefix> d`，或者 `Ctrl-]`（本地逃生口）。
- 范围由服务端强制，`--read-only` 只是本地的方便开关。设计与取舍见
  `docs/design/remote-attach-research.md`。

> 前提是主机可达：局域网里直连，或者网络允许访问 `gtmux tunnel` 的地址（WebSocket 和
> 雷达走同一条隧道）。访客链接在菜单栏里配置（按 pane 的 👁 可见 / ⌨️ 可输入 +
> 新建链接），或者用 `gtmux share`。

## `gtmux pair`：接入你自己的设备（全权）

```
gtmux pair                  # 生成一个一次性配对码，同时给出三种接入方式：
                            #   手机二维码 · 浏览器 https://…/#c=<code> · 另一台终端用的
                            #   单行 `gtmux attach '<url>/#c=<code>'`
gtmux pair list             # 查看已配对设备（访客链接在 `gtmux share` 下）
gtmux pair revoke <id>      # 吊销一台设备，立即生效
```

pair 是 pair/share 模型里的 owner 轨：接进来的设备就是你，所有会话上完整的可见和
可输入。三种介质兑换的是同一个短命配对码（5 分钟，一次性），进的是同一份可吊销的名册。
终端那一种把 token 持久化到 `~/.config/gtmux/remotes.json`（0600），之后裸敲
`gtmux attach <host>` 就能用；`pair revoke` 立刻让它失效。`gtmux tunnel` 开着时链接带
隧道地址，否则是局域网地址。`gtmux devices` 仍是这份名册的别名。

## `gtmux devices`

管理接入本机 `gtmux serve` 的已配对设备名册（与 `gtmux pair list` / `gtmux pair revoke` 共用同一名册）：

```sh
gtmux devices [--port N]                         # 列出已配对设备
gtmux devices revoke <id> [--port N]             # 立即吊销一台设备
gtmux devices --push [--port N]                  # 在名册上标注推送 token（✓ 环境·类型）
gtmux devices --forget-push <id|orphans|all>     # 清理推送 token（仅主机可用）
```

### 推送 token（`--push` / `--forget-push`）

推送 token 绑在注册它的那台已接入设备上，所以 `gtmux devices revoke <id>` 本身就停掉了
那台设备的通知。用这台 Mac 自己的 token 注册的，会标明来源，虽然不属于任何设备，照常推送。
有两类 token 会保留、但**暂停**，什么都不发：

- 绑定的设备已经不在配对清单里：用 `--forget-push <那个 id>` 清掉；
- 没有归属的：既没有设备，也不是用这台 Mac 自己的 token 注册的。这是 token 绑定到设备
  之前留下的注册，其中可能有访客的。用 `--forget-push orphans` 清掉。

暂停的如果是你自己的手机，等手机上的 gtmux 用这台 Mac 仍然认可的凭证重新注册一次就会恢复：
App 和这台 Mac 的通知都开着、Mac 连得上时，打开 gtmux 或把它切回前台就行。设备已被撤销的手机
要先重新配对，光重新打开 App 恢复不了。这些 `--push` 都会列出来。`orphans` 不会删
这台 Mac 自己的 token；`all` 全部删除。仅主机可用（本地主 token），远端设备和访客会被拒绝。

## `gtmux remotes`

管理已与本机配对的远端 gtmux 服务器（保存于 `~/.config/gtmux/remotes.json`，权限 `0600`）。
CLI（`gtmux attach`）、Web 工作台与 macOS 菜单栏的「切换服务器」共享同一列表。

```sh
gtmux remotes [list] [--json]                                         # 列出已配对的远端服务器
gtmux remotes add <配对链接|地址> [--code 短码] [--name 名称] [--json]  # 配对并保存远端服务器（也支持 --token）
gtmux remotes rename <id|地址> <新名称>                                # 重命名已保存的远端服务器
gtmux remotes remove <id|地址>                                         # 移除已保存的远端服务器
```

`gtmux remotes add` 会拒绝访客分享链接（`…#code=`）；请使用 `gtmux pair` 生成的配对链接，
或提供服务器地址并搭配 `--code` / `--token`。

## `gtmux share`：给协作者的受限、可吊销访问

```
gtmux share new --label Alice --view %1,%2 --type %1 --expires 24h
gtmux share set a1b2c3d4 --type %2            # 只改这一条链接（未传的参数保持原样）
gtmux share link a1b2c3d4 [--json]            # 把已有的链接两种形式再给你一次（带二维码）
gtmux share on|off                            # 所有访客输入的总开关
gtmux share status [--json]                   # 每条链接的权限范围摘要
gtmux share revoke a1b2c3d4
```

share 是 pair/share 模型里的协作者轨：一条最小权限的访客链接。每条链接带自己的范围：
访客可以看哪些 pane（`--view`）、可以输入哪些（`--type`，必须是 view 的子集），外加
可选的过期时间（`--expires 45m|24h|7d`，默认永不过期；过期的链接和被吊销的一样认证
失败）。输入还额外需要主人的同意（`share on`，默认关）。这一切由服务端强制，网页和
app 只是镜像。

不带 `--view/--type` 生成的链接会复制当前的全局列表（模板）。历史上的全局写法
（`share add/remove`、`share view add/remove/clear`）仍然能用，但会扇出到每一条已有
链接；要改单条链接用 `share set`。`status --json` 带每个访客的
`view_panes`/`panes`/`expires_at`，永远不含裸 token，还有谁用过这条链接：`last_seen`、
`platform`（`Chrome 141 · macOS`）、`last_ip`，有人用过之前都不存在。链接地址在生成时
`gtmux share link <id>`（或菜单栏那行的复制按钮）随时能把已有的链接再给你一次
（只对全权调用方）。

### 一条分享链接是什么，两端各自会发生什么

一条分享链接就是一个协作者对这台 Mac 的访问权：能看哪些 pane、能往其中哪几个里打字、以及
一个可选的期限。权限跟着链接走，所以你可以发出去三条，单独吊销其中一条。

链接末尾是一串短码，那串码就是链接本身：

```
https://tunnel.example.dev/p35047#code=4F7K-Q9X2
```

发过去，对方点开就行。碰上粘不了的场合（电视浏览器、被锁死的机器，或者你正在电话里），就把
它拆成两行念给对方：

```
https://tunnel.example.dev/p35047
4F7K-Q9X2
```

两种走法到的是同一个地方。码和链接同生共死，所以要记的只有一样，要吊销的也只有一样。猜码这
条路在门口就被掐住了：错得太多，那个接口会有一分钟不再回应。

浏览器这一端：他打开链接，或者打开地址、把码输进门口页的那个框。之后凭证就留在这个浏览器
里，明天再来直接就进。他看得到「可见」清单里的那些 pane，在你的总闸开着的时候（`gtmux share
on`）能往更短的那份「可输入」清单里打字。owner 设置和 HQ API 不向他开放；但获准 pane
里的输入能以该程序的权限控制 shell 或 agent，pane 清单不是系统权限沙箱。

终端这一端做不到：`gtmux attach <链接>`，或者链接是念出来的、写成 `gtmux attach <host>
--code 4F7K-Q9X2`，都会被拒绝，因为终端碰到的是整个 tmux 会话，而不只是这几个 pane。请把链接
发给对方，用浏览器打开。

`gtmux share revoke <id>` 两端一起断：浏览器下一次请求就退回门口页，旧版 gtmux 为这条链接
存下的 token 也会立刻失效。到了期限也一样，只是时间由期限说了算。你其他的链接不受影响。

浏览器存的东西可能会丢：清了网站数据、开了无痕、换了个浏览器，或者 Safari 那条「一周没人来
就清掉站点存储」的规则。对方重新打开那条链接就回来了，不用你再做什么。终端把 token 存在
`~/.config/gtmux/remotes.json` 里，你不吊销、他不删，它就一直在。

以前发出去的老链接照常可用，它们带的是那串长 token，不是短码，打开的是同一份访问权。

</details>

<details>
<summary>安装与配置</summary>

## 安装与更新命令

| 命令 | 用途 |
|---|---|
| `gtmux doctor [--fix [--yes] \| --bundle \| --storage-layout \| --prune-profile-locks]` | 检查本机并查看可用修复 |
| `gtmux install [hooks\|app\|all\|skill\|status\|cloudflared]` | 安装 agent hook 或菜单栏 app |
| `gtmux uninstall [hooks\|app\|all\|skill]` | 把 gtmux 装过的东西撤掉 |
| `gtmux update [--check]` | 更新 gtmux，CLI 和菜单栏 app 一起 |
| `gtmux app` | 打开菜单栏 app |

`gtmux install cloudflared [--yes]` 安装或更新可选的 Standard 客户端。普通更新也会检查已有客户端，`--cli-only` 跳过。依赖更新或运行版本确认未完成时返回 1，已安装组件保留。详见[安全更新](install.zh.md#standard-隧道安全更新)。

`gtmux update` 使用本地代码安装发布包，不再执行下载的安装脚本。镜像提供的 CLI
压缩包和 App 默认匹配自有下载源签名清单中的 SHA256 与字节数；清单异常立即停止。
清单网络不可用时才退回 GitHub 直取 CLI 摘要和 App 的原有通道；官方镜像请求不跟随
重定向。可用 `--cli-only` 跳过 App。来源与信任边界见[托管说明](release-hosting.zh.md)。

更新按 CLI、App 各自比较版本，保留比目标新或版本未知的组件。开发版／预发布版不会
被相同数字版本的正式版替换。`--check --json` 保留 `{current,latest,update}`，另有
`cli_update`、`app_update`、`source` 和可选 `warning`。jsdelivr 给出的是缓存候选，
可能落后；没有发现更新不代表已确认 GitHub 最新版。现有 `GTMUX_VERSION=vX.Y.Z`
仍允许明确指定版本重装或降级。

安装器先校验并替换 CLI，再尝试 App。退出码 3 表示 App 步骤未完成，输出会分别说明
CLI、App 是否安装，以及激活是否失败；已安装组件的更新说明和 CLI 后续检查仍保留。
旧 App 可重试 `gtmux update`；尚未安装时用 `gtmux install app`，激活失败则在桌面会话运行
`gtmux app` 并检查登录启动设置。菜单栏显示“更新未完成”。必要安装步骤失败仍返回 1，
选中步骤全部完成返回 0。

命令行更新成功后，由新版程序运行只读检查 `doctor --no-prompt --progress`，
最多等待 90 秒。发现环境问题不会把安装成功改报为更新失败。
菜单栏更新后，由重启的 App 做一次初始检查并保存结果。
从偏好设置 → 诊断可查看报告、重新检查。
点击「查看修复方案…」会在终端打开 `doctor --fix`，逐项说明并确认操作。
重新打开检查页，或从终端切回这个窗口，都会自动读取最新结果，不用再点「重新检查」。
打开修复终端后，首次展开菜单也会刷新摘要；同时触发的检查会合并，打开终端本身不会消除问题项。

## `gtmux storage`

用 `gtmux storage status --json` 查看文件数、内容大小、实际分配空间、至少 30 天未改的文件数和各月归档大小。月份按记录归属统计，不能用来推算当月磁盘增量。`gtmux storage verify` 检查工作台快照、JSONL 结构和 gzip 完整性，统计每个分片内逐字节相同的重复行。两条命令均只读。

先用 `gtmux storage cleanup --dry-run` 预览，再用 `gtmux storage cleanup` 清理。定期维护也会执行同样的检查。仅回收至少 7 天未改、未被锁定、只有一个硬链接的私有资料写入临时文件。正式资料、笔记、上传文件、重复记录和项目文件均保留。

先升级所有读写端并备份数据。`gtmux storage compact` 按 UTC 月份压缩 HQ 和 Relay 已结束月份的归档，迟到记录写在同名 gzip 文件旁的明文分片中，清单保留逻辑月份名。加 `--pack-history` 可启用工作台格式 4，在快照内压缩超过 30 天的已完成会话。活跃和投递未决的消息保留原样，读取时仍加载完整历史。各分片独立提交，中断后用同版程序校验并重试。**降级前**先执行 `gtmux storage expand` 并再次校验。旧版无法读取打包快照，也可能漏读已压缩的 Relay 记录。

## `gtmux doctor`

`gtmux doctor --progress` 在非交互输出中也显示检查进度；`--bundle` 收集诊断。安装步骤见[安装文档](install.zh.md)。

知识库待处理数与 `gtmux capture --list --json` 一致。处理过的记录仍然保留，但不再计为待处理；读取失败会明确提示。

`doctor --json` 返回 schema 1、CLI 版本、`checked_at`（Unix 秒）、分组检查项
（`status`、`label`、`value`、`note`，以及可选的 `description`）及各状态数量。
`description` 说明检查内容，`note` 保留技术详情。JSON 中的名称面向用户展示，不是固定的机器标识。
状态为 `ok`、`recommended`、`blocking`、`info`；存在阻塞项时退出码为 1，报告仍完整返回。
`--json`、`--no-prompt` 不能与修复或打包参数组合。
`doctor --fix --terminal` 在终端打开交互修复，不能搭配 `--yes`；打开终端不代表修复成功。

「存储」会统计旧版参与者资料的空锁文件。升级或停用所有旧版 hook 写入方、等待执行中的
旧版 hook 退出后，在终端运行 `gtmux doctor --prune-profile-locks` 并确认。
命令保留资料快照和新版分组锁，并报告仍被持有的旧锁。

检查是否完成，与结果分类是两回事：

| 状态 | 含义 |
| --- | --- |
| `ok`：正常 | 已满足这项检查的条件。 |
| `recommended`：建议处理 | 配置或维护项可改进，部分功能可能受限。 |
| `blocking`：影响功能 | 问题会影响相应功能，检查退出码为 1。 |
| `info`：信息 | 供参考的状态，可包含未启用或未核实项，不计入需关注事项。 |

检查结束会明确显示「检查已完成」，即使仍有建议项。重新检查读取当前状态，
不会自动修复。终端报告末尾列出全部影响功能项和建议项，优先显示影响功能项，
保留所属分组、当前结果及处理说明。修复后也用同一清单汇总剩余事项；
有建议项不等于修复失败，部分事项需要在 `doctor --fix` 之外处理。

Doctor 无法核实 Codex 对话关联时，会给出对应的 `gtmux focus %N`。先保存草稿并等当前回合结束，
再正常退出客户端。续开原对话时沿用原启动器和 Codex home。标准启动可在原窗格运行
`gtmux codex -- resume`。Doctor 会保留原对话和绑定记录。

Mac 报告末尾完整展示「需要关注」事项和处理说明，顶部和底部可直接跳转过去。
具体入口可打开 HQ 或复制日志命令，不再只是跳回同一检查项；复制的命令不会自动执行。
查看修复方案仍需在终端逐项确认。信息按钮解释四类结果的含义。

保存检查区分布局快照的最后变化时间与备用保存的成功执行时间。resurrect 会保留内容
未变化的布局，因此旧快照并不直接证明停止保存。只有近期、与当前 tmux 服务和快照
匹配的成功回执才能证明执行情况；备份缺失或无效仍需处理。没有此类证据时显示
“近期保存未确认”。受管 Codex 客户端会自动确认自己的线程绑定；同目录出现更新的
历史不会推翻这份直接证据。旧客户端无法独立确认时只显示说明，不依据目录的新旧关系
要求用户修复或自动改绑。

检查项展开后只展示一次结果，补充说明放在下方。长结果可展开为全文，同一段摘要不再重复出现。

### 数据目录布局

运行 `gtmux doctor --storage-layout` 查看各类数据的当前位置和分组目标。Doctor 也会按阶段盘点 HQ 唤醒，检查终端发送防重档案，并列出可以清理的过期缓存暂存。

`gtmux doctor` 的「HQ 唤醒投递」分别统计待投递、已领取、已拒绝留存、结果未知、待送达核实和未识别的条目。结果未知时，按批次核对送达证据。同一槽位的领取文件和留存文件如果是不同原件，两份都要保留。盘点仅读取文件系统元数据，原件继续留存。

先运行 `gtmux doctor`。有旧数据可以整理时，报告会给出原因和下一步。新布局显示「已按用途整理」。碰到两处都有数据、旧客户端尚未更新或已有其他切换凭证时，请按报告保留原件并处理具体问题。

需要整理时，重启后、恢复 tmux 前从独立终端运行 `gtmux doctor --fix`。菜单栏仍在运行时先退出。核对提示并确认后，Doctor 会暂停它识别的后台服务，移动数据，核验目录，再恢复服务。中断后继续运行同一条命令。历史附件链接继续可用。需要降级时，在相同的离线窗口使用当前 CLI 的 `gtmux doctor --flatten-storage`，待回退核验成功后再启动旧客户端。[按用途整理的数据目录](design/state-storage-lifecycle.zh.md#按用途整理)

## `gtmux awake`：合上盖子也继续跑

```
gtmux awake on       # 请求管理员授权，然后读回确认生效
gtmux awake          # 查看状态、已开启时长和电源
gtmux awake off      # 请求守卫恢复睡眠；通常不用密码
```

合上 MacBook 的盖子系统就睡了，隧道断掉，每个 agent 冻在回合中间。`gtmux awake on`
让 Mac 合着盖子也不睡（旧名字 `gtmux server-mode` 仍然能用）。开启需要在 Mac 上进行
管理员授权：在本地交互终端里优先走 `sudo`（若已在 `/etc/pam.d/sudo_local` 启用
`pam_tid.so` 可直接使用原生指纹授权）；菜单栏 App 走系统脚本密码框，SSH 远程会话保持拒绝。
要让 `gtmux serve` 持续运行：它的心跳告诉守卫仍有服务需要保持；agent
完成任务本身不会结束服务器模式。

正常关闭只写一个免特权的请求，由守卫恢复睡眠；CLI 最多等八秒，也可能返回「已请求关闭」
而尚未完成。守卫缺失时，CLI 会改为请求管理员授权来恢复睡眠，内核读回睡眠已恢复才算成功，
否则报失败。读不到内核的睡眠设置时，状态是 `unknown`：不说开也不说关，保留 gtmux 的记录
和关闭请求，也不当成失效。

同一次授权里会装下一个 root 属主的小守卫。它唯一的权力是把睡眠还回来。以下条件会触发
恢复尝试：

| 触发 | 意思是 |
|---|---|
| 你把它关掉 | 写下免特权标记，由 launchd 的路径监视唤醒守卫 |
| 用电池时电量掉到 20% | 守卫每 30 秒检查；serve 在 30% 时请求桌面提醒 |
| serve 心跳停止 | 心跳超过 120 秒未更新，且已过开机宽限期时，触发恢复 |
| 重启后没人登录 | 有五分钟开机宽限期，让按用户运行的服务有机会在登录后恢复 |

守卫读回确认睡眠已恢复后才删除自己；恢复失败或读不到结果时，会保留请求，留待下一轮
重试。守卫结束服务器模式时，除非是你在这台 Mac 上自己执行的 `gtmux awake off`（包括
菜单栏开关），`gtmux serve` 会在下一次慢节拍发现，并发一条提醒写明原因；发现得晚的话
还会写上时间。是不是你自己关的，按时间判断：在你执行之后十分钟内由守卫完成的关闭才算；
恢复拖得更久的，仍可能收到提醒。（刚升级后，升级前就有、超过一小时的结束记录不会补发。）这条提醒和 30%
的预警都是尽力送达，需要菜单栏 App 运行且通知已开启。[手机预警和结束通知](../openspec/specs/server-mode/spec.md)
仍是规范要求；服务器模式尚未接通这些手机推送。

**没有按时长自动过期的计时器。** 它会持续到你关闭或护栏触发结束；开启期间，菜单栏图标
带着一个缓慢呼吸的红点。

用电池是被支持的场景：合着盖子在房间之间走动照样工作。终结它的是剩余电量，拔掉适配器
不会。

状态命令遇到没有 gtmux 所有权记录的 `disablesleep`，会报告并给出手动撤销命令，不改动
设置。`gtmux doctor` 呈现同一个发现，在从没碰过这个设置的机器上保持沉默。

状态从哪儿读：

| 来源 | 能不能用 |
|---|---|
| `pmset -g` / `-g custom` / `-g live` | ❌ 两种状态下都从不报告 `disablesleep` |
| 电源管理 plist | ⚠️ 落后于写入；它回答的是「重启后还在不在」 |
| `ioreg -r -c IOPMrootDomain` → `SleepDisabled` | ✅ 实时、不需要特权的真相 |

`gtmux awake --json` 报两种读数，外加 `owned_by_gtmux`、`guard` 和一个 `platform`
结论。在项目没有验证过的 macOS 上，`on` 会直说；机制根本不存在的地方，它在要密码之前
就拒绝。`guard.healthy` 只表示守卫的两个文件都在，不等于已经确认 launchd 正在运行它。

两条边界：

- `gtmux serve` 是按用户的 LaunchAgent，重启之后要有人登录它才会起来。在一台开了
  FileVault、没人在场的 Mac 上，心跳不会恢复，睡眠会被还回去，所以服务器模式扛不过
  一次无人值守的重启。gtmux 不会去动 FileVault 或自动登录来「修好」这件事。
- 底层那个设置苹果没有文档。[已有真机记录](design/server-mode-research.zh.md)来自 M4 Pro、
  macOS 26.5.2；用户也已确认 macOS 27.2 上可正常运行。CLI 的 `platform.verified` 基线
  包含 macOS 26.x 与 27.2.x，不代表所有机型或补丁配置都已独立实测。运行时检查发现设置或读回机制不可用时，`on` 会拒绝。

手机界面只展示状态，没有开关。owner 可以通过
[`POST /api/awake`](../api/contract.md#post-apiawake--turn-it-off-write-owner-only-one-direction)
免密码请求远程关闭；成功回包只说明请求已写入，不等于睡眠已经恢复。重新开启仍需在 Mac 上授权。

## `gtmux whatsnew`：对你来说变了什么

```sh
gtmux whatsnew                 # 比当前运行版本更新的所有说明
gtmux whatsnew --since v0.36.0 # 从指定版本算起
gtmux whatsnew --all           # 发布接口返回的最近 30 个版本中的说明
gtmux whatsnew --all --until v1.0.114 --json # 截至指定版本的双语说明
```

每个版本里写给用户的那几行。`gtmux update` 装完之后打印开头几条，这里显示发布接口
返回的最近 30 个版本中符合版本范围的完整说明，不会翻页读取更早的发布。
来源是发布 tag 信息里的一个 `user:` 块，goreleaser 会把它拷进 release 正文。可选的
`user-zh:` 孪生块用中文写同样的内容：

更新成功后，命令行还会提醒运行 `gtmux doctor` 检查本机配置。
`gtmux update --check` 只检查新版本，不运行 doctor。

```
git tag -a v0.40.0 -m "v0.40.0 — …

user:
- spawn --title now names the session
- restore returns you to the window you were on

user-zh:
- spawn --title 现在会命名会话
- restore 会把你带回原来的窗口
"
```

`gtmux update` 和 `gtmux whatsnew` 都打印与你语言匹配的那一块（`GTMUX_LANG`）：中文
优先 `user-zh:`，英文优先 `user:`，某个 tag 只写了一块时另一种语言回退到它。两块先后
顺序随意，每一块在空行、标题行或另一块的标记处结束。两种块都没有的发布不贡献条目。

`--until` 限定最高版本（包含该版本）；不带它时仍显示已发布的新版本。
`--json` 返回 schema 1：`since`、`until`、`limit`（30）、`published_through`、
`oldest_available` 和 `entries`（`version`、`en`、`zh`）。条目按版本倒序，
只包含正式版本的用户说明，缺少的语言用空数组表示；网络失败返回非零退出码。

升级后首次打开菜单栏时，会展示一次**更新内容**，包括最近 30 个发行版范围内跳过的版本。
最新版本展开，较早版本折叠。可从 **⚙ → 更新内容…** 或**偏好设置 → 软件更新**再看。
首次安装不弹窗；成功加载后关闭窗口，才将已安装版本标为已读。读取失败可重试，
不会吞掉未读说明。内容本地缓存，跟随应用语言，缺少译文时显示另一种语言。
只展示截至已安装版本的变化；超出可读取范围时会提示，并提供发布记录入口。

## `gtmux config`：少数几个不按次给的设置

```
gtmux config agent-proxy [<url>|off]   # gtmux 启动 agent 时应用的代理
gtmux config tab-alert   [on|off]      # 在需要你处理的会话终端标签页前打标
gtmux config lang        [en|zh|auto]  # 机器级输出语言（auto = 跟随系统 locale）
gtmux config debug       [on|off|<组件>]  # 开启全部或指定组件的调试日志
gtmux config snapshots   [on|off] [--keep N] [--max-mb M] [--interval-minutes M]  # HQ 自动恢复点策略
```

不带参数调用时，每一条都打印当前值。

### `lang`：让每个 gtmux 进程说同一种语言

launchd 起的 `gtmux serve` 和 hook 子进程既没有 `GTMUX_LANG` 也没有你 shell 的 locale，
没有机器级选择的话，它们发出的唤醒后缀和桌面通知可能和你终端里的语言不一致。
`gtmux config lang zh` 给它们一次性做了选择；`auto` 跟随系统 locale。按进程的
`GTMUX_LANG` 和按次调用的 `--lang` 仍然优先。

### `tab-alert`：不用挨个点开就找到对的标签页

`tab-alert on` 会在任何有 agent 在等待的会话的标签页标题前面放一个 `●`。

- 只有 `waiting` 会标；`working` 和 `idle` 永远不标。
- 标题由 tmux 渲染、终端只负责显示，所以 Ghostty、iTerm2、Warp、Apple Terminal 上都
  一样有效。它是一个字形，因为给标签页上色是各家终端各自的能力。
- 保留你的标题格式。打开时它读你的 `set-titles-string` 存下来，只在前面接上自己那一段；
  `off` 原样还原。如果你在这期间改过格式，`off` 会拒绝覆盖你的修改，那种情况下请自己
  把开头的 `#{@gtmux_alert}` 删掉。
- 由 agent 自己的 hook 事件驱动：agent 一报告等待，标记立刻落下，serve 的节拍做兜底
  对账。HQ 不在这个回路里。
- 也可以在菜单栏 app 的偏好设置 → 通知里开关。

### `debug`：追问题的时候多记一点

```sh
gtmux config debug            # 现在在记什么
gtmux config debug on         # gtmux 的每个部分都写 debug 条目
gtmux config debug serve,hook # 只记这几个
gtmux config debug off        # 回到常规条目
```

它写在 `config.json` 而不是环境变量里，因为真正需要调高的那几个进程，shell 够不着：
launchd 拉起的 serve、隧道客户端、hook。CLI 进程下次启动时生效；菜单栏 app 在切换设置
或读取日志统计时更新自己的开关。`gtmux logs --stats`
会说它是不是开着，菜单栏里的「调试日志」就是这个设置。

### `hqWake`：调 HQ 的唤醒通道

`~/.config/gtmux/config.json` 里 `"hqWake"` 下面手写的键（全部可选；缺失或非法的键
保持默认）。每一项管什么，写在对应行为所在的地方：
[唤醒通道](#唤醒通道hq-怎么知道事情)、[消费水位](#消费水位为什么不会漏掉东西)、
[自轮换](#自轮换hq-自己的会话成了问题)：

| 键 | 默认 | 管什么 |
| --- | --- | --- |
| `done` | `"unattended"` | done 唤醒模式：`unattended` \| `always` \| `tick` |
| `paneMinGapSec` | 120 | `done` 唤醒的按 pane 合并窗口（秒） |
| `tickMinutes` | 10 | 摘要节拍的最小间隔 |
| `tickBurst` | 5 | 攒到多少个结果就提前触发节拍 |
| `unreadDebounceSec` | 120 | 未消费事件要压多久才发一次 `unread` 敲门 |
| `unreadRepeatSec` | 300 | 水位不动时 `unread` 的重敲间隔 |
| `selfRotateCtx` | 0.75 | 上下文占比的越界线（0 关闭） |
| `selfRotateHours` | 12 | 会话年龄的越界线（0 关闭） |
| `selfRotateTurns` | 300 | HQ 回合数的越界线（0 关闭） |
| `selfRotateRepeatSec` | 1800 | 越界持续期间的重敲节奏 |
| `selfRotateFloorSec` | 43200 | 一个没有变化的越界最长能沉默多久 |
| `selfRotateCheckSec` | 300 | 自轮换传感器多久评估一次 |
| `mineIntervalHours` | 24 | 自动会话日志采矿的间隔小时数（0 关闭每日自动采矿） |

### `hqSchedule`：免打扰时段与简报节律

`~/.config/gtmux/config.json` 中 `"hqSchedule"` 下的可选配置（均为本地 24 小时制 `HH:MM`，支持跨午夜区间如 `"23:00"`–`"08:30"`）：

| 键 | 默认 | 管什么 |
| --- | --- | --- |
| `quietStart` | `""` | 机器强制静默时段开始时间（阈值抬升至 `SurfaceCritical`） |
| `quietEnd` | `""` | 机器强制静默时段结束时间 |
| `morningBrief` | `""` | 每日晨间 `horizon·brief` 简报时点（零变化静默，静默时段跳过） |
| `eodBrief` | `""` | 每日日终 `horizon·brief` 简报时点（零变化静默，静默时段跳过） |
| `weekendQuiet` | `false` | 周六周日全天强制静默阈值 |

### `hqProactive`：窗格外 Git 与 PR/CI 只读探针

`~/.config/gtmux/config.json` 中 `"hqProactive"` 下的可选配置：

| 键 | 默认 | 管什么 |
| --- | --- | --- |
| `gitWatch` | `true` | 只读本地 Git 卫生与双窗格同分支冲突探针 |
| `gitIntervalMinutes` | 20 | 本地 Git 卫生扫描最小间隔（分钟） |
| `gitUnpushedHours` | 24 | 未推送提交触发提醒的滞留小时阈值 |
| `prWatch` | `false` | 显式开启的缓存 `gh` PR/CI 探针（需本机已登录 `gh`） |
| `prIntervalMinutes` | 30 | 缓存 PR/CI 扫描最小间隔（分钟） |

## tmux 集成

gtmux 就是一个 CLI，你在 `tmux.conf` 里想绑什么键都行。推荐：

```tmux
set -g set-titles on
set -g set-titles-string '#S — #W'
bind g run-shell -b "gtmux overview --popup"
bind a display-popup -E -w 80% -h 60% "gtmux agents --watch --popup"
bind J run-shell "gtmux focus --last"
```

<a id="gtmux-status把舰队放进-tmux-状态栏"></a>

### `gtmux status`：在 tmux 状态栏显示 agent 状态

```tmux
set -g status-right '#(gtmux status)'
```

一小段带色的计数（`●2 ✓14`）给 tmux 状态行用，你本来就有的那条栏会告诉你谁需要你。
`--plain` 去掉 tmux 的颜色转义，给别的状态栏（或 shell 提示符）用同样的数字。

### 把 pane id 放进标签页标题（可选）

gtmux 在每一块屏上都用 tmux 的 id（`%23`）称呼一个 pane，`gtmux focus %23` 直接吃这个
id。两行配置能让这个 id 在另一边也可见，app 里的一行和你终端里的一个标签页说的就是
同一个东西：

```tmux
set -g automatic-rename-format '#{b:pane_current_path} #{P:#{pane_id} }'
set-hook -g pane-exited 'set-window-option automatic-rename off ; set-window-option automatic-rename on'
```

窗口名于是会列出那个窗口里的每一个 pane（`gtmux %23 %24`），因为 `set-titles-string`
是 `#S — #W`，标签页会继承它。标题格式没变，`focus` 的标签页匹配不受影响。

- `#{P:…}` 遍历的是这个窗口的 pane，所以名字不跟随焦点（原因见
  [TROUBLESHOOTING](TROUBLESHOOTING.md#pane-ids-in-tab-titles)）。
- 那个 hook 是必需的：加一个 pane 会立刻重算窗口名，关掉一个不会。
- 在分屏窗口里，如果你还想让每个 pane 在屏幕上也戴着自己的 id：

  ```tmux
  set -g pane-border-status top
  set -g pane-border-format ' #{pane_id} #{pane_current_command} '
  ```

  `doctor` 不会建议这一条：`pane-border-status` 默认是 `off`，打开它的代价是每个分屏里
  每个 pane 永久占掉一行屏幕。
- `gtmux doctor` 会报这一行，`--fix` 会提议。如果你已经有自己的
  `automatic-rename-format`（哪怕里面带着前台命令），`--fix` 会把 id 追加上去；只有 tmux
  自带的默认格式才会被替换。gtmux 不会重命名你的窗口：
  `rename-window` 会把那个窗口的 `automatic-rename` 关掉，并永久覆盖你的格式。

### 让打印出来的链接可点（可选）

程序把超链接打印成 OSC 8 转义，tmux 只把它转发给声称支持这个能力的终端。默认没有终端
声称，链接就渲染成纯文本。

```tmux
set -as terminal-features ',*:hyperlinks'
```

- 需要 tmux 3.4+（`terminal-features` 从 3.2 起就有，`hyperlinks` 这个 feature 是 3.4
  才有）；更老的 tmux 上这一行是启动错误，所以 `doctor` 在低于它的版本上不建议这一条。
- 只有生效之后打印的输出才带链接。
- Ghostty 和 iTerm2 都处理 OSC 8。链接还是点不动的话，下一个嫌疑是终端自己的点击
  修饰键（有些要 ⌘ 或 ⌥ + 点）。

### 给普通 pane 一个值得读的标题（可选）

agent 会自己写 pane 标题（一行 agent 读作 `整理这周的发布清单和回归结果`）；shell
什么都不写，gtmux 回退到命令名，每一行普通 pane 都读作 `bash`。两个 shell hook 能解决：
跑命令时标题是那条命令，回到提示符时是目录名。

```bash
# bash —— 写进登录 shell 读取的配置文件（见下）
if [ -n "$TMUX" ]; then
  trap 'printf "\033]2;%s\007" "$BASH_COMMAND"' DEBUG
  PROMPT_COMMAND='printf "\033]2;%s\007" "${PWD##*/}"'"${PROMPT_COMMAND:+;$PROMPT_COMMAND}"
fi
```

```zsh
# zsh —— 写进 ~/.zshrc
if [ -n "$TMUX" ]; then
  autoload -Uz add-zsh-hook
  gtmux_pane_title_preexec() { print -rn -- $'\e]2;'"$1"$'\a' }
  gtmux_pane_title_precmd()  { print -rn -- $'\e]2;'"${PWD:t}"$'\a' }
  add-zsh-hook preexec gtmux_pane_title_preexec
  add-zsh-hook precmd  gtmux_pane_title_precmd
fi
```

- tmux pane 跑的是登录 shell，登录 bash 读的是 `.bash_profile` / `.bash_login` /
  `.profile` 里第一个存在的那个，从不读 `.bashrc`，所以 bash 版本要写进那三个之一。
  `doctor --fix` 会挑你的 shell 真正会读的那个文件，而且只往已经存在的文件里追加
  （在你用 `.profile` 的机器上创建一个 `.bash_profile` 会把它盖住）。
- 用 `add-zsh-hook`；定义裸的 `preexec()` 会替换掉你（或 oh-my-zsh）已有的。
- 两者都用 `$TMUX` 把关：在 tmux 之外这会和终端自己的标签页标题打架，而 gtmux 正靠
  那个标题跳转。
- `gtmux doctor` 数有多少个普通 pane 的标题说出了点什么，不管是哪个 hook 产生的。
  只对新开的 shell 生效，已经开着的 pane 保持原标题。

## 通知 hook

`‖ waiting`、`latest` 和点通知跳转都依赖一个把状态文件写到 `~/.local/share/gtmux/`
下的 hook。gtmux 内置了这个 hook：

```sh
gtmux install                       # 询问安装项：hooks | app | all
gtmux install hooks                 # 安装 Claude hook，一次性配置（macOS）
gtmux install hooks --agent codex    # 或 cursor|gemini|copilot|kiro|opencode|kimi|agy|dsh
gtmux install hooks --agent auto     # 识别已安装的 agent CLI
gtmux install refresh-owned --agent dsh  # 仅刷新已有的自有桥接（输出 JSON 回执）
gtmux install status --json
gtmux install skill --dry-run
gtmux uninstall --dry-run
gtmux uninstall [hooks|app|all|skill]     # 卸载还原（未指定目标时询问）
```

安装 hook 时默认选择 Claude。`--agent auto` 使用 PATH 和常见安装位置里的 CLI，跳过配置中禁用 hook 的 agent。旧目录、历史或 hook 文件本身不会让 agent 被选中；明确指定 `--agent <key>` 仍可提前准备配置。
DSH 插件随 gtmux 内置，无需另装 npm 包；`doctor --fix` 可安装或修复模块及启动覆盖文件，
也会管理已有 dst profile 的自有桥接段，并给出下次 `dsh web --patch …` 的命令，不把文件存在当作运行中已加载。见 [DSH 指南](guides/deepseek-harness.zh.md)。

`gtmux install hooks` 把 `gtmux hook` 注册到 `~/.claude/settings.json` 的回合、授权、
会话、压缩及工具事件上（幂等；保留其它 hook，给文件留备份）。
`gtmux hook` 是产出方（由 Claude Code 来跑，你不用跑）。通知载荷区分授权请求和空闲提醒；
没有通知类型时走旧版路径。hook 也会读取提示或回复内容，写入事件日志和支持的对话状态。

其它 agent：`--agent codex|cursor|gemini|copilot|kiro|opencode|kimi|agy` 改成接那个 agent
自己的 hook 文件。Codex 用的是可叠加的 hooks 系统（`~/.codex/hooks.json` +
`features.hooks`），所以和你已有的 `notify`（比如 computer-use）共存。opencode 没有
命令 hook 文件，gtmux 装一个转发它事件的小 JS 插件（`~/.config/opencode/plugins/gtmux.js`）。
Kimi Code 的 hook 是你自己 `~/.kimi-code/config.toml` 里的 `[[hooks]]` 条目，gtmux 只在
文件末尾追加一整块带标记的内容，其余一个字节不动；卸载也只删这一块。块的首尾标记对不上时（比如
手动删掉了一个），gtmux 什么都不改，只告诉你要修哪一行。
Antigravity CLI（`agy`）从 `~/.gemini/config/hooks.json`（`$AGY_CONFIG_DIR`）读取命名 hook，
gtmux 只维护顶层 `"gtmux"` 一项，不注册必须返回权限裁决的 `PreToolUse`，并按 `agy` 的要求
为每个同步 hook 输出 JSON。
`gtmux doctor` 检查已存在的九款 agent 的 hook 配置，`--fix` 可补齐事件、修复绑定和更新桥接插件；先备份，保留其它 hook。Codex 和 Kimi 的用户中断会结束工作状态，不发送完成通知。Kiro 兼容 CLI 2.x profile 和 V3 全局 hook。配置升级后重启相应 agent；Codex 在 `/hooks` 中检查并信任变更。详见 [hook 契约与边界](design/agent-hooks.zh.md)。

菜单栏 app 装在 `~/Applications` 或 `/Applications` 都能识别；已经装好的系统级 app
不会再被 `doctor --fix` 提示重装。

doctor 需要读取运行中的 tmux 设置。读取失败时会显示连接错误，`--fix` 会在改动前
停止；请启动 tmux，或在能访问其 socket 的终端重试。配置已保存但未在当前 tmux
生效时，会报出失败命令并返回非零退出码。结尾的未通过项会带上当前值和处理建议，
其中可能有跳过的配置步骤，也可能有需要 HQ 实际完成的工作。

通知由菜单栏 app 投递，不需要 `terminal-notifier`。hook 把请求排到
`~/.local/share/gtmux/notify/` 下，`Gtmux.app` 弹一条原生横幅（显示为 Gtmux，带 agent
图标和一个 Jump 动作；「跑完了」安静无声，「需要你输入」会响）。点它就落到那个确切的
pane 上。第一次运行时允许通知，并让 app 一直开着才收得到。

### 备份 HQ 的档案

HQ 的档案（整个 HQ 目录）是 gtmux 手上唯一不可再生的东西：态势板、知识库，以及一份
种一次、永不覆盖的 `LOCAL.md`（丢了不会自愈）。

```sh
gtmux hq --export ~/gtmux-hq.tar.gz   # 将整个档案目录导出为加密单文件（询问口令 → .tar.gz.age）
gtmux hq --import ~/gtmux-hq.tar.gz.age   # 导入恢复（询问口令）
gtmux hq --export ~/gtmux-hq.tar.gz --plain   # 导出为未加密归档
```

`gtmux hq --records [--json]`（`--memory` 是旧写法）说档案有多大、备份线索和上次导出。
导出记录不能证明文件已经离开这块盘。菜单栏的阅读器显示同一行、来自同一条命令，两块屏不会对同一个数字说
不同的话。

导出的是普通 tar.gz，用 [age](https://age-encryption.org) 格式加口令上锁（1.0.21 起），
任何 age 工具都能解开。锁加在归档上，Mac 上的知识库本身照旧不动。
口令在终端里输两次、不回显、至少 8 位；脚本用
`GTMUX_HQ_PASSPHRASE`，app 用 `--passphrase-stdin` 从标准输入第一行递，永远不走命令行
参数（那儿 `ps` 看得见）。口令丢了文件就打不开：gtmux 不留副本。`--plain` 写不上锁的
tar.gz。`--import` 看文件头就知道是哪种，需要时才问口令，口令不对什么都不动。
`--records` 还会说上次导出是什么时候、有没有上锁；菜单栏读窗口在一张表单里问口令，
可以记进 Mac 的钥匙串。

`--import` 绝不就地覆盖：已有的档案会被挪到旁边一个名为 `hq.replaced-…` 的文件夹，路径会打印出来。

`gtmux serve` 默认在 `~/.local/share/gtmux/hq-snapshots/automatic-v1/` 保留三个已验核心恢复点，
托管预算64 MiB，两次尝试至少间隔十五分钟。内容不变时跨日不重复保存。
`gtmux config snapshots [on|off] [--keep 3] [--max-mb 64] [--interval-minutes 15]`
可调整；关闭也保留已有恢复点。知识、个性化规则、事项和普通笔记被保护，过程报告及附件
另有范围；独有文件可用 `hqSnapshots.include` 精确纳入。现有旧包不动，也不默认视为有效备份。

显式全量导出包含过程报告和附件。明文、加密和 HTTP 导出在发布前按导入规则验包。
压缩输入和解压后的 tar 各限 128 MiB，最多 10,000 个条目。schema 3 工作台的
`workspace/records.json` 限 64 MiB，包含恢复变换所需空间。其他单文件限 32 MiB。
全量导出超限时保留原有目标文件。
范围、失败保留、交付材料保留及旧档案迁移边界见[存储与恢复设计](design/hq-storage-recovery.zh.md)。

**快照挡的是误操作，挡不住硬盘坏掉。** 它们和数据在同一块盘上。`gtmux doctor` 的
`HQ 档案` 那行会说有多少东西、积累了多久和备份线索；导出到同一块盘的文件仍要另行复制出去。

## 权限

gtmux 只要它需要的：

- 自动化（控制你的终端：Ghostty / iTerm2 / cmux / Warp），`focus` / `restore` / `new` 和
  点通知跳转需要它。gtmux 第一次通过 AppleScript 驱动终端时 macOS 会弹窗，点允许。
- 通知，菜单栏 app 才能弹 agent 横幅。第一次运行时允许。
- 开机自启（可选），只在你到偏好设置里打开时才要。

下面这些它不需要；macOS 要是弹了，可以放心拒绝，不损失任何功能：

- App 管理（「修改你 Mac 上的 app」）。gtmux 从不修改别的 app，它的代码只碰自己的
  bundle（更新/卸载时）。这个弹窗可能出现在 macOS 通过 responsible-process 链把另一个
  app 的自更新归到 gtmux 那个长跑的后台进程上时。拒绝对 gtmux 没有影响。
- 文件与文件夹（下载 / 桌面 / 文稿）。gtmux 不读这些。弹窗可能出现在 `restore` 重建
  一个工作目录恰好在其中之一的 tmux 会话时，那是 `tmux`（由 gtmux 启动）在打开那个
  文件夹。可以放心拒绝。

</details>

<details>
<summary>事件与自动化</summary>

## `gtmux events`：会话事件流（订阅）

```
22:50:40  working          api:0.0        Claude Code (%7)
22:51:02  waiting·permission  api:0.0     Claude Code (%7)
22:53:19  idle             web:1.0        Codex (%11)
```

hook 把每个会话的生命周期事件（开始 / 结束 / 等待 / 后台）追加进一个会轮转的日志；工具跑完但没有解除任何等待的那种不记，它只是遥测，不算新情况
（`~/.local/share/gtmux/events.jsonl`，活动 20 MB + 1 个轮转 ≈ 40 MB 上限，配置项
`eventsCapMB`，`0` 关闭）。`gtmux events` 打印最近一小时；`--since 10m|2h` 给一个
时间窗；`--follow` 先打印这一小时（或 `--since` 给的窗口，`--since 0` 只看新事件），
再逐条流式输出新事件，认得轮转。`--since-seq N` 是一次性的增量读取
（留存记录中序号大于 N 的部分，最旧的在前，可与 `--severity`/`--json` 组合）。它没有
上界，唤醒之后新来的事件也可能读到；带 `--since-seq` 时，`--since` 和 `--follow` 都不改变
这次一次性读取。App 的 `/api/events` 提供雷达变化信号和提醒，不回放这份生命周期日志。

从 HQ 根目录或它的子目录发起、不带过滤的 `--since-seq` 读取，在没有序号断档、起点也
没有跳过原水位时，把水位推进到这批留存增量的末尾（见[消费水位](#消费水位为什么不会漏掉东西)）。`--ack N`
显式回写水位，用于那条流以别的方式对上账的场合，比如一次完整的 `gtmux digest`。
两者都认 HQ 根目录及其子目录（`notes/`、`knowledge/`）；从别处读不会推进 HQ 的水位。
HQ 从已读水位之后开始读取时，只预览所请求的事件。标准错误会提示实际水位和完整重读命令。
`--ack N` 只往前推，不回退，也不超过日志已经分配的序号。出现断档告警时水位不动，
先对账，再回写已经核对过的位置。

从 HQ 根目录拉增量时，略掉那些从来不计数的记录（HQ 自己 pane 的行、没有 pane 的闪烁、
gtmux 的 `gtmux:audit:*` 轨迹），并在 stderr 上说明扣掉了多少条。`--all` 拿回原始
视图；两种不过滤的形态都算消费。子目录读取也算消费，但目前显示原始视图。
HQ 目录以外的读取同样显示原始视图，但不算消费。

`--severity <tier>` 过滤出那一档及以上。档位排的是紧急度，所以它们是三种不同的读法：
不带过滤的 `--since-seq` 增量用来对账；`--severity notable` 用于查看各会话的变化（一条指令
抵达某个会话，`origin:"instruction"`，加上回合结束和生命周期）；`--severity important`
是升级子集（卡住 · 在问 · 崩了），用来先分诊。

`--acts` 只留 HQ 自己做的事（派活、回收、记知识、轮换、自检、蒸馏），去掉唤醒的投递
记录（`wake-delivered` / `wake-dropped`）。这跟手机「HQ 的工作」一节走的
`GET /api/hq/events?acts=1` 是同一道分割，菜单栏「HQ 做了」那一行数的也是这一批；
「HQ 今天干了什么」就是 `gtmux events --since 24h --acts`。和所有过滤读法一样，
它不算消费，加不加 `--all` 都一样。配 `--since-seq` 时照样列出这些动作，虽然普通的增量读取
会把它们当作 gtmux 的审计留痕藏起来。

这条流里还带着 gtmux 自己的控制记录，也就是它替 HQ 发起的周期维护触发，渲染成
`[CONTROL <event>]` 并带上理由：

```
09:57:16  [CONTROL gtmux:self-check]  due (daily) — review feed/ledger/memory health…
04:33:49  [CONTROL gtmux:distill]     due (weekly) — distil the period into the KB…
```

这些记录只表示**发出了请求**。HQ 完成后，从自己的根目录运行
`gtmux hq --maintenance-done distill` 或 `gtmux hq --maintenance-done self-check`。
蒸馏回执要求候选队列已清空。完成时另记一条带 `kind`、`request_at` 的
`gtmux:maintenance-completed` 事件和一条 `act.hq.maintenance` 诊断记录。
`gtmux doctor` 与 `gtmux capture --list` 会把未回执的请求显示为待完成；
只有触发记录不能证明 HQ 已经做完。

</details>

### 服务器访问历史
运行 `gtmux logs --access` 查看本服务器收到的、能确认的外部客户端请求；`--json` 返回一个分页对象，与普通日志的一行一条 JSON 不同。支持 `--since 3d`、`--actor <完整设备 ID>`、`--limit 100` 和 `--before <cursor>`。成功读取按五分钟采样，写入及读取失败逐次记录。HTTP 成功表示请求被接受，不代表 agent 已完成。记录共享诊断日志的保留期及容量，只含元数据，不含输入或对话正文。范围、权限边界及失败处理见[访问历史设计](design/server-access-audit.zh.md)。

#### 筛选与设备汇总
使用 `gtmux logs --access --device-id '<完整ID>' --operation send --outcome failed` 在服务端精确筛选；`--actor` 仍支持精确 actor/完整设备 ID。加 `--group-by device --json` 可按页获得已记录、接受、拒绝及失败数，首次/最近匹配时间和最新元数据。同名设备分开，改名后仍按同一配对 ID 汇总。设备 ID 是 gtmux 的配对标识，不是硬件 ID；没有 ID 的记录按原 actor 分组，不靠名称或 IP 猜设备。

每次最多扫描 4 MiB。日志视图按条数限制；汇总按不同来源数限制，默认 100、最多 200。存在 `next` 就可以继续，并按 group key 累加不同页的计数。部分汇总不代表整个保留期，采样后的记录数也不是完整请求量。命令行给出的续页命令会保留筛选和绝对 `--since` 时间。游标绑定设备/actor、操作、结果及视图，更改这些条件后应从头查询。

默认范围为 `--origin external`。本机工具及来源不明的旧记录保留在诊断中，可结合 `--access` 使用 `--origin local`、`--origin unknown` 或 `--origin all`。先限定来源，再筛选、分页和汇总，续页游标也绑定来源。已验证客户端经回环隧道或代理进入仍属于外部访问；master 权限或回环地址本身不能确定设备。

## `gtmux artifact`

明确提供服务器本地文件的固定版本，供本人已配对设备预览，访客不能读取。已核实会话中的
受支持文件链接可直接打开，无需此命令；该命令用于固定版本或会话链接以外的文件。

```sh
gtmux artifact add /absolute/path/report.html --session-id SESSION_ID [--home-id HOME_ID] [--json]
gtmux artifact list
gtmux artifact remove ID
gtmux artifact show gtmux-file:ID [--json]
gtmux artifact open gtmux-file:ID [--print-url] [--port PORT]
```

`add` 保存本人拥有的普通文件快照，单份不超过 30 MiB，输出 Markdown 引用；`--json`
改为输出元数据。需指定真实的对话及目录身份。`list` 以 JSON 列出副本；`remove` 只移除
已登记副本并停止后续下载，不触碰原文件，不能撤回设备已下载的文件。总上限为 256 份、
240 MiB。支持格式及限制见[会话文件预览](design/conversation-documents.zh.md)。

`show gtmux-file:ID --json` 校验已登记快照并输出元数据。本机工作台运行时，交付固定版本可保留 `add` 的两个链接：App 使用文件引用，Codex 终端使用 **Open on this computer**。JSON 始终提供 `reference`，确认本机服务运行后再提供 `local_preview_url`。离线登记也能取得 App 引用。HTTP 链接在运行工作台的本机打开，浏览器可按提示配对。每次读取都需要本人全权限，并核对登记的会话与 home。
`open ID` 打开同一份预览。`--print-url` 输出不含凭据的地址，默认自动识别运行端口，可用 `--port PORT` 要求与指定端口一致。macOS 菜单栏应用也识别标准 `gtmux-file:` 链接。

登记成功不等于 App 可打开。tmux 没有 home_id 时省略 `--home-id`；交付前按接收端实际 session/home 验证 resolve/content 与 SHA，详见 FILE-SCOPE 交付核验。

## `gtmux screenshot`

`gtmux screenshot` 提供能力查询、来源选择、区域截取、有界垂直滚动长截图、导入、结构化标注、敏感文本脱敏扫描、原生编辑及准确会话投递。详见[截图工作流](guides/agent-screenshots.zh.md)。本地 CLI 即可，不要求 MCP。

```sh
gtmux screenshot capabilities [--timeout 10s] [--json]
gtmux screenshot sources (--app <bundle-id> | --displays) [--timeout 10s] [--json]
gtmux screenshot capture --source-ref REF [--rect x,y,w,h --unit pt] --output FILE.png [--timeout 10s] [--json]
gtmux screenshot scroll --source-ref REF [--rect x,y,w,h --unit pt] [--max-height 18000] --output FILE.png [--timeout 20s] [--json]
gtmux screenshot import --input FILE --output FILE.png [--timeout 10s] [--json]
gtmux screenshot annotate --capture FILE.capture.json --spec MARKS.json --output FILE.png [--timeout 10s] [--json]
gtmux screenshot redact-scan --capture FILE.capture.json [--timeout 10s] [--json]
gtmux screenshot edit --document FILE.capture.json [--timeout 10s] [--json]
gtmux screenshot target --pane %N [--session-id SID] [--timeout 10s] [--json]
gtmux screenshot send --image FILE --target-ref REF --request-id ID [--message-file FILE] [--timeout 10s] [--json]
gtmux screenshot status ID [--timeout 10s] [--json]
```

`gtmux --help` 在单独的 **SCREENSHOTS** 分组中列出截图命令。运行
`gtmux screenshot --help` 查看操作顺序与参数，输出跟随当前选择的中英文帮助语言。
先运行 `gtmux screenshot capabilities` 检查正在运行的 Mac App，这一步不会弹出权限申请。
截取、滚动、敏感扫描、导入、标注与显式投递彼此独立。

- `--rect x,y,w,h` 配合 `--unit pt` 为 `capture` 与 `scroll` 指定来源局部区域。
- `--max-height N` 限制 `scroll` 拼接后的最大像素高度（默认 `18000`，范围 `64`–`24000`）。
- `--timeout <时长>` 设置请求超时（默认和上限均为 `10s`；`scroll` 默认 `20s`，上限 `30s`）。
- `--json` 默认开启，所有操作均输出带版本的 JSON。
