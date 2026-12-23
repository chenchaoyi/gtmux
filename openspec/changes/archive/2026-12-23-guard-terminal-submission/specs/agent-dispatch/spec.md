## MODIFIED Requirements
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

## ADDED Requirements
### Requirement: Current terminal submission evidence
Terminal verification SHALL distinguish the complete draft from status chrome, including multiline paragraphs, quoted continuations and Codex F2 counters with adjacent hints. A known composer SHALL require a fresh submission receipt or new history evidence outside the input. Short substrings, stale history and unrelated same-prefix prompts SHALL NOT suffice. A clear error or unreadable post-clear frame SHALL block repeated paste. Slash commands SHALL verify stable ownership before each Enter.

#### Scenario: Fast phone send
- **WHEN** Enter returns without verified delivery
- **THEN** the response may be submitted but the task ledger SHALL NOT mark the goal landed

#### Scenario: Mixed draft
- **WHEN** user text precedes or follows the pasted request
- **THEN** the ordinary guarded delivery leaves it untouched
