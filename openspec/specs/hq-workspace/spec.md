# HQ workspace

## Purpose
Provide durable, explicitly scoped goals and HQ interaction, preserving source identity
and honest delivery receipts across supervisor turns and conversation changes.

## Requirements

### Requirement: Workspace snapshots fit the same limit before and after restore
Workspace reads and atomic saves SHALL support schema 3 snapshots up to 64 MiB inclusive.
Saving SHALL check that the snapshot also fits after the restore transformation and its audit changes.
Existing history SHALL be retained, and a failure before publication SHALL preserve the previous records.

#### Scenario: History grows past the former capacity
- **WHEN** a workspace snapshot grows past 32 MiB and both forms fit within 64 MiB
- **THEN** the workspace can read and save it with its existing historical records intact

### Requirement: Matters retain explicit goal and conversation identity
The workspace SHALL persist independent matter identifiers and explicit state. Multiple
conversations MAY participate, with role and bounded time interval. Membership SHALL
NOT be inferred from title, cwd or reused pane number. Manual association, move, unlink,
merge and split SHALL retain provenance without operating on agent clients.

#### Scenario: Multiple workers share a goal
- **WHEN** HQ dispatches workers with an explicit matter identifier
- **THEN** they appear under one matter with independent conversation identities
- **AND** completion of one turn does not complete the matter

#### Scenario: Historical reference and pane reuse
- **WHEN** a user associates a historical interval or its former pane is reused
- **THEN** only the selected original conversation interval is referenced
- **AND** the new occupant is neither linked nor controlled

### Requirement: Instructions have durable and honest delivery receipts
The workspace SHALL save scoped user instructions before attempting delivery, protect
drafts and waiting prompts, and separate delivery from execution. Duplicate IDs with
identical content SHALL converge; mismatching reuse SHALL fail. Uncertain attempts
SHALL NOT automatically replay. Failed reads or writes SHALL be visible.

The workspace MAY deliver to a working HQ when the verified input route accepts it and the composer is empty. Queue acceptance SHALL be distinct from execution. Explicit acknowledged retry of uncertain delivery SHALL create a new transport generation; ordinary drains SHALL retain the same idempotency identity.

#### Scenario: Busy HQ and process failure
- **WHEN** HQ is working with an empty composer and a supported guarded input route
- **THEN** the instruction MAY be accepted into its queue without claiming execution
- **WHEN** HQ has an input draft or waiting prompt
- **THEN** the instruction remains pending without overwriting or submitting the draft
- **WHEN** a sender disappears after input may have occurred
- **THEN** the receipt is uncertain and is not blindly submitted again

#### Scenario: Automatic wake competes with an instruction
- **WHEN** another gtmux HQ input channel owns the input lease
- **THEN** the competing instruction or automatic wake remains queued without typing
- **AND** a later drain can deliver it after the lease is released

### Requirement: A modular native workspace exposes matters and HQ activity
The menu-bar HQ card SHALL open a sidebar/detail workspace. New task and global HQ
conversation SHALL be distinct from scoped matter replies. Matter headers SHALL show
associated conversations and management controls. User bubbles SHALL appear on the
right with the existing person-battery avatar and HQ replies on the left. Activity
SHALL expose receiving, processing, dispatch, maintenance and rotation evidence.

#### Scenario: Read without consuming HQ events
- **WHEN** a user opens the workspace, history or HQ activity
- **THEN** existing board, knowledge and transcript records are not rewritten
- **AND** HQ consumption watermark is unchanged

#### Scenario: New instruction and selected matter
- **WHEN** the user chooses New task
- **THEN** a new matter is created without silently appending to the selected matter
- **WHEN** the user sends from matter detail
- **THEN** the message is explicitly scoped to that matter and addressed to HQ

### Requirement: Existing goals can be enrolled without reissuing instructions
HQ SHALL register a verified existing goal with a stable ID, typed source reference and
initial public assessment. Registration SHALL be restricted to the current HQ caller and
atomic, idempotent for identical intent, and reject conflicting reuse. It SHALL neither
create a user instruction nor trigger dispatch/delivery. HQ SHALL reconcile continuing work
on startup and maintain explicit matters across workspace, terminal and observed user channels,
within existing HQ-follow consent. Native conversations without that consent SHALL NOT be enrolled.
Reads SHALL NOT create inferred matters or modify board/knowledge/transcripts.

#### Scenario: Upgrade with an existing board and no matter records
- **WHEN** the workspace has no registered matters
- **THEN** it explains that existing work needs HQ review and exposes the current board
- **AND** preparing a review request neither sends it nor overwrites a draft
- **WHEN** HQ verifies and registers an existing goal
- **THEN** its assessment and source are visible without repeating the original task

#### Scenario: Registration receipt is lost
- **WHEN** HQ retries the same registration after later progress or renaming
- **THEN** it returns the existing matter without resetting progress or adding a delivery
- **AND** conflicting reuse fails without partial writes

### Requirement: The Mac has one HQ workspace window
The Mac SHALL expose Overview, knowledge, machine and usage in the existing HQ
workspace. The first opening and the menu-card board shortcut SHALL select Overview;
opening without a destination after navigation SHALL retain the current selection.
The complete authored situation board SHALL remain available as a dated, read-only
Handoff snapshot from Overview, with no competing live attention list or active links
to historical pane numbers. Knowledge SHALL retain search, list/detail navigation,
judgment actions, archive export, backup restore and selective migration. Overview
and resource destinations SHALL NOT expose an instruction composer or accept a send.
Switching away from a conversation SHALL preserve its draft.

#### Scenario: Open resources from the menu card
- **WHEN** the user opens the board shortcut
- **THEN** the same retained workspace selects Overview
- **WHEN** the user opens knowledge, machine or usage
- **THEN** that resource is selected in the same window
- **AND** reopening HQ without a destination preserves the selection

#### Scenario: Return to a draft
- **WHEN** a user switches from an unsent matter/global/new-task draft to Overview or a resource and back
- **THEN** the original draft is retained and no instruction is sent

### Requirement: Resource reads follow workspace visibility
The Mac SHALL reuse bounded, gated resource reads and refresh only the selected resource destination. Closing or hiding the workspace, or leaving resources, SHALL stop its periodic resource reads. A late read from a prior destination SHALL NOT replace the selected destination's contents. Failures SHALL retain the last valid snapshot and refresh remains available.

#### Scenario: Knowledge followed by usage
- **WHEN** the user switches from knowledge to usage
- **THEN** usage is read without continuing knowledge polling
- **WHEN** the window closes
- **THEN** no resource timer remains active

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

### Requirement: Current work has one presentation source
The sidebar SHALL group explicit matter records by Needs your input, Following and
Recently ended. Overview SHALL use those same records for a bounded brief rather than
repeat the complete directory. Reads SHALL NOT infer state, links or goals from the
board. Each sidebar category SHALL have an independently operable full-row disclosure,
a count and accessible expansion state, retained within the workspace lifetime.
The Resources category SHALL precede all matter groups, below the primary navigation.
The sidebar column SHALL remove the framework-provided sidebar toggle, leaving only
the shared leading toolbar control in both expanded and collapsed layouts.
Matter glyphs SHALL reuse the session status language: waiting red/pause, following
brand cyan/ring, ended green/check. State labels SHALL remain available without color.

#### Scenario: Handoff text disagrees with registered matters
- **WHEN** a board still describes an old pending decision
- **THEN** current counts and actions come only from explicit matter state
- **AND** the full original board remains readable as a dated snapshot without hiding its content

#### Scenario: Collapse and reopen
- **WHEN** a user collapses one sidebar category and navigates or reopens the workspace
- **THEN** its disclosure choice is retained without collapsing other categories or losing selection

### Requirement: Loading is distinct from empty and failed content
Initial workspace, activity, resource and source-conversation reads SHALL use a gtmux
brand loading state until valid data or a failure arrives. A refresh SHALL retain valid
content with compact brand feedback. Errors SHALL expose retry without presenting an
unread conversation as empty or an unread supervisor as offline. Leaving a destination
SHALL NOT allow a late response to replace another destination's content.

#### Scenario: Slow or failed first read
- **WHEN** an initial read is pending
- **THEN** a brand loading view is shown instead of empty history or an offline claim
- **WHEN** it fails
- **THEN** a retryable failure is shown, distinct from a successfully empty result

### Requirement: HQ chat follows the app conversation conventions
HQ and linked-source conversation readers SHALL share avatars and sender names above
readable Markdown bubbles, with Copy full text below each public message and temporary
accessible copy confirmation. Copy SHALL preserve the complete source message.
Time separators SHALL appear at the first valid source time, a calendar day change or
a gap of at least 15 minutes from the previous valid source time. Missing/invalid times
SHALL NOT produce fabricated dates or reset the comparison. Delivery receipts,
source seams and folded processing details SHALL retain their existing meaning.

#### Scenario: A pause in conversation
- **WHEN** successive known timestamps are less than 15 minutes apart on the same day
- **THEN** no repeated timestamp is added
- **WHEN** the gap reaches 15 minutes or crosses midnight
- **THEN** the next message has a date and time separator

#### Scenario: Copy a formatted reply
- **WHEN** a user copies a public message from below its bubble
- **THEN** its full Markdown source is placed on the clipboard and completion is indicated
- **AND** the message scope and delivery state are unchanged

### Requirement: Source details stay within the workspace
Participant source readers and management sheets SHALL remain bounded by the
presenting workspace, independent of transcript length or loading state. Header
and Done/Escape SHALL remain available outside scrolling history. Source citations
SHALL open separately without expanding the matter header beyond its container.

#### Scenario: Long linked history finishes loading
- **WHEN** a source reader loads many long turns in a small workspace window
- **THEN** only its history scrolls and the reader's dimensions remain bounded
- **AND** the close action remains available without sending any instruction

### Requirement: Conversation entry reveals current content without disrupting reading
Opening or reselecting Talk to HQ or a matter SHALL reveal the newest loaded conversation, including cached content. Refresh while deliberately reading older messages SHALL preserve the reading position; a visible new-message action SHALL return to the latest content. Earlier-page loading and drafts SHALL retain their existing scope and content. Explicit latest-position requests SHALL tolerate lazy-row measurement changes within a bounded, navigation-cancelled layout window. They SHALL not run for ordinary historical refresh, and the latest-message action SHALL remain available if the bound is reached. Composer destination labels SHALL name HQ, the new task or the actual matter without internal routing prose or implying that matter association is impossible.

#### Scenario: A cached conversation is opened again
- **WHEN** the selected conversation already has loaded history before its view appears
- **THEN** the view opens at its newest loaded content
- **WHEN** the user scrolls into older history and refresh adds a reply
- **THEN** the reading position is retained
- **WHEN** the user clicks the same conversation destination again
- **THEN** the latest loaded content is revealed without discarding the draft or history

### Requirement: Workspace chrome remains stable across loading and sidebar changes
The leading toolbar SHALL keep Sidebar, Refresh and Open in Terminal at stable
positions when hiding/showing the sidebar, refreshing and resizing the window.
Refresh SHALL replace its existing icon with compact brand progress rather than
insert a new item, retain readable content, and use the selected workspace or
resource read state. It SHALL be disabled during that read or a conflicting action.
Sidebar category children, including Resources, SHALL be visibly indented beneath
their full-row headings without changing independent disclosure or selection state.

#### Scenario: Refresh with the sidebar hidden
- **WHEN** the user hides the sidebar and refreshes cached content
- **THEN** the same leading controls remain in place and refresh changes only its own mark
- **AND** content stays visible and duplicate refresh is unavailable during the read

#### Scenario: Collapse an indented category
- **WHEN** a selected child is inside a category the user collapses
- **THEN** only that category's children disappear and the selected destination remains unchanged

### Requirement: Overview is a bounded brief with explicit provenance
The workspace list SHALL accept an opt-in `--overview` projection built from the same loaded database. Ordinary list output SHALL omit assessment bodies. Overview SHALL show at most three needs-input cards, three following cards and five recent changed matters. Cards SHALL preserve the latest HQ message ID, kind and recorded clock with at most 768 Unicode characters and a truncation flag. A fallback saved assessment SHALL NOT inherit the matter update time as its report time or wait start. Reading SHALL NOT invoke a model, parse event logs/transcripts, mutate records or consume HQ's event watermark.

Current worker status SHALL require exact agent/home/session identity and an ongoing execution association. Idle or a result report SHALL NOT complete a matter. Full-category selection and card selection SHALL open original matter scope without sending an instruction. Wide layouts SHALL place the two brief categories side by side and narrow layouts SHALL stack them. The full sidebar directory and compact handoff entry SHALL remain available.

Recent changes SHALL use explicit state transitions, results, decisions, errors, unconfirmed delivery, registration, merges and splits within the recorded last 24 hours. They SHALL omit ordinary progress, delivery receipts and supervisor wake/turn noise, deduplicate by canonical matter and retain a count of changed matters rather than raw events. Missing clocks, future records and broken identity edges SHALL NOT create recent entries.

#### Scenario: A quiet worker still has unfinished work
- **WHEN** an exact linked execution conversation is idle but its matter remains open
- **THEN** the card reports the current conversation state without completing or reclassifying the matter

#### Scenario: Long history and reports
- **WHEN** the database has many ended matters and long multilingual reports
- **THEN** the default brief remains bounded, excerpts preserve Unicode and original source metadata, and View all keeps the full explicit category reachable

#### Scenario: No report clock exists
- **WHEN** a matter has only an assessment without its source message
- **THEN** the note is labelled as a saved assessment with no invented clock or wait duration

### Requirement: Conversation management starts with identifiable work
The native matter header SHALL open Conversations & records. Its default sheet SHALL name the current matter and list its included agent conversations, showing task title, agent, current terminal state only on exact identity match, and continuous or bounded record scope. A missing current terminal SHALL NOT be labelled proof of process termination. Status-since clocks SHALL NOT be presented as last-message times. Default content SHALL NOT expose split-selection checkboxes, time editors or destination pickers.

#### Scenario: A past record and an idle terminal are included together
- **WHEN** one included conversation has an exact current idle terminal and another has only saved records
- **THEN** their live availability is visibly distinct from their collection roles and time ranges
- **AND** neither an idle state nor the end of a collection range completes the matter or stops an agent

### Requirement: Record management is organized by intended action
Adding SHALL first offer identifiable current conversations and saved records with their existing matter relationships. A saved-only source SHALL be added as a bounded historical reference. Ongoing collection SHALL explicitly default to now with an editable start; future or inverted intervals SHALL be rejected locally. Individual record range and move editors SHALL be separate from whole-matter organization. Moving one conversation SHALL NOT preselect the destination of a later whole-matter merge.

Removal, individual move, split and merge SHALL require confirmation naming the affected scope and destination where applicable. Removal SHALL retain original messages and HQ discussion. A split SHALL move only selected associations and retain prior HQ discussion in the source. A merge SHALL explicitly say it collects all conversations and HQ discussion and closes the source matter. Editors and confirmations SHALL retain their captured revision and immutable identity; a failed save SHALL preserve the draft and display the error. Management SHALL NOT send instructions or drain the delivery queue.

#### Scenario: Review a move, then organize the whole matter
- **WHEN** a user chooses a destination for one conversation and returns to organize the matter
- **THEN** the whole-matter destination starts unselected
- **AND** confirming an individual move affects only that association and its existing range

#### Scenario: A historical source is added and the save fails
- **WHEN** a user selects a saved-only conversation and the metadata save fails
- **THEN** the chosen identity and valid bounded reference draft remain available with the error
- **AND** no instruction is sent to the agent or HQ

### Requirement: Human requests are explicit and distinct from operational reports
HQ SHALL publish a bounded request containing one concrete prompt, its reason, scope and impact, and optional short choices. Only the verified HQ caller SHALL publish or withdraw these requests. New clients SHALL separate unanswered requests from unstructured historical records and saved replies awaiting HQ follow-up. Routine engineering work SHALL NOT be presented as a user decision.

#### Scenario: A summary question repeats its matter title
- **WHEN** a brief card already displays the same title as the current question, allowing only whitespace differences
- **THEN** the card displays that text once while preserving its reason and source-opening action
- **AND** a distinct question remains verbatim, and the complete question/choices and stored records are unchanged

#### Scenario: Reports arrive after a request
- **WHEN** HQ publishes a progress report while a question is unanswered
- **THEN** the current question remains visible above the expandable history
- **AND** choosing an option prepares a draft without executing any action

#### Scenario: A reply is saved or cancelled
- **WHEN** the user explicitly sends a reply linked to the current request
- **THEN** its durable receipt is linked to that request without claiming delivery or execution
- **AND** cancelling an unsent reply makes the question available again

#### Scenario: Historical clarification and verified resolution
- **WHEN** an old needs-input record has no specific current question
- **THEN** clients show that HQ must clarify it instead of asking the user to interpret operational logs
- **WHEN** a verified answer or superseding fact resolves a request
- **THEN** HQ records the explanation and withdraws that request without completing the continuing goal or deleting history

### Requirement: Reply choices provide immediate local feedback
Selecting a current human-input choice SHALL prepare the same matter composer, reveal a prepared state and request input focus without waiting for CLI reads or sending an answer. Existing edited text SHALL be preserved, and obsolete questions SHALL produce explicit feedback. The complete native window SHALL keep the composer reachable when question details are long.

#### Scenario: Choice selected during a slow refresh
- **WHEN** optional session discovery is slow or unavailable
- **THEN** selecting a current question still prepares and focuses its draft without submitting it

### Requirement: Stored workspace reads are independent of optional discovery
An additive stored-only CLI projection SHALL read authoritative matters/overview without roster or history discovery. Native optional source enrichment SHALL preserve newer canonical data and drafts, distinguish unavailable metadata from absent sessions and retain the ordinary full-list entry.

#### Scenario: Source enrichment times out
- **WHEN** optional source discovery fails after stored matters have loaded
- **THEN** the existing matters, questions and draft remain usable and are not replaced by an old full snapshot

### Requirement: Overview previews disclose remaining goals and current state
The native HQ overview SHALL expose the exact remaining count at the bottom of each bounded section and open the existing complete list. Goal state SHALL come from canonical records, separately from worker status.
#### Scenario: More goals exist
- **WHEN** a section contains more goals than its visible preview
- **THEN** the footer names the remaining count and opens all goals without sending an instruction
#### Scenario: A stage result arrives
- **WHEN** a goal remains open after a stage result
- **THEN** the overview keeps its unfinished status and does not infer whole-goal completion

### Requirement: Reports retain reconciliation responsibility
Reports SHALL persist observations without changing matter lifecycle or clearing user requests. Explicit state transitions SHALL validate the exact current matter revision. Question resolution SHALL match the current immutable question identity and revision. Legacy exact-ID replies MAY use that immutable identity as their question version.

#### Scenario: Late progress
- **WHEN** an old open report arrives after completion or a human question
- **THEN** the report is retained for reconciliation without reopening the matter or removing the question

### Requirement: Durable assessment receipts
The workspace SHALL persist a reconciliation queue independently of event consumption, fence expired lease holders, and atomically commit version-checked assessments with their receipts. Recovery and dry-run SHALL NOT send instructions or execute tasks. Source gaps and ambiguous ownership SHALL remain explicit. Transitioning a matter to `completed` or `closed` SHALL close its open-ended execution participant intervals at the transition timestamp, and observation attribution SHALL bound legacy unclosed terminal matters by their canonical `UpdatedAt` so historical completed matters do not trigger false ambiguous triage against active or subsequent work.

#### Scenario: Supervisor replacement
- **WHEN** a lease expires and a new supervisor claims the observation
- **THEN** the old lease cannot commit and the new assessment is durable and idempotent

#### Scenario: Concurrent append after an empty read
- **WHEN** a source read returns no rows and a concurrent append raises the sequence counter before the next checkpoint is saved
- **THEN** ingestion retains its previous cursor and any gap notice, and the next read durably queues the retained event before advancing past it

### Requirement: Continuing goals retain next responsibility
Every explicitly enrolled nonterminal goal SHALL retain either a verified current step drive, an unanswered concrete human request, a sourced hold, or durable HQ follow-up/verification debt. A step SHALL have a stable ID, intended action and citation to existing authority. Missing legacy fields SHALL require HQ verification and SHALL NOT authorize automatic resumption. Ordinary observation acknowledgement, read watermarks, quiet presentation, process restart and healthy rotation SHALL NOT discharge goal debt. The existing reconciliation pass SHALL scan a bounded number of goals with a durable cursor even without new events. Stop and a newly saved HQ relay report SHALL request a lightweight check through the existing workspace marker.

#### Scenario: All observations are noted but work remains
- **WHEN** HQ notes the latest stage report and no new unread events arrive
- **THEN** an unfinished uncovered goal retains one stable HQ obligation across ticks and restart
- **AND** noting or marking that goal obligation conflict without verified coverage is rejected

#### Scenario: Quiet or rotation occurs
- **WHEN** presentation is quiet or HQ performs a healthy handoff
- **THEN** the same durable next responsibility remains recoverable without blocking rotation
- **AND** repeated reminders identify HQ's unfinished coordination rather than asking for already granted permission

#### Scenario: A fresh participant conclusion arrives before an old recheck
- **WHEN** a new Stop or HQ relay report is attributed to the exact participant and leaves HQ coordination outstanding
- **THEN** the workspace reopens any older deferred goal check, and serve schedules a keyed wake independently of the standing reminder interval
- **AND** the next reconciliation cycle can recover a missed wake while the evidence awaits a verified claim for that exact observation
- **AND** other observations stay eligible even if their claim or receipt times match
- **AND** urgent and standing wakes keep independent queue entries and schedules while a draft delays them
- **AND** enqueue, transport and claim remain independently observable; assessment and verified resolution still govern the goal
- **AND** sourced holds and independently verified continuing work prevent unnecessary wakes or execution

### Requirement: Step intent precedes guarded delivery
HQ SHALL persist a stable action ID, exact agent/home/session and task/message/native reference before an explicit drive action. The drive action SHALL use the existing input, identity and draft gates and SHALL attempt a saved action at most once. Queued SHALL mean reliably waiting for reception, not started or completed. Submission uncertainty, refusal and absent probes SHALL require verification, never automatic replay or another channel. Receipt coverage SHALL match the same step, action, reference and unambiguous conversation interval. Existing reliable native/background coverage SHALL prevent duplicate drive.

#### Scenario: Queued becomes received
- **WHEN** a saved intent obtains a queued verdict and later an exact progress receipt
- **THEN** its projection distinguishes waiting for reception from verified drive
- **AND** a repeated drive call, old reminder or restart does not submit the action again

#### Scenario: Target or outcome cannot be established
- **WHEN** the pane has a different SID, membership is ambiguous, a draft/identity gate refuses, or submission crashes before its receipt is committed
- **THEN** the goal remains for HQ verification and the same action is not replayed

### Requirement: Holds and evidence retain their distinct authority
A user pause/refusal SHALL NOT expire automatically; changing it SHALL require an explicit user resumption citation. An external hold SHALL cite its source, recovery condition and future check; reaching that check SHALL request verification only. Verified answers from any channel SHALL resolve the exact existing question through clear-input before continuing. The checked assessment, latest receipt and next responsibility SHALL retain distinct provenance. Body assessment updates SHALL require a nonzero current matter revision; revision-zero observations SHALL NOT transition a newer matter. Backup restore SHALL suspend old drive coverage while preserving user pause/refusal.

#### Scenario: New progress exceeds the old checked assessment
- **WHEN** a receipt reports 206 while the current checked assessment says 150 and acceptance is 181
- **THEN** the sources remain distinct until HQ explicitly updates the assessment with the current revision
- **AND** a progress report cannot overwrite an unanswered question or manufacture current-version evidence

#### Scenario: Restored execution is unknown
- **WHEN** a backup contains a queued or received intent or native/background evidence
- **THEN** restored evidence requires explicit review and cannot replay the saved action
- **AND** a saved user pause/refusal remains effective

### Requirement: Explicit continuation after an inbox reply
The workspace SHALL project reply, active-turn notice, source fetch and execution evidence separately. Only a verified current HQ action binding one eligible receipt to an existing authorized intent MAY arm an idle continuation. The daemon SHALL recheck the original authorization, matter revision, execution membership, current native identity, idle state and composer through ordinary delivery gates before issuing at most one receipt-specific reminder. A submission with unknown outcome SHALL remain reserved for reconciliation.

#### Scenario: Stop precedes a durable reply
- **WHEN** an enrolled source stops after checking its inbox and a reply is saved later
- **THEN** reconciliation records that receipt even if it previously ingested the request, and a later fetch leaves the next step outstanding until the source reports matching execution evidence

#### Scenario: Restart with an explicit continuation
- **WHEN** the daemon restarts with a reviewed reservation and the exact source becomes ready
- **THEN** it may submit the bounded reminder once, preserves blockers and uncertain submissions, and keeps ordinary replies pull-only for idle or unsupported clients

#### Scenario: Reviewed authority and receipt ordering
- **WHEN** HQ claims the current responsibility and verifies a workspace user instruction, an answer to its cleared question, or an independently authenticated direct user assignment with its exact retained target event
- **THEN** the reservation preserves its reviewed event boundary and a later instruction fences the old step even after ingestion
- **AND** noting a fetch or observing a transport receipt before reservation preserves the specific reply and outstanding work; a matching prior attempt is reconciled without resubmission

#### Scenario: Confirmation or membership becomes known after the original plan
- **WHEN** HQ reviews later user confirmation for the same saved action, or verifies continuous unique membership covering a previously unassigned request and reply
- **THEN** the binding records supplemental authority and attributed receipts without rewriting the original action or observations
- **AND** a prior ordinary queued, landed or uncertain drive remains reserved for reconciliation and cannot become a fresh reminder

#### Scenario: A target pauses before it is enrolled
- **WHEN** an exact target's instruction follows a workspace user message but predates enrollment and the general observation cursor has already passed it
- **THEN** the continuation checks the source journal from the original message before submission and holds for HQ when the target changed, the interval is unavailable, or a legacy same-second instruction is unordered
- **AND** a verified later user resumption can cover the same saved action through its original gates

#### Scenario: History coverage changes before dispatch
- **WHEN** a legacy message is committed during an asynchronous scan, or recording is disabled after a direct user assignment
- **THEN** a scan's start time cannot advance that message's lower bound, and the original direct assignment requires verified journal coverage through submission
- **AND** an unrecorded instruction leaves a coverage gap in an already initialized journal counter without storing an event or its contents

#### Scenario: A recording failure or final refusal interrupts a reserved action
- **WHEN** an enabled journal cannot persist an instruction, or its authority source lacks a proven initial boundary
- **THEN** the prior source requires reconciliation even after an unrelated event and a restart; a new verified instruction can authorize the original step
- **AND** when the final local input gate proves zero submissions, the workspace preserves that refusal and may rearm the same action only after a later user instruction and a new HQ review
- **AND** a prior claim, uncertain outcome, or accepted submission remains reserved for reconciliation under its original identifier

#### Scenario: The original collector or refusal boundary cannot establish order
- **WHEN** a direct source or a workspace instruction lacks evidence from the collection interval in which it was issued
- **THEN** verification SHALL NOT initialize a new generation to vouch for the old source
- **AND** rearming after a proven zero submission using a direct event SHALL require a verified journal boundary sampled at the refusal, a higher event sequence and a strictly later source time
- **AND** a workspace user confirmation committed after the refusal can establish order through its durable revision

### Requirement: HQ triages unassigned worker evidence

For a managed terminal conversation or an explicitly followed native conversation at the event time, the prospective workspace event consumer SHALL retain eligible instruction-shaped prompts and worker completions without unique execution attribution as exact HQ triage observations. It SHALL commit the source reference and cursor together, preserve ambiguity, and retry on the existing workspace wake cycle. Supervisor echo SHALL be excluded using the event-time role and exact conversation; a currently reused pane number SHALL NOT discard historical worker evidence. Reading or claiming an observation SHALL NOT resolve it. Only current verified HQ MAY record a cited disposition or handoff to a current goal with verified execution association; a future check SHALL retain the obligation. Triage SHALL NOT infer authorship, create a goal, grant authority, or send input.

#### Scenario: A worker stops after a direct assignment

- **WHEN** HQ misses the first wake and the worker has no unique matter
- **THEN** the exact evidence remains claimable after global event consumption and a retry uses the existing wake path
- **AND** an explicit verified handoff records the target goal responsibility separately from transport or action evidence

### Requirement: Routine rechecks remain visible without requiring user attention

A scheduled verification time SHALL remain visible in the workspace and SHALL
preserve the existing follow-up and audit semantics. The time passing by itself
SHALL NOT signal a missed user deadline. An unanswered explicit question or
durable evidence that the exact current attempt cannot proceed MAY surface an
independent desktop notice with the next action.

#### Scenario: The CI result is still pending

- **WHEN** HQ moves the next check for a running CI job
- **THEN** it remains responsible for checking the same run
- **AND** moving the check does not create another desktop alert

### Requirement: Record confirmed repair work before closing HQ diagnoses

Before marking an HQ diagnosis reviewed, HQ SHALL verify remaining in-scope work, original user authorization, and current ownership. When a confirmed, authorized defect has no verified owner, HQ SHALL register it in the same turn as a separate open matter with a stable ID and record its `goal-followup` using the original `authority_ref`, while preserving the parent matter's external hold, user pauses/refusals, and dispatch gates.

#### Scenario: Diagnosis uncovers an unclaimed authorized defect while an external hold remains
- **WHEN** HQ reviews a diagnosis that confirms a separate authorized defect with no verified owner while the parent matter waits on an external condition
- **THEN** HQ registers the defect via `register` with a stable ID citing the diagnosis and original matter, reads back the registration, and records its next step via `goal-followup` with the original `authority_ref` before closing the diagnosis (stating why in the assessment when a diagnosis leaves no work)
- **AND** the parent matter keeps its external hold, recovery condition, scheduled check time, and any covering user pause or refusal unchanged

#### Scenario: Repeat evidence arrives for an already registered repair matter
- **WHEN** subsequent evidence references the same defect
- **THEN** HQ reuses the existing repair matter and verifies its current owner before any dispatch instead of creating a duplicate matter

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

### Requirement: External hold extension tracking, closure-audit signal, and active vs on-hold grouping

The workspace store and UI surfaces MUST track silent extensions of `hold=external` matters, emit deterministic `closure_audit` signals once an external hold reaches 2 extensions or 7 days of age, and separate held `open` matters from active `Following` matters across backend overview projections, macOS, Mobile, and Web.

#### Scenario: Repeated external hold extension raises closure_audit and separates overview.on_hold
- **WHEN** an open matter's `hold=external` is extended across responsibility assessments to at least 2 extensions or 7 days of age
- **THEN** `GoalHold` preserves `since`, increments `extensions`, `GoalResponsibility` and `MatterBriefing` mark `closure_audit: true` on expiry/audit, and `BuildOverview` routes held open matters to `on_hold` instead of `following`

#### Scenario: macOS, Mobile, and Web separate active Following from default-collapsed On hold
- **WHEN** a workspace snapshot contains both unheld `open` matters and `open` matters carrying `responsibility.hold`
- **THEN** macOS, Mobile, and Web render only unheld open matters under `Following` (`正在跟进`), place held open matters under a default-collapsed `On hold` (`等待与暂缓`) section with count, and label held matters distinctly (`Waiting externally` / `等待外部`, `Paused` / `已暂缓`)

### Requirement: Web HQ dialog exposes tabbed access to Board, Knowledge, and Events
For owner or full-paired Web callers (`SHARE.all`), the Web HQ dialog SHALL expose read-only tabs alongside Matters for Board (`GET /api/hq/board`), Knowledge (`GET /api/hq/knowledge` and `GET /api/hq/knowledge/entry`), and Events (`GET /api/hq/events`). Each tab SHALL render untrusted content safely via DOM construction, distinguish loading, empty, and failed states, and guard against stale responses or HTTP 401 revocation.

#### Scenario: Owner reads Situation Board and Knowledge Base in the browser
- **WHEN** an owner opens the Web HQ dialog and selects the Board tab
- **THEN** the browser fetches `GET /api/hq/board` and renders the situation board Markdown and update time (or an explicit empty notice when no board exists)
- **WHEN** the owner selects the Knowledge tab, enters a search query, and clicks an entry
- **THEN** the browser queries `GET /api/hq/knowledge?q=<query>`, displays matching entries and any pending `candidate_items`, and opens the selected entry body from `GET /api/hq/knowledge/entry?id=<id>`

#### Scenario: Owner filters HQ Events and handles auth loss safely
- **WHEN** an owner opens the Events tab and toggles a severity or HQ-actions filter
- **THEN** the browser fetches `GET /api/hq/events` with the corresponding query parameters and renders the newest-first event feed
- **WHEN** any HQ tab request returns HTTP 401
- **THEN** the dialog closes cleanly and the page transitions to the expired access gate without rendering partial content

### Requirement: Workspace storage separates hot state, runtime cursors, and cold archives
The workspace store under `<hq-home>/workspace/` SHALL separate `records.json` (hot schema-3 snapshot), `runtime/` (disposable polling cursors such as `runtime/scan-cursor.json`), and `archives/` (monthly JSONL cold history under `changes/`, `reconciliations/`, and `assessments/` with `archives/manifest.json`). Automatic HQ core backups SHALL include `workspace/records.json` and exclude `workspace/runtime/` and `workspace/archives/`.

#### Scenario: Automatic HQ backup stays bounded after workspace archiving
- **WHEN** `workspace/runtime/scan-cursor.json` and `workspace/archives/...` shards exist alongside `workspace/records.json`
- **THEN** an automatic HQ snapshot includes `workspace/records.json`
- **AND** excludes `workspace/runtime/` and `workspace/archives/`

### Requirement: Workspace compaction archives cold history before pruning records
The workspace SHALL provide explicit and periodic compaction (`Store.Compact` and `gtmux hq workspace compact`) that durably writes aged or excess `changes` and settled (`assessed`, `superseded`, `recorded`) `reconciliations` and unreferenced `assessments` to monthly JSONL shards and `archives/manifest.json` before pruning them from `records.json`. Non-terminal reconciliations, active matter goals/responsibilities, and `IntentAttempts` references SHALL remain in `records.json`. Pruned non-cursor observation IDs (such as historical `relay-*`, `inbox:*`, and `fetched:*` records) SHALL be recorded in `archived_observations` tombstones so rescanning historical sources on disk SHALL NOT re-ingest them as `pending`.

#### Scenario: Compaction shrinks an overgrown snapshot while preserving active state and full audit history
- **WHEN** `records.json` holds thousands of aged `changes` and settled `reconciliations`/`assessments` alongside active `pending`/`leased`/`goal-followup` items
- **THEN** `Compact` writes all pruned entries to `workspace/archives/{changes,reconciliations,assessments}/YYYY-MM.jsonl` and updates `workspace/archives/manifest.json`
- **AND** retains all active reconciliations, active goal follow-ups, and recent hot history in `records.json`
- **AND** reduces the hot `records.json` size substantially below its pre-compaction size

#### Scenario: Historical relay files on disk are not re-ingested after compaction
- **WHEN** settled `relay-report`, `relay-ask`, `relay-inbox`, and `relay-fetched` observations are archived and pruned by `Compact`, and the underlying relay files remain on disk
- **THEN** subsequent `ingestWorkspaceObservations` scans record zero re-ingested `pending` reconciliations and zero snapshot rewrites
- **AND** brand-new relay files arriving after compaction continue to ingest normally as `pending`

### Requirement: Idle workspace polling avoids redundant snapshot reads and rewrites
Workspace polling SHALL validate file identity via `stat` before re-decoding `records.json` and SHALL avoid full-snapshot rewrites on idle sweeps. `Store.HasPendingMessages()` SHALL serve unchanged files from cache; `Store.ScanGoals()` SHALL advance `runtime/scan-cursor.json` without rewriting `records.json` when no matter changes; periodic event ingestion SHALL defer empty routine-only checkpoint writes until a real observation, gap, count threshold, or checkpoint interval occurs.

#### Scenario: Repeated idle fast ticks and goal scans produce zero snapshot rewrites
- **WHEN** `records.json` has no pending messages and all scanned matters are steady
- **THEN** repeated `HasPendingMessages()` calls trigger zero additional JSON decodes after cache warm-up
- **AND** repeated `ScanGoals()` passes across all matters perform zero writes to `records.json` and append zero `changes` entries
- **AND** `runtime/scan-cursor.json` advances cleanly across batches

### Requirement: First-Class Non-Blocking Proposal Tray and Closed Feedback Loop
The HQ workspace MUST store and expose first-class non-blocking proposals (`Proposal`) separately from blocking `Needs Input` items, supporting 1-tap disposition (`approve`, `defer`, `dismiss`, `always`) with closed feedback into `advice` and `knowledge`.

#### Scenario: Creating and approving a proposal updates workspace and advice ledger
- **WHEN** HQ creates a proposal via `gtmux hq proposals create` with category, summary, `why_now`, `proposed_action`, `autonomy_level`, and `reversibility`
- **THEN** the proposal is stored in `hqworkspace`, linked to a new `advice` record, and projected in `Overview.Proposals` across CLI, Web, Mobile, and macOS
- **AND** acting with `approve` transitions the proposal to `approved` and marks the linked `advice` record `taken`.

#### Scenario: Standing auto-allow refuses irreversible or L4 proposals and records preference on reversible L1/L2
- **WHEN** a user invokes `always` on an irreversible or L4 proposal
- **THEN** the store rejects the action without mutating state or creating a preference
- **WHEN** a user invokes `always` on a reversible L1 or L2 proposal
- **THEN** the proposal transitions to `always_allowed`, the linked `advice` record is marked `taken`, and a `KindPreference` entry is recorded in `internal/knowledge`.

### Requirement: Flow and Breakpoint Presence Estimation
`gtmux serve` MUST estimate commander presence (`deep_focus`, `breakpoint`, `available`, `away`) without CGO by combining platform HID idle time (macOS `ioreg`, graceful fallback on non-macOS) with tmux client activity.

#### Scenario: Sustained active typing enters DeepFocus and window switch or return from away enters Breakpoint
- **WHEN** the commander stays active in the same tmux window/pane beyond the focus hold threshold
- **THEN** the estimator classifies presence as `deep_focus`
- **WHEN** the commander switches windows or returns after extended away idle
- **THEN** the estimator classifies presence as `breakpoint`.

### Requirement: Single-Flight Repo and Branch Action Lease
Autonomous L2 actions MUST acquire a kernel-flock `(repo_root, branch, action_kind)` lease and `CheckCommanderYield` MUST fail closed (`action-lease-held`) when another process holds the lease.

#### Scenario: Concurrent action on same repo and branch yields cleanly
- **WHEN** one worker holds an active action lease for `(repo, branch, kind)`
- **THEN** a second acquire attempt for the same canonical tuple fails with contention and `CheckCommanderYield` returns `Yield: true` with reason `"action-lease-held"`.

### Requirement: Event-Driven Conditional GoalHold
External `GoalHold` records MUST support optional deterministic condition triggers (`on_pane_done`, `on_pr_ci`, `on_user_return`, `on_resource_ok`) that wake a held goal immediately when satisfied while keeping `NextCheck` as a fallback deadline and writing zero bytes when no trigger fires.

#### Scenario: Satisfied condition trigger wakes held matter immediately
- **WHEN** an external `GoalHold` carries `trigger_kind: "on_pane_done"` and the target pane finishes
- **THEN** `EvaluateHoldTriggers` marks `triggered_at`, `GoalResponsibility` transitions immediately from `held` to `owes-hq`, and `GoalCheckStamp` advances.

#### Scenario: Unsatisfied condition triggers perform zero disk writes
- **WHEN** `EvaluateHoldTriggers` runs while no external hold trigger is satisfied
- **THEN** the workspace store performs zero snapshot writes.

### Requirement: Situation Board API provides a structured live-correlated executive summary alongside raw Markdown
`GET /api/hq/board` and `gtmux hq --board --json` SHALL preserve `exists`, `updated_at`, and `text` while adding a deterministic, zero-LLM `structured` executive summary that parses bilingual board sections and correlates listed panes with live fleet state, host resource health, and freshness budgets.

#### Scenario: Prose-only handoff subsections serialize non-null empty entries arrays
- **WHEN** `notes/board.md` contains a `###` handoff subsection with prose paragraphs and zero bulleted entries
- **THEN** `structured.handoffs` preserves `body` and serializes `"entries": []` (never `null`) alongside non-null `decisions`, `panes`, `handoffs`, and `standing` arrays

#### Scenario: Bilingual board is parsed and correlated with live fleet status
- **WHEN** `notes/board.md` contains a live-panes table, a `Still waiting on you` / `还等你定的` decision section, a `Handoff log` / `交接记录` section, and a `Standing context` / `常备边界` section, and a client requests `GET /api/hq/board`
- **THEN** the response includes `Cache-Control: no-store`, preserves `exists`, `updated_at`, and `text`, and returns `structured` containing `freshness`, `fleet` KPIs, numbered `decisions` with suggestion detection, live-correlated `panes` sorted by operational priority, `reaped` panes, `untracked_panes` drift items, `handoffs` with stable IDs, and `standing` policy cards

#### Scenario: Unrecognized custom board format degrades gracefully
- **WHEN** `notes/board.md` uses custom prose or non-standard Markdown headings without standard tables
- **THEN** `hq.ParseBoard` returns a valid non-nil `structured` payload with `freshness`, `fleet`, and fallback `extra_sections` without panicking or dropping raw `text`

### Requirement: Web HQ Hub Situation Board renders an executive briefing conforming to UI Craft rules
The Web HQ Hub Board tab SHALL present a structured executive briefing (KPI strip, lifted pending decisions with HQ composer prefill, live-correlated pane cards with jump-to-pane, chronological handoff timeline, collapsible standing context, search/filter bar, and Raw Markdown toggle) within a bounded reading measure (`<= 960px`) with opaque sticky controls, `>= 14px` SVG stroke chevrons, and explicit hover/focus affordances.

#### Scenario: User scans global status and jumps directly to a pane or replies to a decision on Web
- **WHEN** the user opens the Situation Board tab in Web HQ Hub
- **THEN** pending decisions appear at the top with inline recommendation/reply buttons that prefill the HQ composer, fleet panes render as live-correlated status cards with clickable `%N` focus actions, shell/reaped panes collapse by default, and switching to `Raw` displays the full rendered Markdown with `_italic_` and file-link support

### Requirement: Proposals carry preventable harm tiers and sort high-impact items first
`hqworkspace.Proposal` SHALL support an optional `harm_tier` (`low`, `medium`, `high`) so active proposals sort by preventable harm weight before recency, and UI surfaces highlight `high`-harm proposals calmly without cluttering routine items.

#### Scenario: High-harm proposals rank ahead of newer medium or low proposals
- **WHEN** `OpenProposals` returns active proposals containing `low`, `medium`, and `high` harm tiers
- **THEN** `high`-harm proposals appear ahead of `medium` and `low` proposals regardless of creation timestamp, breaking ties by newest `CreatedAt` then `ID`

#### Scenario: Cross-surface Proposal cards display a calm high-impact badge only for high harm
- **WHEN** Web, Mobile (Phone/iPad), or macOS renders a Proposal card with `harm_tier == "high"`
- **THEN** the card displays a localized `High impact` / `高影响` pill without showing extra harm clutter on `low` or `medium` proposals

### Requirement: Unified Decisions ordering places Blocking items strictly above HQ Suggestions across all surfaces
Across Web, macOS, iPhone, and iPad, workspace overview and HQ hub views SHALL present decision-requiring items under a unified two-tier priority hierarchy: Blocking items (`human_input` / `needs-input`) SHALL render above non-blocking HQ Suggestions (`proposals`). `Overview` payloads SHALL include a `decisions` summary (`blocking_count`, `suggestions_count`, `total_count`).

#### Scenario: Overview payload summarizes Blocking and Suggestions counts
- **WHEN** `GET /api/hq/workspace` or `gtmux hq workspace list --overview --json` builds the workspace overview with open human-input matters and active proposals
- **THEN** `overview.decisions.blocking_count` equals the total count of open blocking human-input matters (not capped by the 3-item `human_input` preview slice), `overview.decisions.suggestions_count` equals the number of active proposals, and `overview.decisions.total_count` equals their sum

#### Scenario: Web, macOS, and Mobile render Blocking above HQ Suggestions
- **WHEN** a workspace snapshot contains both blocking `needs-input` matters and active `proposals`
- **THEN** Web (`app.js` / `hq-matter.js`), macOS (`HQWorkspaceOverview`), and Mobile/iPad (`HQOverview`) render the Blocking section before the HQ Suggestions section in visual and DOM/accessibility order

### Requirement: Owner HQ Calibration API exposes scorecard, user overrides, and omission reporting
The owner-authenticated server SHALL expose `GET /api/hq/calibration`, `POST /api/hq/calibration/override`, and `POST /api/hq/calibration/omission`, paired with `gtmux hq calibration [status|override|omission]` in CLI, allowing users across Web, macOS, and Mobile/iPad to inspect per-category judgment metrics, override category proactivity (`auto` | `normal` | `quiet`), report missed alerts (`omission`), and queue feedback items as Knowledge Base capture candidates (`best-practices` for `taken`, `corrections` for `declined`/`omission`). All proactive and calibration HTTP endpoints SHALL set `Cache-Control: no-store` and return JSON `{"error":"..."}` envelopes on errors.

#### Scenario: User overrides a category to quiet or force-active and sees immediate effect
- **WHEN** the owner sends `POST /api/hq/calibration/override` with `{ "about": "hygiene", "mode": "quiet", "reason": "No weekend reminders" }`
- **THEN** the override persists in `<HQHome>/calibration-overrides.json`, subsequent `GET /api/hq/calibration` returns `userOverride: "quiet"`, `effectiveMode: "quiet"`, and `shouldThrottle: true` for `hygiene`, and resetting `mode` to `"auto"` restores automatic SilentEvo evaluation

#### Scenario: User reports an HQ omission from UI or CLI
- **WHEN** the owner sends `POST /api/hq/calibration/omission` with `{ "what": "Missed disk >95% alert", "about": "hygiene", "harm": "high" }`
- **THEN** the server records an atomic `omission` entry in `advice.jsonl` with harm tier `high` and returns the updated calibration snapshot reflecting the incremented omission count and high-harm recovery state
