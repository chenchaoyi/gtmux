# 知识的三条轴与四个读者：种类 · 出处 · 给谁看

参谋长身上有三处「写着规矩和事实的地方」，它们看起来都像知识，实际归属完全不同。
分不清它们，就会出现这样的错觉：把一条本该所有人都拿到的通用改进，留在了一台机器的私有台账里
（2026-09-05 司令就这样问过：「我以为知识库是个性化的本地用户信息，这个看起来是通用的优化建议」）。

这份文档回答四个问题：知识住在哪、一条知识是什么、它从哪来、谁必须知道它。
同样的内容写给使用者而不是维护者的版本在 [docs/knowledge.zh.md](../knowledge.zh.md)。
前一个是「三层」，后三个是每条条目身上的「三条轴」（openspec change `hq-knowledge-engine`，
调研依据见 `knowledge-engineering-research.md`）。

**`[[链接]]` 会跟着替换它的那条走。** `supersede` 会给改写后的教训一个新 id。加入链接解析之前，正文里的旧 id 可能找不到现存条目，也没有明确报错。当时的调查记录：设计机 524 条里有 38 条带着这种链接，其中一条教训被六个条目引用、从哪一条都读不到，直到有人发现它压根不在库里。

继任关系从来没丢过 —— 每条 supersede 都记着它，lint 一直在算它，就为了报一句「这条链接过期了」。**报出来和用上它是两回事**，所以折叠的时候现在会把每个链接解析到真正在那儿的那条，链条一路跟到底。没有被替换过的名字原样留着；找不到现存目标时，lint 会报 `broken-link`，即使作者只是想给未来的条目占位。

## 「知识库」到底指什么，以及不指什么

知识库就是一个文件夹：`~/.config/gtmux/hq/knowledge/`（2026-09-14 司令要求把这个定义钉死：
「这里的知识库具体指什么」）。里面有：

- 台账 `.ledger.jsonl`：追加式，只通过 `gtmux knowledge add / supersede / retire / promote / land / …`
  写入，每次变更都进审计流；
- gtmux 从台账渲染出来的主题文件（`pitfalls.md`、`best-practices.md`、`accounts.md`……），每次渲染覆盖，不手改；
- `promotions/`，已晋升、还没落地的带走简报；
- `tools/`，HQ 的脚本，每个由一条 `howto` 条目指向（kb-tools-in-knowledge）。

`~/.config/gtmux/knowledge/machine.md` **不属于**知识库。两个目录只差一层路径，这一段就是
为此而写的（2026-09-18 被连着问了两次）。那个文件是**出货口**：读者为 `machine` 的条目渲染出来
准备分发的那一份。不过「仓库和出货口」这个说法连着两次没讲通：真正一说就懂的区别是**读者**。
HQ 的台账不会自动装进每个 worker 的上下文。分发会在各受支持 agent 的指令文件里写入索引，指向这份生成的正本；这只是上下文加载约定，不是同一系统用户下各 agent 之间的文件权限隔离。仓库由动词写、由 HQ 读；出货口是生成物，下次 `sync` 可以重写。
主要档案及生成视图：

```
~/.config/gtmux/
├── hq/                        HQ 的家目录，下面整个叫「档案」
│   ├── AGENTS.md              章程，gtmux 所有，更新时重新生成
│   ├── CLAUDE.md              给 Claude Code 导入 AGENTS.md
│   ├── LOCAL.md               操作者自己的规矩，只种一次，永不覆盖
│   ├── workspace/             CLI 托管的事项、指令和回执，不属于知识库
│   ├── notes/board.md         HQ 当下的姿态，不是知识
│   └── knowledge/             知识库
│       ├── .ledger.jsonl      权威：追加式，每次变更都在
│       ├── <topic>.md         从台账渲染，不手改
│       ├── promotions/        已晋升未落地的带走简报
│       └── tools/             HQ 的脚本，各由一条条目指向
└── knowledge/machine.md       生成物：读者为「本机」的条目，给每个 agent 读
```

一条条目是一条教训，带种类、出处计数、生命周期，晋升后带读者。HQ 可以按需查；派活时，
`gtmux spawn` 给调用者打印最多四条匹配结果，由 HQ 决定转给 worker 哪些内容。
已晋升的条目还会通过下文的指令文件分发给相应读者。

`LOCAL.md`（司令的常备守则，每轮都在上下文里）、`AGENTS.md`（gtmux 的章程）和 `notes/board.md`
（HQ 当下的姿态）都在知识库之外。家目录里包括这些内容和知识库，统称 **HQ 的档案**：
`gtmux hq --export` 打包的、`--import` 还原的、`--records` 量的就是它。这个打包件 2026-09-14 之前叫「记忆」，
弃用是因为它读起来像给知识库起的名，也和 agent 语境里的 memory 撞词。

## 三层：知识住在哪

| | 出厂章程 `AGENTS.md` | 你的守则 `LOCAL.md` | 这台机器的台账 `knowledge/` |
|---|---|---|---|
| 归属 | gtmux 产品 | 这个操作者 | 这台机器的参谋长 |
| 谁写 | 代码：`internal/hq/hq.go` 的 `hqInstructions` + `playbook_zh.go` | 你，手写；`knowledge land` 会为读者是 `hq` 的条目追加带标记的一节 | 参谋长，边干边记 |
| 怎么更新 | 改代码 + 升 `hqPlaybookVersion` → 随 `gtmux update` 下发，重新生成 | 你自己编辑；**gtmux 永不覆盖**（种一次） | `gtmux knowledge add/supersede/retire/…`，追加式台账 |
| 何时生效 | 每轮会话都在上下文里 | 每轮会话都在上下文里（`AGENTS.md` 末尾 `@LOCAL.md` 导入） | 按需：spawn 按仓库和目标打印匹配结果给调用者，HQ 决定转发什么，也可以主动查 |
| 形态 | 一份被管理的文档，不可手改 | 一份你的文档 | 一本带出处的台账（`internal/knowledge`，可 supersede、可退休、有审计） |

导入顺序是有意的：`AGENTS.md` 的正文在前、`@LOCAL.md` 在最后，所以你的守则扩展并覆盖出厂章程。

脚本是带附件的台账条目（kb-tools-in-knowledge，2026-09-14）。HQ 写的脚本放在 `knowledge/tools/`，
一条 `howto` 条目写明路径和什么时候跑；台账是「HQ 会做什么」唯一的索引。设计机上顶层 `tools/` 曾长出自己的
`README.md` 当索引，而台账里指向同一批脚本的条目有三十处，于是一个问题两套索引，派活前没人读的正是 README 那一套。
`gtmux knowledge lint` 会报没有条目指向的脚本（`orphan-tool`）和指向不存在脚本的条目（`broken-tool`）。
这些是主要的手写档案，不是目录的完整文件清单，例如家目录还会生成 `CLAUDE.md` 导入文件。
设计简报当笔记放进 `notes/`，不另建一套 `designs/` 索引。

## 三条轴：每条条目身上的三格

台账里的每条条目在三条正交的轴上各占一格。参谋长和人都能答「这是什么、哪来的、给谁」。

**种类（kind）：它是什么。** 沿 CoALA 的语义 / 程序记忆二分再细一层：

| kind | 意思 | 例 |
|---|---|---|
| `facts` | 这台机器、这个账号、这个世界是怎样的 | 办公网会 TLS reset wrangler |
| `howto` | 事情怎么做 | 发版：打 tag，等 app job，装机 |
| `pitfalls` | 别这么做 | 装机别指定 udid，锁屏时会挂 |
| `judgment` | 什么情况下该怎么判 | 窗口上限看它实际跑到过多少，不看模型名 |
| `decisions` | 为什么选了 A 不选 B | 分发只放索引不放全文，因为块进每个会话的上下文 |

`topic` 保留为 id 的前缀和自由标签（`--tags`），参谋长自己声明的主题照旧。轴出现之前写的条目，
读取时按一张固定表映射种类并标为「推定」（渲染里带 `?`），`gtmux knowledge kind <id> <kind>` 确认；
台账文件本身永不改写，第一次写新格式时会把旧文件备份成 `.ledger.jsonl.bak-v1`。

**出处（provenance）：它从哪来，出现过几次。** `correction`（司令纠正）· `recurrence`（同一个坑又踩）·
`mined`（会话采矿挖出来的）· `capture`（worker 随手记的）· `self`（参谋长自己观察到的），带一个计数。
`gtmux knowledge hit <id>` 让计数涨；采矿器认出台账里已有的报错签名时自动记一笔。一条已经落库的教训
还在涨计数，就该检查教训本身及其分发路径；单靠这个数不能判断别人有没有读过。
它是复发计数，并不是 ACE 分开的「有用 / 有害」反馈计数（[ACE §3.1](https://arxiv.org/html/2510.04618v1#S3.SS1)）。
以前 `corrections` 是一个主题，那是按「谁告诉我的」分类，现在它是这一格。

**读者（audience）：谁必须知道它。** 这条轴只在晋升时填，四个词，也是两块屏上显示的四个词：

| `--for` | 词 | 谁读 | 落在哪 |
|---|---|---|---|
| `hq` | HQ | 只有参谋长自己 | `LOCAL.md`，gtmux 追加一节 |
| `machine` | 本机 | 这台机器上所有 agent | 一份正本 `~/.config/gtmux/knowledge/machine.md`，各 agent 全局指令文件里一个索引块 |
| `repo:<path>` | 仓库 | 在那个仓库干活的 agent | 那个仓库的 `AGENTS.md`（只有 `CLAUDE.md` 时用它）里一个块，不提交 |
| `everyone` | 全体 | 所有 gtmux 用户 | gtmux 产品：一条预填好的 GitHub issue |

判不出「谁」的，就不该晋升，留在台账。

另有一个状态 `hypothesis`：采矿或自述得到、还没证实的线索，`add --hypothesis` 落进自己的一节，
不分发，`confirm <id>` 转正。

## 两种语言：一条条目、两个半份

每条记着写作语言（`lang`），可以带另一种语言的那一半（标题 + 正文），由 HQ 给那种语言的读者写，gtmux 自己
从不翻译（它不调模型）。各端读者按同一条规则拿到自己的语言：源语言对上用源、否则用另一半、都没有就用源并
打上语言标。本机的文件（主题文件、`machine.md`、各 agent 的索引块、仓库块）按台账的多数语言渲染；渲染进程
自己的语言不算数，因为 launchd 起的 serve 没设 `GTMUX_LANG`，跟进程走会让每个 agent 的指令文件来回翻。
`everyone` 的简报和 issue 用英文。缺一半只是 lint 里一条 `monolingual` 计数，HQ 分批补，绝不因此拦住一次记录。
change `kb-bilingual`，2026-09-14。

## 敏感条目：司令自己的信息

库里可以存司令自己的信息：账号、个人情况、他自己决定放进来的凭据（2026-09-14：「KB 可以记录敏感信息，
但是要求用户确认好」）。在一台属于他的机器上，两条规矩就够了。**先问，并且把问过这件事记下来**：HQ 把要写的
标题和正文原样给他看，当轮拿到明确的「可以」，用 `--sensitive --confirmed "<他的原话>"` 写入（已有的条目用
`sensitive <id> --confirmed …` 打标）；没有原话的敏感写入台账直接拒绝，但代码不能验证究竟是谁同意了。
**不进入分发**：`promote` 对它只接受
`hq`，`machine.md` 和仓库块永远不渲染它，每个界面都显示一把锁。`lint` 的 `unmarked-sensitive` 报的是长得像凭据
却没打标的条目，需要人工核查，不能据此断定当时有没有征得同意。别人的密钥照旧不进库，最多记一下它放在哪。
敏感条目的正文（`Body` 与 `Alt.Body`）在写入 `.ledger.jsonl` 时会使用无 cgo 的 `age` X25519 静态加密为 `body_enc`，渲染的主题 `.md` 文件以 `0600` 权限脱敏保存；密钥由跨系统平台适配器托管（macOS Keychain、Linux Secret Service，或自动回退 `0600` 密钥文件，也支持 `GTMUX_KB_KEY` 覆盖）。导出默认要求口令（hq-export-passphrase）；明确指定 `--plain` 则会生成未加密档案。

## 出口：promote → land，或 withdraw

台账是本机私有的，但会长出比这台机器大的条目。出口是一串固定的命令，不靠谁记得：

1. 参谋长判断某条够大 → `gtmux knowledge promote <id> --why … --for <hq|machine|repo:<路径>|everyone>`
2. gtmux 在 `knowledge/promotions/` 写一份带走简报：教训原文、为什么、读者、完整出处、这个读者的出口
3. 落地。前三种读者 gtmux 替你搬：`gtmux knowledge land <id>` 把它写进那个读者看的地方并关闭。
   `everyone` 是人开 issue（简报里有预填链接，两块屏上是「反馈给 gtmux ↗」），再 `land <id> --ref <issue 链接>`。
   自己搬了也行：`land <id> --ref <哪里>`
4. 参谋长判错了、这条不值得搬：`gtmux knowledge withdraw <id> --why …`，条目回到「活着」。
   这里不该用 `retire`（条目没错），也不该编一个假出处
5. `gtmux doctor` 盯着队列：超过约两周没搬的会标出来；`everyone` 的不计超期，产品的事不该由用户背红线

## 分发：本机知识怎么到每个 agent

`machine` 的正本由 gtmux 渲染，然后往每个已支持 agent 的全局指令文件里维护一个带哨兵和哈希的托管块：
Claude Code `~/.claude/CLAUDE.md`、Codex `$CODEX_HOME/AGENTS.md`、opencode `~/.config/opencode/AGENTS.md`、
Kimi Code `$KIMI_CODE_HOME/AGENTS.md`、DeepSeek Harness `$DSH_HOME/AGENTS.md`、Antigravity CLI `$AGY_CONFIG_DIR/GEMINI.md`（路径记在 agent 注册表 `internal/agents`）。

块里放每条的种类、标题、ID 和正文首行最多 120 个字符，加上正本路径，不抄整篇正文。
分发条目越多，索引仍会越长，没有总长度上限；详情由 agent 读取正本。块外的内容一律不动；块被手改过的，`sync` 拒绝覆盖，
`--force` 才写。`gtmux knowledge sync` 刷新，`carriers` 看每家状态，doctor 有一行「知识分发」，`--fix` 补上缺的和过期的。

`repo` 的块放全文（小，只有那个仓库的 agent 读），gtmux 写文件不提交，提交是你的。

## 三层之外：候选池与两道闸

`gtmux capture "<一句教训> @<topic>"` 是成本最低的入口：worker 随手记一句，落进
`knowledge/.pending-distill.jsonl` 的候选池，台账不动。候选池的第二个投递方是会话采矿器
（`gtmux knowledge mine`，serve 每天自动跑一轮）：不用模型，过滤已识别的系统注入、唤醒文本、已记录的发送开头和长粘贴，
再查找回复后形似纠正的用户回合和重复的 shell 报错。得到的仍是待审候选；过滤器不能证明剩下的每条都是人写的。

参谋长的 distill 是**唯一的质量闸门**：把同一件事的候选并成一条（`knowledge add --capture k1,k2,…`；
`capture --list` 已按家族分好组），或带理由驳回（`dismiss --why …`，驳回同样留痕）。distill 增量修改台账条目，
`supersede` 保留旧文（`show <旧 id>` 还能读到）；随后渲染器从台账重新生成主题文件。
整理知识和渲染文件是两步，不是让模型重写全部旧知识。[ACE §2.2–3.1](https://arxiv.org/html/2510.04618v1#S2.SS2)
讨论的是反复让模型改写时出现的简略偏差与上下文塌缩，并提出增量更新。

第二道闸审台账本身：`gtmux knowledge lint` 报孤儿、断链和过时链接、疑似重复、超期、待确认的种类，还有 `ai-voice`：读起来像机器写的条目。最后这条守的是 2026-09-16 那次改写的机械部分，那次把 505 条里的 485 条改成了人话。判法借了 humanizer 的分级，这也是它的全部设计：聊天残留、装饰性的 `⇒`、只有自己人懂的自造词，都是这个库已经否掉的东西，出现一次就是缺陷；破折号、粗体、「不是 X，是 Y」各有正当用法，要凑够两类才算。它只读正文，不读代码、表格和引文，也从不判断一处对举该不该写，那是重写的人要读的。只报不改；
它的一行摘要随 self-check 的敲门送到参谋长面前。`neighbours` 找最相近的条目，`add` 写入前会先列出三条，
同一件事就 `supersede` 已有的那条。

## 权威文件

- 台账与全部动词、渲染、分发、lint：`internal/knowledge/`（叶子包，`hq` 只留监督）
- 采矿器：`internal/mine/`
- 设计决策与被否掉的替代方案：`openspec/changes/archive/2026-09-12-hq-knowledge-engine/design.md`（D1 到 D10）
- 调研：`knowledge-engineering-research.md`

## 来源可靠性（第一批）

候选档案保留原文；待办是按知识台账中的采纳/驳回 ID 计算的视图，不再靠清空档案表达完成。
选择与提交共用跨进程锁；写入失败保留原台账和待办，提交后渲染失败明确报告修复方式。
详情与 `knowledge receipts` 提供来源，分发仍只使用整理后的知识。

## 用户界面

Mac 与手机通过各自的展示模块统一知识术语。默认「HQ 按需查阅」与「HQ 固定规则」分开；条目常显记录用途和待处理／应用记录状态，ID、原因和应用位置按需展开。详见[使用指南](../knowledge.zh.md#在界面里查看和使用知识)。展示层不改变协议字段、权限、机器知识渲染或写入流程；台账已记录不等于会话已加载，也不代表产品反馈已发布。
