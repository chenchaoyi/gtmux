---
title: 连接 ChatGPT 和编程助手
description: 用 ChatGPT 查看哪些会话在等你，让终端助手向 HQ 汇报，或把 Codex 等助手加到 gtmux。
order: 7
category: agents
---

[English](agent-integrations.md) · **中文**

已经[装好 gtmux](../install.zh.md)？按你想做的事选一项即可。

- [在 ChatGPT 里问「有几个会话在等我？」](#用-chatgpt-查看进度)
- [让终端里的助手向 HQ 汇报](#让助手向-hq-汇报)
- [在 gtmux 里查看并回复 Codex、Claude Code 等助手](#把助手加到-gtmux)

## 用 ChatGPT 查看进度

在运行 gtmux 的电脑上打开 **ChatGPT 桌面版**。

1. 在终端运行 `command -v gtmux`，复制显示的完整路径。
2. 打开「插件」→「＋」。如果系统提示安装 Plugin Creator，按提示安装。
3. 把下面这段话发给 Plugin Creator，把「完整路径」换成刚才复制的内容。

> 创建一个叫 gtmux 的本地插件。通过 stdio 启动「完整路径」，只传一个参数 mcp。用它查一下有几个会话在等我输入。

看到等待数量就接通了，**0** 表示当前没有会话在等你。这个插件只能查看状态和数量，读不到对话正文，也不能替你回复。

**用其他桌面助手？** 如果支持本地 MCP，添加服务器时选择 `stdio`，命令填完整路径，参数填 `mcp`。保存后问同一个问题。

**没有「＋」或使用网页版？** 查看 [ChatGPT 插件使用条件](https://help.openai.com/en/articles/20001256-plugins-in-chatgpt)。本地插件只能在桌面版使用。网页版需要管理员提供远程 MCP 地址，请勿粘贴手机配对链接。

## 让助手向 HQ 汇报

先[启动 HQ](hq-supervisor.zh.md#启动-hq)。回到正在运行任务的终端助手，试着发一句话。

> 用 gtmux 检查这段会话能不能联系 HQ。可以的话，向 HQ 汇报一次当前进度，告诉我是否已经收到回复。

如果助手不熟悉 gtmux，在终端运行 `gtmux install skill`。支持共享技能的助手重新打开后就能读到操作说明。安装技能不会增加权限。

**提示无法联系 HQ？** 让助手在原会话里运行 `gtmux context --json`。看到 `can_relay: false` 时，请回到 gtmux 管理的助手会话再试。收到回执只表示消息已保存，之后可以让助手查收回复。

## 把助手加到 gtmux

想在菜单栏或手机上看到任务进展，先在运行助手的电脑上配置状态通知。

```sh
gtmux install hooks --agent auto
gtmux doctor
```

只想接入 Codex，可把第一行的 `auto` 换成 `codex`。保存手头的工作，在 [tmux 中重新打开助手](watch-a-fleet.zh.md)，发一条消息。打开菜单栏或运行 `gtmux agents`，确认能看到会话，状态随任务变化。

| 助手 | 单独安装时填什么 | 还要做什么 |
| --- | --- | --- |
| Codex | `codex` | 如果提示信任，在 Codex 的 `/hooks` 里检查并确认 |
| Claude Code、Gemini CLI、Cursor CLI | `claude`、`gemini`、`cursor` | 重新打开助手 |
| Kimi Code、Antigravity、GitHub Copilot CLI | `kimi`、`agy`、`copilot` | 重新打开助手 |
| Kiro CLI | `kiro` | 旧版用 `kiro-cli chat --agent gtmux` 启动 |
| OpenCode | `opencode` | 见下方启动命令 |
| DeepSeek Harness | `dsh` | 按[终端或 Web 的步骤](deepseek-harness.zh.md)操作 |

Aider、Crush 和 Amp 在 tmux 里可显示基本状态。Hermes 和 Grok 仅提供恢复命令。这五种助手不用安装状态通知。

### OpenCode

在 tmux 中运行 `gtmux opencode`。要在手机上回复，请打开这个终端会话。标为「外部对话」的记录只能查看，回复请回原客户端。

### 停止接入

- 取消 Codex 的状态通知，运行 `gtmux uninstall hooks --agent codex`。其他助手换成表里的名称。
- 移除操作说明，运行 `gtmux uninstall skill`。
- 停用桌面插件，在对应客户端移除 gtmux 连接。
