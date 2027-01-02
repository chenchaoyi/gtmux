---
title: Connect ChatGPT and coding assistants
description: Ask ChatGPT how many sessions need you, have a terminal assistant report to HQ, or see Codex and other agents in gtmux.
order: 7
category: agents
---

**English** · [中文](agent-integrations.zh.md)

Once you’ve [installed gtmux](../install.md), choose the task you want to do.

- [Ask ChatGPT how many sessions need input](#check-progress-in-chatgpt)
- [Have a terminal assistant report to HQ](#report-to-hq)
- [See and reply to Codex, Claude Code and other agents in gtmux](#add-agents-to-gtmux)

## Check progress in ChatGPT

Open **ChatGPT Desktop** on the computer running gtmux.

1. Run `command -v gtmux` in Terminal. Copy the full path it prints.
2. Open **Plugins → Add (+)**. Install Plugin Creator if prompted.
3. Send Plugin Creator the following request. Replace FULL_PATH with the path you copied.

> Create a local plugin called gtmux. Launch FULL_PATH over stdio with the single argument mcp. Use it to tell me how many sessions are waiting for my input.

A count means you’re connected. **Zero** means no sessions need your input. This setup can check status and counts. It can’t read conversations or send replies.

**Using a different desktop assistant?** If it supports local MCP, add a server, choose `stdio`, enter the full path as the command and `mcp` as the argument. Save it and ask the same question.

**Missing the + button or using the web?** Check [ChatGPT plugin availability](https://help.openai.com/en/articles/20001256-plugins-in-chatgpt). Local plugins run on desktop only. On the web, ask your administrator for a remote MCP address. Keep your phone pairing link private.

## Report to HQ

[Start HQ](hq-supervisor.md#start-hq), then ask the assistant in the terminal where it’s working. Try this request.

> Use gtmux to check whether this session can contact HQ. If it can, send HQ one progress update and tell me whether a reply has arrived.

If the assistant needs instructions, run `gtmux install skill` in Terminal. Reopen the assistant to load them if it supports shared skills. Installing the skill grants no permissions.

**Can’t contact HQ?** Ask the assistant to run `gtmux context --json` in the original session. If it shows `can_relay: false`, try again from an assistant session managed by gtmux. A receipt means your message was saved. Ask the assistant to check for a reply later.

## Add agents to gtmux

To see progress in the menu bar or on your phone, set up status updates on the computer running your agents.

```sh
gtmux install hooks --agent auto
gtmux doctor
```

For Codex alone, replace `auto` with `codex`. Save your work, [reopen the agent in tmux](watch-a-fleet.md) and send a message. Check the menu bar or run `gtmux agents` to see the session change status.

| Agent | Name for a single install | Next step |
| --- | --- | --- |
| Codex | `codex` | Review trust prompts in Codex’s `/hooks` if requested |
| Claude Code, Gemini CLI, Cursor CLI | `claude`, `gemini`, `cursor` | Restart the agent |
| Kimi Code, Antigravity, GitHub Copilot CLI | `kimi`, `agy`, `copilot` | Restart the agent |
| Kiro CLI | `kiro` | For older versions, start with `kiro-cli chat --agent gtmux` |
| OpenCode | `opencode` | See the launch command below |
| DeepSeek Harness | `dsh` | Follow the [terminal or Web steps](deepseek-harness.md) |

Aider, Crush and Amp show basic status inside tmux. Hermes and Grok only support restoring a session. These five have no hook installer.

### OpenCode

Run `gtmux opencode` in tmux. Open that terminal session to reply from your phone. Entries marked **External conversations** are read-only. Reply in the original client.

### Disconnect

- Run `gtmux uninstall hooks --agent codex` to stop Codex status updates. For another agent, use its name from the table.
- Run `gtmux uninstall skill` to remove the instructions.
- To disconnect a desktop plugin, remove the gtmux connection in that client.
