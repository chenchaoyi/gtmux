# agent-dispatch Specification

## Purpose
Define how spawn and send deliver work to terminal panes, report the evidence for
delivery, track dispatched tasks, and gate their later reclamation.

## Requirements

### Requirement: Verified programmatic dispatch (`gtmux spawn`)

The system SHALL provide `gtmux spawn [flags] <goal…>`, which launches
a coding agent and delivers a task to it with verification. It SHALL: target a
pane (create a fresh detached tmux session by default, or reuse `--pane <id>`);
optionally create an isolated git worktree with `--worktree <branch>` and run
there; launch the agent through the shared launch path so the CONFIGURED proxy
(when set — the choice is explicit, never probed) is applied by construction;
accept `--model` to
select the agent's model and `--agent` to select the agent; wait until the agent
is actually live at its prompt before delivering; deliver the task text; and
report the outcome. `--json` SHALL emit `{task_id, pane_id, session, delivered,
state, evidence}` where `state ∈ landed | queued | failed | refused-duplicate |
refused-draft | refused-waiting` and
`delivered` is true only for `landed`. When delivery is not verified, `spawn` SHALL
exit non-zero.

#### Scenario: Launch applies the configured proxy by construction

- **WHEN** `gtmux spawn` launches an agent and a proxy URL is configured
- **THEN** the launch command is wrapped with that proxy env (same rule as
  `gtmux hq`/`adopt`); when the proxy is `off` or unset, gtmux adds no proxy prefix.
  Applying the configured environment does not establish network reachability

#### Scenario: Reuse an existing pane

- **WHEN** `gtmux spawn --pane <id> <goal>` runs and the pane already hosts a live agent
- **THEN** no new session is created and the task is delivered into that pane

#### Scenario: Isolated worktree dispatch

- **WHEN** `gtmux spawn --worktree <branch> <goal>` runs
- **THEN** a git worktree for that branch is created and the agent runs there

#### Scenario: A new worktree branch says where it started

- **WHEN** `gtmux spawn --worktree <branch>` creates the branch, and the commit checked out where spawn runs (its `--cwd` or current directory, which may be the main checkout or another worktree) is behind the default branch (the remote's as last fetched, else a local `main`/`master`) or has commits that are not on it
- **THEN** spawn reports on stderr, with or without `--json`, the branch and commit it started from, both counts, a `git rebase --onto` that moves the new branch onto the default branch, and that creating the branch first starts it there next time
- **AND** an existing branch, a reused worktree, a base at the default branch's tip, or a repository with no default branch produces no such report

### Requirement: Delivery via paste buffer, not literal send-keys

For terminal delivery, the system SHALL deliver task text using a tmux paste buffer (`load-buffer` then
`paste-buffer`), NOT `send-keys -l`. The paste SHALL be BRACKETED (`paste-buffer
-p`), so that an agent TUI receives a multi-line payload as one insertion into its
input box: sent raw, every newline reaches the TUI as a bare Return and submits the
line then and there, splitting one instruction into several messages. Delivery and
submission (Enter) SHALL be separate steps so verification can run between them and
re-submit independently. Because `paste-buffer -p` brackets only when the
application has bracketed-paste mode enabled at that instant, the system SHALL NOT
rely on bracketing alone for atomicity: it SHALL confirm the input draft holds the
delivery before sending Enter (see "Landing is the only success"), so a paste that
streamed raw newlines (submitting a line early) or left an unterminated paste state
(which would make a later Enter insert a newline instead of submitting) is detected
as a draft that does not hold the full text, and is retried or reported — never
submitted as a fragment. This applies to EVERY text-into-a-pane path — the verified
dispatch, `gtmux send` with verification skipped, and `POST /api/send` — which differ
only in whether they confirm the LANDING after submit, not in whether they confirm
the DRAFT before it.

#### Scenario: Task text is pasted, then submitted separately

- **WHEN** a task is delivered to a pane
- **THEN** the text is loaded into a tmux buffer and pasted into the pane, and
  Enter is sent as a distinct, separately-verifiable step

#### Scenario: A multi-line instruction is one message, not one per line

- **WHEN** a delivery whose text contains newlines is pasted into an agent pane
- **THEN** the whole text lands in the input draft as a single unsubmitted block, and
  the separate Enter submits it exactly once

#### Scenario: A paste that did not bracket is not submitted as a fragment

- **WHEN** a multi-line paste arrives while the agent's bracketed-paste mode is off,
  so newlines submit early and the draft no longer holds the full payload
- **THEN** the draft fails the full-content check and Enter is not sent against the
  partial draft — the delivery is retried or reported, never submitted as-is

A live kernel-verified Codex frontend MAY instead use addressed `thread/queue/add` after the same draft, waiting, lease and target-recheck guards. It SHALL verify home and backend incarnation, bind a stable message ID and require a matching queue receipt. The durable exclusive attempt claim SHALL precede mutation; uncertain attempts SHALL NOT fall back to paste/Enter or replay. Queue acceptance SHALL NOT be reported as turn execution. Existing authorized upload images SHALL retain image input semantics; other files remain text paths.

Explicit phone user input MAY instead steer the exact eligible active turn, or start
an already-loaded idle thread, after metadata-only state and the same last-moment
identity/draft/menu/hold checks. It SHALL retain the stable message ID, input types,
thread settings and backend/home binding. It SHALL NOT resume threads or consume,
delete or replay older queue entries. Only a definitive unsupported method permits
legacy queue fallback; ambiguous writes or rejections SHALL NOT switch channels.
The HTTP receipt SHALL preserve queue versus direct acceptance, and the App SHALL
bound its full-response wait without an automatic retry. Default CLI/HQ queue
semantics remain unchanged.

#### Scenario: Shared Codex accepts input during a turn
- **WHEN** its exact current home/thread accepts the guarded input with a matching queue receipt
- **THEN** the result is queued rather than executed, and no terminal paste or Enter occurs
- **AND** repeating a settled delivery ID does not create a second input

#### Scenario: Native acceptance is uncertain
- **WHEN** the connection fails after the input may have been written
- **THEN** a durable uncertain attempt remains and no automatic replay or terminal fallback occurs

### Requirement: Layered verification — deterministic evidence before screen-reading

A hook-equipped agent SHALL confirm landing from a fresh `UserPromptSubmit`
on the target pane and bound session after the pre-Enter journal cursor.
The summary must equal the delivery head. A head at the recording limit also
requires the matching outbound payload fingerprint.

The head recorded by the hook and the head
the verifier matches against SHALL be produced by the SAME normalization pipeline
(one shared implementation), so a cleaning/normalization difference can never make
the verifier ignore a genuine submit event. Screen-reading SHALL be used only as a
FALLBACK for agents that emit no such event (or when the event does not arrive within
a short grace). The fallback SHALL be hardened: it SHALL capture the full screen with
scrollback margin (never a tail sample), locate the input region STRUCTURALLY (by its
separator/box line, so "❯ text" is unambiguously draft vs submitted; a box with a prompt
line below it is a box the transcript shows, not the input region, and the split falls
back to the last prompt), treat a final Codex `⚠ N warnings · f2 to view` counter
below the `›` composer as footer chrome (including singular `warning`) while keeping
actual warning output and choice prompts distinct, find evidence by
PATTERN SEARCH rather than a fixed line offset — tolerant of a wrap the pane inserted into
a long line (the head is also matched with all whitespace removed, in the history as in the
draft) — and require TWO consecutive consistent
frames before declaring a delivery not-landed (a single frame has misread a transient
context-usage figure and an in-progress compaction bar). The box-line detector SHALL
recognize a TITLED border — a rule that carries a label, e.g. Claude Code's
"──── SAT ──" or "──── Context left …: 41% ──" input-box top — as a border, not reject
it for containing letters: a mis-recognized titled top rule split the draft into the
status footer below the box and lumped the real draft into history, so the pre-submit
confirm never matched and EVERY send into such a pane failed with "the input box didn't
confirm the full message". A line is a border when a long contiguous rule run is present
(a title), never a content line that merely carries a dash or two.

For Codex, a receipt SHALL match the bound agent conversation ID as well as the pane.
An ownerless event from a shared app-server SHALL NOT confirm delivery; the screen
fallback remains available when the binding or hook identity is absent.

Arbitration between the layers SHALL be positive-monotonic: a stream-confirmed
landing is FINAL and SHALL NOT be overturned by any screen read; before declaring
`delivered:false` the system SHALL perform a final re-read of the event stream over
the delivery window, so a confirmation that arrived after the last poll is never lost
to the timeout. The absence of a stream event SHALL NOT itself constitute failure —
it only defers the judgment to the screen fallback. The reported result SHALL state
which layer judged it (`judged_by: driver | screen`) alongside the existing evidence,
so a misjudgment can be attributed to its layer.

#### Scenario: A hook-equipped agent confirms from the stream

- **WHEN** a task is delivered to a Claude Code pane and a `UserPromptSubmit` event
  with a fresh, fully correlated submission appears on the stream
- **THEN** the delivery is confirmed landed WITHOUT reading the screen

#### Scenario: A titled input-box border still bounds the draft

- **WHEN** the agent draws its input box with a titled top border (a long rule with a
  label in it, e.g. `──── SAT ──`) and a status footer below the bottom border
- **THEN** the titled rule is recognized as the box's top border, so the draft between
  the borders is extracted correctly (the footer is NOT mistaken for the draft, and the
  draft is NOT lumped into history) and a send whose full text is in the box confirms

#### Scenario: A single transient frame is not a verdict

- **WHEN** the fallback screen-read sees one frame that would read as "not landed"
  (e.g. a transient context-usage figure or a compaction progress bar)
- **THEN** no failure is declared until a second capture agrees

#### Scenario: The stream verdict cannot be overturned by the screen

- **WHEN** the event stream has confirmed a landing and a subsequent screen read
  fails to locate the text
- **THEN** the delivery remains landed — the screen read cannot downgrade a
  stream-confirmed success

#### Scenario: The timeout re-checks the stream before failing

- **WHEN** the verification timeout is reached and the event stream, re-read at
  that moment, contains a matching submit event
- **THEN** the delivery is reported landed (`judged_by: driver`), not failed

#### Scenario: Both sides of the head match use one normalization

- **WHEN** a payload contains content the hook-side cleaning would rewrite (e.g. a
  wrapped or prefixed form)
- **THEN** the verifier's needle is produced by the same pipeline as the hook's
  recorded head, so the match succeeds whenever the event genuinely records the
  delivered payload

### Requirement: Hook-equipped identity resolves from the pane's process subtree

Whether a pane is hook-equipped (and thus whether the deterministic receipt path
applies) SHALL be decided from the AGENT running under the pane, resolved by walking
the pane's process SUBTREE — NOT from `pane_current_command`. An agent frequently does
not present its own name as the foreground command: Claude Code renames its process to
its VERSION (e.g. `2.1.220`) and several agents run as a bare `node`, so keying
hook-equipped off the raw foreground command misidentifies a hook-equipped agent as
hook-less, silently disabling the receipt path for the exact panes it is meant to
serve. The same subtree resolution the radar uses to identify these panes SHALL be used
by the send/dispatch path.

#### Scenario: A renamed-process agent is still recognized as hook-equipped

- **WHEN** a send targets a Claude Code pane whose `pane_current_command` reads as a
  version string (`2.1.220`) rather than `claude`, but the pane's process subtree
  contains the real `claude` command
- **THEN** the pane is treated as hook-equipped and the receipt path applies (the send
  is not forced onto the fragile screen-only fallback)

### Requirement: Landing is the only success; fragments and swallowed Enter are handled

Delivery SHALL be considered successful ONLY when the delivery is confirmed landed
(by the stream, or by the hardened fallback). Before submitting, the system SHALL
confirm the FULL task text is present in the input draft — both the leading
fingerprint (head) AND the trailing fingerprint (tail) of the payload, or a TUI's
collapsed-paste placeholder that stands in for a folded large paste; a match on the
head alone (a prefix) SHALL NOT authorize submission, because a half-rendered draft
whose tail has not yet arrived would otherwise be submitted truncated and then
misread as landed. A payload line that is a bare image path (the mobile composer's
attachment shape) SHALL additionally be accepted as placed when the draft shows an
attachment chip (e.g. Claude Code's `[Image #N]`) standing in for it — the TUI folds
a pasted image path into the chip immediately, so the path text itself never appears
in the draft; any remaining prose in the payload must still match head AND tail on
its own, and a chip SHALL NOT vouch for a payload that had no image-path lines. A partial/fragment paste SHALL be retried or reported as failed,
never submitted as-is. For a known guarded composer, two frames SHALL show the complete owned
payload or its recognized folded representation before Enter. A moving screen,
an unreadable boundary or a matching head and tail with a changed middle SHALL
NOT authorize Enter or clearing the input. A plain terminal without a known
composer retains its best-effort submission path. Legacy fragment recovery
SHALL require a stable strict prefix before clearing, successful clear and two
readable empty frames before repeating a paste.

A submission whose Enter was swallowed (the text remains in
the draft and no submit event arrived) SHALL be resubmitted with backoff, and each
resubmit SHALL re-confirm the draft STILL holds the full text first — the system
SHALL NOT re-send Enter blindly against a draft that is empty (already submitted) or
no longer matches. If verification does not succeed within the timeout, the system
SHALL report `delivered:false` (`state:"failed"`) together with on-screen evidence
(a capture of the pane) and SHALL NOT report success.

Codex's `[Pasted Content N chars]` chip SHALL count as a placed paste only when N
equals the payload's byte or character count. The chip is draft evidence, not a submit receipt;
a settled chip with a different count SHALL NOT be submitted.
When the hook is silent, a newly appearing chip in transcript history together with
a newly appearing active-turn indicator and an empty composer MAY confirm that the
turn started after two agreeing frames. A chip still in the composer SHALL NOT.

#### Scenario: Fragment is not silently accepted

- **WHEN** only a prefix of the task text lands in the input draft (e.g. `"cl"`)
- **THEN** the paste is retried, and if it still cannot place the full text the
  result is `delivered:false` with evidence — never a claimed success

#### Scenario: A head-only draft is not submitted as the whole task

- **WHEN** the draft shows the payload's first lines (the head matches) but the tail
  has not rendered yet
- **THEN** submission waits for the tail within the settle window; a draft holding
  only the head is treated as a fragment, not submitted as the complete task

#### Scenario: A churning pane's placed paste submits best-effort, not treated as a fragment

- **WHEN** a legacy send without a known composer shows a non-empty draft but the pane's
  transcript keeps redrawing every frame — the target agent is mid-turn — so no clean
  frame ever reads back the full head+tail within the settle window
- **THEN** the delivery is judged a busy pane, not a fragment: the draft is NOT cleared
  and Enter IS sent (best-effort), and the landing is decided by the submit receipt /
  post-submit check — a send into a working `%pane` is neither silently withheld nor
  mangled by a destructive draft-clear
- **AND WHEN** instead the pane is quiet (its transcript is static) and the draft settled
  short, the fragment handling above still applies — retried or reported, never submitted

#### Scenario: An image path folded into an attachment chip still submits

- **WHEN** the payload is (or ends with) a bare image path — the phone's uploaded
  photo — and the agent's TUI immediately folds it into an `[Image #N]` chip so the
  path text never appears in the draft
- **THEN** the chip (plus a head+tail match on any remaining prose) counts as the
  delivery placed, and Enter is sent — the photo is not stranded placed-but-unsent;
  a chip alone SHALL NOT confirm a payload that contained no image-path lines

#### Scenario: Swallowed Enter is retried, but only against a matching draft

- **WHEN** the task text is pasted but the submitting Enter is swallowed (the full
  text remains in the draft and no submit event appears)
- **THEN** Enter is re-sent with backoff after re-confirming the draft holds the full
  text and nothing else; once the draft is empty or no longer matches, no further Enter
  is sent, and the timeout yields `delivered:false` + evidence if never confirmed

#### Scenario: A re-Enter never submits the user's text with ours

- **WHEN** the box holds the delivery with text added before or after it, or other text
  in its place
- **THEN** no further Enter is sent: the draft must be the delivery and nothing else
  (matched whole as the extraction returns it, wrap and box chrome tolerated; or the
  chip the TUI folded the paste into, alone), the same rule as the wake channel's
  Enter-only repair (`DraftIsExactly`)

#### Scenario: A folded paste is ours only while our own chip stays in the box

- **WHEN** the box holds only a folded-paste chip (Claude Code's `[Pasted text #N +M
  lines]`, Codex's `[Pasted Content N chars]`)
- **THEN** an Enter is re-sent only if it is exactly the chip our paste was confirmed as
  (number and size alike) AND no frame since has shown the box without it; a different
  chip, or one that comes back after the box emptied (even an identical one: a same-sized
  paste of the user's), is never re-entered

#### Scenario: A Claude folded paste that went is landed

- **WHEN** a Claude Code delivery was folded into a chip, the box is now empty, and the
  history holds that chip one more time than before the paste, in two agreeing frames
- **THEN** the result is `landed` (judged by screen), not `failed`: a submitted folded
  paste shows only as its chip, and a `failed` drops the interlock, so a caller's retry
  would send it twice. A Codex fold still needs a started turn (its chip reaches the
  history before the turn runs)

#### Scenario: Empty box without a submit is not "working"

- **WHEN** the input box is empty but no submission was confirmed (nothing actually
  entered the conversation)
- **THEN** the result is `delivered:false` — an empty box plus a nonzero token
  counter is NOT accepted as evidence of work

#### Scenario: Timeout never reports success

- **WHEN** verification does not confirm within the deliver timeout
- **THEN** the result is `delivered:false` with a capture of the current screen

### Requirement: A retry never duplicates a delivery

A delivery SHALL place its text in a pane's input draft AT MOST ONCE. Because a paste
appends to whatever the box already holds, the system SHALL re-paste only after the
draft is confirmed EMPTY, and clearing the draft SHALL NOT be assumed to work: the
clear key empties a single line, so a multi-line draft survives it. When the draft
cannot be confirmed empty, the system SHALL report `delivered:false` with evidence
rather than paste again. A paste SHALL be given a settle window to render before the
draft is judged a fragment (the frame immediately after a paste can still show the
pre-paste box), and a draft that already holds the delivery SHALL NOT be pasted into
again.

#### Scenario: A late-rendered paste is not pasted again

- **WHEN** the frame captured right after a paste does not yet show the text, and a
  later frame within the settle window shows it in full
- **THEN** the delivery proceeds to submit that one paste — the text is never pasted
  a second time

#### Scenario: An unclearable draft fails instead of duplicating

- **WHEN** a fragment is in the draft and clearing it leaves text in the box
- **THEN** no further paste is attempted and the result is `delivered:false` with the
  box in the evidence

#### Scenario: Swallowed Enter is retried

- **WHEN** the task text is pasted but the submitting Enter is swallowed (the text
  remains in the draft and no submit event appears)
- **THEN** Enter is re-sent with backoff until the delivery is confirmed, or the
  timeout yields `delivered:false` + evidence

#### Scenario: Empty box without a submit is not "working"

- **WHEN** the input box is empty but no submission was confirmed (nothing actually
  entered the conversation)
- **THEN** the result is `delivered:false` — an empty box plus a nonzero token
  counter is NOT accepted as evidence of work

#### Scenario: Timeout never reports success

- **WHEN** verification does not confirm within the deliver timeout
- **THEN** the result is `delivered:false` with a capture of the current screen

### Requirement: A queued submission is reported distinctly

The system SHALL report `state:"queued"` when a submission is accepted but QUEUED
behind the current turn (the agent shows a "queued messages" indicator) — a distinct
outcome that is neither a plain success nor a failure — so a caller can tell "will run
after the current turn" from "landed now" and from "failed".

#### Scenario: Queued is not conflated with landed or failed

- **WHEN** a delivered message is accepted into the agent's queue rather than run
  immediately
- **THEN** the result state is `queued`, distinct from `landed` and `failed`

#### Scenario: A queue on screen with our text still in the box is not queued

- **WHEN** a queued-messages indicator is on screen (another message's queue, or the
  box's own "Press up to edit queued messages") while the pasted delivery is still in
  the input box
- **THEN** the delivery is not reported `queued`: its Enter was swallowed, and the
  swallowed-Enter retry runs (a delivery reported `queued` this way sat unsubmitted in
  a pane's box for two hours, refusing every later send as a draft, 2026-10-05)

#### Scenario: Old queue indicators cannot acknowledge a new request
- **WHEN** the same indicator predates Enter or the known input boundary is unreadable
- **THEN** the indicator alone cannot establish queue acceptance

### Requirement: Delivery never writes into an unsubmitted draft

A paste APPENDS to a pane's input box; it does not replace it. So before delivering, the
system SHALL read the target's input draft and SHALL REFUSE the delivery
(`state:"refused-draft"`, writing nothing to the pane) when it holds UNSUBMITTED text without confirmed ownership — otherwise the payload is concatenated onto someone's
half-written line and both are submitted as one message, without its author ever pressing
Enter. The refusal SHALL quote enough of the draft for the caller to recognize whose text
it protected.

**Scope — the guard runs ONLY on a pane a KNOWN AGENT drives.** Routing fails safe to the
agent pipeline for anything that is neither a known agent nor a bare shell (vim, ssh, a TUI
app), and such a pane has no composer at all: the no-box degrade path locks onto whatever
prompt-like line is on screen and reports the TRANSCRIPT as a draft, which would refuse
every send with a reason that is not true. The capability SHALL be off by default, so a
caller that has not established it gets pre-guard behavior rather than a mystery refusal.

**Evidence — the COLOR capture, twice.** The draft SHALL be read from the color capture, so
text the agent renders FAINT (its suggested-next-command ghost, which is not input) is
excluded; a plain capture cannot distinguish the two and refuses sends to panes whose box is
in fact empty. The refusal SHALL require TWO agreeing reads: one frame caught mid-repaint
can show a phantom, and a refusal cannot be taken back the way the wake channel's
queue-and-retry can.

For a known terminal composer the guard SHALL check again after exiting copy mode and refuse persistent unreadable input. An unowned draft, including matching text or an unrelated folded paste, SHALL prevent appending. A proven retry may resume with Enter alone. Plain shells remain outside this composer policy.

The check SHALL cost at most two reads and one poll interval, and SHALL NOT loop, retry, or
wait on any condition — a bounded pre-check may add a known cost to a send; it may not spin
or hang. A delivery refused this way SHALL be reported to its caller and SHALL NOT be
silently dropped by any call site.

**Overrides.** The draft override SHALL be a DISTINCT option from the re-send interlock's
`--force`: the phone sets the interlock override on every send (it carries its own
idempotency key), and folding the two together would leave that surface — a send from
another device into a pane whose owner is typing — unprotected. The operator's `gtmux send
--force` SHALL waive both. The guard SHALL apply to every delivery path, verified and
unverified alike, INCLUDING `POST /api/send`.

#### Scenario: A user's half-written line is not swallowed

- **WHEN** a delivery targets an agent pane whose input box holds text the user has not
  submitted
- **THEN** nothing is pasted, no Enter is sent, and the delivery is refused as
  `refused-draft` with the draft quoted back

#### Scenario: A choice menu is not a draft

- **WHEN** the input region holds the agent's choice menu (a permission prompt or a
  question, recognised by the strict on-screen menu detector, or by Claude Code's menu key
  hints "Enter to select · … · Esc to cancel" in the text read as the box's draft, which a
  question with a preview pane needs: its options sit beyond the detector's window) rather
  than typed text, and
  the delivery is not an answer the menu already shows
- **THEN** nothing is typed and the delivery is refused as `refused-waiting` with evidence
  starting `a choice menu is open:`, not as `refused-draft`: the reader has a question to
  answer, not a box to clear, and the draft refusal's `--force` would type into the menu

#### Scenario: Menu hints quoted above a real draft are not a menu

- **WHEN** the transcript above the box quotes the menu key hints and the box holds
  someone's half-typed line
- **THEN** the delivery is refused as `refused-draft`, quoting that line

#### Scenario: A folded paste that left the box is not forgotten

- **WHEN** the delivery's folded-paste chip left the input box for an EMPTY box after Enter,
  and nothing confirmed it before the timeout (the chip scrolled out of the history)
- **THEN** the result is `failed` with evidence starting `the folded paste left the input
  box after Enter`, and the interlock record is KEPT, so a retry of the same text is
  refused as a duplicate rather than delivered twice (`--force` overrides)

#### Scenario: The agent's own ghost text is not a draft

- **WHEN** a pane's input box is empty but the agent renders a FAINT suggested-next-command
  where a draft would be
- **THEN** the delivery proceeds — the suggestion is not input

#### Scenario: A pane with no composer is not guarded

- **WHEN** a delivery targets a pane running neither a known agent nor a bare shell, whose
  on-screen transcript reads back as a draft
- **THEN** the delivery proceeds — the guard applies only where a draft means something

#### Scenario: An unreadable pane does not block the send
- **WHEN** a plain shell has no composer
- **THEN** terminal input continues through the ordinary shell path

#### Scenario: Known agent input remains unreadable

- **WHEN** a known agent has no readable input boundary on both samples
- **THEN** no paste or Enter occurs

#### Scenario: Our own re-send is not a clobber
- **WHEN** text already appears in the input box
- **THEN** matching content alone grants no permission to append or submit

#### Scenario: The phone cannot waive draft protection

- **WHEN** `POST /api/send` delivers to an agent pane holding an unsubmitted draft
- **THEN** it is refused and the client is told the pane has unsent text — the interlock
  override the phone always carries does not waive this guard

#### Scenario: The operator can override deliberately

- **WHEN** `gtmux send --force` targets a pane with an unsubmitted draft
- **THEN** the delivery proceeds

### Requirement: Re-send interlock refuses an identical duplicate

Before delivering, the system SHALL record a hash of the payload per pane. An
IDENTICAL payload delivered to the same pane within a configurable `resendWindow`
SHALL be REFUSED (delivering nothing, `state:"refused-duplicate"`) unless an explicit
`--force` is given. This seals off a nervous duplicate of a side-effecting command
(e.g. a second `/compact`) while leaving a deliberate repeat available via `--force`.
The interlock SHALL NOT block a different payload, nor a repeat after the window lapses.

The record SHALL be written when the paste is PLACED (so a failure between paste and
submit cannot double-deliver) and SHALL be DROPPED when the delivery ends `failed`
unless the matching Codex folded paste remains in the composer. In that case the
record SHALL remain: a retry within the window may confirm the draft in two frames
and send Enter without pasting again. An unrecorded chip, even with the same length,
SHALL be protected as another user's draft. A delivery reported `queued` was ACCEPTED and
SHALL keep its record — re-sending it would duplicate the instruction the interlock exists
to protect.

#### Scenario: A duplicate within the window is refused

- **WHEN** the same payload is delivered to the same pane twice within `resendWindow`
  and `--force` is not given
- **THEN** the second delivery is refused (`state:"refused-duplicate"`) and nothing is
  sent

#### Scenario: Force overrides the interlock

- **WHEN** the same payload is delivered again with `--force`
- **THEN** the delivery proceeds

#### Scenario: A different payload is unaffected

- **WHEN** a different payload is delivered to the same pane within the window
- **THEN** it is delivered normally

#### Scenario: A failed delivery may be retried immediately

- **WHEN** a delivery ends `failed` and the same payload is sent again within the window
- **THEN** the failed attempt's record was dropped and the payload can be sent again,
  or a matching folded draft was retained and the retry sends only Enter

#### Scenario: A queued delivery still holds the interlock

- **WHEN** a delivery is reported `queued` and the same payload is sent again within the
  window
- **THEN** it is refused, because the agent already accepted the instruction

### Requirement: Pre-flight checks before dispatch

Outside `--json` mode, `gtmux spawn` SHALL report advisory pre-flight information
that warns but never blocks: the configured proxy (or a conditional hint that a proxy
may be needed if a direct launch receives 403), the machine resource watermark, and
cached subscription-window warnings yielding a model suggestion when `--model` is
omitted. It SHALL also print matching knowledge entries. The proxy report SHALL NOT
claim a reachability test; it reads the configured choice without probing the network.
An explicit `--model` SHALL never be overridden by the suggestion. `--json` SHALL
skip this advisory output.

#### Scenario: Red-line resource warns before adding load

- **WHEN** `gtmux spawn` runs without `--json` while a machine resource is at its red line
- **THEN** it warns (and proceeds) rather than silently piling on load

#### Scenario: Model suggestion is advisory only

- **WHEN** `gtmux spawn` runs with neither `--json` nor `--model` and cached subscription data warns that room is tight
- **THEN** it prints a model suggestion but launches with the agent's default; a
  provided `--model` is used verbatim

### Requirement: `gtmux send` verifies delivery by default (CLI)

The CLI `gtmux send <pane> <text…>` SHALL verify a text delivery by default using
the same land-verification, returning as soon as delivery is confirmed (a healthy
send stays fast) and reporting failure with evidence otherwise. `--no-verify` SHALL
opt out; `--key` (a single control key) SHALL be unaffected. `POST /api/send` SHALL
remain unchanged (no synchronous verify loop), preserving mobile reply latency.

An argument that starts with `--` and is not one of its options SHALL be refused before
anything is sent, never delivered as text. Text that starts with `--` SHALL be sendable
after a lone `--` placed before the text (the `--` is dropped), or through
`--message-file`; a `--` that comes after the text has begun SHALL be part of the text.
A value given to an option (`--message-file`, `--attach`, `--key`) SHALL be taken as that
value even when it starts with `--`.

#### Scenario: A mistyped option is not sent

- **WHEN** `gtmux send <pane> --body-file <path>` runs (an option send does not have)
- **THEN** it exits non-zero naming the option, and nothing reaches the pane

#### Scenario: A verified text send confirms or reports

- **WHEN** `gtmux send <pane> <text>` runs without `--no-verify`
- **THEN** it reports the delivery outcome and evidence, distinguishing a confirmed
  landing, a queued submission, a refusal, and a failure. A confirmed landing does
  not require an agent reply or establish that the task has finished

#### Scenario: The mobile reply path is not slowed

- **WHEN** a reply is sent through `POST /api/send`
- **THEN** it behaves as before (no added synchronous verify/retry loop)

### Requirement: Dispatch ledger and needs-you view

The system SHALL record each `gtmux spawn` dispatch (task id → pane → goal → model
→ status), INCLUDING what the dispatch created (its session/window, worktree path,
and branch, for later reclamation), an additive `source` field
(`hq-dispatched` | `user-direct` | `agent-self`), and the DELIVERY VERDICT
(`delivered` plus an additive `state`), and expose `gtmux tasks [--json]`.
`gtmux spawn` SHALL stamp `source: "hq-dispatched"`; `user-direct`/`agent-self`
entries are ones HQ back-fills from work it sensed (gtmux does not fabricate them).

A ledger entry's lifecycle status (working → waiting → done) SHALL be derived from the
dispatched pane's live radar state ONLY for a dispatch whose goal actually reached the
agent. An entry the ledger records as never delivered SHALL read `undelivered` instead,
whatever the pane is doing — a ready-timeout or a refused delivery leaves a live, empty,
IDLE agent pane, and deriving from that pane alone renders a dispatch that never ran as
`done`, with its recorded goal (the INTENT, not the result) beside it. A `queued`
delivery is not undelivered: the agent accepted it behind the current turn. A delivery
that lands LATER by another channel (a `gtmux send` rescue carrying that goal into that
pane) SHALL update the entry, so the honest workaround does not leave a permanently wrong
row. The update SHALL be gated on the delivered text being that goal — an unrelated
message typed into the same pane must not launder a dispatch that never happened. `undelivered`
SHALL sort ahead of the needs-you entries — nothing is running at all.

`gtmux tasks` SHALL lead with entries needing attention (a tracked pane that is
undelivered, waiting, or done-after-work), the same needs-you-first ordering the digest
uses. Every surface presenting this status SHALL respect it: the digest SHALL NOT file an
undelivered dispatch under its completed section (by pane status alone it would, which is
the same false signal on the surface the supervisor actually reads). The `source` and `state` fields are additive and optional — an entry without
`source` is treated as `hq-dispatched`, and an entry without `state` is judged by
`delivered` alone.

#### Scenario: A dispatch is tracked

- **WHEN** `gtmux spawn <goal>` succeeds
- **THEN** a ledger entry exists for it with `source: "hq-dispatched"` and
  `gtmux tasks` lists it with its live status

#### Scenario: A never-delivered dispatch is not done

- **WHEN** a spawn times out at the ready gate, leaving a live agent pane the radar
  reports as idle, and `gtmux tasks` runs
- **THEN** the entry reads `undelivered`, never `done`, and is listed ahead of the
  waiting entries

#### Scenario: The digest does not file it as completed

- **WHEN** the digest renders a pane whose dispatch is undelivered and whose radar status
  is idle
- **THEN** the row is grouped with what needs you, not with completed work, and its badge
  says `undelivered`

#### Scenario: A queued delivery still derives from the pane

- **WHEN** a dispatch was accepted behind the current turn (`state:"queued"`) and its
  pane is working
- **THEN** the entry reads `working` — queued is accepted, not undelivered

#### Scenario: A rescue send closes the record

- **WHEN** a `gtmux send` lands the goal in a pane whose ledger entry is undelivered
- **THEN** the entry is recorded as delivered and its status derives from the pane again

#### Scenario: Needs-you ordering

- **WHEN** `gtmux tasks` runs and a tracked pane is waiting or done-after-work
- **THEN** that entry is listed ahead of still-working ones

#### Scenario: Source round-trips

- **WHEN** a ledger entry is written with a `source` and read back
- **THEN** the same source is returned; a legacy entry without one reads as
  `hq-dispatched`

### Requirement: Safe, approval-gated reclamation (`gtmux reap`)

The system SHALL provide `gtmux reap <pane|task_id>` to reclaim what a dispatch
created. It SHALL run a safety gate FIRST: the worktree must be clean and, unless
`--keep-branch` is given, the branch merged — unless `--abandon` explicitly overrides.
"Merged" SHALL NOT be limited to the branch tip being a literal git ancestor of the
default branch (true only for a fast-forward/regular merge): a SQUASH merge (e.g.
GitHub's default) rewrites the branch's commits into one new commit on the default
branch, so it SHALL also be recognized as merged, either via a commit on the default
branch with a tree identical to the branch tip's, or via the branch's associated PR
reporting a MERGED state (through `gh`, when available).

The merge question SHALL be judged against the REMOTE-TRACKING default branch
(`origin/main`) whenever the repo has one, and the reap COMMAND SHALL refresh that ref
before judging (best-effort and bounded; the hook-driven reap-suggest sweep SHALL NOT —
no network on a hook). A merge lands on the remote and nothing pulls it into the local
branch, so a local base is stale exactly when the answer matters. Only a repo with no
remote default branch SHALL fall back to the local one, where local history is the whole
story.

The three probes SHALL yield a THREE-way result: merged, not merged, or NOT
ESTABLISHED. "No probe could answer" SHALL NOT be reported as "not merged" — in
particular, a `gh` that is missing, signed out, offline, or has no PR for the branch is
an ABSENCE of evidence, and `gh` SHALL be resolved through the shared tool-path search
(a process started by launchd inherits a PATH without the Homebrew prefixes). When
nothing could establish the answer the gate SHALL still fail CLOSED, but SHALL say the
merge state could not be confirmed and name the remedy, rather than assert unmerged
commits that may not exist. When `--keep-branch` is
given, the branch is never deleted, so its merge state SHALL NOT gate the reclaim —
only the worktree-clean check still applies. When the gate fails, `reap` SHALL report
exactly what blocks it (uncommitted changes / unmerged commits / an unconfirmable merge
state) and make NO changes.
When the gate passes, it SHALL close a tmux session the dispatch created, `git worktree
remove` the worktree, and delete the branch only when merged (or `--abandon`) and not
`--keep-branch`, then clear the ledger entry. `reap` SHALL never run automatically —
only when invoked.

Because deleting the branch runs from the main repo, reap SHALL resolve that repo from
the worktree BEFORE removing the worktree — afterwards the directory git would be asked
from no longer exists. And because `git branch -d` applies its OWN merge check, which
accepts only an ancestor of HEAD/upstream and therefore cannot see a squash merge, a
delete authorized by reap's own (strictly stronger) gate SHALL force. Where no gate ran,
`-d` SHALL remain the check.

Every reclamation step SHALL report its outcome. A step that fails SHALL be named,
together with the reason git or tmux gave, and SHALL NOT be silently omitted from the
reported actions; a reap with any failed step SHALL exit non-zero. `--json` SHALL
report the outcome (`reaped`, plus any `blocked_by` and any `failed`).

#### Scenario: Dirty worktree is report-only

- **WHEN** `gtmux reap` targets a dispatch whose worktree has uncommitted changes
  (and `--abandon` is not given)
- **THEN** it reports the uncommitted changes and reclaims nothing

#### Scenario: Unmerged branch is report-only

- **WHEN** `gtmux reap` targets a dispatch whose branch is not merged (and neither
  `--abandon` nor `--keep-branch` is given)
- **THEN** it reports the unmerged state and reclaims nothing

#### Scenario: Clean and merged reaps safely

- **WHEN** `gtmux reap` targets a dispatch whose worktree is clean and branch merged
- **THEN** it kills the session, removes the worktree, deletes the merged branch
  (unless `--keep-branch`), and clears the ledger entry

#### Scenario: A squash-merged branch is recognized as merged

- **WHEN** a dispatch's branch was squash-merged into the default branch (its tip is
  not an ancestor, but the content landed as one new commit — or the branch's PR
  reports MERGED via `gh`)
- **THEN** `gtmux reap` still recognizes the branch as merged and reaps it

#### Scenario: A squash merge that only the remote knows about

- **WHEN** a dispatch's branch was squash-merged on the remote and the local default
  branch has not been updated since
- **THEN** `gtmux reap` refreshes the remote-tracking ref, judges against it, and
  recognizes the branch as merged — it does not decide from a base that predates the
  merge

#### Scenario: An unanswerable merge state is not reported as unmerged

- **WHEN** no probe can establish the merge state (no merge or squash-equivalent commit
  on the base, and `gh` cannot answer — missing, signed out, or no PR)
- **THEN** `gtmux reap` reclaims nothing and reports that the merge state could not be
  confirmed, naming the remedy — it does NOT claim the branch has unmerged commits

#### Scenario: A reaped merged branch is actually gone

- **WHEN** `gtmux reap` passes its gate on a squash-merged branch in a linked worktree
- **THEN** the branch is deleted from the repo and the deletion is reported — the repo
  is resolved before the worktree is removed, and the delete is forced past `git branch
  -d`'s own ancestor-only check, which the passed gate supersedes

#### Scenario: A failed reclamation step is reported, not swallowed

- **WHEN** a reclamation step (kill / worktree remove / branch delete) fails after the
  gate passed
- **THEN** `gtmux reap` names the step and the underlying git/tmux reason, omits it from
  the successful actions, and exits non-zero — it does NOT print a bare success whose
  only sign of trouble is a missing line

#### Scenario: Resource closure fails before worktree cleanup
- **WHEN** closing the owned tmux resource fails
- **THEN** worktree/branch cleanup SHALL NOT run and the dispatch ledger SHALL remain
- **AND** resource_closed SHALL be false and the command SHALL exit nonzero

#### Scenario: Partial cleanup preserves recovery information
- **WHEN** any reclamation step fails after the gate passes
- **THEN** the task ledger SHALL remain even if other steps succeeded

#### Scenario: `--keep-branch` is not blocked by an unmerged branch

- **WHEN** `gtmux reap --keep-branch` targets a dispatch whose worktree is clean but
  whose branch is not merged
- **THEN** it removes the worktree and clears the ledger entry, keeping the branch —
  the merge-state gate does not apply since the branch is not being deleted

### Requirement: Reclaim suggestion when a dispatch looks done

The system SHALL suggest reclamation to a live HQ when a tracked dispatch's pane is
idle-after-work past a threshold AND its branch is merged (or it has no branch) AND it
is not currently snoozed — a `reap-suggest` nudge naming the session/worktree/branch
and the exact `gtmux reap` command, deduped and gated on a live HQ. The suggestion
SHALL be informational and perform no reclamation itself.

IDLE IS NOT DONE. The ledger records only what the supervisor dispatched, so a session
the user drives directly never enters it and goes on showing the one old task it was
spawned for, marked done; a quiet half hour then makes it a candidate. The system SHALL
therefore suggest reclaiming a dispatch ONLY on positive evidence that every prompt that
pane has received since the dispatch was put there by the system itself. Where that
cannot be shown — nothing recorded, a trail that no longer reaches back, a delivery with
no recorded sender — it SHALL withhold the suggestion rather than make it.

The asymmetry is the reason: a suggestion withheld costs a pane that lingers, and a
suggestion acted on costs a live session's whole context. Every path that delivers a
prompt into a pane SHALL record that it did so, with who, or the evidence this rests on
is incomplete in exactly the case it is needed.

#### Scenario: A finished dispatch is suggested for reclaim

- **WHEN** a tracked dispatch is idle-after-work past the threshold with a merged (or
  absent) branch and an HQ pane is live, and nothing but the system has put a prompt in
  that pane since the dispatch
- **THEN** HQ receives a `reap-suggest` nudge with the reclaim command, and nothing
  is deleted until the user runs `gtmux reap`

#### Scenario: A session the user drives is never suggested

- **WHEN** an idle tracked dispatch's pane has received a prompt the user typed since the
  dispatch
- **THEN** no suggestion is made for it, however long it has been quiet

#### Scenario: No evidence is not evidence of none

- **WHEN** the record cannot show who put the prompts in that pane
- **THEN** no suggestion is made

#### Scenario: A trail that no longer reaches the dispatch proves nothing

- **WHEN** the event journal's oldest retained record is later than the dispatch, so the
  prompts from before it are gone, and what remains holds only the system's own deliveries
- **THEN** no suggestion is made, and the task is not considered again: rotation only moves
  forward, so the trail will never reach back

### Requirement: Snooze a declined reap candidate

The system SHALL let the user silence a reap suggestion without reclaiming anything:
`gtmux reap --snooze <pane|task_id> [--for <dur>]` SHALL stamp the ledger entry with a
future `snooze_until` (`now + reapSnoozeTTL` by default; `--for` overrides) and make NO
destructive change. While `snooze_until` is in the future, the reclaim-suggestion check
SHALL skip that entry, so HQ does not re-suggest a dispatch the user chose to keep. The
suggestion SHALL resume once the snooze lapses. The snooze SHALL be cleared when the
entry is reaped.

#### Scenario: Snoozing silences the suggestion, reclaims nothing

- **WHEN** `gtmux reap --snooze <task>` runs
- **THEN** the ledger entry gains a future `snooze_until` and nothing is killed, removed,
  or deleted

#### Scenario: A snoozed candidate is not re-suggested until it lapses

- **WHEN** the reclaim-suggestion check runs for a candidate whose `snooze_until` is in
  the future
- **THEN** no `reap-suggest` nudge fires for it; after `snooze_until` passes, the
  suggestion resumes

### Requirement: Reclaim a bare pane not in the ledger

`gtmux reap` SHALL reclaim a manually-created pane that has no ledger entry, given a
bare pane id: it derives the repo context from the pane's cwd (the enclosing git
worktree + its branch) and applies the SAME safety gate as a ledgered reap — the
worktree must be clean and the branch merged unless `--abandon` overrides — then kills
only the named pane, removes the worktree, and deletes the merged branch. It SHALL
recheck the live pane's server, process, cwd and worktree/branch context after the gate;
if the pane disappeared or changed, it SHALL report failed closure and skip worktree
cleanup. It SHALL refuse to remove a linked worktree while another live pane uses it.
When the gate fails it reports exactly what blocks it and changes nothing. This closes
the gap where `gtmux reap <pane>` reported "no dispatch" for a hand-made pane.

#### Scenario: A manual pane is reclaimed under the safety gate

- **WHEN** `gtmux reap <pane_id>` targets a pane with no ledger entry whose worktree
  is clean and branch merged, with no other pane using that worktree
- **THEN** it reclaims that pane/worktree/branch, leaving other panes in its window alive

#### Scenario: A bare pane shares its linked worktree

- **WHEN** another live pane uses the bare pane's linked worktree
- **THEN** reap closes neither pane and preserves the worktree and branch

#### Scenario: The bare target disappears or changes identity

- **WHEN** the pane disappears or its process, cwd, or worktree/branch context changes
  after resolution but before closure
- **THEN** reap reports refusal or failed closure and does not remove its worktree

#### Scenario: A dirty manual pane is report-only

- **WHEN** the bare pane's worktree has uncommitted changes (and no `--abandon`)
- **THEN** it reports the changes and reclaims nothing

### Requirement: Dispatched work is self-describing in tmux

`gtmux spawn` SHALL set the created window/pane title to a task slug so a glance at
tmux reads the fleet. The slug SHALL be derived as: an explicit `--title`, else the
worktree/branch slug, else a normalized head of the goal. One feature maps to one
worktree by convention.

Naming the window pins it (tmux's `automatic-rename` off), which also stops tmux's own
pane-id-in-tab-title convention (see env-doctor's "panes can be told apart on screen") from
ever reaching that window again. So the window name SHALL carry every pane's `%id` itself,
appended after the slug — this applies the same whether the slug came from `--title` or
was derived, since both go through the same naming call.

#### Scenario: A spawn names its window

- **WHEN** `gtmux spawn <goal>` creates a window
- **THEN** the window/pane title is the task slug (`--title`, else worktree/branch, else
  goal head)

#### Scenario: The window name still carries its pane ids

- **WHEN** `gtmux spawn` names a window, with or without `--title`
- **THEN** the window name is the task slug followed by the `%id` of every pane in that
  window, so it can still be matched to a `%pane` id on screen even though naming it
  turned `automatic-rename` off

### Requirement: Headless dispatch for background heavy work

`gtmux spawn --headless` SHALL dispatch heavy or batch work (a build, a bulk edit)
WITHOUT popping a terminal tab, and SHALL mark its window as background so a glance at
tmux distinguishes it from windows the user should watch — while keeping the dispatch
fully proxied, land-verified, tracked, and reapable (its pane still exists; "headless"
means no terminal tab and out of the way, not untracked). This lets HQ offload heavy
work without parking its main input loop.

#### Scenario: Heavy work runs without a terminal tab

- **WHEN** `gtmux spawn --headless <goal>` runs
- **THEN** no terminal tab is opened, the window is marked background, and the dispatch
  is proxied, verified, tracked, and reapable like any other

### Requirement: Delivery drops the pane out of copy-mode first

Before delivering task text to a pane, the system SHALL drop the pane out of any tmux
mode (copy-mode / view-mode). While a pane is in a mode, `paste-buffer` and `Enter`
are interpreted as mode-navigation and never reach the program, so an un-cancelled
delivery is silently swallowed (and can be mis-verified as landed). The system SHALL
exit the mode (`send-keys -X cancel`) before pasting, and SHALL treat exiting as a
no-op when the pane is not in a mode. This applies to the verified delivery path
(`gtmux spawn` and `gtmux send`) AND to the plain write paths (`gtmux send`
`--no-verify`/`--no-enter`/`--key` and `POST /api/send`). Land-verification is
otherwise unchanged.

#### Scenario: A scrolled pane still receives the dispatch

- **WHEN** `gtmux send`/`spawn` delivers to a pane that is in copy/view-mode
- **THEN** the pane is dropped out of the mode before the text is pasted
- **AND** the payload lands in the input box and is verified as landed, not swallowed

#### Scenario: A non-scrolled pane is not disturbed

- **WHEN** delivery targets a pane that is NOT in a mode
- **THEN** no `-X cancel` is sent (it would error "not in a mode")
- **AND** delivery proceeds exactly as before

#### Scenario: The API and plain send paths also exit the mode

- **WHEN** `POST /api/send` or `gtmux send --no-verify`/`--key` writes to a pane in
  copy/view-mode
- **THEN** the pane is dropped out of the mode before the key/text is sent, so the
  input reaches the agent

### Requirement: A dispatch blocked at a startup gate or holding an undelivered draft is never done

The system SHALL classify a dispatched worker that is blocked BEFORE running a turn —
sitting at a startup/permission gate, or holding its pasted-but-unsubmitted goal in the
composer — as `waiting` (needs-you) in `gtmux tasks` and the digest, and SHALL NEVER
report it as `done`. `done` SHALL be reserved for a dispatch whose session actually
completed a turn. The undelivered-draft state SHALL be judged from a COLOR-aware capture
that EXCLUDES the agent's suggested-next-command GHOST text — the dim autosuggestion the
agent renders faint (SGR 2), which needs a key to accept and is NOT user input — so a
composer showing only a ghost suggestion is NOT read as an undelivered draft.
Filtering faint text SHALL preserve row boundaries, including the blank row separating
the composer from its status footer when faint styling spans a line break. A startup
gate SHALL be judged the same way, from the same frame: faint text is the agent's
placeholder, not a question it is asking.

BEFORE RUNNING is a claim about the DISPATCH, so the ledger SHALL decide it: only a
dispatch whose goal has not landed can be classified this way. A dispatch that is
delivered (or queued) has had its goal accepted by the agent, and SHALL NOT be
screen-classified as stuck at all.

A startup-gate signature SHALL be matched only against the BOTTOM REGION of a capture,
where an agent draws its own chrome — never against the full scrollback, in which a pane
that merely QUOTES a gate phrase would otherwise pose as gated indefinitely. The system
SHALL also surface WHY via a kind (`startup` / `draft`).

#### Scenario: `gtmux tasks` shows a stuck dispatch as waiting, not done

- **WHEN** a dispatch's pane is at a startup gate or still holds its undelivered draft
- **THEN** `gtmux tasks` and the digest show it `waiting` (needs-you), not `done`, so a
  supervisor is never told a task finished when not one step ran

#### Scenario: A dim suggested-next-command does not block `done`

- **WHEN** a dispatch's pane completed its turn and its composer shows only the agent's
  faint suggested-next-command ghost text (SGR 2), with no real unsubmitted input
- **THEN** the ghost text is not read as an undelivered draft, so the completion is NOT
  suppressed as a stuck `draft`

### Requirement: The unverified send path confirms the draft before submitting

The system SHALL confirm that the input draft holds the FULL delivered text (head
AND tail, or a collapsed-paste placeholder) before sending Enter on the unverified
text path — `gtmux send` with verification skipped (`--no-verify`) — using the same
draft-content check as the verified dispatch, so it does not race paste against Enter.
It SHALL skip the post-submit LANDED verification by design, but NOT the draft guard —
skipping verification is not a request to overwrite an unsubmitted line. The phone's
`POST /api/send` also uses this paste/confirm/submit core, with its own `send_id`
cache for successful sends; it does not wait for post-submit landing verification
(see below).

#### Scenario: An unverified send does not race paste against Enter

- **WHEN** a multi-line reply is sent via `gtmux send --no-verify` with Enter
- **THEN** the text is pasted and the Enter is withheld until the draft is confirmed
  to hold the full text, so the reply submits whole rather than as a truncated fragment

#### Scenario: Rejected and unconfirmed submissions are distinct

- **WHEN** a text send through CLI or HTTP is rejected before submission
- **THEN** the CLI SHALL exit nonzero, or the HTTP request SHALL fail, with a stable reason and the proven submission status
- **WHEN** a submit may have reached the receiver but acceptance is unconfirmed
- **THEN** the sender SHALL report the unknown outcome without a successful receipt or success cache entry
- **AND** a supplied HTTP send ID SHALL remain associated with the failure

### Requirement: Addressed terminal input preserves replay evidence across persistence failures

An addressed Go or DeepSeek Harness receiver SHALL synchronize its exclusive
claim and its containing directory before removing pending input or invoking
the receiver. It SHALL publish a complete receipt without replacing an existing
outcome and synchronize the containing directory before acknowledging acceptance
or clearing a claim. An existing receipt SHALL be validated and synchronized
before it can authorize acknowledgement or cleanup. An uncertain outcome SHALL
retain its claim and original request identity.

Before the final authorization, input may be staged in memory or shown as a
terminal draft. A guard refusal at that stage SHALL NOT create a persistent
request. Publication SHALL recheck the cancellation boundary and commit the matching
request index and directory ancestry before the pending name can be consumed.
Cancellation after durable publication but before any possible mutating RPC SHALL
record a definite refusal when the claim is owned. An unresolved index or claim
SHALL retain its identity across retries.

Settled records with durable delivery IDs SHALL retain their full validated receipts
for 72 hours from settlement. After expiration, bounded reclamation MAY retire the
receipt and payload. A known acceptance SHALL first commit an exact retired ID into
a bounded owner-only index, and a subsequent send with that ID SHALL NOT acquire
new submission authority, including through raw tmux fallback. The index SHALL pool
page capacity across prefixes and reserve the final capacity for already admitted
records. An independently committed catalogue SHALL bind page lengths and content
digests before reclamation. First catalogue publication SHALL use an atomic
no-replace rename after synchronizing staged content. A leftover private stage
from an interrupted writer may be cleared under the spool lease.
An unavailable or mismatched committed page SHALL
prevent a negative lookup within its prefix. Healthy prefixes SHALL remain usable
when the global catalogue and available active capacity allow. Doctor SHALL
report capacity, integrity and pending recovery without modifying the archive.
A proven refusal
may expire without an acceptance entry. Missing, malformed, conflicting or
indeterminate outcomes SHALL remain protected. Reclamation SHALL preserve a durable
checkpoint until the exact index and receipt removals are committed so a failed
tail cleanup can resume without discarding unrelated orphan records.

#### Scenario: A receipt appears before the directory sync completes

- **WHEN** the receiver may have submitted input and receipt commitment fails
- **THEN** the sender SHALL report an uncertain outcome and preserve the claim
- **AND** a later attempt MAY adopt the same verified receipt after synchronization without submitting the input again

### Requirement: The phone send returns fast (echo not blocked on verification) and is idempotent

`POST /api/send` with `text`+`enter` SHALL return as soon as the keystrokes LAND — the
paste→confirm→submit core (`PasteAndSubmit`): the full draft is confirmed present, then Enter
is sent once. It SHALL NOT block the response on the post-submit landing-verification loop,
because the response carries the input ECHO and blocking it there delays the typed text until
the client's next poll cycle. Landing reliability comes from resolving the agent's identity
from its process subtree (so hook-equipped agents are correctly detected) and the pre-submit
paste guard's per-agent composer detection — not from a blocking receipt. A genuinely
un-placeable draft (a settled fragment) SHALL still fail synchronously so the client keeps the
text, and a pane holding an UNSUBMITTED draft SHALL be refused with a message naming that
cause (see "Delivery never writes into an unsubmitted draft"); only the post-submit landing
confirmation is dropped from the response path. A send MAY
carry a client `send_id`; a `send_id` that already LANDED SHALL return success WITHOUT
re-injecting, so a retry after an ambiguous network failure never double-sends.

#### Scenario: The echo is not delayed by verification

- **WHEN** the phone sends text to a pane
- **THEN** the response (with the post-send screen) returns once the keystrokes land, not
  after a multi-frame landing-verification loop — so the typed input echoes back promptly
  rather than only on the next poll

#### Scenario: A retried send does not double-send

- **WHEN** a send lands on the Mac but the response is lost, and the phone retries the SAME
  `send_id`
- **THEN** the server returns success without re-injecting the message

#### Scenario: An addressed send ID cannot switch to raw terminal input

- **WHEN** a retried `send_id` belongs to a durable addressed request and its native route is no longer selected
- **THEN** neither the regular tmux paste path nor the direct shell path SHALL type or submit it
- **AND** if the original outcome cannot be verified through the selected route, the sender SHALL preserve the ID and return an unconfirmed outcome without a success receipt

### Requirement: A plain terminal pane is typed into directly, not box-confirmed

The send pipeline's draft confirmation validates a delivery against an AGENT's input
box. A PLAIN terminal pane — no known coding agent in the pane's process subtree and a
bare shell in the foreground — has no input box, and running the box-confirm against
one false-fails whenever the pane's scrollback holds stale box-drawing: a pane that
previously ran an agent keeps the agent's old input-box borders inside the capture
margin, the region detector locks onto that stale box while the shell echoes the paste
BELOW it (invisible to the draft check), and the clear-retry then wipes the user's
typed line. Both send surfaces (`gtmux send`, `POST /api/send`) SHALL therefore
deliver text+Enter to a plain terminal pane DIRECTLY — text (keystrokes when
single-line, the bracketed paste buffer when multi-line), then Enter — with no
input-box confirmation and no re-send interlock (repeating a shell command is normal
shell usage, not a double-dispatch). The plain classification SHALL fail SAFE: a pane
not provably a plain shell — an agent whose process the subtree scan missed and whose
foreground command is its version string, a full-screen non-agent TUI, a remote shell
— keeps the agent delivery pipeline unchanged. A verified `gtmux send --json` into a
plain pane SHALL report the distinct state `sent` (delivered; nothing to land-verify)
rather than claiming a verified landing.

#### Scenario: A bare shell pane with stale agent borders in scrollback

- **WHEN** text+Enter is sent to a bash pane whose scrollback still holds a previous
  agent session's input-box borders
- **THEN** the text is typed directly and submitted — the send is not failed by the
  box-confirm and the user's typed line is never cleared

#### Scenario: An ambiguous pane keeps the agent pipeline

- **WHEN** the pane's process scan finds no agent but the foreground command is not a
  known shell (an agent's version-named process, vim, ssh)
- **THEN** the send takes the agent delivery pipeline exactly as before

#### Scenario: A plain send is reported honestly in --json

- **WHEN** `gtmux send --json` targets a plain terminal pane
- **THEN** the result reports `state:"sent"` and claims no judging layer

### Requirement: A dispatch registers its target pane as awaited

The system SHALL register a dispatch's target pane as AWAITED — a durable marker that
HQ is expecting a completion from that pane — on both dispatch paths: `gtmux spawn`
after a delivered dispatch, and `gtmux send` on a confirmed landing (`landed`). The
`POST /api/send` agent text-plus-Enter path SHALL also register after its
paste/confirm/submit core succeeds, without waiting for a landing receipt. Its plain-shell,
key-only, and no-Enter paths SHALL NOT register. A refused or failed delivery SHALL NOT
register a new awaited marker. The awaited marker SHALL be cleared when the pane's
completion wake fires or when the pane goes away, so it is a one-shot per dispatch
and leaves no stale state.

#### Scenario: A landed `gtmux send` marks the pane awaited

- **WHEN** `gtmux send` confirms its delivery landed on a pane
- **THEN** that pane is marked awaited, so its next completion wakes HQ immediately

#### Scenario: A failed delivery does not mark awaited

- **WHEN** the delivery is refused or fails before its success condition
- **THEN** that attempt adds no awaited marker — HQ is not left awaiting a phantom completion

#### Scenario: A phone submission marks an agent pane awaited

- **WHEN** `POST /api/send` submits text with Enter to an agent pane and its
  paste/confirm/submit core succeeds
- **THEN** the pane is marked awaited even though the response does not wait for
  a post-submit landing receipt

#### Scenario: The await clears on completion

- **WHEN** an awaited pane's completion fires its `done` wake
- **THEN** the awaited marker is cleared, so a later unrelated completion does not
  re-fire an awaited wake unless HQ dispatches to the pane again

### Requirement: Spawn delivery is gated on a ready, stable composer

`gtmux spawn` SHALL NOT deliver a task into a freshly launched agent until the
target pane presents an input-ready, stable composer. Process liveness alone (the
pane's foreground command has left the shell set) SHALL be treated as NECESSARY but
NOT SUFFICIENT: a launched agent whose TUI is still painting a startup banner, a
trust/permission gate, or an unsettled MCP-connect spinner is NOT ready, and pasting
into it risks a truncated goal and a swallowed Enter.

A pane SHALL be considered READY only when its capture shows ALL of: the agent's
input prompt line present (and not a live choice menu), NO startup/trust gate on
screen, NO boot/connect banner on screen, AND two consecutive
captures byte-identical (settled). For an agent whose driver provides a readiness
signal (e.g. a session-start hook event on the target pane after the launch
moment), that signal MAY short-circuit the settle requirement: once the event is
observed, a SINGLE input-ready capture (prompt line present, no gate, no banner)
suffices, because the event deterministically proves the session came up. The
absence of the readiness event SHALL NOT delay or fail the spawn — it only means
the full screen-based gate applies unchanged. The readiness poll SHALL be bounded by
the spawn ready timeout (reusing the existing `spawnReadyTimeout` tune, default 20s)
with backoff. On timeout the system SHALL report `state:"failed"` / `delivered:false`
and SHALL NOT paste — it MUST NOT deliver into a
pane that never became ready. The readiness signatures (banner/gate/prompt-line)
SHALL be per-agent and extensible, NOT hardcoded to one agent.

A boot banner is chrome that RESOLVES BY WAITING. A STANDING NOTICE — a bottom-region
line naming an action only the user can take, such as
`N MCP servers need authentication · run /mcp` — SHALL NOT be treated as boot noise: it
never clears on its own, so treating it as such makes the gate unsatisfiable on any
machine that carries one, timing every spawn out into a false `NOT delivered` while the
session sits there with an empty composer. A settled composer that merely carries a
standing notice SHALL read as READY. A pane that is genuinely still booting — a
connect/load/init banner where the composer will be, or no composer row at all — SHALL
still read as NOT ready.

On timeout the reported evidence SHALL LEAD with the specific condition that kept the
pane not-ready — the matched boot-banner line, the startup gate, a live choice menu, the
absent composer row, an agent that never launched, or a composer that never settled — so
a standing-notice block cannot be misread as a slow agent. The capture SHALL accompany
it as its BOTTOM REGION rather than the full scrollback, so the verdict is not drowned in
the evidence it introduces.

Only after READY SHALL the existing delivery run: an atomic bracketed paste, a
full-payload (head AND tail) draft confirmation before Enter, and a swallowed-Enter
re-confirm that never blindly re-sends Enter or re-pastes the payload. Readiness
gates that machinery; it does not replace it.

#### Scenario: Delivery waits out a boot banner

- **WHEN** `spawn` launches an agent whose pane shows a connecting/loading banner
  while the composer is not yet stable
- **THEN** the goal is NOT pasted until the banner clears and two consecutive
  captures are identical, so the full goal lands rather than a truncated head

#### Scenario: A standing authentication notice does not block delivery

- **WHEN** the target pane shows its composer prompt, has settled across two captures,
  and also carries a persistent `10 MCP servers need authentication · run /mcp` line
- **THEN** the pane is READY and the goal is delivered — the notice is standing chrome,
  not boot noise, and cannot keep the pane not-ready indefinitely

#### Scenario: A pane stuck at a gate to the deadline fails, does not paste

- **WHEN** the target pane is still at a trust/permission gate (or still showing a
  boot banner) when the ready timeout elapses
- **THEN** `spawn` reports `state:"failed"` / `delivered:false` with the capture as
  evidence and pastes nothing — the goal is never sent through the gate keypress

#### Scenario: The timeout evidence identifies the blocker

- **WHEN** the ready gate times out because a bottom line matched a boot-banner
  signature
- **THEN** the reported evidence names that matched line ahead of the capture, not only
  "composer not ready within the ready timeout"

#### Scenario: Codex's startup gates and MCP-connect window are recognized (live-verified)

Codex's signature set is filled from REAL captures (codex-cli 0.147.0, 2026-08-10),
not guessed: its directory trust gate (`Do you trust the contents of this
directory?`) and its hooks review gate after a hooks.json change (`Hooks need
review`) both render as a ›-selected numbered menu, and mid-boot it paints
`• Starting MCP servers (N/M): … (0s • esc to interrupt)` with the composer
ALREADY drawn below.

- **WHEN** `spawn --agent codex` targets a pane sitting at either trust gate
- **THEN** the pane reads NOT ready via BOTH the per-agent gate signature and the
  live-choice-menu detector (belt and braces), and the failure reason names the
  startup gate
- **WHEN** the pane shows the `Starting MCP servers` line (composer already drawn)
- **THEN** the pane reads NOT ready until the line resolves — while the PERMANENT
  `⚠ MCP startup incomplete` / `⚠ MCP client … failed to start` notices remain
  standing chrome that never blocks readiness

#### Scenario: A per-agent gate set is reached by either the agent's key or its label

- **WHEN** a caller identifies the agent by its registry KEY (`codex`, as the dispatch
  ready gate does) or by its display LABEL (`Codex`, as a radar pane row carries)
- **THEN** the same per-agent gate signatures apply — an agent's gates SHALL NOT be
  silently absent on the paths that identify it the other way

#### Scenario: Process-up alone does not authorize delivery

- **WHEN** the pane's foreground command has become the agent but its composer is
  still mid-boot (banner present or capture still changing)
- **THEN** the pane is NOT yet READY and no paste occurs until the composer is
  input-ready and settled

#### Scenario: A session-start event short-circuits the settle wait

- **WHEN** the launched agent's driver observes the session-start event for the
  target pane and one capture then shows an input-ready composer
- **THEN** the pane is READY without waiting for two byte-identical captures, so a
  slow-settling boot (e.g. MCP noise churning the screen) does not run out the clock

#### Scenario: A missing session-start event changes nothing

- **WHEN** the launched agent emits no session-start event (older hook set, or the
  capability is disabled)
- **THEN** the screen-based gate applies exactly as specified above, and the missing
  event is never treated as a failure

### Requirement: Standardized spawned-window title and live locator handle

`gtmux spawn` SHALL name a spawned window by its PURPOSE — a concise title slug (from
`--title`, else derived) applied as the window and pane name — and SHALL report the
window's tmux number as a LIVE locator, never a value baked into the name (so it stays
correct under `renumber-windows`). On a successful dispatch `spawn` SHALL emit the
standard handle `<loc> (%pane) · <title>`, where `loc` is the live `session:window.pane`
and `title` is the purpose slug; `--json` SHALL include `loc` and `title` fields. The
supervisor's playbook SHALL require a concise `--title` on every dispatch and this handle
in every report, so a spawned window can be referred to and jumped to by its number.

#### Scenario: The report exposes the live window number and purpose

- **WHEN** `gtmux spawn --title fix-auth-mw <goal>` lands
- **THEN** it reports `<session>:<window>.<pane> (%id) · fix-auth-mw`, with the window number read live, and `--json` carries `loc` and `title`

#### Scenario: The window number is not baked into the name

- **WHEN** a spawned window's session later has an earlier window closed under `renumber-windows on`
- **THEN** the reported/derivable window number reflects the CURRENT tmux index (the locator is read live), and the window's name remains the purpose title with no stale number in it

### Requirement: An explicit title names the session, independently of delivery

When a dispatch is given an explicit title, that title SHALL name the SESSION it creates,
not only the window, and the name SHALL be applied when the session is created — before
the task is delivered — so that a delivery that is slow, refused, or fails cannot change
it. When no title is given the system SHALL fall back to the branch, then to the goal.

A derived name SHALL be sanitized: characters that read as noise or that complicate
addressing the session SHALL be replaced, and the name SHALL be truncated by CHARACTER
rather than by byte, since a byte-wise cut corrupts any multi-byte script.

When the chosen name is already taken the system SHALL adjust it and keep it, rather than
abandoning it for an automatically generated one — an automatic name is typically a bare
number, which discards what the caller asked for and identifies nothing.

#### Scenario: A title is given

- **WHEN** a dispatch is spawned with an explicit title
- **THEN** the session bears that title, whatever the delivery outcome

#### Scenario: A goal with punctuation and multi-byte text

- **WHEN** a session name is derived from a goal containing punctuation and non-Latin text
- **THEN** the name carries neither the punctuation nor a character cut in half

#### Scenario: The name is taken

- **WHEN** a session of the chosen name already exists
- **THEN** the new session takes an adjusted form of that name

### Requirement: A failed dispatch reports where its session is

A dispatch report SHALL carry the standard handle — location, pane, and title — including
when delivery failed or was refused. A failure leaves a live session behind, so the report
is how the user finds it; a bare pane identifier cannot be jumped to and says nothing about
which session it is or what it was for.

#### Scenario: Delivery fails

- **WHEN** a dispatch is created but its task is not delivered
- **THEN** the report names the session by its standard handle, not by pane id alone

### Requirement: One-shot headless dispatch through a driver

`gtmux spawn --oneshot <goal>` SHALL dispatch a one-shot, non-interactive worker
through the agent driver's headless mode (e.g. `claude -p --output-format
stream-json`, `codex exec --json`), and SHALL be accepted ONLY for an agent whose
driver provides the headless capability — otherwise it SHALL refuse with a clear
message rather than silently degrade to an interactive spawn. The worker SHALL still
run inside a tmux pane (its structured output visible, its radar row present, reap
applicable), preserving observability; the non-interactive nature (no takeover) is
the flag's explicit, documented contract. The worker's lifecycle truth (done /
crash) SHALL come from its structured output stream and exit code, not from screen
classification. An error in the parsed outcome or a nonzero process exit SHALL record failure;
otherwise the runner SHALL record completion. Unrecognized output SHALL be ignored,
with the exit code as the backstop even when no result event was recognized. Its
digest row SHALL use the same session-record and content-reader rules as other rows
(see [agent-digest](../agent-digest/spec.md)); the one-shot flag SHALL NOT force
`sense: driver`. The launch SHALL scrub environment variables that would recursively trigger gtmux hooks
inside the one-shot run. Ledger, tasks, and reap semantics SHALL be unchanged.

#### Scenario: A one-shot worker completes

- **WHEN** `gtmux spawn --oneshot <goal>` runs for a headless-capable agent and the
  worker's output stream reports a result and the process exits zero
- **THEN** the dispatch is recorded done from the stream/exit code — no screen
  classification is involved — and the pane remains inspectable until reaped

#### Scenario: A non-capable agent is refused

- **WHEN** `gtmux spawn --oneshot` targets an agent whose driver has no headless
  capability
- **THEN** the spawn is refused with a message naming the limitation, and no
  interactive session is silently created instead

#### Scenario: Exit zero without a recognized result

- **WHEN** the worker exits zero and its output contains no recognized result or error
- **THEN** the runner records completion using the exit-code backstop

#### Scenario: Content is disabled for a one-shot worker

- **WHEN** headless remains enabled, the digest resolves the worker's session record,
  and that agent's content capability is disabled
- **THEN** the one-shot dispatch remains available, but the digest row has
  `sense: partial` with no `goal` or `last`, as for other rows

### Requirement: Spawn never places a worker in the HQ home

`gtmux spawn` SHALL refuse to run a worker in the HQ home — the directory whose
seeded `AGENTS.md` is the supervisor charter — because an agent launched there
reads the charter and impersonates the supervisor (including dispatching further
workers). The refusal SHALL cover every route in: an explicit `--cwd` naming the
home, the inherited caller cwd when `--cwd` is absent (the exact trap when HQ
itself dispatches), and `--pane` reuse of a pane whose current path is the home.
The comparison SHALL be symlink-normalized, and the refusal message SHALL name the
fix (pass `--cwd <project dir>`).

#### Scenario: HQ dispatches without --cwd from its own pane

- **WHEN** `gtmux spawn <goal>` runs with no `--cwd` while the caller's working
  directory is the HQ home
- **THEN** the spawn is refused with a message telling the caller to pass
  `--cwd <project dir>`, and no session is created

#### Scenario: A project dispatch is unaffected

- **WHEN** `gtmux spawn --cwd <project dir> <goal>` names a normal project
- **THEN** the spawn proceeds exactly as before

### Requirement: A created session never starts at the root of the disk

When `gtmux new` or `gtmux spawn` creates a session without being given a directory
(no `--cwd`), the session SHALL start in the caller's working directory, except when
that is `/` or cannot be read — as for the menu-bar app and `gtmux serve`, which run
there — where it SHALL start in the user's home directory. A shell, and any agent run
in it, at the root of the disk is never what anyone asked for.

#### Scenario: New session from the menu bar

- **WHEN** the menu-bar app's New session runs `gtmux new` from `/`
- **THEN** the new session's shell starts in the home directory

#### Scenario: New session inside a project

- **WHEN** `gtmux new` runs in a terminal whose working directory is a project
- **THEN** the session starts in that project, as before

### Requirement: Shell-free payload channel for dispatch text

The system SHALL accept a dispatch payload from a FILE or from standard input, so that
the payload never traverses a shell: `gtmux spawn --goal-file <path>` and `gtmux send
<pane> --message-file <path>`, each accepting `-` to mean standard input. The bytes read
SHALL reach the target agent's input box verbatim — backticks, `$`, single and double
quotes, interior newlines and multi-byte text included — with exactly ONE normalization,
which SHALL be specified rather than incidental: at most one trailing newline is
stripped (every heredoc and `printf` appends one). The positional argv form SHALL remain
supported for short instructions, and supplying BOTH a payload file and positional text
SHALL be rejected as an error rather than resolved by a silent precedence rule. An empty
payload SHALL be rejected. This exists because a payload passed as argv is necessarily
parsed by the caller's shell, and any sufficiently long natural-language instruction
eventually contains a character the shell assigns meaning to — so per-call caution
cannot be the guarantee.

#### Scenario: A goal containing shell metacharacters survives verbatim

- **WHEN** a goal containing backticks, `$`, double quotes and newlines is delivered via
  `gtmux spawn --goal-file <path>`
- **THEN** the text placed in the agent's input box is byte-for-byte the file's content
  (modulo at most one stripped trailing newline), and no part of it is evaluated

#### Scenario: Payload from standard input

- **WHEN** `gtmux spawn --goal-file -` or `gtmux send <pane> --message-file -` runs
- **THEN** the payload is read from standard input under the same byte-exact rule

#### Scenario: File and positional text together are refused

- **WHEN** `gtmux spawn --goal-file <path> some words` runs
- **THEN** the command exits with a usage error naming the conflict, and dispatches
  nothing

#### Scenario: An empty payload file is refused

- **WHEN** the referenced payload file is empty or holds only whitespace
- **THEN** the command exits with a usage error and dispatches nothing

### Requirement: The one-shot goal travels as bytes, not as a shell word

`gtmux spawn --oneshot` SHALL deliver its goal to the in-pane runner as FILE CONTENT
rather than as a shell-quoted word on the typed launch line. The runner
(`gtmux oneshot-run`) SHALL accept `--goal-file <path>` and read the goal from it. A
multi-line goal SHALL therefore survive a one-shot dispatch intact, where the typed-argv
form necessarily collapsed it to a single line. Only a short goal with no control
character MAY travel inline on the launch line, and then byte for byte. A goal that has
to be staged but cannot be SHALL fail the spawn before any session is created or anything
is typed, and a launch line that cannot be typed SHALL fail it too: neither is ever turned
into a different, collapsed goal.

#### Scenario: A goal that cannot be staged is not sent

- **WHEN** a multi-line one-shot goal cannot be written to its staging file
- **THEN** the spawn fails saying nothing was launched, and nothing is typed into any pane

#### Scenario: A multi-line one-shot goal keeps its newlines

- **WHEN** `gtmux spawn --oneshot --goal-file <path>` dispatches a goal containing
  newlines
- **THEN** the headless runner receives the goal with its newlines intact, not
  whitespace-collapsed onto one line

### Requirement: Re-entrant dispatch — a failed spawn converges on re-run

A `gtmux spawn` that fails partway SHALL NOT leave state that makes the identical command
fail differently the next time. The system SHALL guarantee this two ways, in order:

1. **Idempotent acquisition.** `AddWorktree` SHALL reuse a git worktree that already
   serves the requested branch instead of failing on the occupied path, reporting the
   reuse to its caller. A path occupied by a DIFFERENT branch SHALL remain a hard error —
   silently adopting an unrelated tree is worse than the failure it replaces.
2. **Resume, else rollback.** Before creating a session, spawn SHALL look for a previous
   attempt at the same dispatch — a ledger entry with `delivered:false` that owns its
   session, matches this invocation by worktree path (or by derived session name when no
   worktree is involved), and whose pane is still live — and ADOPT it: no second session
   is created, the agent is relaunched if the pane fell back to a bare shell, the goal is
   delivered, and the EXISTING ledger entry is updated rather than duplicated. When a
   step fails after this invocation created a worktree that cannot be resumed, spawn
   SHALL remove that worktree and delete the branch it created, so the failure leaves
   nothing behind.

#### Scenario: Re-running a failed worktree dispatch reuses the worktree

- **WHEN** `gtmux spawn --worktree <branch> …` is re-run after a prior attempt already
  created that worktree
- **THEN** the existing worktree is reused and reported as reused, instead of failing
  with git's "already exists" error

#### Scenario: Re-running adopts the undelivered session instead of creating a second

- **WHEN** a prior spawn created a session but never delivered its goal, and the identical
  command is re-run while that session's pane is still live
- **THEN** the existing pane is reused, the goal is delivered into it, and the ledger holds
  ONE entry for the dispatch — not a second empty session and a second entry

#### Scenario: A worktree created by a failed invocation is rolled back

- **WHEN** spawn creates a worktree and branch and then fails before a pane exists
- **THEN** the worktree it created is removed and the branch it created is deleted, so
  no half-built state survives the failure

### Requirement: Supervisor-driven sends and reaps are journaled

A `gtmux send` TEXT delivery SHALL, at settlement, append a `gtmux:audit:send`
record naming the target pane, the outcome state, and a bounded head of the
payload — on every text path (verified, unverified, and plain-terminal). A
`--key` send SHALL append nothing (a single whitelisted keystroke carries no
payload worth a record). This gives the sender's side of the story a durable
home: the target pane's own hook event carries the prompt's head but cannot say
WHO drove it, and the re-send interlock keeps only an overwritten hash.

A reap that actually reclaims a dispatch SHALL append a `gtmux:audit:reap`
record naming the task id, the pane, and the actions taken — written BEFORE the
ledger entry is removed, so the journal keeps what the ledger forgets. A snooze
SHALL append nothing: it is already persisted on the task it silences.

Every gate-passed reap attempt SHALL record task_id, resource_closed and settlement
outcome, including failed/partial attempts. The record MAY carry agent_session,
binding_id and loc only when the live incarnation exactly matches a retained verified
binding receipt. A historical resume record alone SHALL NOT identify a replaced
process. Closing a resource SHALL NOT claim shared-backend writer release or deletion
of persisted history. Audit and diagnostic records SHALL share their operation ID.

Both are audit records under the session-events audit rules: trail, not debt.

#### Scenario: A send is attributable after the fact

- **WHEN** `gtmux send %28 "check the failing test"` settles as landed
- **THEN** a `gtmux:audit:send` record names `%28`, the landed state, and the
  payload head — so "what did the supervisor send that pane" is a journal query

#### Scenario: A refused send is journaled too

- **WHEN** a send is refused (a drafted box, a duplicate payload)
- **THEN** the audit record carries the refused state, so the journal shows the
  attempt as well as the outcome

#### Scenario: A reap outlives its ledger entry

- **WHEN** `gtmux reap <id>` reclaims a dispatch and removes its task file
- **THEN** a `gtmux:audit:reap` record with the task id and actions remains in the
  journal

#### Scenario: A keystroke is not a payload

- **WHEN** `gtmux send %28 --key Escape` delivers
- **THEN** no audit record is written

### Requirement: First Codex spawn binding uses independent delivery evidence

For an unbound interactive Codex target, spawn SHALL append a random 128-bit
one-use marker and persist a private intent containing the complete payload's
SHA-256, target pane ID/location/shell PID/Codex client PID/cwd, creation time and incumbent resume record.
The intent SHALL NOT store prompt text. Existing bindings, other agents and
one-shot workers SHALL keep their existing delivery behavior. Preparation failure
SHALL enter structured diagnostics without blocking task delivery.

A submitting hook SHALL bind only an exact prepared payload whose session rollout
identifies a terminal Codex client and whose live target and incumbent remain
unchanged. The marker SHALL expire after ten minutes. A failed resume write SHALL
retain retry evidence; success SHALL consume it. Valid metadata SHALL be omitted
from parsed Chat and mined user prose.

#### Scenario: Shared app-server inherits another pane

- **WHEN** two live Codex panes share a cwd and a spawned worker submits its exact
  prepared payload with a real terminal session ID but the hook inherits its peer's pane
- **THEN** the verified target receives the new binding and active marker
- **AND** its peer's ownership and active marker remain unchanged

#### Scenario: Target or payload no longer matches

- **WHEN** the payload changes, the witness expires, or the target's
  pane ID/location/shell PID/Codex client PID/cwd/incumbent changes
- **THEN** the witness cannot change resume ownership
- **AND** existing ambiguous-cwd safeguards continue to apply

#### Scenario: Resume storage fails

- **WHEN** writing a verified binding fails
- **THEN** the failure is recorded and the intent remains available for retry
- **AND** the operation does not report a confirmed binding

### Requirement: `gtmux send --attach` hands a file to an agent by path

`gtmux send` SHALL accept `--attach FILE`, repeatable, for regular files up to 30 MB. After
the pane is found, each file SHALL be copied into gtmux's uploads dir (pruned by age and
size like the phone's uploads) under a name made of a hash of its content and its sanitized
base name, reusing an identical existing copy, and its absolute path SHALL be appended to
the message on a line of its own. The same file and message SHALL therefore produce the
same payload on a retry, so the re-send interlock recognises it. `--json` SHALL list the
paths as `attachments`. With an attachment the message MAY be empty (the paths alone are
sent); without one an empty message SHALL still be refused, and a message file that cannot
be read SHALL be an error either way. A copy SHALL be reused only once its modification
time has been refreshed and it is confirmed still there, so age-based pruning does not
remove it right after a send; when the refresh fails, or the copy was pruned in between, it
SHALL be written anew, and when that fails the send SHALL fail rather than name a path that
is gone. `--attach` SHALL be refused with `--key`, and nothing SHALL be copied when the pane
does not exist.

A message with an attachment is never meant to answer a question, so it SHALL NOT be typed
into a pane that is asking one. The check SHALL be the radar's own verdict for the pane (the
status every surface shows, which weighs the hook's marker by kind and age, a question
already answered while the approved tool runs, Codex's approval menu with no marker, and a
dispatch stuck at its gate), plus the strict on-screen menu detector for a menu the hook has
not reported yet, and NOT the marker file on its own. It SHALL run before delivery, and again
inside the delivery right before the paste and right before every Enter, including a retried
Enter. When it says the pane is asking, the send SHALL stop there with `refused-waiting`:
nothing typed, or typed and never submitted, and no retry. A pane whose screen cannot be read
SHALL be refused. A send without an attachment SHALL NOT run this check, so a plain
`gtmux send` still answers a menu. The window between the last check and the Enter is not
closed: a question that appears inside it can still receive the Enter. The check errs toward
refusing: a fresh marker reads as waiting unless the radar has seen the pane change or use CPU
across two looks within 6 seconds, so a send with no radar look in the last 6 seconds (the menu
bar app's polling usually provides one), or one to a pane whose approved tool runs silently, MAY be refused
although the question was answered; the user retries later. A refusal after the paste SHALL
say so in its evidence (`stopped before Enter:` or `Enter not retried:`), because the text may
still be in the agent's input box.

#### Scenario: A note and a screenshot

- **WHEN** `gtmux send %5 --message-file note.txt --attach "Screen Shot.png"` runs
- **THEN** the pane receives the note, then the copied file's path on its own line, with
  no space in the copied name

#### Scenario: A menu with no marker

- **WHEN** a pane shows an approval menu the hook has not marked (Codex's ownerless
  approval, or any menu the strict detector recognises) and a message with a file is sent
- **THEN** it is refused as `refused-waiting` and nothing is typed

#### Scenario: A marker the radar no longer believes

- **WHEN** the pane's marker is stale, or the radar shows the agent working because the
  question was answered and the approved tool is running
- **THEN** the message with a file is delivered

#### Scenario: A question that appears after the paste

- **WHEN** the check passes before the paste but says the pane is asking before the Enter
- **THEN** no Enter is pressed, no retry follows, and the result is `refused-waiting` with
  evidence starting `stopped before Enter:`

#### Scenario: An answered question with no recent radar poll

- **WHEN** a marker is fresh, the approved tool runs silently, and no radar poll ran in the
  last 6 seconds
- **THEN** the send MAY be refused as `refused-waiting`; nothing is typed

#### Scenario: A plain send answers the menu

- **WHEN** `gtmux send %5 1` targets a pane showing a menu, with no attachment
- **THEN** it is typed as before

#### Scenario: The same screenshot sent twice

- **WHEN** the same file and note are sent again within the interlock window
- **THEN** the payload is identical and the second send is refused as a duplicate

### Requirement: Composer region ignores auxiliary status drawers below a prompt box

When an agent TUI renders a boxed status or background-task drawer directly beneath its boxed prompt composer, `SplitInputRegion` SHALL select the upper prompt-bearing box as the draft region whenever the lower box contains no prompt marker and the adjacent upper box begins with a recognized prompt marker.

#### Scenario: Empty composer above a running background-task drawer

- **WHEN** a pane renders an empty `> ` composer box immediately above a boxed background-task row (`● [19:56:02] ... running`)
- **THEN** `DraftOfColored` returns an empty structured draft (`draft == ""`, `structured == true`) and `BoxEmpty` permits delivery

#### Scenario: Unsubmitted user draft above a running background-task drawer

- **WHEN** a pane renders `> draft message` inside the upper composer box above a boxed background-task row
- **THEN** `SplitInputRegion` extracts `"draft message"` as the draft without including the background-task drawer text, and `BoxEmpty` reports `ReachDraft`

### Requirement: Inline Bracketed Prompt Detection and Historical Prompt Exclusion
The prompt parser and dispatch draft guard MUST recognize active bottom-of-screen inline bracketed choice prompts (such as `[1] Good  [2] Fine  [3] Bad  [0] Skip`) as waiting options rather than unsubmitted drafts, and MUST NOT misclassify an already-submitted historical prompt line that has agent turn output below it as an unsubmitted composer draft. Optional CLI satisfaction/feedback surveys (such as Antigravity's `How's the CLI experience so far? Help us improve: [1] Good  [2] Fine  [3] Bad  [0] Skip`) SHALL be excluded from actionable waiting status (`prompt.ActionableWaitingOptions`) so radar, notifications, HQ wakes, and `/api/interaction` keep the pane `idle` instead of alerting the user for a reply, while `prompt.WaitingOptions` continues to protect `dispatch` from pasting prompts into the survey bar.

#### Scenario: Inline bracketed survey is detected by dispatch without promoting radar to waiting
- **WHEN** a pane displays a previous submitted `> ...` turn, agent output/error lines, and an inline `[1] Good  [2] Fine  [3] Bad  [0] Skip` feedback survey replacing the composer box
- **THEN** `prompt.WaitingOptions` returns the four choices (`1`, `2`, `3`, `0`)
- **AND** `prompt.IsFeedbackSurvey` returns true and `prompt.ActionableWaitingOptions` returns nil so radar keeps the pane `idle` rather than `waiting`
- **AND** `dispatch.DraftOfColored` does NOT report the historical `> ...` line as an unsubmitted draft
- **AND** `dispatch.Deliver` refuses with `StateRefusedWaiting` (`EvidenceMenuOpen`) instead of `StateRefusedDraft`
- **AND** `dispatch.Reach` reports `ReachWaiting` rather than `ReachDraft`

#### Scenario: Prose citations and dismissed inline prompts do not trigger waiting options
- **WHEN** a pane contains Markdown links or numbered citations in prose, or shows an empty composer prompt below an earlier inline survey
- **THEN** `prompt.WaitingOptions` returns nil

### Requirement: Preset and reasoning-effort dispatch flags on `gtmux spawn`

`gtmux spawn` SHALL accept `--preset <name>` and `--effort <level>` for interactive panes and `--oneshot` runs, resolving them via `internal/routing` with explicit flags overriding preset defaults. `dispatch.Task` and `--json` output SHALL record resolved `preset`, `model`, and `effort`, while bare `gtmux spawn` preserves its prior default behavior.

#### Scenario: Interactive and oneshot spawn pass resolved effort flags

- **WHEN** `gtmux spawn --preset deep --agent codex` or `gtmux spawn --oneshot --agent claude --effort high` runs
- **THEN** the launched agent receives the translated effort flags (a compatible high-effort flag or isolated profile for Codex, `--effort high` for Claude) and the ledger records `preset` and `effort`

#### Scenario: Unsupported explicit effort refuses before creating a tmux session

- **WHEN** `gtmux spawn --agent dsh --effort high <goal>` or `gtmux spawn --agent kimi --effort high <goal>` runs
- **THEN** `spawn` exits non-zero with a clear capability error before creating any tmux session or worktree

#### Scenario: Native effort without mutating user defaults
- **WHEN** Codex advertises an effort option or layered file profiles
- **THEN** the launcher SHALL prefer the supported invocation for that mode and preserve explicit user profiles, never overwriting configuration

### Requirement: Optional CLI feedback surveys are distinguished from actionable waits in reachability

`dispatch.Reach` SHALL return `ReachFeedbackSurvey` (with `ok=false`) when an optional CLI feedback survey replaces the composer, while continuing to return `ReachWaiting` for actionable prompts and `BoxEmpty == false` for both so normal text is never pasted into a survey bar.

#### Scenario: Feedback survey returns ReachFeedbackSurvey and keeps BoxEmpty false

- **WHEN** `dispatch.Reach` inspects an idle agent pane showing `[1] Good  [2] Fine  [3] Bad  [0] Skip`
- **THEN** `Reach` returns `(ReachFeedbackSurvey, false)` and `BoxEmpty` returns `false`
- **AND** a genuine approval or trust menu still returns `(ReachWaiting, false)`

### Requirement: Codex dispatch verification re-resolves live binding after prompt submission
`dispatchbridge.DispatchIO` SHALL lazily re-query `resume.LoadLive` when a Codex pane had no bound `codexSession` prior to `Deliver` so that a freshly spawned Codex session that binds on its first prompt submission is confirmed by its hook event rather than falling back to screen-only failure.

#### Scenario: Freshly spawned Codex pane binds during delivery
- **WHEN** `gtmux spawn --agent codex` delivers the initial task carrying `[gtmux session binding]` to a pane whose `resume.LoadLive` was empty before submission, and the Codex hook writes the live binding and `UserPromptSubmit` event
- **THEN** `DispatchIO.Events` re-resolves the newly bound Codex session ID and returns the matching hook event so delivery settles as confirmed

### Requirement: Literal tmux text delivery preserves semicolons and leading dashes
`tmux.SendText` SHALL pass `--` before literal text arguments and escape trailing `;` tokens so payloads starting with `-` or ending with `;` are delivered verbatim without `tmux` command-separator truncation or flag misparsing.

#### Scenario: Sending literal text beginning with a dash or ending with a semicolon
- **WHEN** `tmux.SendText` delivers `-n` or `echo ok;` to a target pane
- **THEN** `tmux send-keys -l` receives `--` before the escaped literal argument and types the exact characters into the pane

### Requirement: Current terminal submission evidence
Terminal verification SHALL distinguish the complete draft from status chrome, including multiline paragraphs, quoted continuations and Codex F2 counters with adjacent hints, even when the counter shares the shortcut row. A known composer SHALL require a fresh submission receipt or new history evidence outside the input. Short substrings, stale history and unrelated same-prefix prompts SHALL NOT suffice. A clear error or unreadable post-clear frame SHALL block repeated paste. Slash commands SHALL verify stable ownership before each Enter.

#### Scenario: Fast phone send
- **WHEN** Enter returns without verified delivery
- **THEN** the response may be submitted but the task ledger SHALL NOT mark the goal landed

#### Scenario: Mixed draft
- **WHEN** user text precedes or follows the pasted request
- **THEN** the ordinary guarded delivery leaves it untouched

### Requirement: Bounded Antigravity quota recovery
HQ SHALL resume only followed, authorized unfinished Antigravity work after confirmed exhaustion and fresh same-pool recovery. It SHALL yield to user activity, holds and concurrent writers. Only the recognized quota sheet with blank input may receive one Escape. The sender SHALL recheck the composer, use verified dispatch and require new transcript input and work. Uncertainty SHALL remain visible without retry.

#### Scenario: Recovery after the quota reset
- **WHEN** the same eligible worker is blocked on the recognized sheet, its session and weekly windows have capacity and HQ confirms current authority
- **THEN** the worker can receive one continuation after dismissal and a fresh empty-box check
- **AND** the same episode cannot submit a second continuation

#### Scenario: Refusal or uncertain progress
- **WHEN** evidence is stale, scope changes, a user acts, another menu appears, or receipt and work cannot be established
- **THEN** the system holds or reports the uncertain attempt without selecting an option or replaying input

### Requirement: Follow up incomplete Antigravity deliveries
The quota recovery sender SHALL persist the delivery boundary before paste and before submission. HQ SHALL be notified when a paste is stranded, submission is uncertain or receipt lacks new work. Only the original attempt may be observed, without further terminal input.

#### Scenario: Interrupted before submission
- **WHEN** the guard stops after a successful paste
- **THEN** HQ receives a distinct unsubmitted alert and the slow tick observes the original attempt for at most five minutes without sending any key

#### Scenario: Ambiguous submission
- **WHEN** submission is possible but receipt is unknown
- **THEN** a matching new explicit input can advance the alert to received, and only subsequent real model progress can confirm work
- **AND** timeout or lost scope keeps the outcome unconfirmed without replay

#### Scenario: Execution handoff
- **WHEN** a replacement joins the matter after exhaustion, receives a new assignment or becomes the next action target
- **THEN** the previous worker cannot resume that interruption, even if its execution association is still open
