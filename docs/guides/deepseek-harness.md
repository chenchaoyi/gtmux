---
title: Read and reply to DeepSeek Harness conversations
description: Open saved Web conversations or start a terminal session you can reply to from your phone.
order: 8
category: agents
---

**English** · [中文](deepseek-harness.zh.md)

**Just reading?** Open **External conversations** in the menu bar, phone app, iPad app or browser. Choose DeepSeek Harness to read Web conversations saved on the host. To continue one, return to the original client.

**Want to reply from your phone?** Start a terminal session on the host, then open the app on your [paired phone](phone-and-web.md).

## Start a session you can reply to

1. Install the DeepSeek Harness CLI and the community terminal client dst. Open dst once to finish setup.
2. Run `gtmux install hooks --agent dsh` on the host.
3. Run `gtmux spawn --agent dsh`. If you’re already in tmux, you can also run `dst --backend dsh`.
4. On your phone, open the new DeepSeek Harness session. Send a message and check that it appears in the same conversation on the host.

When the terminal closes, the saved conversation may reappear under **External conversations** for reading only.

## If you can’t send a message

- **Only a read-only entry appears.** Make sure dst is using DeepSeek Harness and the conversation is open. Run `gtmux doctor` in another terminal to check the connection and input permissions.
- **The message was refused.** Save your draft on the host, close any menus or expanded editor, and return to the input field. Widen the terminal if it’s narrow.
- **Delivery is unclear.** Check the original conversation before sending again. A delivery receipt means the message is queued for the assistant.

## Get live status updates for Web conversations

To see when Web conversations start working or need input, use the full `dsh web --patch …` command printed by the installer the next time you start Web. Skip this step if you only want history.

See [setup for other agents](agent-integrations.md) or run `gtmux uninstall hooks --agent dsh` to disconnect.
