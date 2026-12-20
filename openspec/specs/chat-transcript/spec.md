# Chat Transcript Specification

## Purpose

Turn each coding agent's on-disk session log into a clean chat history — one user
prompt, the agent's reply, and the tool calls it ran along the way — so the phone
and browser can show a readable "对话/chat" view of what an agent did, not just
its raw terminal screen. The parser is agent-agnostic over a shared Turn model and
is served read-only via `GET /api/transcript`.

## Requirements

### Requirement: Parse an agent session log into ordered turns

The system SHALL parse a pane's resumable agent session log into an ordered list of
`Turn`s, each a user `Prompt` plus the agent's reply, agent-agnostically over a
shared model. It SHALL support Claude Code logs (`~/.claude/projects/<slug>/<id>.jsonl`)
and Codex rollout logs (`$CODEX_HOME/sessions/.../rollout-*-<id>.jsonl`), keyed to
the pane's session, and return an empty list when the pane has no resumable session
or no readable log.

#### Scenario: Claude log becomes turns

- **WHEN** a pane has a Claude session log with user prompts and assistant replies
- **THEN** the parser returns one `Turn` per user prompt, each carrying the reply
  that followed it

#### Scenario: Codex log becomes turns

- **WHEN** a pane has a Codex rollout log (`response_item` user and public assistant
  messages, `function_call` / `custom_tool_call`, or legacy `agent_message` / `task_complete` records)
- **THEN** the parser returns turns with the same `Turn` shape as Claude

#### Scenario: Codex speaks before its turn finishes

- **WHEN** a working Codex session writes an assistant `response_item` with phase
  `commentary` and `output_text`, then a tool call, then another commentary message
- **THEN** both messages appear as separate Chat bubbles around the tool step before
  `task_complete`, without exposing analysis/reasoning records
- **AND** a later `final_answer`, `agent_message`, and `task_complete` carrying the
  same closing text produce one final bubble

#### Scenario: Verified session without messages

- **WHEN** the pane has a verified association but no recorded messages
- **THEN** the parser returns an empty list (not an error)

#### Scenario: Missing or damaged association

- **WHEN** a pane's primary association is missing or malformed
- **THEN** history MAY recover from one independently saved, fresh frontend receipt only after exact home, location, process birth and terminal checks
- **AND** invalid, ambiguous, newer conflicting or excessive receipt evidence MUST prevent recovery
- **AND** read-only recovery MUST NOT modify the primary index or authorize terminal input or restore
- **AND** only its authenticated current bridge MAY republish its own index under the existing lease and epoch guard, from its exact fresh receipt, without replacing a valid incumbent
- **AND** unavailable association or source reads MUST be distinguished from empty history
- **AND** browser and App MUST retain displayed messages and offer clear retry guidance

### Requirement: Keep every reply segment with its interleaved steps

A turn's reply SHALL be modelled as ordered `Segments`, where each segment is one
assistant text bubble plus the tool steps that ran AFTER it (text → tools → text →
…), preserving chronological interleaving. The system SHALL keep EVERY assistant
text segment of a turn (not only the last), and attach each tool call as a `Step`
(`kind`, tool `title`, short `detail`) to the segment it followed. A `Response`
field SHALL also be derived (all segment texts joined by a blank line) for
back-compat / simple consumers.

#### Scenario: Multi-segment reply with steps between

- **WHEN** an assistant emits text, then runs tools, then emits more text in one turn
- **THEN** the turn has multiple segments in order, each text segment carrying the
  steps that ran after it, and `Response` is all the texts joined

#### Scenario: Leading tools

- **WHEN** a turn's first activity is tool calls before any assistant text
- **THEN** those steps attach to a leading segment so no step is dropped

### Requirement: Recover rejection feedback as turns

The system SHALL surface a user's tool-rejection feedback (the note typed when
declining a tool call) as part of the transcript, while NOT treating a bare
rejection with no feedback as a turn of its own.

#### Scenario: Rejection with a note

- **WHEN** the user rejects a tool call and types a reason
- **THEN** that feedback appears in the transcript

#### Scenario: Bare rejection

- **WHEN** the user rejects a tool call with no note
- **THEN** no empty turn is produced

### Requirement: Strip harness/meta noise

The system SHALL omit harness-injected and meta content from prompts and replies so
the chat shows only human-meaningful conversation, and SHALL expose one shared
sanitizer so the SAME filtering applies wherever a "last user prompt" is read (the
transcript AND the hook's `UserPromptSubmit`), so an injected block never surfaces as
a session goal or a goal-changed nudge. The filter SHALL drop: `<system-reminder>` and
`<task-notification>` blocks — whether properly closed OR truncated/unclosed (a
streamed fragment such as `<task-notification> <task-id>…</` must not survive);
command wrappers and meta-prompts; `[SYSTEM NOTIFICATION …]` notices; and gtmux's own
`[gtmux] …` nudge lines echoed back into a pane (its own event lines must never read
back as a user goal). A prompt that is ONLY injected content collapses to empty and is
dropped; injected content appended to a real prompt is trimmed off, leaving the real
prompt.

#### Scenario: Meta prompt hidden

- **WHEN** a log line is a harness/meta prompt rather than a real user instruction
- **THEN** it is not shown as a user turn

#### Scenario: A truncated task-notification is not a goal

- **WHEN** a "user" prompt is an unclosed/streamed `<task-notification>` fragment (no
  close tag), a `[SYSTEM NOTIFICATION …]` notice, or a `[gtmux] …` nudge echoed back
- **THEN** the sanitizer yields no real prompt, so it becomes neither a session goal
  nor a goal-changed nudge

#### Scenario: Injected content trailing a real prompt is trimmed

- **WHEN** a real user prompt has an injected block or `[gtmux]` line appended
- **THEN** only the real prompt text remains

#### Scenario: A Desktop question reply is readable conversation

- **WHEN** a leading complete `send_user_message_question_reply` envelope contains
  the known answer/question/questionItemId schema and a valid input-request item ID
- **THEN** one answer renders as the answer text, without transport tags, JSON or IDs
- **AND** multiple answered questions retain their question/answer associations in order
- **AND** trailing user text is retained, and transcript, goal and receipt readers use
  the same cleaned text
- **AND** quoted examples, incomplete envelopes and unknown schemas remain visible
  rather than being discarded

### Requirement: Incremental tail cache

The system SHALL cache parsed turns per session and, when a log grows, re-parse from
the saved start of the last turn rather than re-reading the whole log — extending an open turn in
place, splicing on new turns, and never duplicating or dropping turns. It SHALL cap
how much tail it reads and how many turns it retains.

#### Scenario: Log grows

- **WHEN** the session log gains content since the last parse
- **THEN** the cache re-parses from the saved last-turn start, updates the open turn and
  appends new turns, without duplicating earlier turns

#### Scenario: A log rewritten at the same size, or replaced

- **WHEN** the log is rewritten in place without changing its size (its modification time
  moves), or replaced by another file at the same path (its file identity changes)
- **THEN** the cache parses it again and the transcript's validator (the HTTP ETag) changes,
  rather than serving the old turns under the old tag. Change is judged by size,
  modification time and file identity, so a same-size rewrite that also restores the old
  modification time on the same file is not detected

### Requirement: The served transcript is bounded by size, not only by turn count

The system SHALL bound the transcript payload it serves by its SIZE, keeping the most
recent turns that fit a byte budget and dropping older ones. A bound on the NUMBER of
turns is not sufficient and SHALL NOT be relied on alone: turns vary in size by orders of
magnitude, so a turn count cannot imply a payload a client can hold — a session well
under any reasonable turn cap has produced a payload large enough to exhaust a phone's
memory on parse and render. The system SHALL report how many turns were dropped, so a
client can tell the user the history is truncated instead of presenting a partial
conversation as if it were complete. It SHALL always serve at least the most recent turn,
even when that single turn exceeds the budget, since serving nothing is worse than
serving the part the user is looking at.

#### Scenario: A long conversation is truncated to its tail

- **WHEN** a session's parsed history exceeds the payload budget
- **THEN** the most recent turns that fit are served, the older ones are dropped, and the
  response reports how many were dropped

#### Scenario: A short conversation is served whole

- **WHEN** a session's parsed history fits within the budget
- **THEN** every turn is served and nothing is reported as dropped

#### Scenario: One oversized turn is still served

- **WHEN** the single most recent turn is by itself larger than the budget
- **THEN** it is still served, rather than returning an empty history

### Requirement: A conversation that was started over is announced as such

The system SHALL report when a session BEGAN by starting the conversation over — the
agent's `/clear` or `/new`, including the one `gtmux hq --rotate` types on a supervisor's
behalf — together with when it happened. This is distinct from truncation and SHALL NOT
be reported as it: a reset does not itself count as dropped turns. What came before lives
in a previous session log. The default request reads the pane's current resume record;
an HQ request with `earlier=N` can prepend earlier sessions from its recorded replacement
chain, as described in the [HTTP contract](../../../api/contract.md#get-apitranscriptidn--the-panes-parsed-chat-history-read-only).
The byte budget applies independently, so a reset and dropped turns can both be reported.

Only the live supervisor pane SHALL follow or advertise the HQ replacement chain.
The predecessor lookup SHALL retain only handoff links and incrementally read complete
journal lines appended since its previous lookup. An unchanged poll SHALL NOT decode
the retained lifecycle journal again. Rotation, replacement and truncation SHALL
rebuild from the retained generations; incomplete lines SHALL wait for completion.

#### Scenario: A worker opens Chat

- **WHEN** a non-supervisor pane requests its transcript, including with `earlier=N`
- **THEN** only its current session is served and no HQ predecessor is advertised

#### Scenario: Repeated HQ history checks

- **WHEN** HQ's transcript is polled repeatedly without a journal append
- **THEN** predecessor lookups reuse their handoff index without decoding journal records

Announcing it is required because otherwise a reset is indistinguishable from a fault. A
cleared supervisor shift served three reply bubbles where the shift before it had
hundreds, and the emptiness was diagnosed as a truncation bug that did not exist.

The judgment SHALL be the session's FIRST non-meta user entry — a reset session opens
with the slash invocation itself — so it stays a bounded read of the log's head however
large the log has grown, and so a reset typed mid-session (which starts its own log
anyway) cannot be misattributed to a session that did not begin with one.

Where an agent's log does not record the invocation, the system SHALL make no claim
rather than an unfounded one.

#### Scenario: A cleared session

- **WHEN** a session's log opens with a `/clear` (or `/new`) invocation and its served
  history fits the byte budget
- **THEN** the transcript response reports the reset kind and the time it happened, and
  reports nothing as dropped

#### Scenario: An ordinary session

- **WHEN** a session's log opens with a real prompt, or with a slash command that does
  not start the conversation over
- **THEN** no reset is reported

#### Scenario: An agent whose log does not record it

- **WHEN** the session belongs to an agent whose log has no record of such an invocation
- **THEN** no reset is reported, rather than one inferred from other evidence

### Requirement: A binding that has stopped moving is reported, not rendered as calm history

A pane's chat is served from the transcript its resume binding names. When that binding
goes stale — the agent moved the conversation to another session id and gtmux did not
learn of it — the served history is a complete, quiet, hours-old conversation that is
indistinguishable from a session that simply has nothing new to say. That silence is the
failure mode, so the system SHALL make it observable.

`gtmux doctor` SHALL report a bound pane when a newer conversation beside its log has
not been claimed by any pane. "Beside" is the agent's own layout. For Codex, whose date
directories hold every project's rollouts, it is a rollout whose session metadata names
the same working directory, identified by the session id that metadata records rather
than by its file name. For other agents it is a log with the same extension in the same
directory, identified by its file name without the extension. The candidate's last
message must lead the bound log's last message by more than ten minutes and be less than
two hours old.
The report SHALL name the pane and the age of its bound log's last message. A binding
whose last-message time cannot be read SHALL NOT be diagnosed from that absence alone.
Tmux window activity and a file's modification time alone SHALL NOT establish staleness.

This is the rule delivered by #846, after its initial window-activity comparison
flagged neighbouring panes. The [dated proposal](../../changes/archive/2026-08-18-hook-pane-identity/proposal.md)
preserves that initial design; the comparison here describes the delivered calibration.

#### Scenario: A recent unclaimed conversation leads the bound log

- **WHEN** an unclaimed conversation beside the bound log has a message from three
  minutes ago and the bound log's last message is five hours old
- **THEN** `doctor` reports that pane's binding as stale, with the pane id and the age

#### Scenario: A quiet session is not an error

- **WHEN** the only newer conversation belongs to another pane or has itself been
  quiet for at least two hours
- **THEN** that conversation does not establish a stale binding

### Requirement: The chat view refreshes without needing a status change

The mobile chat SHALL keep its history current while the view is open, rather than
refetching only when the pane's status flips or the phone sends a prompt. A pane whose
status is itself stuck cannot flip, so a status-only trigger can never recover — which is
how a reader was left looking at five-hour-old history on a working pane.

`GET /api/transcript` SHALL support conditional requests so this polling is cheap: it
SHALL return a validator derived from the underlying log, and SHALL answer `304 Not
Modified` when the caller presents a matching validator.

#### Scenario: New turns appear without a status flip

- **WHEN** the chat view is open and the bound transcript grows while the pane's status
  does not change
- **THEN** the new turns appear

#### Scenario: The HQ console stays current while idle or waiting

- **WHEN** the HQ console is on screen, HQ is idle or waiting, and its conversation gains a
  reply without a status change
- **THEN** the reply appears on the next poll, on the phone and the iPad layout alike

#### Scenario: Polling an unchanged transcript is nearly free

- **WHEN** the client polls with the validator it was last served and the log has not
  changed
- **THEN** the server answers `304` with no body

### Requirement: A turn says who delivered its prompt

A served turn SHALL carry the SENDER of its prompt whenever gtmux itself delivered that
prompt on someone else's behalf, and SHALL carry nothing when it did not.

The reader's own channels are not senders. Typing in the pane, sending from the phone, and
sending from the browser are all the person reading the conversation, and a turn from any
of them SHALL be unmarked, which is how every turn renders today.

Attribution SHALL come from gtmux's own record of the delivery, never from the prompt's
text: the audit journal records each delivery's target pane, a bounded head of its payload,
and the sender in the action log's actor vocabulary. A turn is matched to a delivery by
pane and by a normalized head of the text, case and whitespace folded.

An unmatched turn SHALL be unmarked rather than guessed. The journal is rotated by size, so
a turn older than the journal cannot be attributed, and saying nothing is the only honest
answer available.

#### Scenario: The supervisor relays an instruction

- **WHEN** HQ sends a message into a worker's pane
- **THEN** that turn is served marked as HQ's, and the chat draws HQ's own mark rather than
  the reader's avatar

#### Scenario: HQ's message is shown whole

- **WHEN** a turn marked as HQ's carries a prompt long enough that the phone and iPad chat
  would collapse it (over 600 characters or 12 lines) behind a "Show all" toggle
- **THEN** that prompt is shown in full with no toggle, because HQ's message is what the
  reader is there to read; a long prompt from the reader or from another session is still
  collapsed, and the browser mirror, which never collapses a prompt, is unchanged

#### Scenario: The reader sends from their phone

- **WHEN** the person reading sends a message from the phone or the browser
- **THEN** the turn is unmarked, because it was them

#### Scenario: Another agent dispatches a task

- **WHEN** one agent delivers a task into another agent's pane
- **THEN** that turn is marked with the sending session, so a dispatch is not read as the
  reader's own instruction

#### Scenario: Nothing to join against

- **WHEN** a turn is older than the audit journal, or no delivery matches it
- **THEN** it is served unmarked, and renders exactly as it did before this existed

#### Scenario: A closed DSH terminal remains attributable in external history

- **WHEN** a DSH terminal has closed and the reader opens its saved conversation
- **THEN** retained successful delivery evidence joined to the exact harness, home,
  session and native public-message sequence SHALL preserve HQ or agent sender identity
- **AND** repeated text, another home/session, failed/refused sends, reused sequences,
  stale timestamps and tied evidence SHALL NOT claim a prompt
- **AND** the same sender rule SHALL apply to a currently managed DSH pane; phone/browser
  actors SHALL remain unmarked, and internal native sequence evidence SHALL NOT be serialized
- **AND** incremental bounded journal evidence SHALL be reused; an unchanged request SHALL
  not decode the entire journal, and late sender evidence SHALL invalidate the validator
- **AND** historical attribution SHALL NOT restore an expired terminal binding or grant follow/input

### Requirement: Every served turn carries its source agent identity

Every transcript turn SHALL carry the canonical agent key of the session that produced it.
The current session identity SHALL come from its resume binding. A prior HQ session SHALL use
the agent key persisted in its replacement record; legacy links may use unique log-based
inference. If identity remains ambiguous, the server SHALL not label that turn as another
agent.

#### Scenario: HQ switches from Claude to Codex

- **WHEN** the phone loads a history chain containing a Claude predecessor and a Codex current
  session
- **THEN** each turn carries its own source agent and the reader can distinguish the boundary

### Requirement: Codex user prompts support current and legacy rollout records

The Codex transcript parser SHALL read user input from both legacy `event_msg.user_message`
records and observed `response_item` message records with `role: user` and `input_text` blocks.
It SHALL filter injected repository instructions and environment context, collapse duplicate
representations of the same adjacent prompt, and continue past unknown records.

#### Scenario: Current Codex rollout records a user prompt

- **WHEN** a Codex rollout contains a user `response_item` followed by recognized reply events
- **THEN** the chat shows that prompt paired with its reply and omits injected setup text

### Requirement: Owners can read verified desktop conversations
The system SHALL resolve a verified Codex thread ID in the configured home to bounded public transcript turns. Owner and paired-device reads SHALL be allowed without enabling HQ follow. Guest requests SHALL be rejected before reading a transcript. Unknown identities and unavailable/ambiguous home scopes SHALL be rejected; unavailable or failed reads SHALL not masquerade as an empty completed conversation. Reading SHALL not change follow, notification or knowledge permissions.

#### Scenario: A status-only conversation is opened
- **WHEN** its owner opens a verified desktop conversation whose HQ follow is off
- **THEN** prompts, public commentary, tools and answers can be read without opting into HQ follow

#### Scenario: A guest tries an arbitrary session
- **WHEN** a guest calls the desktop transcript endpoint
- **THEN** no transcript dependency is invoked and the request is forbidden

### Requirement: Desktop conversation readers update safely
The first-batch phone, iPad and native Mac readers SHALL update public conversation content while open, including intermediate replies before a final answer. Reads SHALL be serial, stop when closed or inactive, and ignore responses belonging to a prior session/server/home. The HTTP reader SHALL use conditional revisions covering all resumed rollout files. A transient failure SHALL preserve already displayed history and expose a retry/error state. Readers SHALL provide no terminal, composer, approval action or adoption action. Follow settings SHALL remain a separate affordance. Web remains a status diagnostic surface for these conversations in this batch.

#### Scenario: A continuation publishes commentary
- **WHEN** a resumed rollout adds public assistant text during a running turn
- **THEN** the next reader update includes it without waiting for turn completion

#### Scenario: A slow old request completes
- **WHEN** the user switched conversation, server or home before that response arrived
- **THEN** the response cannot populate the new reader

#### Scenario: The app is backgrounded or reader closed
- **WHEN** the reader stops being active
- **THEN** scheduled reads stop and outstanding responses cannot update its closed state

### Requirement: Conversation reading does not acquire control
History readers SHALL use bounded stored public history until a safe existing-backend
observer is validated. Reading SHALL NOT resume a thread, start a backend, submit input,
change consent or acquire a writer. CLI-created threads SHALL use the same reader as
Desktop-created threads. Explicit foreign home requests SHALL fail before content reads;
ID-only requests SHALL fail when recorded scopes are ambiguous.

#### Scenario: Read a CLI-created thread
- **WHEN** an owner opens its verified public history
- **THEN** bounded history and public intermediate updates SHALL be returned without control or consent changes

#### Scenario: Fork shares a tree root
- **WHEN** metadata contains a thread ID and a different tree-root sessionId
- **THEN** the root SHALL NOT resolve to that fork's content

### Requirement: Codex history retention is independent of tool log volume
Codex conversation loading SHALL retain the most recent parsed turns up to the
existing cache limit, even when intervening non-chat records exceed the raw tail
byte limit. Non-chat records SHALL NOT consume the conversation retention budget.
The loader SHALL preserve ordered prompts and public assistant segments without
changing the original log. Existing HTTP turn and payload limits still apply.

#### Scenario: Tool output exceeds the raw tail limit
- **WHEN** two user turns are separated from the file end by more than 64 MiB of tool output
- **THEN** both turns remain available from the transcript loader in order
- **AND** collapsing their replies does not combine the turns

#### Scenario: A long active turn grows
- **WHEN** new complete records are appended to a cached Codex rollout
- **THEN** the loader reads from its last complete-record offset
- **AND** updates the active turn without mutating previously returned snapshots

#### Scenario: Partial record and log replacement
- **WHEN** the last record is only partially written
- **THEN** it remains pending and is parsed once after completion
- **WHEN** the log shrinks, is replaced or is rewritten at the same size
- **THEN** the cache is rebuilt from the current file

### Requirement: Bound reusable legacy transcript retention

The legacy Claude/Codex loader SHALL retain at most 16 parsed files under a conservative 32 MiB cache accounting budget and evict entries unused for 24 hours on subsequent cache access. Eviction SHALL discard reusable parses only, preserving source history, returned content, file-identity replacement checks and incremental append behavior. Oversized histories MAY be returned without being cached. This budget SHALL NOT be represented as a process RSS limit or a bound for separate native readers.

#### Scenario: A reader visits many large histories

- **WHEN** parsed histories exceed the retained byte or entry budget
- **THEN** least-recently-used entries are evicted and a later read reconstructs the same public history from its source

#### Scenario: A cached file is replaced or expires

- **WHEN** the file identity changes or its idle time reaches 24 hours
- **THEN** the next read reloads the file instead of returning the old parse

### Requirement: Inspect the participant without changing conversation state

The system SHALL open a participant profile from a message avatar, retaining
reading position, draft and disclosure state. Human profiles SHALL use the agreed
human identity and Dune quotation. Agent profiles SHALL describe the identified
participant and distinguish historical message facts from current runtime facts.

#### Scenario: Historical speaker

- **WHEN** a reader opens an older message or another agent's sender avatar
- **THEN** no facts from the current pane, account or installed binary are borrowed

### Requirement: Collect scoped native profile facts

The system SHALL share profile data through the Go core, use per-agent native
contracts, keep subscription, task mode, permission, variant and reasoning facts
distinct, and omit unsupported fields. Missing facts SHALL remain unrecorded.
Reading SHALL NOT run model turns or execute user configuration. Sensitive process
arguments SHALL be omitted before persistence; profile access SHALL require owner
scope and a verified conversation binding.

#### Scenario: Guest or ambiguous session

- **WHEN** a guest requests a profile, or its conversation binding is ambiguous
- **THEN** private profile facts and process evidence are not returned

### Requirement: Fold each reply at its own content boundary

The system SHALL support independent per-turn reply folding with an attached
copy/share/fold footer, a two-line collapsed preview and full-text copy/share.
Global reply folding and tool-card disclosure SHALL remain separate controls.

#### Scenario: Fold in globally expanded mode

- **WHEN** a reader collapses one reply while other replies are expanded
- **THEN** only that reply folds and its avatar remains independently actionable

### Requirement: Profile loading and launch observations have explicit scope

The participant dialog SHALL show an explicit, stable loading state before a profile request settles, without flashing unrecorded or previous-target facts. Failed reads SHALL offer Retry; successful empty results SHALL state that facts were not recorded. A message's historical model, tier and options SHALL remain unchanged when inspecting runtime evidence. A separate on-demand current-profile request MAY show the latest recorded sanitized chain/time only for the same verified source session and agent. Its section SHALL label the current observation scope and SHALL NOT claim live ownership or message-time ancestry. A current header profile SHALL reuse its current response. Stitched older sessions and other senders SHALL NOT borrow another runtime. Missing chains SHALL be explicit.

#### Scenario: First profile read is delayed

- **WHEN** a reader opens an avatar and the request is pending
- **THEN** a labelled placeholder appears at a stable dialog height, without an unrecorded-data notice

#### Scenario: Inspect a message's same-session current chain

- **WHEN** historical facts are visible and the reader opens the current-chain disclosure
- **THEN** only the separately verified same-session chain/time appears, without replacing historical facts with current values

#### Scenario: Tmux radar row has no session ID

- **WHEN** a message has a source session ID but its tmux radar row identifies only a pane
- **THEN** the reader can request the current chain with that pane and the message's session ID; the server verifies its current binding and the client verifies the returned session and agent before displaying or copying observations
- **AND** a changed or closed binding offers an explicit failed read without falling back to another session's runtime

#### Scenario: DSH native bridge captures ancestry

- **WHEN** a DSH Web or terminal bridge starts a direct hook child for a native identity event
- **THEN** it permits bounded ancestry capture before the child loses its parent, without marking it as an already reparented worker or deriving input authority from the Web host
- **AND** missing past observations are not filled with a later process tree

#### Scenario: Changed target or invalid current binding

- **WHEN** the target changes during a read or a current response identifies another session or agent
- **THEN** late or mismatched facts/chain are not displayed or copyable

### Requirement: Compact profiles preserve identity scope

The participant dialog SHALL fit settled content within its viewport limit, retain
scrolling for longer details and show a stable labelled placeholder while loading.
Known provider identifiers SHALL use canonical brand casing in display only;
unknown/custom identifiers and raw metadata SHALL remain unchanged. An HQ profile
SHALL explain its coordinating role. A message sender's recorded agent and the
current supervisor's agent SHALL be explicitly distinct. Current HQ identity SHALL
come only from an unambiguous supervisor row on the same connected server;
missing historical identity SHALL NOT be inferred from the recipient or current HQ.
The global reply-fold control SHALL display brand-coloured localized Collapse all
or Expand all text, separate from per-reply and tool disclosures.

#### Scenario: HQ sender has no historical agent identity

- **WHEN** an HQ sender profile has no recorded agent but the connected server has one supervisor
- **THEN** the profile explains HQ's role and labels that supervisor's agent as current only, without claiming the message-time agent or borrowing the recipient's facts

#### Scenario: Custom provider identifier

- **WHEN** a provider fact identifies a custom gateway rather than a recognized provider
- **THEN** its identifier is displayed unchanged and its raw fact remains intact

### Requirement: Mobile conversation identity has balanced optical size

Mobile HQ sender and participant-profile avatars SHALL use gtmux's pane-grid brand
mark while retaining the HQ sender caption. The official DeepSeek whale SHALL use
80% of the avatar width and height on a full white tile; the avatar frame, other
agent images and unavailable-image monograms SHALL keep their existing sizing.
Missing HQ message-time agent identity SHALL appear as a secondary explanation.
Current HQ details SHALL be collapsed by default behind a minimum 44pt disclosure,
and preserve same-client, live-connection and unique-supervisor identity guards.

#### Scenario: Inspect an HQ sender without a recorded harness

- **WHEN** the reader opens an HQ sender profile with no message-time agent type
- **THEN** the gtmux avatar and role description remain visible with a small explanation
- **AND** current supervisor information appears only after expanding Current HQ
- **AND** that information does not replace the message's missing historical identity

### Requirement: Conversations expose live terminal interaction
A managed tmux conversation SHALL expose pending input even when numbered choices cannot be parsed. It SHALL provide a bounded current-screen view and explicit keyboard input without requiring a switch to Terminal. The card SHALL appear only while waiting and SHALL fold after a numbered response and disappear when work resumes. It SHALL NOT add a separate Interact mode or duplicate the composer keyboard. Scope and input permissions SHALL remain authoritative. Failed/stale reads SHALL not leave old choices actionable; external read-only conversations SHALL not gain input.

#### Scenario: Unrecognized picker
- **WHEN** a waiting tmux conversation has no safe numbered choices
- **THEN** Chat shows a current-screen preview and explicit keys for the reader to operate it
- **AND** no choice or default is invented

#### Scenario: Missing wait signal
- **WHEN** a managed conversation has no identified wait
- **THEN** the existing composer Keys and Terminal remain available without changing agent status
- **AND** no separate Interact entry or automatic prompt polling is added

### Requirement: Native external readers align with conversation interaction semantics

The native external reader SHALL group assistant segments by turn with one participant header. Human prompts SHALL use the right-hand avatar and bubble without a redundant You heading; HQ/agent prompts SHALL retain their source label. The reader SHALL preserve core prompt attribution, render public Markdown and display compact source information. It SHALL offer local reply and global folding, icon-only copy/share with accessible names, and structured tool groups with operation icons and a scrollable recorded-input inspector. Copy/share SHALL include the complete recorded textual reply even when folded. Missing or truncated tool evidence SHALL be explicit and SHALL NOT imply execution success. Native colours SHALL follow light/dark appearance. Initial/latest navigation SHALL be bounded and ordinary refresh SHALL preserve deliberate historical reading. The implementation SHALL reuse existing native reading/avatar/copy/positioning primitives and keep the read-only CLI contract, polling and scope rules.

#### Scenario: A prompt was sent by HQ

- **WHEN** the core attributes a prompt to HQ or another agent
- **THEN** its native reader shows that sender and does not label it as the human reader

#### Scenario: A long tool input is inspected

- **WHEN** the user expands a recorded command or delegation call
- **THEN** the original recorded whitespace, working directory and truncation notice are available, with scrolling and copying
- **AND** collapsing the reply retains a preview and full textual copy/share actions

### Requirement: Working-screen previews are opt-in
Phone and iPad conversations SHALL default to a compact working/thinking row with known elapsed time, an explicit Show live view / Hide live view disclosure and an accessible expanded state. The screen preview SHALL be bounded and scrollable and SHALL mount only while expanded. Ordinary screen/transcript refresh SHALL preserve the reader’s choice. The reader’s choice SHALL survive radar timestamp corrections and working/waiting/idle transitions within the same mounted conversation. A different server, pane or source session SHALL start collapsed. An unknown start SHALL not invent elapsed time. Pending input/choices and the existing composer keys SHALL remain independently visible and operable. Native/read-only conversations without a terminal screen SHALL retain the status without an empty preview disclosure.

#### Scenario: Inspect progress without persistent raw output
- **WHEN** a working conversation receives terminal output
- **THEN** only the compact status row appears by default
- **AND** tapping its disclosure reveals the screen and tapping again hides it
- **AND** an ordinary refresh preserves that choice

#### Scenario: Status observations change while inspecting progress
- **WHEN** the radar timestamp changes or the same conversation briefly leaves working and returns
- **THEN** the working preview retains the reader’s expanded or collapsed choice
- **AND** while waiting, its prompt and choices remain available independently

#### Scenario: Inspect another conversation
- **WHEN** the reader switches to a different server, pane or source session
- **THEN** its working preview starts collapsed

### Requirement: Shared attachment envelope normalization

Observed complete local-image prompt envelopes SHALL become Markdown image links
in the shared public transcript. Code examples, malformed envelopes and external
paths SHALL remain literal. Original provider logs SHALL remain unchanged.

#### Scenario: Read the same image prompt on App and Web

- **WHEN** a prompt contains an observed local image envelope outside a code block
- **THEN** every transcript consumer receives the same escaped Markdown destination
- **AND** file resolution still verifies that destination against its conversation

### Requirement: Codex structured and freeform tool-call compatibility
The shared Codex transcript reader SHALL retain both `response_item/function_call` with JSON-string arguments and `response_item/custom_tool_call` with literal input. Code-mode custom exec SHALL display as a code step while legacy JSON exec remains a command. Original submitted text SHALL use existing UTF-8 input/turn limits. Partial records SHALL be retried without emitting duplicate steps. Results, reasoning and mirrored item-completed events SHALL remain excluded; code text SHALL NOT be interpreted as evidence that nested tools ran.

#### Scenario: Interleave new code calls and old wait/command calls
- **WHEN** a rollout contains both freeform code input and structured wait or command calls
- **THEN** each public call appears once in source order in the shared Chat/Trace model with its recorded input
- **AND** tool output and internal reasoning remain absent

#### Scenario: Append a long freeform call
- **WHEN** a freeform record is partially written and then completed
- **THEN** the completed call appears once with a valid UTF-8 bounded input and a truncation marker when required

### Requirement: Bounded recorded context with audience isolation
The shared transcript reader SHALL preserve explicitly recorded known harness context
separately from human prompts, assistant prose and calls. It SHALL NOT ingest private
reasoning or tool results as context. Prefix records SHALL attach before the next real
prompt without creating a fake turn. Complete known harness envelopes in Codex/Claude
input, known Kimi origins and public DSH injection appends SHALL be supported;
unsupported logs SHALL NOT trigger reconstruction. Each record SHALL be UTF-8 bounded
to 8 KiB, and each turn to 32 context records / 64 KiB, with retained truncation marked.
Context SHALL count towards existing cache/response budgets. Compatible readers SHALL
opt in with context=1; older readers SHALL retain the original public-message segment
shape. Opted-in owner/full-scope paired transcripts MAY include additive segments[].context;
guest responses SHALL strip it
and empty context-only segments, with audience-separated conditional revisions.

#### Scenario: Append after prefix instructions
- **WHEN** a log contains only known prefix context and later receives a real user turn
- **THEN** incremental parsing retains the context once before the real prompt
- **AND** no context text becomes a human message or public response

#### Scenario: Read the same pane with owner and guest credentials
- **WHEN** owner, paired and guest readers request a context-bearing transcript
- **THEN** owner and paired readers receive context and the guest receives original public messages without context-only segments
- **AND** an owner conditional revision cannot reuse its representation for the guest

#### Scenario: Read examples and unsupported records
- **WHEN** text contains inline, fenced or incomplete harness examples, private thinking, tool output or an unsupported provider record
- **THEN** no context is reconstructed from those records

#### Scenario: Keep an older App readable during a server upgrade
- **WHEN** an owner client requests a transcript without the context capability query
- **THEN** context and empty context-only segments are omitted
- **AND** its conditional revision cannot reuse the opted-in reader representation

### Requirement: Public turns carry stable opaque source positions
Transcript parsers SHALL attach an optional opaque record_id derived from source position, scoped by the conversation. JSONL offsets SHALL remain stable through incremental reads and tail limits; distinct source files SHALL not share offset identities. DSH public append sequence SHALL identify its recorded turn without exposing replay state or creating an input capability. Older consumers MAY ignore this additive field.

#### Scenario: Identical clockless prompts and a growing reply
- **WHEN** multiple equal prompts are parsed, older history is requested and the active reply grows
- **THEN** each recorded turn keeps its distinct record_id

### Requirement: Complete selected tool input on reader intent
The server SHALL retain bounded tool previews for polling and provide an optional original-call reference for a complete selected input read. The authenticated read SHALL independently verify session/home, source identity and position, call ordinal and content hash. It SHALL exclude tool results, unrelated arguments and context, deny guests and fail explicitly for missing, rewritten, incomplete or oversized records.

#### Scenario: A later call exhausts a turn preview
- **WHEN** a visible call has no remaining preview budget and the reader opens its details
- **THEN** a compatible owner/full-paired reader can retrieve its complete original selected input without widening regular transcript polls
- **AND** copying cannot silently use a partial preview as complete source

### Requirement: Bounded earlier trace pages with source turn positions
The system SHALL retain each turn's one-based position within its source session before newest-turn limits or byte budgets are applied. A supported source history SHALL be reachable in earlier pages of at most 50 turns, independently bounded by the transcript response budget. History cursors SHALL identify an anchor in an authorized source session and SHALL NOT authorize another conversation or expose filesystem paths.

#### Scenario: Long session tail
- **WHEN** a session has 167 parsed turns and the newest response retains ten
- **THEN** their source positions are 158 through 167, and the oldest returned turn offers an earlier-page cursor

#### Scenario: Earlier than the newest-turn cache
- **WHEN** the reader loads pages older than the cache's retained turns
- **THEN** the system reads canonical source boundaries, returns the adjacent earlier page, and preserves original turn positions

#### Scenario: Live update during historical reading
- **WHEN** a reader has opened earlier pages and a newer snapshot arrives
- **THEN** overlapping records are updated without discarding explicitly loaded history, folds, selection or the visible scroll anchor
- **AND** a nonoverlapping snapshot is not silently joined across an unobserved gap; the reader can explicitly return to latest records

#### Scenario: Changed source or denied connection
- **WHEN** the cursor's session, source identity or anchor no longer matches, or the connection cannot read that conversation
- **THEN** the history page fails explicitly, existing displayed records remain available for retry, and the existing pane/home and guest context restrictions apply

### Requirement: Codex native action records supplement code mode

The shared transcript reader SHALL accept supported typed native item_completed
CommandExecution, FileChange, McpToolCall and recorded web-search actions alongside
original response calls. Explicit parsed command categories MAY supply unambiguous
read/list/search operations. Mixed/unknown commands SHALL stay generic. File changes
SHALL expose selected recorded change/status data with bounded previews and the
existing scoped full-input reader, labeled as recorded changes rather than original
patch arguments. Exact call ID plus normalized tool identity SHALL deduplicate
mirrors across incremental reads. Different calls with identical text SHALL remain.
The implementation SHALL NOT infer executed calls from JavaScript source or retain
reasoning, generic extension telemetry, tool results, stdout/stderr or unrelated MCP
configuration. Browser and native Chat/Trace SHALL reuse these core facts.

#### Scenario: Code mode edits a file

- **WHEN** an outer code call is followed by an actual FileChange record
- **THEN** Chat and Trace expose the file change and its selected details
- **AND** ordinary refresh does not add a duplicate row or lose its full-input identity

#### Scenario: Native and response records mirror a call

- **WHEN** records carry the same actual call ID and compatible tool identity
- **THEN** they produce one tool row while retaining original recorded input
- **AND** private result or reasoning text cannot create a file action

### Requirement: Read recorded native tool details on demand

The system SHALL preserve bounded selected inputs in ordinary transcript polls and expose only bounded metadata for recorded Codex native MCP/command completions. Their arguments/results SHALL be recoverable through the existing authenticated owner/full-paired exact-record reader, without widening guest access or retaining result bodies in transcript caches. Structured credential fields and binary MCP blocks SHALL be filtered and identified as filtered.

#### Scenario: Service query includes parameters and a recorded result

- **WHEN** a native service call records repository/hash parameters and structured or textual output
- **THEN** App and Web Chat/Trace use shared analysis to show the actual tool, provider, recorded status/duration, named parameters and the recorded result
- **AND** Preview and Raw are useful even when no command/path field was selected
- **AND** missing, empty, error, loading and failed-read states remain distinct

#### Scenario: Native completion mirrors an earlier invocation

- **WHEN** the exact call ID and normalized tool identify an earlier invocation
- **THEN** it remains one chronological call with the original input/ref intact and a separate exact native detail reference
- **AND** unrelated IDs remain distinct, and stale or foreign-session references cannot select another record

#### Scenario: Large result is opened

- **WHEN** a recorded detail fits the existing 32 MiB source-record bound but is too large for a compact reader
- **THEN** the visible content is explicitly paged and complete section copying remains available
- **AND** oversized, incomplete or rewritten records fail explicitly rather than appearing complete

### Requirement: Recent chat reads preserve full source history
The pane transcript endpoint SHALL support an opt-in recent window of at most20 turns before its existing byte budget. The default API SHALL remain compatible, original source ordinals and history cursors SHALL remain intact, and cache eviction SHALL NOT truncate requested public content.

#### Scenario: Large cached tail and explicit earlier page
- **WHEN** a large session exceeds the parse retention budget and a reader requests its recent window
- **THEN** a bounded whole-turn tail MAY be cached, a larger request beyond coverage SHALL still read its complete requested range, and an authorized earlier-history request SHALL resolve its cursor without first parsing a redundant recent window

### Requirement: History paging respects refusal and newer reading intent
The shared React Native Chat reader SHALL retire all snapshots already observed for the current reader after a pagination authorization refusal. Rolling recent updates or reusing an old snapshot SHALL NOT hide that refusal; only a newer authorized source snapshot MAY restore content. Jump to latest SHALL invalidate an in-flight page in both continuous and disconnected history, retire stale UI continuations and prepend anchors, and preserve existing identity, deadline and incremental mount limits.

#### Scenario: Polling advances before an earlier page is refused
- **WHEN** the recent source window changes during a page request and that page then returns 401 or 403
- **THEN** the current and previously observed snapshots remain retired with a visible refusal until newer authorized source data arrives
- **AND** an old reader failure cannot retire a new selected session

#### Scenario: A late page returns after Jump
- **WHEN** the reader chooses the latest window before a pending page or its layout callback settles
- **THEN** the old operation cannot expand that window or apply a history offset, even before the Jump animation ends
- **AND** deliberate later expansion still uses the current authoritative cursor and valid cached history

#### Scenario: A quiet conversation recovers after a refused page
- **WHEN** pagination is refused and subsequent conditional reads reuse the retired snapshot
- **THEN** explicit Retry in Detail and HQ SHALL retire a pending read and request a complete recent response without its previous ETag
- **AND** only a successful current-reader response restores content; failed retries and late or old-reader responses SHALL NOT restore it
- **AND** ordinary polling and automatic Codex prompt refresh SHALL retain conditional-read behavior and in-flight coalescing, without cancelling a slow valid response

### Requirement: Explicit owner-only historical observation reads

The pane transcript endpoint MAY provide an owner-only historical observation with explicit observation=1 when current association is unavailable and verified historical evidence is sufficient. Ordinary reads SHALL retain their contract. Observation reads SHALL keep existing response/recent/page bounds, distinguish last-known history in response state and conditional responses, and SHALL NOT stitch unverified earlier HQ sessions or alter live metadata. Supported UI SHALL visibly restrict Chat sending while history is last-known; a verified response may remove that restriction without replacing unchanged turns.

#### Scenario: Conditional read changes association state
- **WHEN** an explicit observation read receives an unchanged response with verified conversation state
- **THEN** existing turns remain visible and the last-known-only Chat restriction is removed

### Requirement: Recorded Activity action facts

Optional action metadata SHALL distinguish a recorded skill read, web search, page open and page find across all supported agent adapters and shared App/browser/Trace presenters. Distinct file target counts SHALL describe one invocation without increasing real call counts. Explicit methods, complete known web argument structures and canonical recorded skill-read paths MAY supply these facts; shell text, results, arbitrary filenames and incomplete or mixed operations SHALL NOT invent them. For native `dsh` and `opencode` `skill` tool invocations only, the parser MAY also recognize `name` or `id` alongside `skill` when all present non-empty values agree, and SHALL reject empty or conflicting values. For native `dsh` `web_search` invocations lacking a scalar `query`, the parser MAY format a comma-separated preview of up to 3 items from a non-empty `queries` list bounded to at most 64 string entries. Original input, scoped references, recorded status and bounded retention SHALL remain intact; unknown or old payloads retain neutral fallback.

#### Scenario: One native invocation reads three files
- **WHEN** a native record with the same exact call identity adds three parsed read targets to an existing generic call
- **THEN** the row shows one call with three file targets and retains its original input and scoped reference
- **AND** App, browser and Trace use the same factual action label without claiming success

#### Scenario: Native DSH or OpenCode skill tool uses `name` or `id`
- **WHEN** a `dsh` or `opencode` `skill` tool call supplies a non-empty `name` or `id` (and no conflicting `skill`/`name`/`id` values)
- **THEN** the activity step records action `skill` with that skill identity and subject count 1
- **AND** non-`dsh`/non-`opencode` adapters do not interpret `name` or `id` as skill aliases, and conflicting values produce no skill action

#### Scenario: Native DSH web search supplies a bounded `queries` array
- **WHEN** a `dsh` `web_search` call omits `query` and supplies between 1 and 64 non-empty string entries in `queries`
- **THEN** the activity step records action `web_search` with a preview of up to the first 3 queries
- **AND** an empty list, a list exceeding 64 entries, or any empty/non-string entry leaves the search detail unset

### Requirement: State-invariant step-group disclosure headings
Collapsible tool-step groups across Mobile, Web, and macOS SHALL display the exact same heading text in both collapsed and expanded states so toggling only rotates the disclosure chevron without renaming the row. Single-action groups SHALL show that action label, groups with two distinct known actions SHALL join both labels ordered by frequency then first appearance, and groups with three or more actions or generic tool calls SHALL use the consistent neutral label (`Steps` / `步骤`).

#### Scenario: Expanding a step group preserves its heading
- **WHEN** the user expands a collapsed step group (`Run command · 3`, `Read file, Edit file · 3`, or `Steps · 7`) on Mobile, Web, or macOS
- **THEN** the disclosure header keeps the identical label and count and does not swap to a different noun such as `Tool calls`

### Requirement: Visible scoped conversation reload
Readers SHALL keep empty, failed and read-only states distinct. An explicit reload SHALL show pending feedback immediately, request fresh content for the same identity and reject stale completions. Chat and Trace SHALL share the same request. A deadline SHALL settle the visible pending state even if the transport does not cooperate.

#### Scenario: A failed reload preserves readable content
- WHEN the reader retries a failed current conversation read
- THEN existing authorized content remains visible and a pending action is shown until that read succeeds or fails
- AND old or differently scoped replies cannot settle the new request.

### Requirement: Stable sent-message presentation
An ingress receipt SHALL remain distinct from execution. The source occurrence matching a pending message SHALL replace that message in place, preserving its presentation key and attachments; an old identical prompt SHALL NOT acknowledge a new send.

#### Scenario: A recorded attachment echo arrives
- WHEN a newly recorded matching prompt becomes visible
- THEN the existing pending bubble becomes the recorded turn without a second bubble or removal and reinsertion
- AND matching never sends or replays a message.

#### Scenario: An earlier page contains the same prompt
- WHEN a send baseline was captured from the recent-message window and an earlier page contains an identical prompt
- THEN the earlier page does not acknowledge that send or consume its optimistic bubble
- AND a genuinely new recent record hands off the bubble by exact source identity after history is merged.

### Requirement: Complete recorded tool copy across reader expansion
Expanding a readable or paged tool result SHALL preserve the complete original section as its copy source, separately from the display text. The copy label and source SHALL remain bound to the displayed snapshot. A paged expanded view SHALL identify its page range.

#### Scenario: A readable result omits terminal controls and later pages
- WHEN the user expands that result and copies the complete recorded section
- THEN the copied text includes the original controls and all pages
- AND Raw, inline complete copy and ordinary code readers keep their existing exact-copy behavior.

### Requirement: Recover bounded participant reads without historical metadata

A message lacking a timestamp SHALL keep its historical details unavailable. Its explicitly recorded raw agent and session MAY independently verify current launch observations when no historical profile identity is available. The reader SHALL retain exact session/agent and server/home binding checks, SHALL NOT infer source identity from a radar display name, and SHALL NOT present current model or tier as historical facts. Unknown source identity SHALL NOT offer a futile read. Profile and process reads SHALL include body parsing in a 15-second deadline, retire superseded attempts and ignore late replies. Retry SHALL provide a visible accent button and immediate busy feedback.

#### Scenario: Reply has a source identity but no timestamp

- **WHEN** the owner opens such a reply and expands launch processes
- **THEN** only a current response matching the recorded source session and agent is shown
- **AND** missing historical details remain separate; current facts are not substituted

#### Scenario: Read ignores cancellation

- **WHEN** a profile read remains unresolved past its deadline
- **THEN** the reader shows a timeout and allows a fresh explicit retry
- **AND** the retired response cannot replace the retry's result

### Requirement: Clear client chat caches when a pane switches agent
Web Focus/Workbench Tile chat views and Mobile `DetailScreen` SHALL scope cached turns, ETag, and optimistic pending-prompt state to the pane's active agent identity so switching agents on the same pane ID immediately clears the previous agent's conversation state while preserving same-agent transient `409` recovery.

#### Scenario: Web Focus Chat clears Claude turns when pane switches to Antigravity
- **WHEN** Web Focus Chat is open on `%42` with loaded Claude Code turns and the roster updates `%42` to `agent: "Antigravity"`
- **THEN** Web invalidates `chatScope`, clears cached Claude turns and ETag, and does not render Claude turns under the Antigravity header

### Requirement: Persisted local slash-command turns in Claude transcripts
The transcript parser SHALL emit Claude local slash command invocations (`<command-name>` with optional `<command-args>`) as turns with `kind: "command"` and attach paired `<local-command-stdout>` or `<local-command-stderr>` text (ANSI-stripped) as the turn's response, while keeping `CleanUserPrompt` and `ClassifyUserPrompt` unchanged.

#### Scenario: Claude /rename and stdout parse as a command turn
- **WHEN** a Claude JSONL log contains a user `<command-name>/rename</command-name>` record followed by `<local-command-stdout>Conversation renamed to: demo</local-command-stdout>`
- **THEN** `transcript.Load` returns a `Turn` with `kind: "command"`, `prompt: "/rename"`, and `response: "Conversation renamed to: demo"`, while `CleanUserPrompt` still returns `("", false)`.

### Requirement: Server command execution receipts include command and extracted pane output
`POST /api/command` SHALL return additive `command` and `output` fields on `delivery` for non-skill slash commands by diffing pre-command and post-command pane text, stripping ANSI escapes and TUI chrome, and bounding output size.

#### Scenario: Running /rename returns command and extracted output
- **WHEN** a client sends `POST /api/command` for `/rename gtmux general dev` and the pane prints `└ Conversation renamed to: gtmux general dev`
- **THEN** `delivery.command` equals `/rename gtmux general dev` and `delivery.output` contains `Conversation renamed to: gtmux general dev`.

### Requirement: Mobile and Web Chat display lightweight command rows and TUI live handoff
Mobile and Web Chat views SHALL render persisted `kind: "command"` turns and live `POST /api/command` receipts as lightweight command rows distinct from chat bubbles, deduplicate persisted receipts, retire completed transient receipts after an 8s TTL (paused while expanded) or on newer conversation/prompt/command activity, expose a dismiss control on settled live receipts, and open inline live view only for interactive TUI pickers.

#### Scenario: Running a local command in Chat shows immediate receipt and output
- **WHEN** a user runs `/rename demo` from Chat in Mobile or Web
- **THEN** Chat immediately shows a lightweight command row for `/rename demo` and updates it with the returned output (or error on refusal) without opening inline live view or requiring a manual switch to Terminal.

#### Scenario: Running an interactive TUI command opens inline live view
- **WHEN** a user executes an interactive TUI picker command such as `/model` from Chat
- **THEN** Chat records the command receipt and opens the inline live terminal disclosure so the picker is immediately visible.

#### Scenario: Completed transient command receipts auto-retire and support manual dismiss
- **WHEN** a live slash-command receipt settles to `done` in Mobile or Web Chat without persisting a `kind: "command"` transcript turn
- **THEN** Chat retires the receipt automatically after 8 seconds (unless expanded) or immediately upon a newer conversation turn, user prompt submission, subsequent slash command, or tapping the receipt's dismiss button, while keeping `failed` receipts visible until dismissed.

### Requirement: Claude prompt-expanding slash commands promote to full turns and preserve local output
When a Claude transcript entry opens a `Kind: "command"` turn from `<command-name>`, the parser MUST preserve any `<local-command-stdout>` and `<local-command-stderr>` carried in the same message (joining both non-empty outputs when paired), and MUST clear `Kind` to a normal conversational turn as soon as an assistant message emits text or tool steps.

#### Scenario: Prompt-expanding slash skill becomes a conversational turn
- **WHEN** a Claude user entry carries `<command-name>/review</command-name>` followed by an assistant message with tool steps and Markdown prose
- **THEN** the parsed turn clears `Kind` so tool steps and Markdown prose render normally and conversation ownership checks recognize it as a conversation turn

#### Scenario: Local command stdout and stderr in same message are preserved
- **WHEN** a Claude user entry carries `<command-name>/cost</command-name>` with `<local-command-stdout></local-command-stdout>` and `<local-command-stderr>Quota warning</local-command-stderr>`
- **THEN** the parsed turn keeps `Kind: "command"` and includes `Quota warning` as its output

### Requirement: Command output extraction strips unchanged footers and interactive TUI receipts expose Terminal access
Command output extractors MUST strip unchanged trailing status-bar lines and MUST NOT dump ancient scrollback without a pre-command anchor or command echo. Interactive TUI receipts on Web and Mobile MUST expose `"Terminal ›"` alongside an idempotent `"Live view ›"`, Web late send-status confirmation MUST settle failed receipts, and deduplication MUST track persisted command counts.

#### Scenario: Persistent status bar is excluded from extracted command output
- **WHEN** `before` and `after` pane captures share an identical trailing status footer with new command output inserted above it
- **THEN** the extracted output contains only the new command output and omits the unchanged status footer

#### Scenario: Interactive TUI receipt offers both Live view and Terminal
- **WHEN** a user runs an interactive TUI slash command such as `/model` from Chat on Mobile or Web (including a Workbench tile)
- **THEN** the command receipt offers an idempotent `"Live view ›"` button and a `"Terminal ›"` button to switch into interactive terminal control

### Requirement: Clock-skew-safe command receipt retirement and direct Chat slash routing
Mobile and Web Chat SHALL retire settled `done` transient command receipts by comparing the trailing conversational turn identity (`priorTailTurnKey`) rather than cross-clock timestamps or total turn counts, and SHALL route direct single-line `/command` submissions in Chat mode as slash-command executions with compact command receipts (requiring user confirmation first when `requires_confirm` is set).

#### Scenario: Server clock skew and Load earlier messages keep active receipt visible
- **WHEN** a user runs `/status` in Chat while the existing tail turn carries a server timestamp ahead of the client clock and then prepends older history pages via `Load earlier messages`
- **THEN** the `/status` command receipt remains visible until its 8-second TTL expires, a new tail conversational turn arrives, or the user dismisses it

#### Scenario: Direct typed slash command in Chat mode renders a command receipt
- **WHEN** a user types `/status` or `/rename demo` directly into the Chat composer and submits without opening the command picker
- **THEN** Chat executes it as a slash command and displays a compact command receipt instead of leaving an ordinary user prompt bubble
