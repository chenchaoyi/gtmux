# HQ decisions and calibration

**English** · [中文](hq-supervisor.zh.md) · [User guide](../guides/hq-supervisor.md)

## Three concepts: Decisions, Situation Board, and Knowledge & HQ Calibration

Across the terminal, macOS Workspace, Web, iPhone, and iPad, HQ organizes everything into three clean views so you never have to chase internal logs or competing queues ([design details](UNIFIED-DECISIONS-AND-CALIBRATION.md)):

1. **Decisions (`Blocking` + `HQ Suggestions`)**: one inbox ordered strictly by urgency.
   - **Blocking** items—waiting agent prompts and escalations that stop work until you answer—always appear at the top.
   - **HQ Suggestions**—non-blocking proactive proposals ranked by impact—sit immediately below. Each card offers one-tap **Approve**, **Defer**, **Dismiss** (with an optional short reason inline), or **Always allow** (for reversible L1/L2 actions).
2. **Situation Board**: the global fleet snapshot (live sessions, active matters, host resources, handoff log) with a compact Decisions count rather than a duplicate inbox.
3. **Knowledge & HQ Calibration**: long-lived rules in the **Knowledge Base**, paired with an **HQ Calibration** sub-view where you steer how proactive HQ should be:
   - **Inspect the scorecard**: view HQ's 30-day acceptance rate, omissions, and per-category status (`neglect`, `momentum`, `hygiene`, `autonomy_upgrade`, plus any custom category).
   - **Override category proactivity**: switch any category between **Auto** (SilentEvo dual-window harm-weighted calibration), **Active** (keep reminding even if past acceptance dipped), and **Quiet** (suppress suggestions in that category).
   - **Report a missed alert (`Omission`)**: log something HQ should have caught (`--harm low|medium|high`) so an auto-throttled category recovers immediately and avoids premature L3 automation.
   - **Save recurring feedback to KB**: turn a dismissal reason or omission in Recent Feedback into a lasting Knowledge Base preference in one tap.

From the terminal, the same controls are available under `gtmux hq calibration`:

```sh
gtmux hq calibration status
gtmux hq calibration override --about hygiene --mode quiet --reason "No weekend cleanup nudges"
gtmux hq calibration omission --what "Missed disk >95% alert" --about hygiene --harm high
```

## Proactive HQ: schedules, proposals, dynamic highlights & calibration

Beyond reactive wakes, HQ operates as a calibrated proactive chief of staff ([design authority](PROACTIVE-HQ.md) · [unified decisions & calibration](UNIFIED-DECISIONS-AND-CALIBRATION.md)):

- **Machine-enforced schedules & off-pane probes**: Configure `hqSchedule` (`quietStart`,
  `quietEnd`, `morningBrief`, `eodBrief`, `weekendQuiet`) and `hqProactive` (`gitWatch`
  default on, `prWatch` opt-in) in `~/.config/gtmux/config.json` ([reference](../cli.md#hqschedule-quiet-hours-and-briefing-slots)).
- **Unified Decisions & HQ Suggestions (`gtmux hq proposals`)**: Blocking `Needs Input` items
  always render above non-blocking HQ Suggestions across CLI, macOS, Phone, iPad, and Web.
  Suggestions carry preventable harm tiers (`--harm low|medium|high`); high-impact items rank
  first with a calm `High impact` badge, and 1-tap **Approve / Defer / Dismiss (optional short
  reason) / Always allow (reversible L1/L2 only)** actions feed directly into `advice.jsonl`
  and KB `kind: preference`. Expired suggestions and standalone advices older than 7 days
  auto-expire to `moot`.
- **HQ-synthesized dynamic pushes (`gtmux hq notify`)**: Sends concise 1–2 sentence
  summaries (`hq-highlight`) gated by quiet hours, `deep_focus` detection, Value-of-Information
  active-focus skip (`<60s` idle on the target pane), hourly rate caps with final-slot
  reservation against `low`-harm chatter, and 2h deduplication.
- **L0–L4 autonomy & Yield-to-Commander**: Autonomous reversible L2 actions (`gtmux send --l2`,
  `gtmux reap --l2`) run a live pre-flight check (`EnforceCommanderYield`) against newer user
  instructions, busy panes, drafts, active focus, and repo/branch action leases—aborting with
  `gtmux:audit:yielded` instead of competing with you.
- **Self-calibration, user overrides & omission audit (`gtmux hq calibration` / `gtmux advice`)**:
  Tracks per-category acceptance with harm weights, a 7-day vs. long-window Dual-Window Hold
  Gate (`[hold:<reason>]`), explicit L2→L3 graduation readiness (`[L3-ready]`), bounded daily
  silent `spot-check:` / `passive-omission:` hints on due self-checks, persistent user category
  overrides (`auto` / `normal` / `quiet`), and verified omission recovery
  (`gtmux hq calibration omission` / `gtmux advice --omission ... --harm high` → `[recovered]`).
