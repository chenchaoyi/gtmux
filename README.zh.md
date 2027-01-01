<div align="center">

<img src="docs/assets/logo.png" width="104" alt="gtmux logo" />

# gtmux

面向 tmux 会话与 Coding Agent 的跨端控制中心，本地和远程都能用。

[![Release](https://img.shields.io/github/v/release/chenchaoyi/gtmux?color=06B6D4&label=release)](https://github.com/chenchaoyi/gtmux/releases)
[![CI](https://github.com/chenchaoyi/gtmux/actions/workflows/ci.yml/badge.svg)](https://github.com/chenchaoyi/gtmux/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/go-1.26-00ADD8?logo=go&logoColor=white)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

[English](README.md) · **中文**

</div>

gtmux 直接识别你现有的 tmux 会话以及里面运行着的 coding agent，不需要改变启动方式。在终端、macOS 菜单栏、浏览器、iPhone、iPad 或 Android 上就能看清每个会话是在等输入、工作中还是已空闲，并直接回复或接管终端。

## 能力速览

| 端 | 平台 | 核心能力 |
|---|---|---|
| **CLI 与服务端** | macOS / Linux（`amd64`/`arm64`，无 cgo） | 全局雷达（`gtmux agents`）、终端跳转、远程 PTY（`gtmux attach`）、重启恢复、HQ 协调、本地 HTTP/SSE 服务 |
| **菜单栏 App** | macOS 14+ | 状态弹窗（`⌘⌥G`）、一键聚焦目标 pane、桌面通知、原生小组件、截图标注投递（`⌥⌘4`） |
| **Web 工作台** | 主流浏览器 | 本机直连或远程配对、多窗格看板、对话/终端/轨迹/Diff、桌面浮动 HQ 中心与知识库在线编辑 |
| **iPhone / iPad** | iOS / iPadOS（[App Store](https://apps.apple.com/cn/app/gtmux/id6791144062)） | 推送通知、灵动岛 Live Activity、主屏/锁屏小组件、多主机切换、iPad 分栏工作台与全窗格网格 |
| **Android** | Android 手机与平板（[说明](mobileapp/ANDROID.zh.md)） | 与 iOS 同源客户端，支持多主机雷达、对话/终端、Trace、Diff 与推送提醒 |

**支持的 Agent：** **Claude Code**、**Codex**、**Gemini CLI**、**Kimi Code**、**OpenCode**、**Antigravity（`agy`）**、**DeepSeek Harness（`dsh`）**，以及 Cursor CLI、Copilot CLI、Kiro CLI 等共 15 个 Agent（详见[各 Agent 如何接入 gtmux](docs/guides/agent-integrations.zh.md)）。

<a id="开始使用" data-doc-heading="安装并连接"></a><a id="快速上手" data-doc-heading="1. 下载并安装"></a>

## 安装并连接

### 1. 下载并安装

在 macOS 上用官方安装脚本一次装好 CLI 和菜单栏 App：

```sh
curl -fsSL https://ccy.pub/gtmux/install | bash
```

海外环境可把域名换成 `https://ccy.dev/gtmux/install`（同一套签名发布包）。脚本会校验发布签名，把 `gtmux` 装进 `~/.local/bin`，并启动菜单栏 App。

运行前提是已安装 [tmux](https://github.com/tmux/tmux/wiki/Getting-Started)（macOS 用 `brew install tmux`）和至少一个已登录的 coding agent。Homebrew、Linux、指定版本或仅装 CLI 见 [docs/install.zh.md](docs/install.zh.md)。

<a id="配置" data-doc-heading="2. 用 doctor 配置"></a>

### 2. 用 doctor 配置

```sh
gtmux doctor
```

运行 `gtmux doctor --fix` 可逐项确认并自动补齐环境配置（tmux 标题、会话快照自动保存、已装 Agent 的 hook、菜单栏 App）。每项改动都会先说明再执行；新配置的 hook 会在 Agent 下次启动时生效，不会打断正在跑的会话。详见[用 doctor 配置](docs/install.zh.md#用-doctor-配置)。

### 3. 连接手机或浏览器

需要跨网络远程访问时，在主机上保持隧道运行：

```sh
gtmux tunnel
```

仅局域网使用时，改跑 `gtmux serve`，再在另一个终端执行 `gtmux pair` 打印一次性配对二维码和浏览器链接（5 分钟失效）。在 macOS 菜单栏 App 中也可以从 **gtmux → ⚙︎ → 让其他设备连接本机…** 直接操作。

- **iPhone / iPad：** 在 [App Store](https://apps.apple.com/cn/app/gtmux/id6791144062) 安装 gtmux，点 **添加服务器 → 扫描配对二维码**。
- **Android：** 见 [mobileapp/ANDROID.zh.md](mobileapp/ANDROID.zh.md)。
- **浏览器：** 打开 `gtmux pair` 打印的链接，或直接点 Mac 菜单栏底部的 **打开本机工作台**（无需隧道）。
- **另一台 Mac：** 在目标电脑复制配对链接，回到这台 Mac，点菜单栏 **gtmux → ⚙︎ → 添加服务器…**，粘贴并确认地址，再点 **连接**。

网络环境、常驻服务与推送排障见 [docs/phone.zh.md](docs/phone.zh.md)。

<a id="主要能力" data-doc-heading="选择你的入口"></a><a id="五个入口" data-doc-heading="选择你的入口"></a><a id="上手指南" data-doc-heading="选择你的入口"></a><a id="长什么样" data-doc-heading="选择你的入口"></a>

## 选择你的入口

点击下方截图可查看原图。

<a id="雷达" data-doc-heading="1. 全局雷达与桌面直达"></a><a id="终端查看状态和接回会话" data-doc-heading="1. 全局雷达与桌面直达"></a><a id="mac-菜单栏打开等待回复的会话" data-doc-heading="1. 全局雷达与桌面直达"></a>

### 1. 全局雷达与桌面直达

让每个 agent 跑在各自的 tmux pane 里（如 `tmux new -s api 'claude'`），打开实时雷达：

```sh
gtmux agents --watch
```

用 `↑`/`↓` 选中条目，按回车直接跳转到目标 pane。红色代表在等你输入，青色正在工作，绿色空闲，灰色表示回合状态未知。在 Mac 菜单栏（`gtmux app`，快捷键 `⌘⌥G`）点会话或桌面通知可直接切到对应终端窗口（支持 Ghostty 1.3+、iTerm2、cmux，Warp 尽力支持）。iOS 主屏、锁屏、灵动岛 Live Activity 及原生 Mac [用量小组件](docs/widgets.zh.md)可随时查看会话状态、额度与本地输出统计。

[![终端渲染的 gtmux agents 输出，以示例会话展示等输入、运行中、空闲等状态](docs/guides/img/terminal-agents-zh.png)](docs/guides/img/terminal-agents-zh.png)

<details>
<summary>终端输出示例（纯文本）</summary>

```text
gtmux agent · 7 agent · 1 等输入 · 2 工作中 · 3 空闲 · 1 运行中

‖ 等输入   Claude Code  api:0.0                permission to run tests %7
⠿ 工作中   Claude Code  hq:0.0                 api is waiting on you · rest normal %1
⠿ 工作中   Claude Code  web:0.0                refactor auth middleware %11
✓ 空闲     Claude Code  app:0.0                wire up the dashboard %9
✓ 空闲     Codex        worker:0.0             add retry backoff %8  最近完成
✓ 空闲     Gemini       docs:0.0               draft the API reference %3
● 运行中   Claude Code  infra:0.0              — %5

跳转：gtmux focus <pane>   （例如 gtmux focus %7）
```

</details>

[![原生 Mac 菜单栏面板，显示等待回复、运行中和空闲的示例会话，以及本机工作台入口](docs/guides/img/menubar-agents-zh.png)](docs/guides/img/menubar-agents-zh.png)

相关指南：[启动 agent、查看状态与恢复会话](docs/guides/watch-a-fleet.zh.md) · [用量小组件](docs/widgets.zh.md)。

<a id="iphone离开电脑后回复" data-doc-heading="2. 远程回复、多机切换与受控分享"></a><a id="ipad并排查看会话" data-doc-heading="2. 远程回复、多机切换与受控分享"></a><a id="web在浏览器打开工作台" data-doc-heading="2. 远程回复、多机切换与受控分享"></a>

### 2. 远程回复、多机切换与受控分享

- **移动端（iPhone / iPad / Android）：** 查看结构化对话或原始终端输出，直接点选审批选项或输入回复；支持在一个服务器切换器里管理多台 Mac / Linux 主机。
- **Web 工作台：** 在看板上把多个窗格拖到一起并排盯盘，或切到支持状态筛选的「所有 pane」网格（回车换行，`Ctrl`/`Cmd+回车` 发送）。
- **远程终端：** 在另一台电脑执行 `gtmux attach <host>`，把远端 tmux pane 的 PTY 直接接进本地终端（`Ctrl-]` 断开，远端任务继续跑）。
- **受控协作：** **Pair（配对）**留给自己的设备；给协作者发可随时吊销的 **Share（分享）**链接，按 pane 粒度控制只读或允许输入。

<a href="docs/guides/img/watch-a-fleet-radar-zh.jpg"><img src="docs/guides/img/watch-a-fleet-radar-zh.jpg" width="320" alt="iPhone 雷达，等待回复的 agent 排在最上面，其后是正在工作和空闲的会话" /></a>

[![iPad 侧栏保留雷达，主区打开所有 pane](docs/guides/img/watch-a-fleet-panes-zh.jpg)](docs/guides/img/watch-a-fleet-panes-zh.jpg)

[![浏览器工作台，左侧为雷达，右侧看板打开一个会话](docs/guides/img/web-workspace-zh.png)](docs/guides/img/web-workspace-zh.png)

相关指南：[用手机、iPad 和浏览器管理](docs/guides/phone-and-web.zh.md) · [应用内预览](docs/guides/in-app-previews.zh.md) · [从任意电脑接回会话](docs/guides/attach-from-anywhere.zh.md)。

### 3. 对话阅读、斜杠命令、轨迹与截图上下文

- **对话、终端与实时画面：** Agent 窗格默认打开整洁的对话流，可随时切回原始终端，或按需展开从尾部加载的实时画面。
- **内联 `/` 命令与 Skills：** 在 Web 和移动端输入框键入 `/` 即可检索并执行各 Agent 的斜杠命令与本地技能，执行回执直接留在对话记录中。
- **后台并发子任务：** 正在运行的并行 subagent 与后台命令会直接展示在会话底部，点击即可切入实时输出。
- **轨迹、Git Diff 与截图：** 在 **Trace** 按时序核查提示词和工具调用，在 **Diff** 审阅代码改动，或用 Mac 菜单栏 `⌥⌘4` / 本地 `gtmux screenshot` 截图标注后直接投递给指定会话。
- **会话洞察（`gtmux insights`）：** 零模型调用增量索引多 Agent 本机日志，统计 Prompt 返工率、活跃时段热力图、工具连续报错与沉睡技能，并在 CLI、Web、macOS 与移动端支持按需脱敏深度复盘。

相关指南：[给本地 agent 使用的截图能力](docs/guides/agent-screenshots.zh.md) · [浏览器操作与轨迹](docs/guides/phone-and-web.zh.md#网页操作)。

### 4. 合盖持续运行与重启恢复

- **合盖服务器模式（`gtmux awake on`）：** 让 MacBook 合上盖子后继续保持 `gtmux serve` 和隧道在线。在本地终端执行时优先走 `sudo`（已在 `/etc/pam.d/sudo_local` 开启 `pam_tid.so` 时支持原生指纹）；关闭服务器模式不需要密码。
- **会话恢复（`gtmux restore`）：** 机器重启后按快照重建 tmux 布局（兼容 tmux 3.8 JSON 格式），并带进程级启动校验地恢复各个 Agent 会话，输出结构化的恢复结果清单。

<a id="hq中控" data-doc-heading="5. HQ 参谋长、跨端知识库与加密敏感库"></a>

### 5. HQ 参谋长、跨端知识库与加密敏感库

多个 Agent 并行干活时，`gtmux digest` 可以在不调模型的前提下汇总全部窗格状态；`gtmux hq` 则基于你本机已装的 Agent CLI 启动一个常驻中控会话：

- **态势板与带核验派活：** HQ 用 `notes/board.md` 跨上下文重置保存任务和阻塞点，用 `gtmux spawn` 派活并确认消息真正落地，用 `gtmux reap` 安全清理已合并的 worktree。
- **主动式机制与防撞护栏：** 支持用户偏好条目（`preference`）、配置驱动的静默时段（`hqSchedule`）、卡滞与遗忘巡检，以及 `Yield-to-Commander` 实时退让检查：你正在窗格里输入或操作时，HQ 会自动让位避免冲突。
- **统一待你拍板与 HQ 调教校准：** 在 Web、macOS 与移动端将阻塞待决严格置于非阻塞 HQ 建议之上，配套近 30 天判断成绩单、分类 `Auto` / `Active` / `Quiet` 主动度覆盖以及漏报上报。
- **跨端知识库（KMS）：** 可在 CLI、Mac 菜单栏、移动端或 Web 浮动 HQ 中心直接检索、审阅、带并发冲突保护地在线编辑 Markdown 知识条目并查看修订历史。日常纠错、`gtmux capture` 与每日免模型日志挖掘（`gtmux knowledge mine`）都会汇入台账；派活或排查前，`gtmux knowledge consult` 与 `gtmux spawn --inject-kb` 自动带出匹配项目的非敏感规则。
- **静态加密敏感库：** 标记为 `--sensitive` 的账号、内网地址或 SSH 密钥路径默认采用无 cgo 的 `age` X25519 静态加密落盘（自动适配 macOS Keychain、Linux Secret Service 或 `0600` 密钥文件回退），渲染视图自动脱敏，绝不混入普通 Agent 指令，并支持 `gtmux knowledge vault backup` 备份。

相关指南：[使用 HQ 协调任务](docs/guides/hq-supervisor.zh.md) · [HQ 知识库](docs/knowledge.zh.md) · [审核知识条目](docs/guides/knowledge-review.zh.md) · [Proactive HQ 架构设计](docs/design/PROACTIVE-HQ.zh.md) · [统一决策与调教校准](docs/design/UNIFIED-DECISIONS-AND-CALIBRATION.zh.md)。

### 6. 多 Agent 适配器接入

进程识别、hook 上报、历史记录读取与终端控制按适配器独立解耦，覆盖 **Claude Code**、**Codex**、**Gemini CLI**、**Kimi Code**、**OpenCode**、**Antigravity（`agy`）**、**DeepSeek Harness（`dsh`）** 及 Cursor CLI、Copilot CLI、Kiro CLI 等共 15 个 Agent。运行 `gtmux doctor --fix` 即可为本机已安装的 Agent 自动完成配置。

本地助手运行 `gtmux context --json` 查看 HQ 和可用操作。桌面客户端可用 `gtmux mcp` 只读查询状态。[助手接入和权限](docs/design/agent-connections.zh.md)

相关指南：[各 Agent 如何接入 gtmux](docs/guides/agent-integrations.zh.md) · [DeepSeek Harness 接入](docs/guides/deepseek-harness.zh.md)。

## 安全与工程边界

- **本地优先：** 核心为单个无 cgo 的 Go 二进制，局域网内客户端直连本机服务，不经过云端中转。
- **草稿防覆盖：** 发送指令前先对输入框做带色彩信息的帧检测，忽略灰色的幽灵提示，一旦检测到你尚未提交的草稿立即拒绝发送。
- **非对称合盖守卫：** 开启合盖模式必须在本地交互授权（远端不可触发）；关闭只需写免特权标记，且随开启安装的 root 守卫只具备恢复休眠的能力，遇到手动关闭、心跳超时或电量降至 20% 会自动恢复休眠并自删。
- **最小权限访问：** 配对码一次性使用、5 分钟过期；分享链接限定具体 pane 并可随时吊销。
- **敏感信息隔离：** `--sensitive` 知识条目以 `age` X25519 静态加密保存，仅在显式查看（`gtmux knowledge show <id> --reveal`）时解密。

<a id="docs" data-doc-heading="按需查阅"></a><a id="参考" data-doc-heading="按需查阅"></a>

## 按需查阅

- [安装、更新与卸载](docs/install.zh.md)：Homebrew、Linux、指定版本与换机迁移。
- [连接排障](docs/phone.zh.md)：局域网与隧道选择、常驻服务、配对与推送排障。
- [CLI 参考](docs/cli.zh.md)：命令速查、结构化 `--help --json`、参数与配置项。
- [HQ 知识库](docs/knowledge.zh.md)：台账主题、加密敏感库、备份与 `LOCAL.md` 常驻规则。
- [用量小组件](docs/widgets.zh.md)：iOS 与 macOS 上的额度、余额及 Token 小组件。
- [Android 指南](mobileapp/ANDROID.zh.md)：Android 手机和平板构建、安装与测试说明。
- [故障排查](docs/TROUBLESHOOTING.md)：常见问题与恢复手册。

参与开发：[CONTRIBUTING.md](CONTRIBUTING.md)、[设计文档](docs/design/README.zh.md)、[测试分层与用例目录](docs/test/TEST-PLAN.zh.md)。

## 许可

[MIT](LICENSE) © ccy
