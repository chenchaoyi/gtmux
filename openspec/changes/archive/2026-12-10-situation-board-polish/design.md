# Design: Situation Board Executive Briefing & Cross-Surface Polish

## 1. Go Core Single Source of Truth (`internal/hq/boardparse.go`)

### Data Model (Additive `BoardStructured` on `/api/hq/board` & `gtmux hq --board --json`)
- **Backward compatibility**: `hqBoardResponse` keeps `exists`, `updated_at`, and `text` untouched; adds `structured *hq.BoardStructured \`json:"structured,omitempty"\``.
- **Deterministic zero-LLM parser (`hq.ParseBoard(text string, updatedAt, now int64, live *BoardLiveContext) *BoardStructured`)**:
  - **Fence-aware block/section splitting**: Parses `##` and `###` headings while skipping fenced code blocks (` ``` ` / `~~~`), handling both English (`① Now — live panes`, `Still waiting on you`, `② Handoff log`, `Standing context`) and Chinese (`① 现状 — 在跑的 pane`, `还等你定的`, `② 交接记录`, `常备边界`, `已回收窗格`) headings as well as arbitrary custom sections.
  - **Table parser**: Respects escaped pipes `\|` and inline code spans `` `...` `` so pipes inside code never corrupt columns.
  - **Pane row extraction & live correlation**:
    - Detects pane tables by header columns (`pane`, `loc`, `doing`/`在做什么`, `dispatched`/`谁派的`, `state`/`状态`, `your call`/`等你定`).
    - Separates `panes` (active/live table) from `reaped` (`已回收` / `reaped` table or rows prefixed with `已回收` / `reaped`).
    - Joins each row's primary `%N` ID against `BoardLiveContext.Panes` (populated from `radar.Gather` / live tmux panes in `serve.go` and `hq.go`) to attach `live_status`, `live_agent`, `live_role`, `live_ctx`, `live_since_sec`, `live_present`, and `category` (`attention` | `active` | `supervisor` | `idle` | `shell` | `gone`).
    - Recognizes grouped shell rows (e.g. `%2,%5,%8,...` or `shell/工具`) as `category: "shell"` so surfaces can tuck shell clutter into a clean collapsible drawer by default.
    - Computes `untracked_panes`: live non-shell agent panes present in tmux whose `%N` does not appear anywhere in `panes`, plus `drift_gone`: single-ID non-shell board rows whose `live_present == false`.
    - Extracts concise display headlines (`headline`) from dense `board_state` cells by separating the bold lead/first clause from trailing parenthetical audit refs (`events:...`, `rev ...`) while keeping the full `board_state` intact for expand-on-click.
  - **Decisions extraction (`decisions[]`)**:
    - Parses numbered items inside `Still waiting on you` / `还等你定的`, tracking bold group headers (`**Quick decisions**` / `**一句话就能定的**`), item `number`, `headline`, `detail`, `has_suggestion` (matching `"I suggest"` / `"I recommend"` / `"我建议"` / `"我推荐"`), and linked `matter_id` if present.
  - **Handoff timeline (`handoffs[]`)**:
    - Groups `### YYYY-MM-DD ...` subsections under `② Handoff log` / `② 交接记录`, assigning stable content-derived IDs (`slug(date + title)` rather than positional index), parsing bullet items into `{time, headline, body, panes}` (extracting leading `HH:MM` and `%N` references).
  - **Standing context (`standing[]`)**:
    - Extracts bold-lead bullets (`- **Label**：body` or `- **Label**: body`) under `Standing context` / `常备边界` into structured `{label, body}` cards.
  - **Freshness & Fleet KPIs**:
    - `freshness`: `updated_at`, `age_sec`, `stale` (`age_sec > 6*3600 && activeLive > 0` or `age_sec > 24*3600`), `bytes`, `lines`, `oversize` (reusing `BoardByteBudget` / `BoardLineBudget`).
    - `fleet`: `total_live`, `waiting`, `working`, `errored`, `idle`, `shell`, `decisions`, `open_proposals`, `active_matters`, `resource_tier`, `resource_summary`, `hq_verdict`, `drift_untracked`, `drift_gone`.

## 2. Cross-Surface Executive Layout (Web, Mobile, macOS)
All three visual surfaces share one coherent 5-tier hierarchy strictly aligned with `docs/design/DESIGN.md` and `docs/design/UI-CRAFT.md`:
1. **Sticky Command Header + KPI Strip**: Freshness badge (green/neutral/amber stale), Refresh, `Ask HQ to reconcile` (when stale/drifted or on demand), `Briefing | Raw` view switch, 4-tile responsive KPI grid (`Needs You`, `Active`, `Idle`, `System Health`), and search + quick filter pills (`All`, `Attention`, `Active`, `Idle`, `Handoffs`).
2. **Zone A — Needs Your Decision** (lifted top, WCAG AA attention palette): Numbered `#N` cards with headline, subtle detail, and direct inline `Accept suggestion` / `Reply` actions (no truncated `Alert.alert`).
3. **Zone B — Live Fleet Posture**: Priority-sorted structured pane cards (Attention → Active → Supervisor → Idle) with live status dot, compact `11px` `%N` pill, project/location title, live agent + `ctx%` badge, clamped task/status preview with expand for full text, and 1-tap `Open %N` jump. Shell & Reaped panes collapse into clean summary drawers by default; untracked live agent panes appear in a compact drift banner with jump buttons.
4. **Zone C — Recent Handoffs**: Chronological timeline grouped by date (latest group open by default, older groups collapsed with stable IDs and vector chevrons), bold timestamp pills (`02:52`), crisp headlines, clickable `%N` chips, and expand-on-click details.
5. **Zone D — Standing Context**: Collapsible structured policy cards (`label` + `body`) plus any unrecognized custom Markdown sections rendered cleanly below.

## 3. UI Craft & Reliability Guarantees
- **Web (`internal/server/web/`)**: Single-definition CSS in `style.css`; `max-width: 960px; margin: 0 auto` reading column; opaque sticky toolbar with symmetric 4px-scale padding; `>= 14px` SVG stroke chevrons (`uiIcon`); explicit `:hover`/`:focus-visible`/`:active` states; `minmax(min(150px, 100%), 1fr)` KPI grid; `_italic_` support + `mdRender` context wired.
- **Mobile (`mobileapp/src/`)**: Pass initial board from `HQWorkspaceView` to `BoardSheet`, add `loading`/`error`/`onRetry` states, WCAG AA light/dark red tokens, vector chevrons (zero raw `›`), search-aware filtering & auto-expand of matching pane cards and handoffs, container-width responsive layout (`onLayout`), and separate clean Board metrics vs Machine warnings on `HQResourceCards`.
- **macOS (`macapp/Sources/GtmuxBar/`)**: First-class sidebar item (`"Situation Board"` / `"态势板"`), remove `snapshot: true`, `maxWidth: 920` centered reading measure, full-row clickable pane cards with hover/focus highlights, stable IDs immune to 20s poll prepend shifts, and `~~strikethrough~~` + `<br>` rendering in `Markdown.swift`.
