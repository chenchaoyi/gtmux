# Design: Responsive Dual-Pane macOS Command Deck

## Architecture & Module Decomposition

Keep `CommandPalette.swift` focused on state model, keyboard routing, controller lifecycle, and main layout by splitting distinct responsibilities into cohesive Swift files under `macapp/Sources/GtmuxBar/`:

1. **`PalettePinyinSearch.swift`**: Pure, allocation-light Chinese Pinyin helper using `CFStringTransform(.toLatin)` + `.stripCombiningMarks` with a bounded static cache so repeated search keystrokes stay sub-millisecond. Produces both normalized full pinyin (`richanggengxin`) and initials (`rcgx`), integrated into `AgentStore.searchScore` / `PaletteModel` search matching for agents, HQ matters/proposals, and commands.
2. **`PaletteContextStore.swift`**: `@MainActor ObservableObject` that supplies non-blocking live context for the preview pane and HQ Attention entries:
   - Fetches `GET /api/digest` via `RadarSnapshotReader.currentServeEndpoint()` (loopback HTTP, ephemeral no-proxy session, 2.5s timeout; fallback `gtmux digest --json`) and indexes `PaletteDigestRow` by `paneID` and `sessionID`.
   - Fetches `GET /api/hq/workspace` (or `HQWorkspaceClient.summary()` `--overview --stored` fallback) with a 5-second throttle so opening `⌘⌥G` repeatedly renders immediately from cache without spawning blocking subprocesses.
   - Exposes `actOnProposal(id:action:)` wired to `POST /api/hq/proposals/act` (or `HQWorkspaceClient.actOnProposal` fallback) and refreshes the cached HQ snapshot immediately.
3. **`PalettePreviewView.swift`**: Right-hand preview column rendered in dual-pane mode:
   - **Agent entry**: Header (agent badge, title, status badge, elapsed duration, pane ID), metadata strip (project/branch, context % bar, memory/CPU, `in_mode` warning), `Goal`, `Last`, `Ask` sections from `PaletteDigestRow`, `WaitingReplyView` (`1–9` direct reply buttons when waiting), and `⌘R` inline quick-reply text field for tmux panes.
   - **HQ Blocking matter entry**: Header (Blocking badge, title, state, age), prompt question, `Why` & `Impact` blocks, choices chips, linked execution panes (with `⌘⏎` jump hint), and primary `⏎ Open in HQ Workspace` action.
   - **HQ Proposal entry**: Header (Suggestion badge, category/urgency, title), rationale/impact summary, linked pane if any, and keyboard action bar (`⌘Y` Accept · `⌘D` Dismiss · `⏎` Discuss in HQ).
   - **Command entry**: Icon, full description, shortcut keycap, and `⏎ Run` hint.
4. **`CommandPalette.swift`**:
   - **`PaletteLayout`**: Screen-relative geometry matching `PanelMetrics` philosophy:
     - `canShowDualPane(visibleFrameWidth:)`: true when `visibleFrameWidth >= 960`.
     - `panelWidth(visibleFrameWidth:dualPanePreferred:)`:
       - Dual-pane: `clamp(round(width * 0.62), min: 820, max: 1120)` capped at `width - 32`.
       - Single-pane: `clamp(round(width * 0.50), min: 560, max: 720)` capped at `width - 32`.
     - `listColumnWidth(panelWidth:)`: `clamp(round(panelWidth * 0.52), min: 410, max: 560)`.
     - `bodyHeight(content:chrome:visibleScreenHeight:dualPane:hasEntries:)`:
       - `topInset = max(24, round(visibleHeight * 0.08))`
       - `maxPanelHeight = min(round(visibleHeight * 0.78), 840)` clamped to `max(360, visibleHeight - topInset - 24)`.
       - `bodyCap = max(220, maxPanelHeight - chrome)`.
       - When `dualPane && hasEntries`, floor at `min(bodyCap, max(360, round(visibleHeight * 0.44)))` so preview never collapses to a sliver on 1-match searches; otherwise grow smoothly with content up to `bodyCap`.
     - Keeps legacy `listHeight(content:visibleScreenHeight:)` helper delegating cleanly for backwards compatibility.
   - **`PaletteScope`**: `.all`, `.attention`, `.working`, `.hq`. Cycled via `Tab` / `⇧Tab`, or implicitly overridden by query prefixes (`!` → attention, `?` → HQ, `>` → commands).
   - **`PaletteEntry`**: `.agent(Agent)`, `.hqMatter(HQMatter, HQOverviewPreview?)`, `.hqProposal(HQProposal)`, `.command(PaletteCommand)`.
   - **Menubar-aligned visual ordering**:
     1. `HQ` (supervisor agent)
     2. `HQ Attention` (Blocking `humanInput` matters in overview order, followed by active `Proposals` — hidden when empty)
     3. `Needs you` (`.waiting`)
     4. `Errored` (`.idle`, `errored: true`)
     5. `Needs review` (`.idle`, `needsReview: true`)
     6. `Working` (`.working`)
     7. `Idle` (`.idle`, normal — collapses tail beyond top 3 when `totalAgents > 10 && query.isEmpty && scope == .all && !idleExpanded`)
     8. `Watched`
     9. `Elsewhere` (non-desktop native, matching `MenuView.swift`!)
     10. `External sessions` (desktop native)
     11. `Quick actions` (commands)
   - **Smart initial focus (`selectSmartInitial()`)**: On `reset()` (when `query.isEmpty && scope == .all`), pick first matching entry by urgency priority:
     `waiting agent` → `HQ blocking matter` → `errored agent` → `needsReview agent` → `HQ proposal` → `working agent` → `HQ supervisor` → `index 0`.
   - **MRU Last Session (`⌘L`)**: Controller maintains a lightweight MRU ring of jumped agent IDs (`[current, previous]`); pressing `⌘L` immediately jumps to the previous still-present agent (or second-most-recent if the current selection matches the latest).
   - **Keyboard router (`CommandPaletteKeyRouter`)**: Pure, IME-safe routing adding:
     - `Tab` / `⇧Tab` → `.cycleScope(1 / -1)`
     - `⌥↑` / `⌥↓` → `.moveSection(-1 / 1)`
     - `⌘\` → `.togglePreview`
     - `⌘U` / `⌘⇧U` → `.toggleReviewFlag` / `.clearAllReviewFlags`
     - `⌘Y` / `⌘D` → `.acceptProposal` / `.dismissProposal`
     - `⌘R` → `.toggleQuickReply`
     - `⌘L` → `.jumpLastSession`
     - When inline quick-reply field is active: `Escape` exits quick-reply back to search (without closing panel), `Return` submits the quick reply, and navigation/digit shortcuts pass through to the text input cleanly.

## UI Craft Conformance (`docs/design/UI-CRAFT.md`)

- 4px spacing rhythm across header, scope strip, split divider, preview cards, and bottom shortcut bar.
- Symmetric vertical padding on every divider-bounded bar (`search`, `scopeBar`, `bottomBar`).
- Vector SF Symbols (`>= 12–16pt`) for all disclosure chevrons, status icons, and controls — zero Unicode triangles (`▸`/`▾`).
- Interactive rows maintain comfortable height (`>= 44pt`) with explicit hover, selected, and focus states in both dark and light themes.
- Strict top-edge anchoring (`PaletteLayout.anchoredFrame`) when content or preview toggles resize the panel so the search box never shifts vertically.
