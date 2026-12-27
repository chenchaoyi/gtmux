---
title: 使用 HQ 协调任务
description: 启动 HQ，了解事件通知、任务分派、决策范围、知识库和档案迁移。
order: 5
category: hq
---

[English](hq-supervisor.md) · **中文**

HQ 是一个负责协调其他 agent 的 HQ 会话。gtmux 使用你已安装的 coding agent，在独立 tmux 会话中加载 HQ 章程。HQ 读取各会话的事件和摘要、记录进展、分派任务，并把需要你决定的事项提交给你。

![iPad 上的 gtmux HQ：中间是和 HQ 的对话，右侧是一件等你拍板的事，左侧是雷达](img/hq-supervisor-ipad-zh.jpg)


Mac 上点击 HQ 卡片进入统一的 **HQ 工作台**，侧栏包含对话、运行记录和
**态势板／知识库／机器／用量**。卡片快捷入口也会进入同一窗口的对应页面。
**知识库 → 导入…** 可恢复备份、从另一台 Mac 选择性迁移，或继续核对暂存内容。
关联会话显示 agent、当前 pane ID 和状态；无法匹配当前会话时，旧位置标为
“最近窗格”。点击卡片可查看原始对话。
Mac 和 App 摘要卡片中的事项标题与问题相同时只显示一次，保留需要你处理的原因；
不同的问题与完整详情仍可查看。

## 启动 HQ

先装好并登录 HQ 要用的 coding agent CLI，再给你在用的 agent（包括 HQ 自己）装上 gtmux hook（`gtmux install hooks --agent <名字>`）：唤醒 HQ 靠的就是 hook 上报的事件。然后：

```sh
gtmux hq
```

- 装了不止一个受支持的 agent 时，第一次 `gtmux hq` 会问用哪个来跑 HQ（有 Claude Code 就默认它），并记住你的选择。`gtmux hq --agent codex` 或环境变量 `GTMUX_HQ_AGENT` 可以直接指定。受支持的 agent 都能跑 HQ，[自轮换](#自检与自轮换)已自动支持 Claude Code（`/clear`）、Codex（`/new`）、Antigravity `agy`（`/clear`）与 DeepSeek Harness `dsh`（`/new`）。
- HQ 跑在自己的 tmux 会话 `Gtmux HQ` 里，家目录是 `~/.config/gtmux/hq/`。HQ 永远只有一个：在哪儿敲 `gtmux hq` 都是切过去；它退出了，就在原窗口重新拉起。
- 想换个位置：`--here`（你正敲命令的这个 pane）、`--pane %N`（一个空 shell pane）、`--new-pane`（在当前窗口拆一个新 pane）。已有 HQ 在跑时三者都会拒绝。
- 它的第一条消息是启动简报：一句自我介绍，加一张现状表。第一次启动时，简报最后会问你三个问题（主要在做什么、想怎么收汇报、有没有免打扰时段），并把回答写进 `LOCAL.md`。

HQ 遵循的章程（家目录里的 `AGENTS.md`）归 gtmux 所有。`gtmux update` 之后，如果带来了新版章程，下次 `gtmux hq` 会重新生成，旧的留备份。你自己的规矩写在 [`LOCAL.md`](#你自己的规矩localmd)，升级永远不碰它。HQ 跟随你的语言（`GTMUX_LANG`），`gtmux hq --lang en|zh` 可以切换。

## 什么会叫醒 HQ，什么不会

HQ 通过 gtmux 的通知接收事件，再主动读取详情。需要处理的事件发生时，gtmux 会向 HQ 的 pane 发送一行通知：

<!-- gtmux:rendered wake-lines -->
```
» ◆ gtmux·waiting·permission  api:0.0 (%7) │ title:"run the tests?"
» ▸ gtmux·done  web:2.0 (%11) │ 3m │ goal:"fix the login bug" │ tail:"tests pass" · #a3f1c2
```

`»` 后的符号表示通知级别：`◆` 需要决定，`▸` 值得关注，`·` 用于记录。HQ 随后通过 `gtmux events` 和 `gtmux digest` 读取详情，处理后回复一行。以下事件会触发通知：

| 发生了什么 | 那一行 |
|---|---|
| 有 agent 在等你：授权、计划或提问 | `waiting·<kind>` |
| 那个等待解除了，比如你已经在 pane 里回了 | `resolved` |
| 回复末尾问了个问题，但没给菜单 | `asks` |
| 一个你没在看的 agent 干完了活 | `done` |
| 这一回合死在 agent 或 API 报错上 | `crash` |
| 你直接在某个 agent 自己的 pane 里下了指令 | `goal-changed` |
| 出现了一个新的 agent 会话 | `new-session` |
| 某次派活看起来可以收尾了 | `reap-suggest` |
| 某个 pane 等你太久了 | `stuck·waiting` |
| 非 HQ 执行窗格连续 `working` 超过空转阈值（默认 25 分钟） | `stuck·working` |
| 工作台开放事项变陈旧或触发延期收口审计 | `matter·neglect` |
| 到达配置的晨间 / 日终地平线简报时点（零变化静默） | `horizon·brief` |
| 只读本地 Git 卫生巡检发现脏/未推送工作树或双窗格同分支冲突 | `git·hygiene` |
| 显式开启的 PR/CI 缓存探针发现全绿未合并 PR、孤儿失败或变更评审 | `pr·watch` |
| 磁盘、内存、电量、订阅额度或某个会话的上下文越线 | `resource·warn`、`limits·warn`、`usage·warn` |
| HQ 上一回合遭遇瞬态 API/网络异常并获得一次有界恢复唤醒 | `hq-recover` |
| 远程访问断了或恢复了 | `tunnel` |
| 有 agent 通过 `gtmux relay` 提了一个阻塞请求 | `agent-relay` |
| 唤醒送不到 HQ 了 | `wake-degraded` |

不会打扰它的：普通的进展永远不上 HQ 的屏幕。默认情况下，你正看着的 pane 干完活不叫醒它，只记进下一条简报；但如果这个 pane 的活是 HQ 派的（spawn 或 send 过去的），HQ 在等它，照样会被叫醒。同一个 pane 连着完成几次会合并成一条。HQ 输入框里有写了一半的字时绝不往里敲，等输入框空了再送。

gtmux 还会定期检查以下事项：

- **定时简报**：最多每 10 分钟一次，攒够 5 个结果会提前，而且只在真有变化时才来。HQ 收到 `tick`，写一条不超过六行的简报。
- **未读提醒**：上面那张表管的是先后，不管全不全。gtmux 记着 HQ 读到了事件流的哪儿，事件压了两分钟没读，就敲门报一个数和从哪儿读；之后每五分钟再敲，直到 HQ 读完。所以哪一类都没认领的事件也丢不了。
- **家务**：`self-check` 约每天一次，`distill` 约每周一次，见[下文](#自检与自轮换)。

<!-- gtmux:rendered unread-line -->
```
» · gtmux·unread  7 unconsumed (%21 ×4 · %13 ×2 · control) │ pull: gtmux events --since-seq 6653 --json
```

这里不少事靠 `gtmux serve`（远程访问用的也是这个后台进程），所以它得一直在跑。关于回合的那些行由各 agent 的 hook 直接发（`waiting·<kind>`、`resolved`、`asks`、`done`、`crash`、`goal-changed`、`new-session`、`reap-suggest`、`usage·warn`），`agent-relay` 由 `gtmux relay` 发；其余都来自 serve：上面这三种，`stuck·waiting`、`stuck·working`、`matter·neglect`、`horizon·brief`、`git·hygiene`、`pr·watch`、`resource·warn`、`limits·warn`、`hq-recover`、`tunnel`、`wake-degraded`、`self-rotate`，还有 `gtmux hq --rotate` 排队的那次重置。因为输入框不空、或者落在某个 pane 的合并时间窗里而暂缓的行，由 serve 几秒后的下一轮送出，或者等到下一个回合结束。

在 `~/.config/gtmux/config.json` 里写 `"hqNudge": false` 只关掉 hook 发的那些行，`agent-relay` 和 serve 发的照样会到。间隔在 `hqWake` 里调（[参考](../cli.zh.md#hqwake调-hq-的唤醒通道)）。每一类的完整规则见[唤醒通道](../cli.zh.md#唤醒通道hq-怎么知道事情)。

## 态势板

HQ 在 `~/.config/gtmux/hq/notes/board.md` 中记录各会话的进展与判断。上下文重置或启动新会话后，HQ 会先重读态势板。

- 上面是一张表，每个在跑的 pane 一行，用 pane ID 命名（`%23`，和 `gtmux focus %23` 用的是同一个），活干完就删。
- 下面是交接记录，新的在最上面。
- 「还等你定的」一节专放需要你决定的事，手机和菜单栏会把它提到最顶上；大多数时候它是空的。

用 `gtmux hq --board`、菜单栏 HQ 卡片上的态势板按钮，或手机 HQ 页的**态势板**来看。它是 HQ 最近一次写下的样子，不是实时雷达，看的时候留意更新时间。

菜单栏阅读窗将标准分区显示为**会话概览**和**交接记录**，不显示编号和排序说明。
会话表格后的补充信息放在默认收起的**HQ 备注**中，点击可查看完整记录。
空栏目不显示；需要你处理的事项单独置顶。窗格编号用于跳转，箭头用于展开详情。
这些是显示方式的调整，不改变原始档案。

## HQ 怎么分轻重

事件流里每条事件都带严重度，HQ 按它决定说不说：

- `important`：有 agent 卡住、在问或崩了。一定说。
- `notable`：全局有变化，比如一条指令送到了某个会话、一个回合结束、会话起停。除非你[开了 quiet](#hq-说多少gtmux-quiet)，否则会说。
- `routine`：只记进态势板和台账，不说。

同一条事件流你也能自己读：

```sh
gtmux events --severity important    # 谁卡住了、在问、崩了
gtmux events --severity notable      # 全局有什么变化
gtmux events --since 24h --acts      # 最近 24 小时的监督记录：HQ 的动作，加上 gtmux 自己发起的触发
```

回合中途的工具完成事件若未解除等待，不会单独记录。HQ 转告某个 agent 正在等待前，会复查实时状态，避免重复提醒已经处理的事项。唤醒回复以 `⟣` 和级别符号开头，通常占一行；定时简报最多再附五行缩进内容：

| 回复 | 意思 |
|---|---|
| `⟣ ✅ …` | 一次值得知道的完成，以及下一步 |
| `⟣ ▪ noted: …` | 例行事项，已记进态势板 |
| `⟣ 📓 captured: …` | 一条经验进了知识库 |
| `⟣ ⚠ …` | 有事要你定 |
| `⟣ ◈ 简报 …` | 定时简报 |

## HQ 什么时候自己定，什么时候问你

和 HQ 配合有三种方式：你自己派，采纳它的建议，或者和它商量完让它定。最后这种情况下，只有一步**可撤销、低风险、而且在你们已经谈过的方向之内**，它才自己做，并说清做了什么、交给了谁。下面这些它会交回给你：

- 做了就撤不回的，
- 碰到权限或凭据的，
- 改变计划或做法的，
- 超出你们谈过的范围的。

别的 agent 弹出的授权、计划或提问，它绝不替你回答，而是带着建议转给你。它不往 agent 的界面里发方向键或 Tab，也不亲自跑项目里的命令：构建、git，哪怕只是看一眼仓库，都交给它挑中或新起的 agent。

一条指令有两种理解、会做出不同的活时，HQ 用一句话说明它按哪种理解，然后直接开始。只有其中一种理解撤不回、会伸出这台机器、或碰到凭据时，它才停下来问。

交给你的事都会放上你的待办，答完才撤下：

```sh
gtmux tasks --pending     # 等你拍板的事
```

这是 HQ 记的一本账，上面的每一项都是 HQ 放上去的。手机上打开 HQ → **概览 → 待你决定**（旧版服务端显示**等待输入的会话**）是实时视图：列出此刻需要你处理或正在等你的会话，等得最久的在前。反过来，`gtmux advice --tally` 记着它提的建议被采纳和被否的次数。

![手机 HQ 待处理视图：此刻唯一在等你的 agent，下方有「打开会话」和「问 HQ」](img/hq-supervisor-your-call-zh.jpg)

## 派活与收尾

你或 HQ 都用 `gtmux spawn` 开工：

```sh
gtmux spawn --title fix-login --cwd ~/src/app "fix the login redirect loop"
gtmux spawn --title bump-deps --cwd ~/src/app --worktree chore/deps --goal-file /tmp/goal.txt
gtmux spawn --pane %14 "keep going, then run the tests"
```

- `--title` 用一个「动词-宾语」的短名给窗口起名，回报里给出 `<loc> (%pane) · <title>`，按编号就能跳过去。
- `--cwd` 指定项目，`--worktree <分支>` 给 agent 一个独立的 git worktree，`--preset`、`--agent`、`--model` 与 `--effort` 决定谁来干、以及思考多深。内置预设（`fast`、`standard`、`deep`）零配置开箱即用——默认沿用已装 CLI 自己的主力模型并结合 `gtmux limits` 配额调节推理强度。HQ 每次派活都会按任务轻重挑档位或显式参数，独立重推理优先用 `gtmux spawn --oneshot --preset deep` 外包，低档 worker 连续卡壳时会级联升级到 `deep`。详见[模型与推理强度路由设计](../design/model-effort-routing.zh.md)与 [`gtmux route`](../cli.zh.md#gtmux-route)。
- 超过一行的任务写进文件，用 `--goal-file` 交出去，文字不经过 shell。
- 送达是核验过的：gtmux 等 agent 就绪，把任务贴进去，再确认它真收到了（有 hook 的看 agent 自己的提交事件，没有就读屏幕）。没送到会打印 `✗ 未送达 → <loc> (%pane) · <title>。证据：`，后面是它看到的东西；同一条 spawn 再跑一次，会接着用上次建好的东西。
- 输入框里有别人没发出去的字时，`spawn` 和 `gtmux send` 都不往里敲，而是拒绝，并把那段草稿原样给你看。

跟踪和收尾：

```sh
gtmux tasks                        # 每次派活和它的实时状态，没送到的和在等的排前面
gtmux reap <task_id>               # 收掉一次干完的派活
gtmux reap <task_id> --snooze      # 留着：24 小时内不再建议回收（--for 72h 换个时长）
```

`reap` 先确认 worktree 干净、分支已合并，才会关会话、删 worktree、删分支；否则只说明卡在哪，什么都不动。HQ 看到能收尾的会提议（`reap-suggest`），你同意了才执行。

agent 也能找 HQ。在干活的 pane 里，`gtmux relay report` 报进度，`gtmux relay ask` 提问。阻塞的请求才会叫醒 HQ：`ask` 默认就是阻塞的（加 `--nonblocking` 才不是），`report` 要带 `--blocking` 或 `--for user`；其余的安静地记进台账。只有你能拍板的事（`--for user`）照样回到你手里，HQ 替不了你（[relay](../cli.zh.md#gtmux-relayagent-向-hq-汇报和提问)）。

## 向 HQ 提问

可从 Mac 的 HQ 工作台、手机或 HQ 终端窗格发送指令。

- 问「status」会得到一张表：先列等你的，再列在跑的和跑完的，还有 token 用量和订阅窗口剩多少。
- 手机 HQ 页有一键提问：**简报**、**待处理会话**、**要事**、**待确认事项**。
- 菜单栏面板里，HQ 是会话列表上方单独的一张卡片。点它打开 HQ 工作台，卡片标题栏的图标打开态势板和知识库。
- iPad 上，HQ 的对话旁边就是等你的事和 HQ 做过的事。

## 知识库，以及从纠正里学习

HQ 在知识库中记录可供后续任务参考的经验，例如登录方法、网络故障和工具使用注意事项。

- 你纠正了 HQ、某个 agent 崩了、或者同一个坑踩到第二次时，HQ 要么记下一条经验（`⟣ 📓 captured`），要么用一句话说明为什么没有值得留的东西。
- 任何 agent 都能投一条候选：`gtmux capture "wrangler TLS-resets on the office network; retry @pitfalls"`。gtmux 每天还会读一遍各 agent 的会话日志（不调用模型），把你纠正 agent 的地方和反复失败的工具排进队列。大约每周一次（`distill`），HQ 逐条归档或驳回，并写明理由。
- 给你建议或派活之前，HQ 先用 `gtmux knowledge consult --role hq` 查阅范围规则，并直接带出 `knowledge/tools/` 下自建的可复用脚本。`gtmux spawn` 派活前也会优先显示匹配的 `consult` 卡片；加 `--inject-kb` 可把最多 3 张非敏感卡片（上限 300 token）直接附带进 worker 任务正文。
- 超出这台机器的经验会被提升：进 `LOCAL.md`、给这台主机上的所有 agent、进某个仓库的 `AGENTS.md`，或者以预填好的 issue 交给 gtmux 本身。`gtmux knowledge lint` 会标出反复踩中却尚未晋升或需要收紧的条目（`escalation-due`）。
- 你自己的信息（账号、环境 IP、SSH 密钥路径等）只有在 HQ 把原文给你看过、你点头之后才会记；敏感条目落盘前即用 `age` X25519 静态加密（自动适配 macOS Keychain、Linux Secret Service 与 `0600` 密钥文件回退），渲染文件以 `0600` 权限脱敏保存，需要时用 `gtmux knowledge show <id> --reveal` 解密。

知识库存在哪、有哪些命令、你自己能改什么，见 [HQ 知识库](../knowledge.zh.md)。

![iPad 上的 HQ 知识库：两条已提升、等你处理的经验，最近的条目，以及打开的一条和它的来历与操作](img/hq-supervisor-knowledge-zh.jpg)

图中是示例数据。数字表示待处理的经验条数。切换服务器后，请等当前服务器的知识库加载完毕，再打开条目。刷新失败时，请检查连接后重试。

## 你自己的规矩：LOCAL.md

`~/.config/gtmux/hq/LOCAL.md` 保存你的常设规则。托管章程在末尾引用它，升级会保留原文件。新 HQ 会话如果没有自动加载引用文件，需要主动读到结尾。适用于每轮工作的规则放在这里。

```markdown
- 我主要做 api 和 web 两个仓库，手机 app 可以往后放。
- 汇报用一张短表，不要大段文字。
- 22:00–08:00 免打扰：只有卡住的事才叫我。
```

> 提示：若希望免打扰时段与晨间/日终简报在桌面端与手机端由**程序级硬执行**（不只靠 `LOCAL.md` 文案约定），请在 `~/.config/gtmux/config.json` 中配置 [`hqSchedule`](../cli.zh.md#hqschedule免打扰时段与简报节律)。

可复用的经验留在知识库，写明出处和适用范围。确实需要成为 HQ 常设规则的条目，可以提升到 `LOCAL.md` 的标记区。落到指令文件前先核对受众。

## 三个核心概念：待你拍板、态势板、知识与调教

在终端、macOS 工作台、Web、iPhone 与 iPad 上，HQ 将日常协作收敛为三个互不重叠的视图，不必在多种后台队列里来回翻找（[设计详情](../design/UNIFIED-DECISIONS-AND-CALIBRATION.zh.md)）：

1. **待你拍板（阻塞待决 + HQ 建议）**：按紧急程度严格分层的统一决策收件箱。
   - **阻塞待决（Blocking）**——卡住等待你回复或批准的会话与事项——永远排在最顶部。
   - **HQ 建议（HQ Suggestions）**——非阻塞主动提案，按可预防伤害降序紧随其后。每张卡片支持一键**批准**、**稍后**、**忽略**（可顺手填一句简短原因），或对可逆 L1/L2 动作选**以后自动允许**。
2. **态势板（Situation Board）**：全局舰队快照（活跃会话、跟进事项、主机资源、交接日志），仅以紧凑数字汇总待拍板总数，不再另设一套相互打架的待办队列。
3. **知识与调教（Knowledge & HQ Calibration）**：同一入口下并列**知识库**（长期复用的规则与偏好）和 **HQ 调教**子视图，用来直接校准 HQ 的主动程度：
   - **查看判断成绩单**：浏览近 30 天采纳率、漏报数，以及 `neglect`、`momentum`、`hygiene`、`autonomy_upgrade` 等各类别的当前生效模式。
   - **调节分类主动度**：按类别随时切换 **自动（Auto）**（交由 SilentEvo 双窗口伤害加权校准）、**保持提醒（Active）**（即使历史采纳率偏低也继续提醒）或 **静音（Quiet）**（主动静默该类建议）。
   - **上报漏报（Omission）**：把 HQ 该提醒却没提醒的事直接记下来（可选 `low` / `medium` / `high` 影响级别），让被自动降频的类别立刻恢复监测并阻断过早自动升级。
   - **把反馈沉淀进知识库**：在近期反馈列表里，一键将反复出现的忽略原因或漏报转为长期知识库偏好。

终端里可以通过 `gtmux hq calibration` 完成完全相同的操作：

```sh
gtmux hq calibration status
gtmux hq calibration override --about hygiene --mode quiet --reason "周末不提醒清理"
gtmux hq calibration omission --what "磁盘超过 95% 未提前告警" --about hygiene --harm high
```

## 主动式 HQ：节律、提案卡片、动态推送与自校准

在被动响应唤醒之外，HQ 已具备完整的主动式个人管家闭环（详见[主动式 HQ 架构](../design/PROACTIVE-HQ.zh.md)与[统一决策与调教设计](../design/UNIFIED-DECISIONS-AND-CALIBRATION.zh.md)）：

- **机器强制节律与窗格外只读探针**：在 `~/.config/gtmux/config.json` 中配置 `hqSchedule`（`quietStart`、`quietEnd`、`morningBrief`、`eodBrief`、`weekendQuiet`）与 `hqProactive`（`gitWatch` 默认开启、`prWatch` 显式开启），参考 [CLI 配置段](../cli.zh.md#hqschedule免打扰时段与简报节律)。
- **统一待你拍板与 HQ 建议（`gtmux hq proposals`）**：全端统一将阻塞待决（`Needs Input`）置于非阻塞 HQ 建议上方。提案携带可预防伤害等级（`--harm low|medium|high`），高影响条目置顶并带「高影响」标签；一键**批准 / 稍后 / 忽略（支持内联简短原因）/ 同类自动允许（仅限可逆 L1/L2）**自动回流 `advice.jsonl` 与 KB `kind: preference`。过期提案与超过 7 天的未决独立建议自动归档为 `moot`。
- **HQ 动态总结手机推送（`gtmux hq notify`）**：发送 1–2 句动态摘要（`hq-highlight`），经过静默时段、`deep_focus` 抑制、VoI 聚焦跳过（目标窗格 `<60s` 空闲直接跳过且不耗配额）、每小时上限（为高影响预留最后一条槽位）与 2 小时去重门控。
- **L0–L4 分级自治与 Yield-to-Commander 礼让**：自主执行可逆 L2 动作（`gtmux send --l2`、`gtmux reap --l2`）前自动校验更新的用户指令、窗格忙态、草稿、活跃焦点与仓库/分支动作锁，冲突即零副作用中止并写 `gtmux:audit:yielded`。
- **信任自校准、分类覆盖与漏报审计（`gtmux hq calibration` / `gtmux advice`）**：按可预防伤害加权与 7 天/长窗双窗口防抖（`[防抖保持:<原因>]`）评估采纳率，支持显式 L2→L3 升档提议（`[可提议升档]`）、到期自检的有界静默 `spot-check:` / `passive-omission:` 提示、持久化的用户分类覆盖（`auto` / `normal` / `quiet`），以及核实漏报自动恢复监测（`gtmux hq calibration omission` / `gtmux advice --omission ... --harm high` → `[已恢复监测]`）。

## 模型与推理强度档位（HQ 巡航与派活预设）

不需要先手写 `config.json`，gtmux 开箱自带 4 个默认档位预设，且不写死容易过时的模型版本号——默认直接沿用你本机各 CLI 自己的主力模型，按任务轻重与 `gtmux limits` 实时配额调节推理强度（`effort`）：

| 内置预设 | 适用场景 | 默认 `effort` | 配额紧张时 |
|---|---|---|---|
| `cruise` | HQ 日常巡航、状态对账与常规推进 | `medium` | 自动降为 `low` |
| `fast` | 查状态、写文案、轻量巡检、机械修改 | `low` | 保持 `low` |
| `standard` | 日常功能开发、修 bug、补单测 | `medium` | 自动降为 `low` |
| `deep` | 架构设计、复杂排查、独立严格审查 | `high` | 自动降为 `medium` |

- **HQ 默认轻快巡航**：`gtmux hq` 启动时默认使用主力模型 + `cruise` 巡航档，日常唤醒响应快、省配额。遇到独立的深度分析或审查，HQ 优先派一个 `gtmux spawn --oneshot --preset deep` 外包跑完拿结论，不撑大自己的常驻上下文。
- **按需临时升挡，用完自动回落**：当某段持续规划或跨仓仲裁确实需要 HQ 自己深度思考时，HQ（或你）可以执行 `gtmux hq --rotate --effort high --temporary --reason "架构评审"`。常驻 `serve` 会在确认输入框无草稿后安全退出旧进程并在原窗格以新档位拉起接棒；下一次常规 `gtmux hq --rotate` 会自动回落回默认 `cruise` 巡航档（也可随时显式执行 `gtmux hq --rotate --reset-default`）。
- **透明预览与可选进阶定制**：运行 `gtmux route presets` 或 `gtmux route resolve --preset deep` 即可在不启动任何进程的前提下查看最终命令与配额依据。如果你有进阶需求（如配置跨 Agent 候选退避链，或附加 Codex `-c service_tier="fast"`、Claude `--fallback-model` 等扩展参数），可在 `~/.config/gtmux/config.json` 的 `"routing"` 字段覆盖，普通用户无需改动（详见 [CLI 参考](../cli.zh.md#gtmux-route) 与[路由设计文档](../design/model-effort-routing.zh.md)）。

## 自检与自轮换

gtmux 定期提醒 HQ 执行以下维护：

- `self-check` 约每天一次。HQ 检查过期待答、态势板、事件消费进度和知识库诊断。
- `distill` 约每周一次，积累五条候选时可提前。HQ 审核获准查看的候选，附证据采纳有用经验，为驳回留下原因。

每轮维护完成后，HQ 要为这次具体请求写回执，检查完没有变化也要登记。在 `gtmux doctor` 中分别查看「HQ 事件跟进」「HQ 自检」和「知识蒸馏」。状态为「已请求」时还在等完成回执。

从已读水位之后预览事件，水位会停在原处。要补读，在 HQ 目录或其子目录内执行 `gtmux events --since-seq N --json`，用未读提醒 `pull:` 一行或预览提示中的序号替换 `N`。补读时去掉 `--severity` 和 `--acts`，命令才会推进水位。如果提示序号断档，先用完整的 `gtmux digest` 对账，再确认已核对到的序号。见[消费水位说明](../cli.zh.md#消费水位为什么不会漏掉东西)。

**自轮换。** 为减少长会话和上下文累积的影响，gtmux 监测 HQ 的会话状态。上下文达到 75%、会话持续 12 小时或达到 300 个回合时，会触发 `self-rotate`。HQ 更新态势板和知识库、写好交接后，执行 `gtmux hq --rotate`。

gtmux 等当前回合结束且输入框为空，再发送重置命令：Claude Code 与 Antigravity（`agy`）使用 `/clear`，Codex 与 DeepSeek Harness（`dsh`）使用 `/new`。检测到新会话 ID 才算完成，新会话会重读态势板。其他 agent 不支持自动轮换，需要先退出，再运行 `gtmux hq`。阈值在 `hqWake` 中配置，`gtmux doctor` 的 HQ 会话健康项显示当前数值（[详情](../cli.zh.md#自轮换hq-自己的会话成了问题)）。

## HQ 说多少：gtmux quiet

```sh
gtmux quiet on       # 只有 CRITICAL 才会到你面前
gtmux quiet off      # 关掉 quiet 开关
gtmux quiet status   # 现在生效的是哪档
```

`quiet off` 只关这个开关：`config.json` 里的 `hqSchedule` 静默时段与 `surfaceTier`，以及单个进程的 `GTMUX_SURFACE_TIER`、`GTMUX_QUIET`，仍然能定门槛；都没有时是 NORMAL 及以上，`quiet status` 显示实际生效的那档（含当前生效的日程时段）。quiet 只改 HQ 说什么，不改它记什么。只有一件事永远不静音：事件日志出现缺口，意味着 HQ 可能漏看了东西。

## 把 HQ 搬到另一台 Mac

HQ 的档案（态势板、知识库和你的 `LOCAL.md`）是 gtmux 里唯一没法重建的东西。导出成一个带口令的文件：

```sh
gtmux hq --export ~/gtmux-hq.tar.gz        # 要你设口令，写出 gtmux-hq.tar.gz.age
gtmux hq --import ~/gtmux-hq.tar.gz.age    # 在另一台 Mac 上，先退出 HQ
gtmux hq --records                         # 大小、备份情况、上次导出
```

`--import` 替换整个家目录：原来的会挪到旁边一个名为 `hq.replaced-…` 的文件夹，路径会打印出来。之后跑一次 `gtmux hq`，让 HQ 从恢复的态势板开始。口令丢了文件就打不开，gtmux 不留副本。换机的其余步骤（hook、手机重新配对）见[换一台 Mac](../install.zh.md#换一台-mac)。

只想搬知识库或 `LOCAL.md`、并且先过目，用 `gtmux hq migrate`，或者菜单栏的 HQ → 知识库 → 导入… → 从另一台 Mac 迁移…（[选择性迁移](../cli.zh.md#hq-备份恢复与选择性迁移)）。

`gtmux serve` 还会在 `~/.local/share/gtmux/hq-snapshots/automatic-v1/` 保留 3 个已校验的核心恢复点（总上限 64 MiB，两次尝试至少间隔 15 分钟；可用 `gtmux config snapshots` 配置）。它们和原件在同一块硬盘上，所以导出的文件另存一处。

---

接下来：[用手机和网页远程管理](phone-and-web.zh.md) · [从任意电脑接回会话](attach-from-anywhere.zh.md) · 全部参数：[CLI 参考里的 `gtmux hq`](../cli.zh.md#gtmux-digest--gtmux-hqhq-会话)
