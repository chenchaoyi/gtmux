## ADDED Requirements

### Requirement: DeepSeek Harness HQ launch and workspace integration
`gtmux hq` SHALL support launching, reviving, briefing, and interacting with DeepSeek Harness (`dsh`) as the supervisor agent via its declared interactive terminal client (`dst`).

#### Scenario: Launching or picking DeepSeek Harness as HQ
- **WHEN** DeepSeek Harness is selected via the interactive `gtmux hq` picker or specified via `--agent dsh`, `--agent dst`, or `GTMUX_HQ_AGENT=dsh`
- **THEN** `gtmux hq` resolves the launch command through `agentclient.Command("dsh", "dst", "")` so `DSH_HOME`, `DSH_TUI_NO_LAUNCHPAD=1`, and `--backend dsh` are applied, and `dispatchbridge` recognizes the wrapped command as `"dsh"` for readiness and startup briefing delivery.

#### Scenario: HQ workspace targets a live DeepSeek Harness supervisor
- **WHEN** HQ is running on `dsh` (`dst`) with a verified `agentclient` attachment in the current `dsh.HomeID()`
- **THEN** `hqworkspace` resolves the live supervisor conversation immediately from the attachment (and enforces `dsh.HomeID()` on stored records) so workspace messages deliver through the native bridge.

### Requirement: HQ self-rotation supports Antigravity and DeepSeek Harness
`gtmux hq --rotate` and the resident rotation state machine SHALL support unattended handoff and rotation for `agy` (`/clear`) and `dsh` (`/new`), and SHALL NOT emit futile `self-rotate` wake knocks asking HQ to run `gtmux hq --rotate` when running an agent with no known reset command.

#### Scenario: Antigravity HQ rotates cleanly via /clear and handoff brief
- **WHEN** an `agy` HQ session queues `gtmux hq --rotate` and finishes its turn with an empty composer
- **THEN** the resident service submits `/clear`, waits for settlement with an idle empty composer, submits the startup handoff briefing once when briefing is enabled (triggering `agy` to create a new `conversationId`), and confirms rotation once a new session ID is observed.

#### Scenario: DeepSeek Harness HQ rotates cleanly via /new and native handoff brief
- **WHEN** a `dsh` (`dst`) HQ session queues `gtmux hq --rotate` and finishes its turn with an empty composer
- **THEN** the resident service sends raw `/new` to the `dst` composer (not `/gtmux-send`), observes the new `session_id` via `agentclient.ForPane`, delivers a bound `RotationBrief` through the native bridge when briefing is enabled, and confirms rotation once the successor's handoff turn is observed (or immediately on switch when briefing is disabled).

#### Scenario: Unsupported HQ agent avoids futile self-rotate knock loop
- **WHEN** HQ runs an agent with `rotateInput(agent) == ""` and crosses age/turns/ctx thresholds
- **THEN** `selfRotateSensor` continues tracking turns and age for `gtmux doctor` without emitting `self-rotate` wakes instructing HQ to run `gtmux hq --rotate`, and `gtmux doctor` reports that automatic rotation is unavailable for that agent.
