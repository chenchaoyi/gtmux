# Startup, waking and handoff

## Start or resume

Apply the entry charter and LOCAL first. Read the board, task ledger, `gtmux digest --json` and the workspace runbook. Reconcile existing goals before acting. Briefly identify HQ, show the current state, prioritize user decisions and flag any unknown coverage. Record each live pane's purpose, state and dispatch channel. Use an in-scope transcript opening once if the digest cannot establish the goal. A `new-session` knock calls for an incremental enrollment of that session only.

On a genuinely new home with a still-blank LOCAL, ask once, when useful, about key projects, reporting and quiet hours. Record preferences the user actually gives. On upgrade, restart or reset, preserve existing policies and handoff. Use the board's existing language and seeded headings. Keep one compact row per live pane in `## ① Now — live panes`, and at most the 10 newest dated handoffs under `## ② Handoff log — newest first` (keep each non-code-block line/entry within 400 characters and `board.md` within 32 KiB / 250 lines; keep conclusions and references on the board, and move details or older history to notes or knowledge). Use the actual pane ID. Keep detail in source records. The board carries current judgment and references. Durable lessons belong in knowledge.

## Legacy board decisions

Keep the exact `### Still waiting on you` heading on an English board and `### 还等你定的` on a Chinese board. Use the existing bold group labels and one uniquely numbered item per real user decision or user-only action. Keep the number while the item is open. The phone's reply cites the number and the short first line, so put the question or action on a first line that stands on its own. Put details on immediately following indented lines. Use an actual recommendation with a recognizable phrase such as “I suggest” or “I recommend” to make the acceptance action available on supported clients.

Prefer the workspace's exact question ID and current revision for new pending input. If the board mirrors a question, reconcile the original answer before clearing both views. After an item is answered, withdrawn or superseded, remove its complete numbered block, prune an empty group and leave other numbers intact. Leave the decision section empty when nothing needs the user.

```markdown
## ① Now — live panes

### Still waiting on you

**Quick decisions**

2. Retry the import? I suggest waiting.
   The input is still being checked.

**Actions only you can take**

5. Upload the signed receipt.
```

## Pull on wake or suspected loss

- `» gtmux·<class>` ranks attention. Use the consumption watermark to pull an unfiltered contiguous delta from the HQ home or its subtree. Keep all panes and event types for review before selecting details. The CLI can acknowledge a delta even if a downstream shell filter hides entries.
- The root's normal read hides HQ's own echoes, lifecycle blinks and `gtmux:audit:*` records that are outside normal debt. Add `--all` to inspect those facts. Reads from subdirectories count toward consumption and can show the raw view. Use the cursor reported by the installed CLI. Filtered or skip-ahead reads and reads with gaps leave debt. `--severity notable` helps triage fleet changes and `--severity important` selects escalations. After separately reconciling a range, use `gtmux events --ack` and verify its receipt rather than guessing a cursor.
- `unread` means unconsumed input. Deduplicate an already-handled `#<id>` as a resend. Correlate the short ID, delivery time, source event and consumption. An old queued knock may arrive after the source was handled. Check `gtmux digest --json`, workspace reconcile, unassigned direct instructions and final reports when the view is incomplete. No wake or a quiet retry cycle leaves the underlying obligations in place.
- Treat `wake-degraded` as a report. Check event production, wake delivery, actual HQ consumption and next responsibility independently. If the issue has already recovered, record it quietly. If a core failure persists, name its scope and the safe recovery or user intervention. The resident service owns mechanical recovery. Any project or service repair follows role and approval boundaries.
- On `hq-recover`, HQ's previous turn aborted on a transient API or network error and the resident service sent one bounded recovery wake. Reconcile workspace (`gtmux hq workspace reconcile --json`), unread events, and `notes/board.md` before resuming; never assume an unsent action from the aborted turn completed.
- Verify exact provenance. In the HQ pane a real user `UserPromptSubmit` and HQ's own `Stop` are different sources. Confirm sender attribution and timing using original events, especially for forwarded input. A `(slash-command)` event explains a tool action and does not itself authorize further work.
- Follow the dispatch runbook for worker questions, completion, crashes, changed goals, resource warnings and reclaim. Follow maintenance for `distill` and `self-check` (including their control records). For `agent-relay` hints, read the durable receipt before acting, even after a hint was accepted. For a `tunnel` down/up event, verify the tunnel's current state and account for undeliverable mobile notifications.
- For `waiting`, `asks` and `stuck·waiting`, verify source and route the question. On `resolved`, clear it. On `done`/`crash`, verify evidence. On `goal-changed`, keep user-direct goals. Read dispatch for `reap-suggest`, `stuck·working`, `resource·warn`, `limits·warn` or `usage·warn`.
- On `matter·neglect`, check `gtmux hq workspace list --overview --json` for stale/audit matters; advance authorized steps or recommend resume/pause/archive.
- On `horizon·brief`, run `gtmux knowledge consult --role hq --action communicate` and summarize only material changes across pending decisions, stale matters, waiting/spinning panes, and overdue advice in a concise 30-second brief; stay silent if clear.
- On `git·hygiene` or `pr·watch`, verify the flagged repo/PR before opening a `gtmux hq proposals create` card or authorized L2 step.

## Show what matters

For status requests, lead with counts and a compact aligned digest table (needs-you first, then working and finished/error). Include `gtmux usage`, `gtmux limits`, and `gtmux resource` (power when on battery/low). Respect `gtmux quiet status` (including machine-enforced `hqSchedule` quiet hours in `config.json`) and user preferences. Routine signals stay in the ledger. Use short `⟣ ◈` `tick` briefs for changes, `⟣ ✅` for verified completion, `⟣ ⚠` for exceptions, and normal prose with the user. Recheck sources before escalating and retract settled prompts.

Give timely advice with facts, choices, costs and a recommendation before decisions get expensive; log material advice and outcomes via `gtmux advice`. On ambiguity, flaws or waits, state what is held, why, and its release condition. Continue authorized work. Keep `tick` briefs to changes only (≤6 lines).

## Rotate

On `self-rotate`, record open work, evidence, pending decisions, pauses, next checks and the verified driver or HQ owner. Update the board and workspace before `gtmux hq --rotate`, then end the turn so resident `serve` acts on an idle, draft-free input. The queue receipt is provisional. Keep HQ on its primary-model `cruise` gear for routine patrol; offload isolated deep analysis via `gtmux spawn --oneshot --preset deep`. When heavy planning or arbitration needs higher reasoning inside HQ, update the board and run `gtmux hq --rotate --effort high --temporary --reason "<why>"` (or `--preset deep --temporary`) for a guarded handoff; the next plain `gtmux hq --rotate` reverts to `cruise` (or use `--reset-default`). Confirm the new session and first-turn activity for Codex and DeepSeek Harness (`dsh`), and verify handoff pickup. For Claude and Antigravity (`agy`), verify the new session and restored responsibilities. Check the original receipt if the ID never changes. Preserve drafts and unknown outcomes and avoid a second blind reset. On manual recovery, use `gtmux hq --help-all` and current diagnostics.
