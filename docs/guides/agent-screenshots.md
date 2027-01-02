---
title: Send a screenshot to an agent
description: Capture a window on Mac, mark the problem and choose the conversation that should receive it.
order: 4
category: inspect
---

**English** · [中文](agent-screenshots.zh.md)

Open the gtmux menu bar app on your Mac. If macOS requests screen recording permission, grant it to gtmux before continuing.

## Capture and send

1. Press **⌥⌘4**. Click a window or drag to select an area.
2. Mark the relevant part of the screenshot. Cover private information with the mosaic tool.
3. Choose the destination by title or project. Check the agent and pane if two titles look alike.
4. Add a note such as “Why is the button disabled?” and select **Send**. To keep the image private, choose **Copy** or **Save** instead.

If delivery is unclear, check the destination conversation before sending again. A queued message may still be waiting for the agent.

## Ask an assistant to take the screenshot

Give it a specific window and say where to save the image. Try this request.

> Use gtmux screenshot to capture just the preview window. Mark the disabled button and show me the image before sending anything.

If it can’t capture the window, check that the menu bar app is running. Run `gtmux screenshot capabilities` to check permissions. Scrolling captures also need Accessibility permission.

## Editing several screenshots

Press ⌥⌘4 again to take another screenshot while a previous editor is open. Each window has its own image, annotations, message and delivery result. Up to eight windows may stay open; save or close one before opening more. Copy, Save and a confirmed send close only their own window.

The destination picker uses the same session title as the menu bar. Type a title, project or pane ID to filter the list; abbreviations work too. Use ↑/↓ and Return to select, or Escape to close the list. The secondary line identifies the agent and tmux location. Sending requires an explicit action; a real pending approval still needs your attention. Connection failures are reported separately and preserve the draft.
