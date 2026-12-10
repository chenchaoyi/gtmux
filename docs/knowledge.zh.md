# HQ 知识库

[English](knowledge.md) · **中文**

<a id="hq-记住的东西"></a>

HQ 是 `gtmux hq` 启动的 HQ 会话。它在协调任务时，将可复用的操作方法、环境问题和用户纠正整理到主机上的知识库。选定供本机共同使用的条目，可以经过晋升和同步，写入受支持 agent 的指令索引，供新会话查阅。

本页说明知识库的存储位置、条目的使用与分发方式，以及你可以修改的内容。除非主动发送，这些内容保留在本机。

## 在界面里查看和使用知识

每条知识默认显示「HQ 按需查阅」：HQ 可以查询它、派活时参考它，当前记录没有注明固定指令用途。
例如一次排查的背景资料通常留在这里即可；约束 HQ 每次怎么派活、审阅或向你确认的协作约定，才适合加入「HQ 固定规则」。

Mac 和手机的列表、详情都会显示使用方式与处理状态，不必先打开设置弹窗：

| 使用方式 | 适合的知识 | 下一步 |
|---|---|---|
| HQ 按需查阅 | 背景资料、偶尔查用的经验 | 无需额外操作 |
| HQ 固定规则 | 派活、审阅、何时向你确认的协作约定 | 写入 HQ 的固定指令 `LOCAL.md` |
| 本机 Agent | 共同的环境事实、操作注意事项 | 同步本机 Agent 的指令入口 |
| 指定项目的 Agent | 某项目的构建、测试、代码约定 | 写入该项目指令，文件不会自动提交 |
| gtmux 产品改进建议 | 值得让产品改进的问题 | 审阅预填反馈，自行提交，再记录 issue 链接 |

Mac 的「设置使用方式」先保存方案与原因；随后在同一条目的详情里完成「写入指令」或产品反馈。
「待完成写入」和「已记录应用」是台账中的处理进度，不是 Agent 已读取的证明；运行中的会话可能需要重新加载。
机器范围的正文由台账渲染，已有入口可能已经可查，因此「待完成写入」也不能理解为文件绝对不可访问。
没有注明用途的旧处理记录显示「用途待确认」，不会猜测已经用于所有 Agent。
取消本次安排不删除知识，也不会回滚此前写入的指令文件；没有用途记录，不能反推文件里从未写过这条知识。

中文界面将 `judgment` 显示为「判断依据」，`correction` 为「用户纠正」，自动推测的类别明确标注「类别待确认」。
原始 ID、使用原因和应用位置收在「记录详情」中；主题、分类与来源有中文名称，自定义主题保留原名。
「备份与迁移」保存的是 HQ 指令、任务记录和知识库，不是一种知识使用范围。使用范围也不是同一用户下进程的文件访问权限。

## 存在哪

HQ 的东西都在 `~/.config/gtmux/hq/` 下面，另有一个自动生成的文件在它外面：

| 路径 | 是什么 | 谁写 |
|---|---|---|
| `hq/knowledge/.ledger.jsonl` | 知识库本体：所有条目、所有改动，只追加 | HQ，通过 `gtmux knowledge …` |
| `hq/knowledge/*.md` | 同一批条目按主题渲染出来，给人读的 | gtmux，每次渲染覆盖 |
| `hq/knowledge/promotions/` | 已指定用途、尚待处理的使用方案 | gtmux |
| `hq/knowledge/tools/` | HQ 给自己写的脚本，每个都有一条条目指着它 | HQ |
| `hq/AGENTS.md` | HQ 的章程：它怎么干活，随 gtmux 发布 | gtmux，更新时整份换掉 |
| `hq/LOCAL.md` | 你自己的长期规矩 | 你维护，普通更新保留；面向 HQ 的条目落地可追加分节，明确执行恢复或迁移时可替换 |
| `hq/notes/board.md` | HQ 当前记录的会话进展与判断，不属于知识库 | HQ |
| `knowledge/machine.md` | 这台机器上每个 agent 都该知道的那几条 | gtmux，自动生成 |

两个目录都叫 `knowledge`，但服务的读者不同。`hq/knowledge/` 保存 HQ 的完整台账，
不会自动装入普通项目会话。这是分发范围，不是文件权限隔离；能访问这些文件的 agent，
在得到路径或指示后也可以读取。

本机共同知识通常通过受支持 agent 的全局指令文件分发，例如 Claude Code 的
`~/.claude/CLAUDE.md`。生成的短索引指向 `machine.md` 中选出的条目，不会把 HQ 的整个
知识库装进每个会话。

例如，某台主机将 `rm` 设置为交互式别名，可能让非交互运行的 agent 在未获确认时跳过删除。只在 HQ 知识库中记录这个问题，新会话不会自动获得提示。将条目同步到 `machine.md` 并写入 agent 指令索引后，使用已同步指令的新会话才能在启动时查阅。

本机共同知识只保留适用于各 agent 的少量条目，其余经验留给 HQ 按需查询，避免占用每个会话的上下文。删除 `machine.md` 后，下次同步会重建。

## 三层，哪一层是你的

规矩从三个地方到达一个 agent，三者不能互相顶替：

| | HQ 章程 `AGENTS.md` | 你的规矩 `LOCAL.md` | 本机知识库 `knowledge/` |
|---|---|---|---|
| 归谁 | gtmux 的 | 你的 | 这台机器的 |
| 谁写 | 产品写，随版本发 | 你写 | HQ 边干边写 |
| 什么时候生效 | 每次会话都在 | 每次会话都在 | 相关时才取，或 HQ 主动查 |
| 你能不能改 | 不能，它会被重新生成 | 能，这就是给你改的地方 | 走下面的命令，不要手改 |

`LOCAL.md` 在章程末尾被引入，所以你写在里面的东西会延伸并覆盖 gtmux 发的那份。想让
HQ 每次都照办的，写这儿；想让它记住自己摸索出来的，那是知识库。

## 一条经验怎么走完全程

```
出了点事  →  HQ 记成一条  →  （可选）选择使用方式  →  完成写入或记录结果
```

HQ 一学到能复用的东西就写一条：发生了什么、怎么认出它又来了、该怎么办。
任何 agent 都可以用 `gtmux capture "<一句教训> @<主题>"` 随手丢一条候选，由 HQ 判断哪些
成条目。gtmux 每天还会不用模型地读一遍各 agent 的会话日志，把你纠正别人的地方、以及
反复失败的工具调用排进同一个队列。

多数条目就待在原地。当一条经验不再只关于这台机器，而是关于你本人、关于
这里所有 agent、关于某个仓库、或者关于 gtmux 本身时，HQ 可以为它选择使用方式：

| 读者 | 谁会读到 | 落在哪 |
|---|---|---|
| HQ 固定规则 | HQ 的固定指令 | 追加进你的 `LOCAL.md` |
| 本机 | 这台 Mac 上每个 agent | `knowledge/machine.md`，外加各 agent 全局指令文件里一个短块 |
| 某个仓库 | 在那个仓库里干活的 agent | 仓库 `AGENTS.md` 中的块；没有它而已有 `CLAUDE.md` 时写后者，只写文件不提交 |
| 产品改进建议 | 由你审阅后反馈给 gtmux 项目 | 一个填好的 GitHub issue，等你去开 |

晋升写好简报。不带 `--ref` 的 `land` 会把条目写到指定的本地读者入口；带 `--ref` 时，
则记录你已经把它带到了哪里。日常常用的是「本机」这一档：
你的 Claude Code、Codex、OpenCode、Kimi Code、DeepSeek Harness、Antigravity CLI
各自的全局指令文件里都会有一个块，列出这几条
并指向全文，新开的会话不用谁去粘贴就知道。`gtmux knowledge carriers` 能看到每个 agent 的
文件和是否最新，`gtmux doctor --fix` 补上过期的。

条目不再适用时，可以用 `retire` 标记并写明原因；台账会保留这次变更。

## 本机指令什么时候同步

HQ 把面向「本机」的条目 `land` 时，gtmux 会生成 `~/.config/gtmux/knowledge/machine.md`，
并更新 Claude Code、Codex、OpenCode、Kimi Code、DeepSeek Harness、Antigravity CLI
（`~/.gemini/config/GEMINI.md`）全局指令文件里的短索引块。普通条目只留在
HQ 知识库里，不会自动进入所有 agent 的指令。安装 gtmux 或运行 `gtmux update` 本身不会
执行这次同步；升级后如果索引块过期，运行 `gtmux knowledge sync`，或用
`gtmux doctor --fix` 检查并确认修复。`gtmux knowledge carriers` 会列出支持的文件和状态。
新版索引块还附有简短的 `gtmux relay` 入口说明，它由 gtmux 提供，不是 HQ 晋升的知识条目。

同步只改 `gtmux:knowledge` 标记之间的内容，保留块外文字；块内若被手工修改，默认拒绝覆盖，
核对后才使用 `gtmux knowledge sync --force`。全局指令由 agent 在新会话启动时读取，已运行
的会话不会因为同步而自动重新加载。其他 agent 类型目前没有这条全局知识分发通道。

## 怎么看，怎么改

遇到可能已有规则的决定，先用 `gtmux knowledge consult` 查当前任务和项目。HQ 自己做决定时可加
`--role hq`，让结果按 HQ 的适用范围筛选，并在匹配卡片中直接带出 `knowledge/tools/` 下的自建脚本路径。
派活时，`gtmux spawn` 预检会优先显示匹配的 `consult` 卡片；加上 `gtmux spawn --inject-kb` 可自动将最多 3 张匹配的非敏感、非假设卡片（上限 300 估算 token）附带进任务正文。

```sh
gtmux knowledge consult --query "发布新版，沿用现有访问策略" --action release --repo .
```

采用之前先读条目正文和例外。某条规则对决定有实际影响时，在任务证据中留下条目 ID 和修订号。
`gtmux knowledge usage summary` 显示近 30 天主动登记的使用情况。结果为空，表示这段时间没有使用回执。

手机和 iPad 上打开 HQ，点「**知识库**」。

![iPad 的 HQ 页面：顶部的「知识库」卡片位于「态势板」与「用量」之间](guides/img/hq-supervisor-ipad-zh.jpg)

知识库列表优先显示需要你处理的条目，点一条即可查看正文。

![iPad 上的知识库列表，旁边打开一条知识的正文](guides/img/hq-supervisor-knowledge-zh.jpg)

菜单栏里展开 HQ 卡片，点「**知识库**」那一行，打开同一份列表。

![菜单栏展开的 HQ 卡片，下面是「知识库」入口](guides/img/knowledge-menubar-zh.png)

终端里：

```sh
gtmux knowledge list                 # 所有在库条目
gtmux knowledge list --topic pitfalls
gtmux knowledge show <id>            # 看某一条全文（敏感条目加 --reveal 解密）
gtmux knowledge lint                 # 体检：问题、待晋升项与复核候选（默认折叠长尾统计，--detail 展开）
gtmux knowledge vault status         # 查看敏感知识密钥后端与加密状态
gtmux knowledge carriers             # 哪些 agent 装了本机块，是不是最新的
gtmux knowledge promotions           # 已晋升、还等着被带走的
```

改是 HQ 的活，那些动词是它的工具。其中四条你可能会想自己用：

```sh
gtmux knowledge retire <id> --why "办公网已经修好了"
gtmux knowledge sensitive <id> --confirmed "<你自己的原话>"   # 加密并只留本机
gtmux knowledge vault backup                                  # 一键异地备份恢复密钥（剪贴板自动清空或加密 .age 文件）
gtmux knowledge sync                                          # 把本机块重新推一遍
```

日常改 HQ 知道什么，最省事的办法是直接在 HQ 的会话里跟它说，让它自己写条目。这样理由、
出处和两种语言的两半都还在，手改丢掉的正是这些。

## 两种语言

每条条目都写两遍，中英各一半，各按各自语言的读者写，不是逐字翻译。各个界面都给你你那
半份，只有另一半时会标出来。缺一半只是一个待补的计数，绝不因此就不记。

## 用户偏好与隐式品味（`kind: preference`）

长期个人偏好——包括汇报风格（`communication`）、项目优先级（`priority`）、可逆 L1/L2 常驻自动许可（`autonomy`）、简报与专注节律（`rhythm`）以及测试/评审习惯（`workflow`）——作为**非敏感**的一等类型 `kind: preference` 存放在知识库中（与下方 `--sensitive` 密钥/凭据严格区分）。HQ 在沟通、排序、提案或升级前通过 `gtmux knowledge consult --role hq --action <communicate|prioritize|propose|escalate>` 自动召回这些偏好，默认不混入普通 worker 的派发上下文。会话采矿器（`gtmux knowledge mine`）还会从对话中提取正向常设偏好线索（`KindApproval`）与活跃项目热度（`TopProjects`），并在 `knowledge dream` 周期内识别同范围重叠或超过 90 天未命中的偏好漂移（`preference drift`）供时间覆盖。

## 你自己的敏感信息

你可以让 HQ 记你私密的账号、环境 IP、SSH 密钥路径或私密凭据。这类条目会被标成 `--sensitive`，
gtmux 把这个标记当硬规矩：

- **跨系统静态加密**：写入 `.ledger.jsonl` 前，敏感条目的正文使用无 cgo 的 `age` X25519 加密为密文存储；
  渲染出的主题 `.md` 文件以 `0600` 权限保存，且正文替换为锁定占位提示，绝不落盘明文。
- **无感密钥托管**：首次写入 `--sensitive` 条目时自动创建密钥；macOS 优先存入系统 Keychain，
  Linux 优先使用 Secret Service（`secret-tool`），无桌面环境自动回退到本地 `0600` 密钥文件
  （`knowledge/.vault.key`），也支持通过环境变量 `GTMUX_KB_KEY` 覆盖。本机日常使用无需任何操作；
  仅换机或重装时需要异地备份，运行 `gtmux knowledge vault backup` 即可交互式选择静默复制到剪贴板
  （60 秒自动清空并打开系统「密码」App）、生成口令加密 `.age` 恢复文件（`--file`），或直连
  `--to 1password|pass`；换新机器运行 `gtmux knowledge vault restore <文件|--from-clipboard>`
  即可还原。原始 `export-key` / `import-key` 仍保留供脚本使用；旧的明文敏感条目可用
  `gtmux knowledge vault encrypt` 一键就地加密并清理历史明文。
- **显式解密与严格边界**：敏感条目不渲染进 `machine.md`、不写进任何仓库指令块、不进入 `consult` 与
  `spawn --inject-kb`、也不进导出简报。终端里 `gtmux knowledge show <id>` 默认隐藏正文，加 `--reveal`
  才解密显示；Mac 菜单栏与已认证的手机／iPad／Web 详情页在机主点开时按需解密。HQ 只有在你明确同意后才打标，并原样记录你的确认原话。

gtmux 不会自动上传知识库。`gtmux hq --export` 可生成加密副本，由你自行保存或传输；
`gtmux hq --memory` 可查看占用空间。菜单栏 **HQ → 知识库 → 导入…** 提供两个独立入口：

- **恢复 HQ 备份**：还原整份 HQ 目录，包括旧态势板；当前目录另存为备份。
- **从另一台 Mac 迁移**：选择当前知识及修订历史、个人要求，或仅暂存工具附件。
  默认均不勾选；旧态势板、会话、待整理线索、内置规则和连接授权不迁移。

知识先进入核对界面，敏感历史需另行选择；核对后才应用，旧分发范围会清除。
个人要求并排核对，默认保留当前内容，替换需单独确认。中途关闭后可用
**继续核对暂存内容** 返回。应用或恢复前需退出 HQ，空闲也不算退出。
CLI 对应 `gtmux hq migrate --help`；`--import` 仍是整份恢复。
详细规则和限制见[换机迁移](design/hq-move-between-macs.zh.md)。

## 想再往下读

[docs/cli.zh.md](cli.zh.md) 里有全部命令和参数。背后的设计，包括三层为什么要分开、
每道闸各管什么，在 [docs/design/knowledge-layers.zh.md](design/knowledge-layers.zh.md)。

## 来源与处理回执

每次观察都有独立 ID 和内容摘要，同类线索仍用同一个 key 归组。采纳或驳回时，先将
保留下来的原文、上下文和可获得的来源信息提交到台账，再从待办视图排除这些 ID。
校验或写盘失败时，线索仍待处理；同一个 key 后来出现的新线索仍会进入队列。
驳回理由留在台账，但不会变成知识条目。

`gtmux knowledge show <id> --json` 提供条目来源；
`gtmux knowledge receipts --capture <key> --json` 提供已提交的采纳、驳回及其来源。
修订条目会沿用来源，条目退役后仍可查回执。缺失的来源位置表示未知；历史上已经丢弃的
来源无法补回。内容摘要用于检测文字是否改变，不代表事实可信度。原文上下文不会进入
索引、生成的规则、agent 指令块或公开推广简报。

失败由命令直接报告；日志可写时，事件和诊断日志还会用 `op_id`、`outcome`、`phase`
关联。若错误说明“已提交，但视图更新失败”，请先查回执，再执行
`gtmux knowledge render`，不要重复采纳。写入共用跨进程锁，完整的新文件就绪后才替换
原文件，临时空间与该文件大小相当；新写入的台账和来源档案仅允许当前用户访问。
请用当前版本处理队列，旧版本的队列清空逻辑可能截断来源档案。
