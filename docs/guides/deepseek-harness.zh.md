---
title: 用 gtmux 查看和回复 DeepSeek Harness 对话
description: 打开已保存的 Web 对话，或在终端启动一个能从手机回复的会话。
order: 8
category: agents
---

[English](deepseek-harness.md) · **中文**

**只想看历史？** 打开菜单栏、手机、iPad 或网页上的「外部对话」，选择 DeepSeek Harness。电脑上已保存的 Web 对话可以直接看。要继续这段对话，请回原客户端。

**想从手机回复？** 在电脑上按下面的步骤启动终端会话，再打开[配对后的手机](phone-and-web.zh.md)。

## 启动可回复的会话

1. 在电脑上装好 DeepSeek Harness 命令行工具和社区终端客户端 dst，先打开一次 dst 完成初始设置。
2. 在终端运行 `gtmux install hooks --agent dsh`。
3. 运行 `gtmux spawn --agent dsh`。如果已经在 tmux 里，也可以直接运行 `dst --backend dsh`。
4. 在手机会话列表中打开刚启动的 DeepSeek Harness，发一条消息。在电脑上确认同一会话收到了它。

终端关闭后，已保存的对话可能回到「外部对话」。这里仍能查看历史，但不能发送消息。

## 发不出去怎么办

- **只有只读记录**　确认 dst 正在使用 DeepSeek Harness，并打开目标对话。另开终端运行 `gtmux doctor`，检查终端连接及输入权限。
- **发送被拒绝**　回到电脑，保存草稿，退出菜单或全屏编辑，切回普通输入框。窗口太窄时先拉宽。
- **发送结果不确定**　先看原会话，避免重复发送。显示已送达后，仍需等助手处理。

## 让 Web 对话实时更新状态

如果还希望看到 Web 对话何时开始工作或等待输入，下次启动 Web 时，使用安装命令输出的完整 `dsh web --patch …` 命令。只读历史可以跳过这一步。

查看[其他助手的设置](agent-integrations.zh.md)，或运行 `gtmux uninstall hooks --agent dsh` 移除接入。
