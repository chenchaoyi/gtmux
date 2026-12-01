# Proposal: HQ Matter Human-in-the-Loop (HITL) Tracking UX

## Why

Inspecting an open HQ matter in the workspace currently makes it hard for a human to judge status or intervene within a few seconds:

1. **Missing situation briefing & health/staleness signals**: `hqworkspace.Matter` already stores `assessment`, `updated_at`, `participants`, `responsibility`, and `user_input`, yet matter detail headers only display a plain state label (e.g., `Following` / `跟进中`). A matter with 7 days of silence and 0 live sessions looks identical to one with an active worker updated 2 minutes ago.
2. **Timeline noise & undifferentiated historical decisions**: Timeline entries lead with dense machine-audit tokens (`UserPromptSubmit...`, `SID...`, `relay:...`), and previously withdrawn or answered decision requests remain visually indistinguishable from active prompts or ordinary updates.
3. **Hidden intervention controls**: When `state == "open"`, there is no visible Human-in-the-Loop action bar — `Mark completed` and `Close matter` are buried in the top-right `...` menu, and there is no direct one-click way to ask HQ for a fresh plain-language status briefing or focus guidance input.

## What Changes

1. **Go Core Deterministic HITL Projection & Timeline Metadata (`internal/hqworkspace`, `internal/app`)**:
   - Add additive `briefing` (`MatterBriefing`) to `MatterProjection` (WireSchema stays 1): deterministically computes `health` (`active | quiet | stale | needs-input | held | terminal`), `stale`, `last_activity_at` (without fabricating clocks), `idle_seconds`, exact live execution session counts (`active_session_count`, `working_session_count`, `waiting_session_count`, `live_sessions_known`), `human_action_needed`, `summary` / `summary_kind` / `summary_at`, and `next_step`.
   - Add additive per-message decision lifecycle metadata (`decision_status`: `active | answered | withdrawn | superseded`, `resolved_by`, `resolved_at`) computed deterministically from the full workspace store.
2. **Human-Oriented HQ Playbook (`internal/hq/playbook/{en,zh}/`, `internal/hq/hq.go`)**:
   - Bump `hqPlaybookVersion` from 70 to 71 with updated fingerprint.
   - Teach HQ to structure `assessment` and human-facing matter `report` bodies in plain HITL order: **Goal & verdict -> Current progress & blockers -> Whether user action is needed**, keeping internal audit IDs (`UserPromptSubmit`, `SID`, `relay:...`, `events:...`) in trailing reference lines or structured metadata rather than flooding the opening sentence.
3. **Top Situation Briefing Card + Explicit HITL Action Bar + Denoised Timeline across macOS, Mobile, and Web**:
   - **macOS (`HQWorkspaceView`)**: Show the structured Situation Briefing Card above the conversation, an explicit HITL Action Bar (`Check latest status`, `Add guidance`, confirmed `Mark completed` / `Close matter`, or `Continue following` when terminal), preserve the top highlighted `HQHumanInputCard` for unanswered `user_input`, and de-emphasize withdrawn/answered/superseded decision messages in the timeline with explicit badges and collapse-by-default presentation.
   - **Phone & iPad (`HQMatterSheet`, `hqWorkspaceModel`, `api/hqWorkspace.ts`)**: Consume additive `projection.briefing` and `decision_status` to render the same Situation Briefing Card, read-only HITL Action Bar (prefilling the HQ console without introducing HTTP write endpoints), and denoised historical decision timeline.
   - **Web (`internal/server/web/hq-matter.js`, `app.js`, `style.css`, `index.html`)**: Add an owner-only read-only HQ Matters & Matter Detail dialog over existing `GET /api/hq/workspace` (never exposed to guests) rendering the same Situation Briefing Card, read-only HITL prefill actions, pending `user_input` card, and denoised historical decisions.

## Surfaces

- **Terminal (`cmd/gtmux`, `internal/`)**: `gtmux hq workspace show <matter> --json` and `list --overview --json` emit additive `projection.briefing` and message `decision_status` / `resolved_by` / `resolved_at` fields under WireSchema 1. `gtmux hq` seeds playbook v71. Remote attach is unaffected.
- **Menu bar (`macapp/`)**: `HQWorkspaceView` renders the Situation Briefing Card, explicit HITL Action Bar (one-click scoped status-check send without overwriting user draft, composer focus for guidance, confirmed mark-completed/close/reopen), preserved highlighted `HQHumanInputCard`, and denoised historical decision bubbles.
- **Phone (`mobileapp/` compact)**: `HQMatterSheet` renders the same Situation Briefing Card, read-only HITL Action Bar (prefilling HQ console for status check, guidance, or confirmed closure instructions; no new HTTP mutation route), highlighted `HQHumanInputCard`, and denoised historical decisions.
- **iPad (`mobileapp/` regular)**: Shares the exact `HQMatterSheet` and `hqWorkspaceModel` implementation with Phone, presenting the same Situation Briefing Card, HITL actions, and denoised timeline in its pageSheet layout.
- **Web (`internal/server/web/`)**: Adds an owner-only (`SHARE.all`), read-only HQ Matters & Matter Detail dialog (`hq-matter.js`) over existing `GET /api/hq/workspace`, matching macOS/Mobile briefing health signals, pending decision card, prefill-only HITL actions, and denoised timeline. Guests remain blocked (403) and see no HQ Matters entry.

## Impact

- Backward-compatible additive JSON fields only (WireSchema remains 1; Storage Schema remains 3).
- No new HTTP mutation endpoints; `GET /api/hq/workspace` remains strictly owner-only and read-only.
- No modification to `mobileapp/release-notes/` or version stamps during the concurrent `v1.0.220` release window.
