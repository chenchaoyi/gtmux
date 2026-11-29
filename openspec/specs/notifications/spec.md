# Notifications Specification

## Purpose

Tell the user when an agent needs them (a permission/approval prompt) or finishes
its turn — through typed hook events and lifecycle state, not message keywords — and deliver a desktop
notification that, when clicked, jumps to the agent. This is also the source of
the `waiting` and `latest` state the radar surfaces.

## Requirements

### Requirement: Hook state transitions by event timing

The system SHALL run as a hook (`gtmux hook`) on an agent's lifecycle events and
SHALL transition on-disk markers by event TIMING, never by message keywords:
`UserPromptSubmit` starts a turn, `Stop` ends it (records last-finished),
`Notification` marks waiting only mid-turn.

These are canonical lifecycle events after the per-agent classifier, not every raw
vendor event with the same name. For Claude's raw `Notification`, the implementation
accepts `permission_prompt`, `agent_needs_input` and `elicitation_dialog` as input
notifications; a missing `notification_type` retains the legacy mid-turn rule.
Other types, including `idle_prompt`, `auth_success` and `agent_completed`, are
telemetry and do not enter these transitions. This filtering has existed since
[#258](https://github.com/chenchaoyi/gtmux/pull/258); it does not remove the canonical
timing rules below or the later Codex-specific checks in this specification.

#### Scenario: Mid-turn notification is "needs you"

- **WHEN** a `Notification` event fires while a turn is active (active marker
  present)
- **THEN** the pane is marked `waiting` and a notification fires

#### Scenario: Idle nudge is not "waiting"

- **WHEN** a `Notification` event fires with no active turn (an idle nudge)
- **THEN** the pane is NOT marked waiting

#### Scenario: Turn finished

- **WHEN** a `Stop` event fires
- **THEN** active+waiting markers are cleared, the pane is recorded as
  last-finished, and a "finished" notification fires

### Requirement: Generic per-agent hook contract

The system SHALL accept `gtmux hook [--agent <key>] [<event>]`, mapping each
agent's raw events onto a canonical vocabulary (Claude's event names), so agents
beyond Claude Code (e.g. Codex's turn-complete) can drive the same behavior.

#### Scenario: Codex turn-complete

- **WHEN** Codex's notify runs `gtmux hook --agent codex` with its JSON payload
- **THEN** the `agent-turn-complete` event maps to the canonical `Stop`

### Requirement: Notification delivery via the app queue

The system SHALL deliver notifications through a queue the menu-bar app drains
(`internal/notify` writes JSON; the app posts native banners). There is no
terminal-notifier/osascript fallback — banners require the app running.

Here, firing a notification means requesting delivery through that queue after the
hook's suppression checks. A queued request is not proof that a banner appeared:
the app's notification setting, system authorization and stale-request filtering
also apply. `internal/notify/notify.go` produces requests;
`macapp/Sources/GtmuxBar/NotificationManager.swift` consumes them.

#### Scenario: Suppress when already viewing

- **WHEN** a notification would fire but the user is already viewing that
  session's terminal tab
- **THEN** the notification is suppressed

### Requirement: Install / uninstall the Claude hook

The system SHALL register/de-register `gtmux hook` in `~/.claude/settings.json`
idempotently (`install-hooks` / `uninstall-hooks`), and `doctor --fix` SHALL be
able to install it.

#### Scenario: Idempotent install

- **WHEN** `gtmux install-hooks` is run more than once (even from a moved binary)
- **THEN** the hook is registered exactly once, not duplicated

### Requirement: The supervisor is a meta-layer in notifications

The supervisor (HQ) session SHALL NOT be treated as a normal worker in the notification,
push, and lockscreen layers. The fleet tally that drives the lockscreen (the
Waiting/Working/Idle counts and the "who's waiting" headline) SHALL exclude the
supervisor, so HQ never inflates the worker counts nor hijacks the headline. The hook
SHALL suppress the supervisor's routine `done` notification (a supervisor finishing a
think-cycle must not notify the user); the supervisor's `input` notification (it needs a
decision from the user) SHALL be kept.

#### Scenario: HQ does not pollute the worker tally

- **WHEN** the serve fleet snapshot includes a `role:"supervisor"` pane that is waiting
- **THEN** the lockscreen tally's waiting count and "who's waiting" headline are computed from the worker panes only — the supervisor is excluded

#### Scenario: HQ's routine completion is silent

- **WHEN** the supervisor session finishes a turn (a `done`/Stop event) with the user not viewing it
- **THEN** no `done` notification is posted for it (unlike a worker), because a chief-of-staff completing a think-cycle is routine noise

#### Scenario: HQ still reaches you when it needs a decision

- **WHEN** the supervisor session emits an `input`/Waiting event (it needs the user's decision)
- **THEN** a notification is still posted, since that is the one thing the supervisor should surface

### Requirement: Codex completion banners require a verified pane

A Codex Stop event without a verified tmux pane SHALL remain in the lifecycle
journal but SHALL NOT post a desktop `done` notification. An attributed worker
completion SHALL retain its normal notification. This rule SHALL NOT suppress
HQ's `input` notification or native non-tmux Claude notifications.

#### Scenario: Shared app-server emits an unowned Stop

- **WHEN** a Codex Stop cannot be matched to a pane
- **THEN** the event is retained, no completion banner is queued, and diagnostics record the suppression reason

#### Scenario: Worker completion has a pane

- **WHEN** a Codex Stop is matched to an ordinary worker pane
- **THEN** the normal completion notification can be queued with that pane as its jump target

### Requirement: Codex approval alerts require a persistent user menu

Codex `PermissionRequest` SHALL be treated as an early observation, because it
can precede auto-review. It SHALL create a waiting marker and an input desktop
notification only if a numbered approval menu persists on the attributed pane
after a settling interval. An ownerless event SHALL not notify or mark a pane;
the radar MAY detect a live menu on its own pane later.

#### Scenario: Auto-review handles HQ permission

- **WHEN** Codex HQ emits PermissionRequest and continues without a persistent approval menu
- **THEN** no waiting marker or input notification is produced by the hook

#### Scenario: Codex needs a human decision

- **WHEN** an attributed Codex pane shows the same live approval menu after settling
- **THEN** the hook marks the pane waiting and may notify the user

### Requirement: HQ Codex does not bypass notification policy through its terminal

gtmux SHALL launch a Codex HQ with its TUI notifications filtered to input
prompts, excluding routine completion. It SHALL not change the user's global
Codex configuration. An explicit HQ agent command that sets
`tui.notifications` SHALL take precedence.

#### Scenario: Codex HQ finishes a think-cycle in Ghostty

- **WHEN** HQ was launched by gtmux using the default Codex options
- **THEN** Codex does not emit a Ghostty terminal completion notification

### Requirement: Polling completion alerts exclude terminal cancellation and failure

The independent server alert poller SHALL retain the hook or rollout outcome across radar reads. A working-to-idle transition caused by interruption or terminal failure SHALL update shared agent state without emitting a successful completion alert. A later actual new turn that completes normally SHALL remain eligible for the usual completion alert.

#### Scenario: Cancellation followed by normal completion

- **WHEN** an active turn is interrupted or fails and the independent poller observes idle
- **THEN** it emits the agent-state update without a done alert
- **AND** a subsequent real turn ending successfully emits the normal done alert

### Requirement: Bound the owned desktop delivery queue

The hook writer SHALL keep at most 256 timestamped notification requests and expire owned requests and orphan temporary files older than the consumer's 30-second stale threshold. Maintenance SHALL stream directory entries with bounded memory, serialize cooperating writers with a kernel lease, and preserve foreign files and symlinks. Lease contention SHALL be a bounded best-effort delivery failure rather than waiting for the app. Notification requests SHALL remain private atomic files; queueing SHALL NOT prove banner delivery.

#### Scenario: The menu-bar app is absent

- **WHEN** many hooks enqueue requests without a running consumer
- **THEN** new writes retain only the newest bounded owned backlog without touching logs or other state

### Requirement: Native delivery is per event, with honest system diagnostics

Each distinct queued event SHALL remain eligible even when an earlier event on the same pane had the same kind or its system submission failed. Stable native identifiers SHALL coalesce retained banners without permanently suppressing future turns. The consumer SHALL watch before its first drain, retain requests while reading authorization, recover via normal polling, and withdraw resolved waits even when the status item is hidden. It SHALL log stale, off, permission and malformed-request refusals without conversation contents; successful submission SHALL NOT be described as visible delivery.

Ordinary needs-input alerts SHALL use active priority and MAY request sound while respecting Focus. Successful turn-end alerts SHALL remain silent and SHALL describe the turn rather than the entire task. Existing viewing/HQ/outcome/consent gates and the 30-second expiry SHALL remain unchanged.

#### Scenario: Two successful turns in one pane

- **WHEN** a second independent completion request follows the first in the same pane
- **THEN** macOS receives both submissions, using the same banner identifier for replacement
- **AND** failure of either request does not suppress later requests

#### Scenario: Authorization changes while a request arrives

- **WHEN** a settings read is pending and a fresh request arrives
- **THEN** the request stays in the queue until the current verdict is known
- **AND** a denied-to-allowed change can resume delivery without restarting the app

### Requirement: Deliberate local notification test

Mac preferences SHALL show current system authorization and banner capability as compact secondary information, with a test button and a system-settings link. Returning from system settings SHALL refresh the status. Tests SHALL have no agent target or reply/jump action, SHALL NOT send terminal input, and SHALL report submission rather than promise a visible banner. This SHALL NOT opt external conversations into notification grants or change APNs or access policy.

#### Scenario: User checks Mac delivery

- **WHEN** the user submits a test and macOS accepts it
- **THEN** feedback says to check the banner or Notification Center
- **AND** no agent receives a message

### Requirement: Notification settings hierarchy

The menu-bar preferences SHALL group the desktop notification switch with its explanation, system permission state and test controls. Test feedback SHALL remain attached to the test action and distinguish system acceptance from visible delivery. Terminal-tab markers SHALL have their own setting group. Setting titles SHALL be concise names rather than conversational instructions.

#### Scenario: Reviewing notification settings

- **WHEN** the user opens notification preferences
- **THEN** the desktop notification control, permission status and test action are grouped, while the terminal marker is separate

#### Scenario: Testing notification delivery

- **WHEN** macOS accepts a test notification
- **THEN** feedback beside the test action reports submission without claiming that a banner appeared

### Requirement: HQ desktop notices follow the exact outstanding condition

The Mac app SHALL use stable, separate notification identities for actionable HQ
matters and outstanding managed reports. Updated evidence SHALL replace the
corresponding notice. When a verified current snapshot no longer includes that
identity, the app SHALL withdraw its notice, including after restart. A missing
or unreadable snapshot SHALL NOT be treated as resolution. Other desktop
notifications and the durable HQ audit remain independent.

#### Scenario: A review report is claimed or closed

- **WHEN** HQ has a live claim or closes the exact original report
- **THEN** its previous desktop notice is withdrawn while independent outstanding reports remain visible

#### Scenario: HQ schedules another routine check

- **WHEN** a matter is awaiting an external result and HQ moves the next check
- **THEN** the workspace shows the check without creating a desktop alert
- **AND** an unanswered user question or a verified continuing blockage can still generate an independent notice

#### Scenario: The same HQ question remains unanswered

- **WHEN** the same workspace question stays active after its desktop request was admitted, including after a refresh, restart, or cooldown
- **THEN** the workspace keeps the question visible without queuing another desktop request
- **AND** a new question remains eligible under the same matter notification identity
- **AND** a confirmed queue refusal retains the existing retry cooldown

#### Scenario: The HQ question attempt ledger cannot establish the queue result

- **WHEN** the attempt ledger is unreadable or the producer cannot durably reserve the question
- **THEN** the current question remains visible and the producer holds its desktop request
- **AND** failed reservations leave sending slots and cooldowns available for independent verified blockers
- **AND** the running producer records known unsubmitted or refused attempts after storage recovers
- **AND** an interrupted request with an unknown queue result is reported and held while other requests can proceed

#### Scenario: A managed request arrives during notification polling

- **WHEN** the producer publishes a current scope snapshot and then its request
- **THEN** the consumer checks the snapshot after observing that request or checks it on a later poll
- **AND** a failed snapshot write leaves the current alert eligible after recovery

#### Scenario: An upstream attention source is unavailable

- **WHEN** the workspace records or the entire relay store are temporarily unavailable
- **THEN** the last verified active notice stays in place
- **AND** a confirmed resolution or absence of a single report in an available store only withdraws that report

#### Scenario: A cleanup scan encounters an unreadable snapshot

- **WHEN** the live snapshot is temporarily unavailable while the app checks delivered notices
- **THEN** that scope remains pending for cleanup
- **AND** a later verified snapshot resumes cleanup even if its bytes match a previous read

#### Scenario: The OS finishes a delivery after the app's last cleanup

- **WHEN** a managed notification is added after its matter was resolved
- **THEN** a late callback retains cleanup work when the source is unavailable
- **AND** a bounded periodic sweep can withdraw a stale notice after an app restart, even when the old callback was lost

### Requirement: HQ wake and attention desktop notices are localized, coalesced, and auto-withdrawn

HQ channel, workspace, and relay desktop notices SHALL localize via `i18n.Tr` according to configured language, coalesce channel alerts under `channel/wake-delivery` (`hq-channel.attention`) with auto-withdrawal upon recovery, and refrain from paging the desktop for standalone `submission-unknown` bookkeeping.

#### Scenario: Chinese channel notice coalesces and withdraws on recovery

- **WHEN** `lang` is `"zh"` and an actionable HQ wake channel issue occurs and later resolves
- **THEN** `watchWakeHealth` posts a Chinese notice with `AttentionID: "channel/wake-delivery"`, updates `hq-channel.attention`, and writes `[]` on recovery so the menu-bar app withdraws the banner
