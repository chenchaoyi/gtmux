# Delta Specification: hq-workspace

## MODIFIED Requirements

### Requirement: Matter headers identify conversations without repeating replies
Matter headers SHALL show linked conversation names, agent, current pane/location and status when an exact current identity is available. Saved pane locators SHALL be labelled historical when no current identity matches, and SHALL NOT inherit another occupant's status. Above the timeline, matter detail SHALL show a structured Situation Briefing Card with the assessment, deterministic health/staleness, active session count, next step and human-action flag without repeating the full conversation.

#### Scenario: A linked worker exits and its pane is reused
- **WHEN** no current candidate matches the full linked conversation identity
- **THEN** its saved pane is shown as a last-known pane and its source remains readable
- **AND** another conversation occupying that pane does not supply the status or title

#### Scenario: An open matter has been silent with no active sessions
- **WHEN** an open matter has no active execution sessions and its last verified activity is at least 24 hours old without a valid hold
- **THEN** the core projection marks `briefing.health` as `stale`, `briefing.stale` as true, and `briefing.human_action_needed` as true
- **AND** matter detail surfaces highlight the staleness signal alongside the current assessment in the Situation Briefing Card without inventing clocks

#### Scenario: An open matter has an active working session
- **WHEN** an open matter has at least one exact matching live execution session in `working` status and recent activity
- **THEN** the core projection marks `briefing.health` as `active`, `briefing.stale` as false, and reports the exact `working_session_count` and `last_activity_at`
- **AND** matter detail surfaces display the active health summary without raising a false staleness warning

## ADDED Requirements

### Requirement: Matter detail exposes an explicit Human-in-the-Loop action bar
Matter detail surfaces SHALL place contextual HITL actions directly below the Situation Briefing Card. Active matters SHALL expose status-check, guidance, completion and closure actions; terminal matters SHALL expose reopening. Completion and closure SHALL require confirmation naming the matter. Unanswered `user_input` requests SHALL keep a top decision card. Local status checks SHALL preserve unsent drafts; remote clients SHALL prefill HQ input without HTTP writes.

#### Scenario: One-click status check preserves an unsent draft on macOS
- **WHEN** the user clicks Check latest status on an open matter while an unrelated unsent draft is in the composer
- **THEN** a scoped status-check instruction is durably submitted to HQ for that matter with its own message ID
- **AND** the user's unsent composer draft remains intact

#### Scenario: Mark completed and Close matter require confirmation
- **WHEN** the user activates Mark completed or Close matter from the HITL action bar
- **THEN** a confirmation dialog naming the matter is presented before applying the state change or prefilling a closure instruction
- **AND** cancelling the confirmation leaves the matter state unchanged

#### Scenario: Add guidance focuses the composer without overwriting text
- **WHEN** the user activates Add guidance on an open matter
- **THEN** the composer is focused for that matter on macOS (or the HQ composer is prefilled with matter context on Mobile/Web)
- **AND** existing edited draft text is not silently overwritten

### Requirement: Historical decision requests are explicitly tagged and visually de-emphasized
The core workspace detail projection SHALL classify each HQ decision message as `active`, `answered`, `withdrawn`, or `superseded` from the full workspace store, recording `resolved_by` and `resolved_at` when known. Timeline views on macOS, Mobile and Web SHALL badge non-active decision messages, visually de-emphasize them, and collapse old choice bodies by default with an expand toggle while preserving stored text and copyability.

#### Scenario: A decision request was withdrawn by HQ via ClearInput
- **WHEN** an HQ `decision` message is later cleared by an HQ `progress` message referencing it via `reply_to` with no user answer
- **THEN** the detail projection annotates the decision message with `decision_status: "withdrawn"` and the clearing message's ID and timestamp
- **AND** macOS, Mobile, and Web timelines render the message with a Withdrawn badge, muted styling, and collapsed default view without deleting its original text

#### Scenario: A decision request was answered by the user
- **WHEN** a non-cancelled user message references the decision message via `reply_to`
- **THEN** the detail projection annotates the decision message with `decision_status: "answered"` and the user reply's ID and timestamp
- **AND** timeline views badge it as Answered and keep it distinct from an active unanswered request

### Requirement: HQ playbook mandates human-readable assessments and reports
The versioned HQ playbook (`en` and `zh`) SHALL instruct HQ to structure matter `assessment` and human-facing `report` bodies in plain HITL order: goal/verdict first, current progress and blockers second, and whether user action is needed third. Internal audit identifiers SHALL go in structured citation fields or a compact trailing reference line rather than opening sentences, and `hqPlaybookVersion` with its fingerprint SHALL be bumped.

#### Scenario: Fresh or upgraded HQ home receives HITL reporting rules
- **WHEN** `gtmux hq` seeds or upgrades an HQ home
- **THEN** both English and Chinese `workspace.md` runbooks teach the HITL briefing structure and trailing reference placement under the bumped `hqPlaybookVersion`

### Requirement: Web exposes an owner-only read-only HQ matter detail view
When the Web caller holds owner or full-paired scope (`SHARE.all`), the Web interface SHALL expose an HQ Matters view consuming existing `GET /api/hq/workspace` and `GET /api/hq/workspace?matter=ID` endpoints to render the Situation Briefing Card, pending human request, read-only HITL prefill actions, and denoised timeline. Guest share links SHALL NOT render the HQ Matters entry or access workspace data.

#### Scenario: Owner opens HQ matter detail on Web while guest stays excluded
- **WHEN** an owner-scope Web session opens an HQ matter from the HQ section
- **THEN** the dialog renders the briefing health signals, assessment summary, HITL prefill actions, and denoised timeline from `GET /api/hq/workspace`
- **WHEN** a guest share link renders the Web interface
- **THEN** no HQ Matters entry is rendered and `/api/hq/workspace` remains forbidden (403)
