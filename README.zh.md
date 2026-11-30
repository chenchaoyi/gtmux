<div align="center">

<img src="docs/assets/logo.png" width="104" alt="gtmux logo" />

# gtmux

集中查看 tmux 会话和 coding agent 的状态，并在本机或远程操作。

[![Release](https://img.shields.io/github/v/release/chenchaoyi/gtmux?color=06B6D4&label=release)](https://github.com/chenchaoyi/gtmux/releases)
[![CI](https://github.com/chenchaoyi/gtmux/actions/workflows/ci.yml/badge.svg)](https://github.com/chenchaoyi/gtmux/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/go-1.26-00ADD8?logo=go&logoColor=white)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

[English](README.md) · **中文**

</div>

gtmux 集中显示 tmux 中 coding agent 的状态：正在工作、等待回复或已经完成。你可以在 Mac 上打开对应会话，也可以从手机、iPad、浏览器或另一台电脑的终端继续操作。已有的 tmux 会话会自动识别，无需通过 gtmux 启动 agent。

第一次使用，先在运行 agent 的电脑上完成下面三步，再[选择日常使用的入口](#选择你的入口)。

<a id="开始使用" data-doc-heading="安装并连接"></a><a id="快速上手" data-doc-heading="1. 下载并安装"></a>

## 安装并连接

### 1. 下载并安装

在 Mac 终端运行官方安装器，同时安装 CLI 和菜单栏 App：

```sh
curl -fsSL https://ccy.pub/gtmux/install | bash
```

也可将命令中的地址换成 `https://ccy.dev/gtmux/install`，两个入口提供同一套签名发行包。安装器会验证发行清单和文件，把 CLI 装到 `~/.local/bin`，并打开菜单栏 App。装完找不到 `gtmux` 时，按安装器提示将该目录加入 PATH。

使用 Homebrew、手动下载、指定版本或只安装 CLI，见[安装选项](docs/install.zh.md)。

还需要 [tmux](https://github.com/tmux/tmux/wiki/Getting-Started)，以及已安装、已登录的 coding agent。macOS 可用 `brew install tmux` 安装 tmux。CLI／服务端支持 macOS 和 Linux 的 amd64、arm64；菜单栏 App、桌面跳转和合盖控制仅适用于 macOS。

<a id="配置" data-doc-heading="2. 用 doctor 配置"></a>

### 2. 用 doctor 配置

安装后，在 Mac 终端运行：

```sh
gtmux doctor
```

doctor 先检查环境。有可修复项时，回答「现在查看可修复项？」后逐项配置；也可直接运行 `gtmux doctor --fix`。每一步都会先解释改动，再询问是否应用。它会按本机情况补齐 tmux 标题、会话快照与自动保存、已安装 agent 的 hook、菜单栏 App 等设置；需要单独处理的权限或依赖会列出下一步。

如果提示没有 tmux 服务，先用 `tmux new -s work` 创建会话，再从里面运行修复。结束后重新跑 `gtmux doctor`：先处理 **✗**，再按所需功能处理 **⚠**，**✓** 表示该项检查通过。hook 显示「已配置」不代表运行中的 agent 已加载，下次正常启动 agent 后才会生效。[doctor 说明与排障](docs/install.zh.md#用-doctor-配置)。

### 3. 连接手机或浏览器

保持主机唤醒、联网。需要从其他网络访问时，在 Mac 终端运行，并保持它运行：

```sh
gtmux tunnel
```

首次运行时，按提示安装所需的隧道组件。它会启动所需服务并打印配对二维码。只在同一局域网使用时，改用 `gtmux serve`，再在另一个终端运行 `gtmux pair` 获取二维码。已有连接也可用 `gtmux pair` 生成新码。每个码只能用一次，5 分钟过期。

在 iPhone 或 iPad 从 [App Store](https://apps.apple.com/cn/app/gtmux/id6791144062) 安装 gtmux，点「添加服务器 → 扫描配对二维码」，扫描 Mac 上的码，再打开保存的服务器。看到雷达即表示已连通。连接自己的浏览器时，打开 `gtmux pair` 打印的浏览器链接；每台设备都要生成新码。

也可在 Mac 菜单栏 App 的「偏好设置 → 远程访问」开启连接，再打开「配对设备…」。设备在同一可互通网络时选「局域网」，跨网络时选「任意网络」。网络不通、需要常驻连接或收不到通知，见[连接方式与排障](docs/phone.zh.md)。自己的设备用配对；给协作者用限定范围的[分享链接](docs/guides/phone-and-web.zh.md#把一个-pane-开给协作者)。

<a id="主要能力" data-doc-heading="选择你的入口"></a><a id="五个入口" data-doc-heading="选择你的入口"></a><a id="上手指南" data-doc-heading="选择你的入口"></a><a id="长什么样" data-doc-heading="选择你的入口"></a>

## 选择你的入口

gtmux 将日常多 Agent 协作按五大场景组织。点击截图可查看原图。

<a id="雷达" data-doc-heading="1. 一屏盯紧所有 Agent，一键直达待处理窗格"></a><a id="终端查看状态和接回会话" data-doc-heading="1. 一屏盯紧所有 Agent，一键直达待处理窗格"></a><a id="mac-菜单栏打开等待回复的会话" data-doc-heading="1. 一屏盯紧所有 Agent，一键直达待处理窗格"></a>

### 1. 一屏盯紧所有 Agent，一键直达待处理窗格

每个 agent 跑在独立的 tmux pane 中（例如 `tmux new -s api 'claude'`），然后在终端或原生 Mac 菜单栏中实时监控全局：

```sh
gtmux agents --watch
```

用 ↑/↓ 选择，按回车直达目标 pane。红色表示在等你，青色正在工作，绿色空闲，灰色表示已识别 agent、但回合状态未知。在 Mac 菜单栏（`gtmux app`，快捷键 `⌘⌥G`）点击会话或桌面通知即可聚焦对应终端（支持 Ghostty 1.3+、iTerm2、cmux，Warp 尽力支持）。iOS 主屏幕、锁屏与原生 Mac [用量小组件](docs/widgets.zh.md)可随时一瞥额度、余额与本地输出统计。

[![终端渲染的 gtmux agents 输出，以示例会话展示等输入、运行中、空闲等状态](docs/guides/img/terminal-agents-zh.png)](docs/guides/img/terminal-agents-zh.png)

<details>
<summary>终端示例的文字版</summary>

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

图为 2026-10-30 使用示例会话采集的原生菜单栏。[启动 agent、查看状态与恢复会话](docs/guides/watch-a-fleet.zh.md) · [用量小组件](docs/widgets.zh.md)。

<a id="iphone离开电脑后回复" data-doc-heading="2. 离开电脑继续指挥，按需安全分享给协作者"></a><a id="ipad并排查看会话" data-doc-heading="2. 离开电脑继续指挥，按需安全分享给协作者"></a><a id="web在浏览器打开工作台" data-doc-heading="2. 离开电脑继续指挥，按需安全分享给协作者"></a>

### 2. 离开电脑继续指挥，按需安全分享给协作者

完成[设备连接](#3-连接手机或浏览器)后，随时在 **iPhone**、**iPad**、**浏览器**或**另一台电脑的终端**接管工作：

- **iPhone**：点雷达中的 agent 查看对话或终端，直接点选给出的选项或输入回复；开启 iOS 通知，在 agent 等你或跑完时第一时间获知。
- **iPad**：同一个 App Store 应用，宽屏自动切换为侧栏 + 主区双栏工作台，支持外接键盘快捷键、自适应「所有 pane」多列网格与并排阅读。
- **Web 工作台**：在 Mac 菜单栏底部点「打开本机工作台」（免隧道直连），或在另一台电脑打开新的浏览器配对链接。把多个会话拖进看板并排盯盘，回车换行、Ctrl/Cmd+回车发送。
- **远程终端**：在另一台电脑运行 `gtmux attach <host>` 将远端 tmux pane 的 PTY 直接接进本地终端（`Ctrl-]` 断开，远端会话继续运行）。
- **受控协作分享**：**Pair（配对）**留给自己的设备；给协作者发送可随时吊销的 **Share（分享）**链接，精确控制可见窗格与是否允许输入。

<a href="docs/guides/img/watch-a-fleet-radar-zh.jpg"><img src="docs/guides/img/watch-a-fleet-radar-zh.jpg" width="360" alt="iPhone 雷达，等待回复的 agent 排在最上面，其后是正在工作和空闲的会话" /></a>

[![iPad 侧栏保留雷达，主区打开所有 pane](docs/guides/img/watch-a-fleet-panes-zh.jpg)](docs/guides/img/watch-a-fleet-panes-zh.jpg)

[![浏览器工作台，左侧为雷达，右侧看板打开一个会话](docs/guides/img/web-workspace-zh.png)](docs/guides/img/web-workspace-zh.png)

iPhone 和 iPad 图使用 App 模拟器中的示例会话，采集于 2026-10-08。[用手机、iPad 和浏览器管理](docs/guides/phone-and-web.zh.md) · [从任意电脑接回会话](docs/guides/attach-from-anywhere.zh.md)。

### 3. 深度审阅对话、调用轨迹与截图上下文

在整洁的**对话**历史、原始**终端**画面和按需展开的**实时画面**之间即时切换。打开**轨迹（Trace）**按序检索用户输入、回复与工具调用，查看当前会话的 **Git Diff**，或通过 Mac 菜单栏 `⌥⌘4` 截图标注及本地 `gtmux screenshot` CLI 把视觉上下文准确投递给指定会话。

[给本地 agent 使用的截图能力](docs/guides/agent-screenshots.zh.md) · [浏览器操作与轨迹](docs/guides/phone-and-web.zh.md#网页操作)。

<a id="hq中控" data-doc-heading="4. 用 HQ 参谋长统筹全局、派活与加密记忆"></a>

### 4. 用 HQ 参谋长统筹全局、派活与加密记忆

同时跑多个 agent 时，`gtmux digest` 不调用模型即可汇总各会话进展；`gtmux hq` 则用你已安装的 agent CLI 起一个常驻中控会话。它不只是一次性对话，而会在日常协作中越用越顺手：

- **态势板与带核验派活**：HQ 用 `notes/board.md` 跨重置记住每个窗格的任务与阻塞点，用 `gtmux spawn` 派活并确认消息真正送达，用 `gtmux reap` 安全回收已合并的 worktree；可逆低风险事项自行推进，只有需要你拍板的事才交回给你。
- **主动式知识库与自建工具**：你的纠正、worker 随手记下的候选（`gtmux capture`）以及每日免模型日志挖掘（`gtmux knowledge mine`）都会汇入带出处的知识台账。派活或排查前，`gtmux knowledge consult` 和 `gtmux spawn --inject-kb` 会按项目范围取出简短规则，并直接带出 HQ 在 `knowledge/tools/` 下沉淀的可复用脚本。
- **跨系统加密的个人敏感信息库**：经你同意记录的敏感事实（账号、环境 IP、SSH 密钥路径等，`--sensitive`）默认使用无 cgo 的 `age` X25519 静态加密落盘（自动适配 macOS Keychain、Linux Secret Service 与 `0600` 密钥文件回退），渲染文件自动脱敏且权限收紧为 `0600`，支持 `gtmux knowledge vault backup` 一键安全备份，绝不泄露给普通分发块，只有显式执行 `gtmux knowledge show <id> --reveal` 或机主本人查看详情时才解密。
- **你的规矩永远归你**：常设要求写在 `LOCAL.md`（升级不覆盖，并受 24 KiB 常驻预算守护），反复踩中的通用经验可一键晋升并同步到本机各 agent 或指定仓库的指令文件。

[使用 HQ 协调任务](docs/guides/hq-supervisor.zh.md) · [HQ 知识库](docs/knowledge.zh.md) · [使用与审阅知识](docs/guides/knowledge-review.zh.md)。

### 5. 多 Agent 统一接入与排障

gtmux 支持统一识别与接入 **Claude Code**、**Codex**、**Gemini CLI**、**Kimi Code**、**OpenCode**、**Antigravity（`agy`）** 与 **DeepSeek Harness（`dsh`）**。进程识别、hook 事件上报、历史对话读取与终端控制按适配器解耦，运行 `gtmux doctor --fix` 即可自动配置，不中断正在运行的会话。

[各 Agent 如何接入 gtmux](docs/guides/agent-integrations.zh.md) · [DeepSeek Harness 接入](docs/guides/deepseek-harness.zh.md)。

<a id="docs" data-doc-heading="按需查阅"></a><a id="参考" data-doc-heading="按需查阅"></a>

## 按需查阅

- [安装、更新与卸载](docs/install.zh.md)：PATH、Homebrew、指定版本和换 Mac。
- [连接排障](docs/phone.zh.md)：网络选择、常驻隧道、配对、权限与通知。
- [CLI 参考](docs/cli.zh.md)：常用命令速查、结构化 `--help --json`、命令参数、语言与持久设置。
- [HQ 知识库](docs/knowledge.zh.md)：档案、加密敏感库、备份恢复与你自己的规则。
- [用量小组件](docs/widgets.zh.md)：主屏幕、锁屏与原生 Mac 上的额度、余额及 Token 小组件。

参与开发可看 [CONTRIBUTING.md](CONTRIBUTING.md) 和[设计文档](docs/design/README.zh.md)。

## 许可

[MIT](LICENSE) © ccy

[维护者：测试分层、CI 阶段与用例目录](docs/test/TEST-PLAN.zh.md)。新增或调整测试前先记录并评审测试设计。
