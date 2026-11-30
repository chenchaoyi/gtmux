---
title: DeepSeek Harness conversations
description: Read Web histories and manage verified DeepSeek Harness terminal sessions.
order: 8
category: agents
---

**English** · [中文](deepseek-harness.zh.md)

gtmux reads saved DeepSeek Harness Web conversations and manages verified terminal sessions through dst. Both appear as DeepSeek Harness. For other agents, see the [integration guide](agent-integrations.md).

## Web histories

gtmux discovers saved root conversations under `$DSH_HOME/sessions` (default
`~/.dsh/sessions`). External conversations are read-only on the menu bar, phone,
iPad and Web. Explicit CLI reads need no plugin, credentials, model request or
session writer lease:

```sh
gtmux transcript <session_id> --json
```

Discovery supports DSH 0.2.0-rc.2 v4 JSONL and concatenated checksummed Zstandard
frames. Partial appends wait; unknown generations, ambiguous IDs and corrupt
sources are refused. Public text and tool steps are readable; private reasoning,
raw tool results, injected instructions and replacement/replay copies are excluded.
Detection alone does not enable HQ follow, notifications or learning. Use the
existing `gtmux follow <session_id> …` controls for one external conversation.
Web histories cannot receive input, be adopted, or be relaunched by gtmux.

## Native bridge and terminal setup

No separate gtmux npm package is needed. gtmux bundles bridge scripts; DSH supplies
its own Cordis runtime. Install the official DSH CLI and the community dst client
separately and complete dst's first profile initialization, then run:

```sh
gtmux install hooks --agent dsh
# --agent auto and the regular installer also detect dsh/dst.
dst --backend dsh
gtmux doctor
```

The installer writes its owned modules, native component manifest and overlays
under `$DSH_HOME/gtmux`. When a dst profile already exists, it adds a marked block
to `profiles/dsh-tui/cordis.patch.yml`, preserving other text and custom tags and
saving a content-addressed backup. Uninstall removes only that block and gtmux's
owned files. It refuses linked/ambiguous configuration and foreign artifacts.
Nonempty flow-style root arrays require conversion to a block sequence. No
third-party client is installed or upgraded automatically, and no process is restarted.

For native **Web lifecycle events**, deliberately select the separately printed
`dsh web --patch '…/gtmux/gtmux.cordis.yml'` on your next Web launch. Reading saved
history does not need it. The bridge uses DSH's own `session/event` and
`user-questions/request`; it does not use Codex compatibility hooks, answer questions
or approve permissions. Doctor distinguishes installation from live terminal
attachment and input permission; it cannot prove a running Web loaded the overlay.

## Managed terminal conversations

The terminal adapter targets dst 0.16.1's DSH backend. A fresh native bridge must
agree with the exact DSH home/session, process ancestry, tmux server and current
foreground selection before the core presents a managed DeepSeek Harness pane.
Background mounts, another dst backend, stale records and ambiguous bindings do
not authorize input. The same conversation is suppressed from external history
rows while managed. Mac, phone, iPad, Web and CLI use the same core data and icon.

Use ordinary pane capture/focus/chat/send workflows. `gtmux spawn --agent dsh`
launches the declared client directly in its chat workspace, skipping the landing
screen; a native live root can be recognized before its first history file. Verified terminal resume records relaunch that same
home/client. Select the model in dst: this adapter refuses generic `--model` and
one-shot spawn. Submitted text travels through a session-targeted native command,
with a private one-use request and an acceptance receipt from the actual receiving
agent. It protects existing drafts and refuses a switch, menu, question, Vim normal
mode or expanded editor. Narrow wrapped command tokens may also refuse. An
acceptance receipt means queued, not executed or completed. Unknown delivery
outcomes are not automatically re-enqueued. Completed retry metadata lasts 24h;
unresolved claims eventually stop new sends at the bounded spool cap.

After the terminal closes or its binding expires, saved conversation history may
appear among read-only external conversations. That label describes the absence
of a current managed pane; it does not prove that the conversation began in Web.
Recorded HQ or agent deliveries keep their sender when the retained journal can
join the exact home, session and native message sequence to a successful delivery.
Repeated text alone is insufficient. Missing, expired or ambiguous evidence stays
unattributed, and reading historical sender evidence never restores input rights.

## HQ public-message review

The reconciler incrementally recovers committed public user and assistant messages
for verified foreground intervals; it does not enroll older Web/background activity.
`ConversationMessage` events carry stable identity and a short public summary.
For full public text, use bounded pages:

```sh
gtmux transcript <session_id> --messages --after-seq -1 --limit 100 --json
# After judging the returned messages, explicitly declare review of that page:
gtmux transcript <session_id> --messages --after-seq -1 --limit 100 --review-through <last_message_seq> --json
```

Continue from `reviewed_through`; `has_more` means another page remains. Reading
messages, consuming the HQ event stream, notifications and input receipts never
mark a message reviewed. Review is observation, not a pre-execution approval gate.
Source failures/replacement/truncation produce `ConversationGap`; replacement resets
review coverage. Reconcile missing history rather than claiming complete coverage.
Only text messages are in this page view; tool/permission interactions remain in
the original client. Local DSH v4 session token metering reads root-session settlements directly from saved artifacts, and optional DeepSeek Account wallet balances use the native Cordis account service when the bridge is loaded (API-key and custom-provider balances remain unsupported); see [DSH usage and account coverage](agent-integrations.md#dsh-usage-and-account-coverage).

## Native terminal status during repaint

A verified lifecycle-aware terminal adapter uses a separate native event snapshot,
bound to its current harness, data home, session, pane and client incarnation.
Start, question, resume and end hooks determine the phase; frame/CPU changes and
generic active/finished caches cannot override it. In particular, a finished-time
cache may have been inferred by radar and is not proof of a native completion.

A later explicit turn boundary in the exact DSH durable history can recover a
missed hook. Default history state, unrelated sessions and older boundaries cannot.
The reader uses the existing incremental DSH catalog, not the global event journal.
Without either source the row stays neutral (`running`), with no invented completion
time. Existing sessions need a natural hook or explicit history boundary; there is
no guessed backfill or extra plugin to install. A native question remains waiting
through repaint until a native resume/end or later explicit turn boundary settles it.
The adapter declares this capability; replacing the community client keeps `dsh`
as the harness identity. Other integrations retain their existing documented fallbacks. A tracked goal still
blocked in the input box retains the separate undelivered-dispatch waiting guard.

## Sources and validation

The [official favicon](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.2.0-rc.2/apps/web/public/favicon.svg)
is the shared icon source. Native APIs:
[DSH sessions](https://github.com/deepseek-ai/deepseek-harness/tree/dsh-v0.2.0-rc.2/packages/core/session),
[dst v0.16.1](https://github.com/ccch1mneyyy/dsh-TUI/tree/73ff99fbed56563bf154d719effd09f9f9725349).
See the [terminal design](../design/dsh-terminal-clients.md) for trust, retention
and validation boundaries. Author fixtures, actual component admission, live TUI
queue acceptance and model execution are separate evidence; consult the delivery
report for which were established on the installed version combination.


## Restore and GUI discovery

A saved `node /…/bin/dst` or direct dst command is terminal-client liveness evidence only when paired with the existing verified DSH/home/client/session resume record and an available root conversation. An explicit other backend, saved idle shell, missing record or foreign home cannot gain a resume. This outer-command recognition never authorizes live input: current process, pane and native attachment checks stay separate. GUI discovery finds NVM installations without starting a login shell; launches include the paired Node runtime. Read-only Web history remains outside terminal restoration.

Update/startup maintenance refreshes an already installed gtmux-owned bridge, without changing profiles or restarting clients. Missing optional clients and no current terminal connection are informational. See [environment checks](../design/post-update-environment-check.md).
