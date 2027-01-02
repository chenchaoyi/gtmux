package dispatch

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chenchaoyi/gtmux/internal/prompt"
)

// State is the deterministic outcome of a delivery.
type State string

const (
	StateLanded     State = "landed"            // confirmed in the conversation
	StateQueued     State = "queued"            // accepted input, not yet confirmed in the conversation
	StateSubmitted  State = "submitted"         // unverified Enter completed without a native receipt
	StateFailed     State = "failed"            // not confirmed within the timeout
	StateRefusedDup State = "refused-duplicate" // identical payload re-sent inside the window
	// StateRefusedDraft: the pane's input box already held UNSUBMITTED text that is not
	// ours. Pasting appends to a draft — it does not replace it — so delivering would
	// concatenate someone's half-written sentence onto the payload and submit both as one
	// message. The nudge channel has refused to type into a non-empty box since
	// hq-nudge-hardening; this is the same rule for the dispatch channel.
	StateRefusedDraft State = "refused-draft"
	// StateRefusedWaiting: the caller's Hold said stop — the agent is asking the user
	// something — right before the paste or before an Enter. Nothing more was typed.
	StateRefusedWaiting State = "refused-waiting"
)

// JudgedBy values — which evidence layer decided a delivery's outcome. Attributed
// so a misjudgment can be pinned to its layer instead of reconstructed from
// timelines (openspec change agent-drivers).
const (
	JudgedByDriver = "driver" // deterministic agent evidence (submit event on the stream)
	JudgedByScreen = "screen" // Layer-1 screen read (two-frame fallback / timeout)
)

// Result is what Deliver returns. Delivered is true ONLY for StateLanded.
type Result struct {
	Delivered      bool
	Delivery       string // optional native receipt: active-turn or started-turn; never completion
	State          State
	Evidence       string // capture tail on failure, or a short note
	Attempts       int    // submit (Enter) attempts made
	JudgedBy       string // JudgedByDriver | JudgedByScreen ("" when refused before judging)
	FailureCode    InputFailureCode
	Submission     Submission
	NativeQuestion bool         // explicit refusal from a native receiver
	WakeReceipt    *WakeReceipt // receiver acknowledgement, independent evidence still required
}

// WakeReceipt is an exact native receiver acknowledgement. A returned turn
// alone does not prove the request started the turn or appeared in history.
type WakeReceipt struct {
	Request string `json:"request"`
	Session string `json:"session"`
	Home    string `json:"home"`
	Turn    string `json:"turn"`
}

// Event kinds carried by IO.Events (mapped from the session-events stream).
const (
	EvSubmit  = "submit"  // UserPromptSubmit — Head is the prompt's normalized head
	EvStop    = "stop"    // Stop — the turn completed
	EvCompact = "compact" // PreCompact — compaction began
)

// Ev is one recent lifecycle event for the target pane, reduced to what verify
// needs (read from events.jsonl by the caller).
type Ev struct {
	Seq          int64
	DispatchHash string
	Kind         string
	Head         string // normalized content head (EvSubmit)
	Ts           int64
}

// IO is the injectable I/O surface — real tmux/events in production, fakes in
// tests. Every field that Deliver may call must be non-nil except the optional
// ClearDraft / Events / RecentSend / RecordSend (guarded before use).
type IO struct {
	// SubmitNative addresses one verified conversation after the same draft,
	// menu, hold and resend guards. It never falls back to terminal input.
	SubmitNative func(Opts, string, func() string) Result
	// Begin selects optional transport retry semantics before any draft check.
	// It never types or bypasses the ordinary pane safeguards.
	Begin func(Opts, string)
	// PreflightError preserves a failed native preparation before draft or
	// submit checks can turn it into an unrelated refusal.
	PreflightError       func() error
	PriorDeliveryUnknown func(Opts) bool
	// Accepted proves this exact prepared transport request was already queued.
	Accepted func() bool
	Capture  func() string // full-screen capture (with scrollback margin)
	// CaptureColor is the COLOR capture (`capture-pane -e`) the draft guard reads, so
	// Claude Code's FAINT suggested-next-command ghost text is excluded. Optional; falls
	// back to Capture, which cannot tell the ghost from a typed draft.
	CaptureColor func() string
	Paste        func(text string) error  // load-buffer + paste-buffer (no Enter)
	Enter        func() error             // submit
	ClearDraft   func() error             // clear the input draft (C-u); optional
	InMode       func() bool              // pane is in tmux copy/view-mode (input swallowed); optional
	ExitMode     func() error             // drop out of copy/view-mode before typing; optional
	EventCursor  func() int64             // journal sequence immediately before Enter
	Events       func(sinceTs int64) []Ev // recent lifecycle events for this pane; optional
	Now          func() int64             // unix seconds (injectable clock)
	Sleep        func()                   // wait one poll interval (prod sleeps; test advances)
	RecentSend   func(pane string) (string, int64)
	RecordSend   func(pane, hash string, ts int64)
	// ForgetSend drops a pane's interlock record. Called when a delivery ends FAILED, so
	// the interlock cannot refuse the retry of a send that never landed; optional.
	ForgetSend func(pane string)
	// Hold is an optional last look before typing, consulted right before the paste and
	// right before EVERY Enter. A non-empty answer says why the delivery stops there: no
	// further paste, no Enter, no retry. A caller that must never answer a question for
	// the user (a message carrying a file) sets it; a send meant to answer one does not.
	Hold func() string
}

// Evidence prefixes of a StateRefusedWaiting whose text WAS pasted: Hold fired before the
// Enter, or before an Enter retry. The text may still sit in the agent's input box, and the
// menu bar tells the user to look before sending again (ScreenshotSend.swift reads these).
const (
	EvidenceHeldBeforeEnter = "stopped before Enter: "
	EvidenceHeldBeforeRetry = "Enter not retried: "
)

// EvidenceMenuOpen prefixes a StateRefusedWaiting the draft guard returned because the
// "box" was the agent's choice menu (a permission prompt, a question), not anyone's text.
// Nothing was typed. It used to come back as refused-draft, "unsent text in its input box,
// clear it or use --force", and --force types into the menu, where Enter picks an option.
const EvidenceMenuOpen = "a choice menu is open: "

// held asks the caller's Hold, if it set one.
func held(io IO) string {
	if io.Hold == nil {
		return ""
	}
	return io.Hold()
}

// Opts configures a delivery.
type Opts struct {
	Context context.Context // optional caller deadline; nil preserves legacy callers
	// Optional exact-recipient guard for explicitly addressed artifact input.
	// Empty retains existing callers' behavior; native adapters check this before
	// preparing another recipient's payload as well as before input mutation.
	ExpectedSessionID string
	ExpectedHomeID    string
	ExpectedInstance  string
	ExpectedClientPID int
	DeliveryID        string // caller idempotency key for an addressed native transport
	DirectUserInput   bool   // explicit phone text+Enter; default CLI/HQ retains queue semantics
	ActiveImageInput  bool   // explicit attachment ingress; never inferred from message text
	IdleWakeInput     bool   // trusted automatic HQ producer; best-effort fresh idle, never future queue
	Pane              string
	HookEquipped      bool // prefer the deterministic event stream over the screen
	Force             bool // override the re-send interlock
	// ClobberDraft overrides the DRAFT guard — deliver even when the input box holds
	// someone else's unsubmitted text. Deliberately NOT folded into Force: the phone sets
	// Force on every send (it carries its own sendID idempotency), and letting that also
	// waive draft protection would leave the surface most likely to clobber a draft — a
	// send from another device, into a pane the user may be typing in — unprotected.
	ClobberDraft bool
	// HasComposer says a KNOWN agent drives this pane, so it has a real input composer and
	// the text below it is a draft worth protecting. The draft guard runs ONLY then.
	//
	// Routing fails SAFE to the agent pipeline for anything that is neither a known agent
	// nor a bare shell — vim, ssh, a TUI app — and those panes have no composer at all. On
	// them SplitInputRegion's no-box degrade path locks onto whatever prompt-ish line is on
	// screen and reports the transcript as a "draft" (measured live: a pane running `worker`
	// yielded 347 characters of log output), which would refuse every send with a reason
	// that is not even true. Off by default, so a caller that has not thought about it gets
	// the pre-guard behavior rather than a mystery refusal.
	HasComposer    bool
	menuAnswer     string // exact menu shown when the operator selected an option
	ResendWindow   int64  // seconds; 0 disables the interlock
	DeliverTimeout int64  // seconds to confirm before giving up
	HookGrace      int64  // seconds to wait for a submit event before using the screen fallback
	PasteRetries   int    // extra paste attempts on a fragment
	PasteSettle    int    // extra frames to let a paste render before calling it a fragment
	EnterRetries   int    // extra Enter attempts on a swallowed submit
}

func (o Opts) MatchesTarget(session, home, instance string, pid int) bool {
	return o.ExpectedSessionID == "" || o.ExpectedSessionID == session && o.ExpectedHomeID == home &&
		(o.ExpectedInstance == "" || o.ExpectedInstance == instance) && (o.ExpectedClientPID <= 0 || o.ExpectedClientPID == pid)
}

func (o *Opts) fillDefaults() {
	if o.DeliverTimeout <= 0 {
		o.DeliverTimeout = 15
	}
	if o.HookGrace <= 0 {
		o.HookGrace = 3
	}
	if o.PasteRetries < 0 {
		o.PasteRetries = 0
	}
	if o.PasteSettle <= 0 {
		o.PasteSettle = 3
	}
	if o.EnterRetries <= 0 {
		o.EnterRetries = 3
	}
}

// Deliver pastes text into a pane and verifies it LANDED, layered: deterministic
// hook evidence first, a hardened two-frame screen-read as a fallback. See the
// hq-dispatch design for the full state machine.
func Deliver(io IO, opts Opts, text string) (result Result) {
	if io.PriorDeliveryUnknown != nil && io.PriorDeliveryUnknown(opts) {
		defer func() { result = result.WithUnverifiedPriorDelivery() }()
	}
	opts.fillDefaults()
	if io.Begin != nil {
		io.Begin(opts, text)
	}
	if io.Accepted != nil && io.Accepted() {
		return Result{Delivered: true, State: StateLanded, JudgedBy: JudgedByDriver}
	}
	if io.PreflightError != nil {
		if err := io.PreflightError(); err != nil {
			return InputFailureResult(err, 0)
		}
	}
	// The event needle rides the SAME pipeline as the hook-recorded Summary
	// (NormalizeNeedle) so a cleaning difference can never make the verifier
	// ignore a genuine submit event. Screen comparisons keep using the raw text —
	// the screen shows what was pasted, uncleaned.
	head := NormalizeNeedle(text)

	// 1 · Re-send interlock (incident ⑨): refuse an identical payload within the window.
	resumeDraft := false
	if !opts.Force && io.RecentSend != nil &&
		isDuplicate(io.RecentSend, opts.Pane, text, io.Now(), opts.ResendWindow) {
		// A failed submit may leave OUR folded paste in the composer. The recorded
		// payload and two agreeing draft frames are required before sending Enter
		// again. In particular, an unrelated same-sized chip has no send record.
		resumeDraft = opts.HasComposer && stableCollapsedDraft(io, text)
		if !resumeDraft {
			return Result{State: StateRefusedDup, Evidence: "identical payload re-sent within resendWindow"}
		}
	}

	// A normal send never appends to a draft, even when the text matches.
	// An interlocked folded retry is eligible only for Enter.
	if resumeDraft {
		if !stableCollapsedDraft(io, text) {
			return draftRefusal(evidenceTail(io.Capture()))
		}
	} else if blocked, evidence := checkDraft(io, &opts, text); blocked {
		return draftRefusal(evidence)
	}

	// 1c · Hold, before anything is typed.
	if why := held(io); why != "" {
		return waitingRefusal(why, InputUnavailable)
	}
	if io.SubmitNative != nil {
		return io.SubmitNative(opts, text, io.Hold)
	}

	start := io.Now()
	var preSubmitScreen string
	pasteIO := io
	pasteIO.Capture = func() string {
		preSubmitScreen = io.Capture()
		return preSubmitScreen
	}

	// 2·3 · Paste with the fragment guard (incident ③).
	//
	// For a HOOK-EQUIPPED agent we DO NOT abort on the guard's "settled fragment" verdict:
	// on a busy pane that verdict is usually a redraw race where the FULL paste actually
	// landed, and letting the fragile pre-submit screen scrape be the final word is the
	// recurring false "input box didn't confirm the full message". Submit anyway and let the
	// deterministic receipt below judge — the UserPromptSubmit event is matched on the FULL
	// needle, so a complete paste confirms (StateLanded) and a genuinely truncated one won't
	// match (StateFailed). A hook-LESS agent has no receipt, so the draft scrape stays its
	// only confirmation and a settled fragment must still fail (submitting a known-truncated
	// draft is worse than reporting it).
	if !resumeDraft {
		if err := pasteWithGuard(pasteIO, opts, text); err != nil {
			result := InputFailureResult(err, 0)
			if err == errUnconfirmedPaste {
				result.Evidence, result.JudgedBy = evidenceTail(io.Capture()), JudgedByScreen
			}
			return failed(io, opts, text, result)
		}
	}
	if !resumeDraft && io.RecordSend != nil {
		io.RecordSend(opts.Pane, PayloadHash(opts.Pane, text), io.Now())
	}

	// 4 · Submit — unless something started asking between the paste and now. The text
	// stays where it went; the Enter that would submit it, or pick a menu's default, does not.
	if why := held(io); why != "" {
		result := waitingRefusal(EvidenceHeldBeforeEnter+why+"\n"+evidenceTail(io.Capture()), InputUnavailable)
		result.JudgedBy = JudgedByScreen
		return failed(io, opts, text, result)
	}
	if resumeDraft {
		preSubmitScreen = io.Capture()
		_, draft, ok := SplitInputRegion(preSubmitScreen)
		if !ok || !codexPasteChipMatches(draft, text) || (io.InMode != nil && io.InMode()) {
			return draftRefusal(evidenceTail(preSubmitScreen))
		}
	}
	var cursor int64
	if io.EventCursor != nil {
		cursor = io.EventCursor()
	}
	attempts := 1
	if err := io.Enter(); err != nil {
		return failed(io, opts, text, InputFailureResult(err, attempts))
	}
	lastEnter := io.Now()
	heldWhy := "" // set once Hold stops the Enter retries

	// 5 · Verify loop.
	deadline := start + opts.DeliverTimeout
	var prevLanded, prevOurs bool // two-frame consistency for the fallback
	preSubmitHistory, pastedDraft, _ := SplitInputRegion(preSubmitScreen)
	// The chip the TUI folded OUR paste into, as the paste was confirmed: Claude Code's
	// "[Pasted text #N +M lines]" or Codex's "[Pasted Content N chars]". A chip alone in the
	// box later is ours only if it is this one, number and size alike (a chip is all a
	// folded paste shows, so any other is someone else's paste), and only while it has
	// stayed there: once a frame shows the box without it, ours has gone, and a chip that
	// appears afterwards is a new paste even when identical, which nothing on screen can
	// tell from ours. pastedChip keeps it for the landing read; ourChip is cleared.
	pastedChip := ""
	if c := strings.TrimSpace(pastedDraft); collapsedPasteChip.MatchString(c) || codexPasteChipMatches(c, text) {
		pastedChip = c
	}
	ourChip := pastedChip
	chipWent := false // our chip left the box for an empty one: the Enter most likely took it
	first := true
	for {
		if !first {
			io.Sleep()
		}
		first = false

		// PRIMARY — deterministic hook evidence (no screen-read needed).
		if submitConfirmed(io, opts, head, start, cursor, text) {
			return Result{Delivered: true, State: StateLanded, Attempts: attempts, JudgedBy: JudgedByDriver}
		}

		screen := io.Capture()
		history, draft, structured := SplitInputRegion(screen)
		if ourChip != "" && strings.TrimSpace(draft) != ourChip {
			chipWent = structured && strings.TrimSpace(draft) == ""
			ourChip = ""
		}

		// A queued submission is a distinct, reported outcome (incident ④), once OUR text
		// has left the box. The markers are read off the whole screen, so another message's
		// queue, or the box's own "Press up to edit queued messages", shows them while our
		// paste still sits in the box with its Enter swallowed. Calling that queued ended
		// the delivery before the re-Enter below: the text stayed in %6's box for two
		// hours, and every later send was refused as somebody's draft (2026-10-05).
		if (!opts.HasComposer || structured) && looksQueued(screen) && !looksQueued(preSubmitScreen) && !(structured && draftHasDelivery(draft, text)) {
			return Result{State: StateQueued, Attempts: attempts, JudgedBy: JudgedByScreen}
		}

		// FALLBACK — hardened, two-frame screen-read (hook-less agent, or the hook
		// stayed silent past the grace; the latter also covers a swallowed Enter for a
		// hook agent, since no submit event will ever arrive for an unsent draft).
		if !opts.HookEquipped || io.Now()-start >= opts.HookGrace {
			// Wrap-tolerant on both sides, as draftHasDelivery already is: a long line
			// with no break points (Chinese) wraps, and the wrap reads back as a space the
			// text never had, so a 40-rune head straddling it never matched the history —
			// a narrow Codex pane reported a landed prompt as failed (2026-10-04, %16).
			wrapHead := NormalizeHead(text)
			landed := (!opts.HasComposer || structured) && !ContainsHead(draft, text) && !containsSpaceless(draft, wrapHead) &&
				(freshHistory(history, preSubmitHistory, text, opts.HasComposer) || (!opts.HasComposer && !structured && ContainsHead(history, text)) ||
					codexStartedFromFold(history, draft, screen, preSubmitHistory, text) ||
					chipLanded(history, draft, preSubmitHistory, pastedChip))
			// An Enter submits whatever the box holds, so it is pressed again only on a box
			// that holds this delivery and nothing else (draftIsOurs): text typed before or
			// after ours keeps its head and tail in view, and the Enter would send it too.
			ours := structured && draftIsOurs(draft, text, ourChip)
			// Only a verdict that AGREES with the previous frame is trusted (defeats the
			// single-frame ctx%/compact-bar misread, incident ⑩).
			if landed && prevLanded {
				return Result{Delivered: true, State: StateLanded, Attempts: attempts, JudgedBy: JudgedByScreen}
			}
			if ours && prevOurs && attempts <= opts.EnterRetries && heldWhy == "" &&
				io.Now()-lastEnter >= backoff(attempts) {
				if heldWhy = held(io); heldWhy == "" && (io.InMode == nil || !io.InMode()) {
					if err := io.Enter(); err != nil {
						result := InputFailureResult(err, attempts)
						// A blocked retry cannot resolve the previous Enter.
						result.FailureCode, result.Submission = InputOutcomeUnconfirmed, SubmissionUnknown
						return failed(io, opts, text, result)
					}
					attempts++
					lastEnter = io.Now()
				}
			}
			prevLanded, prevOurs = landed, ours
		}

		if io.Now() >= deadline {
			// FINAL receipt re-check (invariant I2): a submit event that arrived between
			// the last poll and the deadline must not be lost to the timeout — this was a
			// real misjudgment source ("NOT delivered" reported while UserPromptSubmit sat
			// in the stream). Only after this re-read may the screen's failure verdict
			// stand; a stream-confirmed landing is final.
			if submitConfirmed(io, opts, head, start, cursor, text) {
				return Result{Delivered: true, State: StateLanded, Attempts: attempts, JudgedBy: JudgedByDriver}
			}
			if heldWhy != "" {
				// The first Enter did not submit, and by the retry something was asking.
				return failed(io, opts, text, Result{State: StateRefusedWaiting,
					Evidence: EvidenceHeldBeforeRetry + heldWhy + "\n" + evidenceTail(io.Capture()), Attempts: attempts,
					JudgedBy: JudgedByScreen, FailureCode: InputOutcomeUnconfirmed, Submission: SubmissionUnknown})
			}
			if chipWent {
				// Our folded paste left the box after the Enter, and nothing on screen
				// proves where it went: its chip has scrolled out of the history, or it
				// never showed. It most likely went, so the interlock record stays and a
				// retry of the same text is refused, not sent twice (--force overrides).
				return Result{State: StateFailed, Evidence: EvidenceChipLeftBox + evidenceTail(io.Capture()), Attempts: attempts, JudgedBy: JudgedByScreen,
					FailureCode: InputOutcomeUnconfirmed, Submission: SubmissionUnknown}
			}
			return failed(io, opts, text, Result{State: StateFailed, Evidence: evidenceTail(io.Capture()), Attempts: attempts,
				JudgedBy: JudgedByScreen, FailureCode: InputOutcomeUnconfirmed, Submission: SubmissionUnknown})
		}
	}
}

// EvidenceChipLeftBox prefixes a StateFailed whose folded paste left the input box after
// Enter without a confirmation: probably delivered, so its interlock record is kept.
const EvidenceChipLeftBox = "the folded paste left the input box after Enter but was not confirmed; it may have been delivered: "

// failed normally drops the pane's interlock record, so a retry is not refused.
//
// The interlock records the payload the moment the paste is placed, which is right: a
// crash between paste and submit must not let the same instruction be delivered twice. But
// it recorded "we tried this" and was read as "this was delivered", so a send that failed
// verification poisoned its own retry — `gtmux send` answered `refused-duplicate` to the
// one thing the operator obviously wanted, and `--force` was the only way through. Measured
// against a Codex whose receipt channel was dead, that was every retry.
//
// A failed send forgets unless its matching folded draft is still present: that
// record lets the next attempt retry Enter without pasting a second copy. StateQueued
// was ACCEPTED and always keeps its record.
func failed(io IO, opts Opts, text string, r Result) Result {
	// Keep the interlock while our paste is visibly waiting for submission. A
	// retry can then send Enter without pasting the task a second time.
	if io.ForgetSend != nil && (!opts.HasComposer || !stableCollapsedDraft(io, text)) {
		io.ForgetSend(opts.Pane)
	}
	return r
}

// submitConfirmed scans the pane's event stream for a submit event whose recorded
// head matches the delivery needle — the deterministic receipt that both the verify
// loop and the pre-failure final re-check consult. False when the event channel is
// absent or silent, which is NEVER failure evidence — the judgment falls to the
// screen (I2).
func submitConfirmed(io IO, opts Opts, head string, since, cursor int64, text string) bool {
	if io.Accepted != nil && io.Accepted() {
		return true
	}
	if !opts.HookEquipped || io.Events == nil {
		return false
	}
	for _, e := range io.Events(since) {
		// A 40-rune summary may have discarded a distinguishing suffix.
		if io.EventCursor != nil && (e.Seq <= cursor || (len([]rune(head)) >= headRunes && e.DispatchHash != PayloadHash(opts.Pane, text))) {
			continue
		}
		if e.Kind == EvSubmit && HeadsMatch(e.Head, head) {
			return true
		}
	}
	return false
}

// PasteAndSubmit pastes text into a pane's input draft (with the same fragment guard
// the verified dispatch uses), confirms the FULL payload is present, THEN sends Enter
// once. It is the paste→confirm→submit core shared by the UNVERIFIED send paths —
// `POST /api/send` (phone / menu-bar reply) and `gtmux send --no-verify` — so they no
// longer race a blind Enter against a still-rendering paste (the truncation / swallowed-
// Enter bug). It deliberately does NOT run the post-submit LANDED-verification loop:
// those paths stay fast on the phone's latency budget, differing from verified dispatch
// only in whether they confirm the landing AFTER submit — not in whether they confirm
// the DRAFT before it.
//
// Known terminal composers require stable owned content before Enter.
// Plain shell input retains its ordinary best-effort submission behavior.
// The bool wrapper preserves the older callers' success and refusal contract.
func PasteAndSubmit(io IO, opts Opts, text string) (ok bool, refused State) {
	result := PasteAndSubmitResult(io, opts, text)
	if result.Submitted() {
		return true, ""
	}
	return false, result.State
}

// PasteAndSubmitResult also carries the reason and the submission boundary.
func PasteAndSubmitResult(io IO, opts Opts, text string) (result Result) {
	if io.PriorDeliveryUnknown != nil && io.PriorDeliveryUnknown(opts) {
		defer func() { result = result.WithUnverifiedPriorDelivery() }()
	}
	opts.fillDefaults()
	if io.Begin != nil {
		io.Begin(opts, text)
	}
	if io.Accepted != nil && io.Accepted() {
		return Result{Delivered: true, State: StateLanded, JudgedBy: JudgedByDriver}
	}
	if io.PreflightError != nil {
		if err := io.PreflightError(); err != nil {
			return InputFailureResult(err, 0)
		}
	}
	if blocked, evidence := checkDraft(io, &opts, text); blocked {
		return draftRefusal(evidence)
	}
	if why := held(io); why != "" {
		return waitingRefusal(why, InputUnavailable)
	}
	if io.SubmitNative != nil {
		return io.SubmitNative(opts, text, io.Hold)
	}
	if err := pasteWithGuard(io, opts, text); err != nil {
		return InputFailureResult(err, 0)
	}
	if why := held(io); why != "" {
		return waitingRefusal(EvidenceHeldBeforeEnter+why, InputUnavailable)
	}
	if err := io.Enter(); err != nil {
		return InputFailureResult(err, 1)
	}
	if io.Accepted != nil && io.Accepted() {
		return Result{Delivered: true, State: StateLanded, JudgedBy: JudgedByDriver, Attempts: 1}
	}
	return Result{State: StateSubmitted, Attempts: 1}
}

// draftBlocked reports whether the pane's input box holds someone ELSE's unsubmitted text,
// which delivering would concatenate onto and submit as one message.
//
// A paste APPENDS to the box; it does not replace it. So a half-written line sitting there
// gets mangled and sent without its author ever pressing Enter. The nudge channel has
// refused a non-empty box since hq-nudge-hardening; the dispatch channel never did, which
// left `gtmux send` (CLI, HQ, and the phone) able to eat a draft silently.
//
// Matching text alone does not prove ownership. Recorded folded retries
// are handled separately before calling this guard.
func checkDraft(io IO, opts *Opts, text string) (bool, string) {
	if opts.ClobberDraft || !opts.HasComposer {
		return false, ""
	}
	// Read the live composer only after exiting scrollback.
	if io.InMode != nil && io.InMode() {
		if io.ExitMode == nil || io.ExitMode() != nil || io.InMode() {
			return true, "cannot inspect composer in copy mode"
		}
	}
	held := func() (string, bool, bool) {
		raw := ""
		if io.CaptureColor != nil {
			raw = io.CaptureColor()
		} else if io.Capture != nil {
			raw = io.Capture()
		}
		if menuOpts := prompt.WaitingOptions(raw); len(menuOpts) > 0 {
			if isMenuAnswer(menuOpts, text) {
				opts.menuAnswer = formatWaitingOptionsSummary(menuOpts)
				return "", false, false
			}
			return formatWaitingOptionsSummary(menuOpts), true, true
		}
		draft, structured := DraftOfColored(raw)
		if !structured {
			return "", true, false
		}
		if normalizeSpace(draft) == "" {
			return "", false, false
		}
		return draft, true, false
	}
	if _, blocked, _ := held(); !blocked {
		return false, ""
	}
	// TWO frames must agree, the same discipline the wake channel's guard uses: one frame
	// mid-repaint can show a phantom, and refusing a legitimate send is not free either.
	//
	// EXACTLY two reads, never a loop: the guard is a bounded pre-check on the send path,
	// so it can add a known cost (one capture, or two plus one poll interval on the way to
	// a refusal) and can never spin, hang, or retry its way into blocking a send.
	if io.Sleep != nil {
		io.Sleep()
	}
	draft, blocked, isMenu := held()
	if !blocked {
		return false, ""
	}
	// A choice menu replaces the composer, and the region read takes its options for a
	// draft. Say so: the user has a question to answer, not a box to clear.
	if isMenu || (io.Capture != nil && prompt.WaitingOptions(io.Capture()) != nil) || menuHints(draft) {
		return true, EvidenceMenuOpen + clampEvidence(draft)
	}
	if draft == "" {
		return true, "composer unavailable after two reads"
	}
	return true, "input box holds unsubmitted text: " + clampEvidence(draft)
}

func isMenuAnswer(opts []prompt.Option, text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return false
	}
	for _, o := range opts {
		if strconv.Itoa(o.N) == trimmed {
			return true
		}
	}
	return false
}

func formatWaitingOptionsSummary(opts []prompt.Option) string {
	parts := make([]string, 0, len(opts))
	for _, o := range opts {
		parts = append(parts, "["+strconv.Itoa(o.N)+"] "+o.Label)
	}
	return strings.Join(parts, "  ")
}

// menuHints reports Claude Code's choice-menu key hints in the text the guard read as
// the draft: "Enter to select · ↑/↓ to navigate · … · Esc to cancel". A question with a
// preview pane puts its options 20-odd lines above the bottom, out of WaitingOptions'
// window, and the guard called the menu someone's text (%6, 2026-10-05). The draft, not
// the screen's last lines: a status bar under the menu pushed the hints out of a
// fixed window, and hints quoted in the transcript above a real draft were taken for a
// menu (%6's review of #1346). Only a refusal's wording depends on it: the box was
// already judged not empty.
func menuHints(draft string) bool {
	for _, l := range strings.Split(draft, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "Enter to select") && (strings.Contains(l, "Esc to cancel") || strings.Contains(l, "to navigate")) {
			return true
		}
		if strings.Contains(l, "↑/↓ Navigate") {
			return true
		}
	}
	return false
}

// pasteWithGuard puts text in the pane's input draft and confirms the FULL text (or
// a collapsed-paste placeholder) is there, retrying a genuine fragment. It
// preserves a transport error and uses errUnconfirmedPaste for a settled fragment.
//
// The guard is IDEMPOTENT: the same text is never pasted twice into the same draft.
// It used to be — a stale frame or an unconfirmed clear sent it round the loop, and
// with PasteRetries=2 one instruction could be pasted three times, concatenated into
// the box and submitted as that mess. Two rules make a duplicate impossible: a
// re-paste happens only after the draft is CONFIRMED free of the last attempt's text
// (see clearedForRetry), and a draft that already holds the delivery is left alone.
//
// When the pane has NO locatable input region (structured == false, e.g. a plain
// shell prompt), it does NOT treat the empty draft as a fragment — clearing the
// draft (C-u) there would DESTROY the just-pasted text. It proceeds and lets
// post-submit verification decide.
var errUnconfirmedPaste = errors.New("the input box did not settle on the full message")

func pasteWithGuard(io IO, opts Opts, text string) error {
	for attempt := 0; ; attempt++ {
		// A retry re-reads FIRST: if the last attempt's paste is now in the draft (it
		// only rendered late), it is already delivered and pasting again would duplicate it.
		if attempt > 0 {
			_, d, ok := SplitInputRegion(io.Capture())
			if !ok || held(io) != "" || (io.InMode != nil && io.InMode()) {
				return errUnconfirmedPaste
			}
			if draftIsOurs(d, text, "") {
				return nil
			}
			if normalizeSpace(d) != "" {
				return errUnconfirmedPaste
			}
		}
		// Copy/view-mode swallows paste-buffer (and the later Enter) as mode-nav
		// commands (incident: a scrolled pane silently ate a whole dispatch). Drop out
		// of the mode BEFORE pasting so the payload actually reaches the input box.
		if opts.HasComposer && !opts.ClobberDraft {
			if io.InMode != nil && io.InMode() {
				return errUnconfirmedPaste
			}
		} else {
			exitCopyMode(io)
		}
		if err := io.Paste(text); err != nil {
			return err
		}
		if opts.menuAnswer != "" {
			// A digit answers only the menu that was visible before the paste.
			for i := 0; i < 2; i++ {
				if i > 0 && io.Sleep != nil {
					io.Sleep()
				}
				if formatWaitingOptionsSummary(prompt.WaitingOptions(io.Capture())) != opts.menuAnswer || (io.InMode != nil && io.InMode()) {
					return errUnconfirmedPaste
				}
			}
			return nil
		}
		// Retain the actual confirmed frame. Two unrelated folded chips
		// cannot establish ownership even when each looks valid in isolation.
		var confirmed string
		probe := io
		probe.Capture = func() string { confirmed = io.Capture(); return confirmed }
		verdict, _ := confirmPaste(probe, opts, text)
		if opts.HasComposer && !opts.ClobberDraft {
			// Never clear a known composer on ambiguous evidence. A second
			// read must still show the complete payload before submitting.
			if verdict == pasteInDraft {
				if io.Sleep != nil {
					io.Sleep()
				}
				_, first, _ := SplitInputRegion(confirmed)
				current := io.Capture()
				_, d, ok := SplitInputRegion(current)
				if ok && first == d && prompt.WaitingOptions(current) == nil && ownedPaste(d, text) && (io.InMode == nil || !io.InMode()) {
					return nil
				}
			}
			return errUnconfirmedPaste
		}
		// A fragment verdict on a pane where something DID reach the box is the one case
		// where the guard's cure is worse than the disease. The verdict authorizes C-u —
		// destroying the draft — and the scrape cannot tell "the agent rendered less than
		// we pasted" from "the agent has not finished rendering what we pasted". On an IDLE
		// Codex it is reliably the latter: the pane is still (so the busy escape above does
		// not fire) while the draft renders a beat late, and the guard wiped a perfectly
		// good paste, re-pasted into the wreckage, and the message was lost.
		//
		// So when the agent is hook-equipped, a non-empty draft is treated as PLACED and
		// submitted: the receipt then judges on the FULL needle, which a genuinely truncated
		// paste cannot match — the delivery is reported failed instead of silently mangled.
		// A hook-LESS agent has no receipt, so the scrape stays its only evidence and the
		// clear-and-retry remains (submitting a known-truncated draft would be worse).
		if verdict == pasteFragment && opts.HookEquipped {
			return nil
		}
		if verdict == pasteWrongFold {
			return errUnconfirmedPaste
		}
		switch verdict {
		case pasteInDraft, pasteUnverifiable, pasteBusy:
			// pasteBusy: the pane is churning and the box read never confirmed, but the
			// paste is placed. Return placed (do NOT clear+retry — that would destroy a
			// good paste) and let the submit go through; the receipt / post-submit verify
			// is the authority. Withholding here is the "message never sent into a working
			// pane" bug.
			return nil
		}
		// A settled fragment. Retry only while a retry can't duplicate anything.
		if attempt >= opts.PasteRetries || !clearedForRetry(io, opts, text) {
			return errUnconfirmedPaste
		}
	}
}

// pasteVerdict is what confirmPaste concluded about the draft after a paste.
type pasteVerdict int

const (
	pasteInDraft      pasteVerdict = iota // the full delivery is in the draft
	pasteFragment                         // the draft settled on less than the delivery
	pasteUnverifiable                     // no locatable draft — nothing to validate against
	pasteBusy                             // the pane kept redrawing (agent busy), so the box read never confirmed — but the paste is placed
	pasteWrongFold                        // Codex reports a folded count different from the payload
)

// confirmPaste waits for a paste to RENDER in the draft. paste-buffer returns as soon
// as tmux has written the bytes to the pty, but the agent TUI redraws on its own
// schedule and a loaded pane can be a frame behind — so the frame right after a paste
// is not proof of anything. A positive is trusted as soon as it appears (the common
// case, and it keeps a healthy send fast); "fragment" is the verdict that authorizes
// destroying and re-pasting, so it is returned only after the whole settle window has
// passed with no match.
//
// A CHURNING pane (the agent mid-turn, still redrawing — an HQ session mid-answer, or a
// Codex turn ticking its footer timer, is the recurring case) is a THIRD outcome, distinct
// from a fragment. The paste lands in the box, but the box-region scrape never catches a
// clean frame that reads back the full head+tail — the pane keeps redrawing and races every
// read. Calling that a fragment (and clearing / withholding Enter) silently drops the send
// into a working pane; the user watched their message never submit against a busy %pane. So
// the "is it still rendering?" signal watches the WHOLE capture, not just the transcript
// ABOVE the box: Codex draws its working state — an elapsed-time counter and a spinner — in
// the status footer BELOW the box, so a transcript-only diff read a working Codex as "quiet"
// and false-failed every send into it ("the input box didn't confirm the full message").
// When the settle window expires with the pane still moving AND a non-empty draft (the paste
// demonstrably reached the box), return pasteBusy — placed, submit best-effort, let the
// receipt / post-submit verify judge. A pane that goes and STAYS still is a real fragment.
func confirmPaste(io IO, opts Opts, text string) (pasteVerdict, bool) {
	budget := settleFrames(opts.PasteSettle, text)
	// A BUSY pane (an agent mid-render) draws a long paste PROGRESSIVELY: the draft
	// fills in frame by frame while the agent's own output competes for redraws. A fixed
	// window read the half-rendered draft, called it a fragment, and CLEARED it — which
	// truncated a send into a churning pane and refused to submit (the "into a working
	// pane, only the first words land" report). So while the draft is still GROWING toward
	// the target, keep waiting; declare a fragment only once BOTH the settle budget has
	// passed AND the draft has STALLED (stopped advancing) for a few frames — with a hard
	// ceiling so a pathological pane can't stall a send forever.
	prevLen, stall := -1, 0
	ceiling := budget + pasteStallCeiling
	peak := 0            // max non-empty draft length seen (the paste reached the box)
	var prevFrame string // last frame's FULL capture, to sense motion ANYWHERE on screen
	frameSeen := false   // have we captured a baseline frame to diff against
	renderStall := 0     // consecutive frames the WHOLE pane held STILL (agent not rendering)
	for i := 0; ; i++ {
		frame := io.Capture()
		_, draft, structured := SplitInputRegion(frame)
		if !structured {
			if opts.HasComposer && !opts.ClobberDraft && i < budget {
				io.Sleep()
				continue
			}
			return pasteUnverifiable, peak > 0
		}
		if draftHasDelivery(draft, text) && (!opts.HasComposer || opts.ClobberDraft || ownedPaste(draft, text)) {
			return pasteInDraft, true
		}
		wrongFold := strings.Contains(draft, "[Pasted Content ")
		switch {
		case !frameSeen:
			// first frame — no baseline to diff against yet
		case frame != prevFrame:
			renderStall = 0 // something on screen moved — the agent is actively rendering
		default:
			renderStall++ // the whole pane held still this frame
		}
		prevFrame, frameSeen = frame, true
		n := len(normalizeSpace(draft))
		if n > prevLen {
			prevLen, stall = n, 0 // still arriving — do not clear a paste mid-render
		} else {
			stall++
		}
		if n > peak {
			peak = n
		}
		// The motion signal is the WHOLE capture, not just the transcript above the box, so a
		// Codex ticking its footer timer reads as busy (see the doc comment). Two asymmetric
		// thresholds decide, and they must not share one sample: a QUIET pane's frame goes
		// static and its renderStall climbs in lockstep with `stall`, so a single sample at
		// the stall point can't tell "quiet" from "mid-gap between two slow footer ticks".
		if i >= ceiling {
			if wrongFold {
				return pasteWrongFold, false
			}
			// Hard cap: still moving + placed ⇒ busy (submit best-effort); else a fragment.
			if peak > 0 && renderStall < renderMotionFrames {
				return pasteBusy, true
			}
			return pasteFragment, peak > 0
		}
		if i >= budget && stall >= pasteStallFrames {
			// The draft stopped growing. Moving RIGHT NOW (renderStall short) + placed ⇒ busy
			// immediately — keeps a Claude mid-turn / just-ticked Codex send fast. Held STILL
			// across a full footer-tick window ⇒ a genuinely quiet pane, so a short draft is a
			// real fragment. In between (a gap between slow footer ticks), keep looping: the
			// next tick resets renderStall→busy, or sustained stillness→fragment.
			if renderStall < pasteStallFrames && peak > 0 && !wrongFold {
				return pasteBusy, true
			}
			if renderStall >= renderMotionFrames {
				if wrongFold {
					return pasteWrongFold, false
				}
				return pasteFragment, peak > 0
			}
		}
		io.Sleep()
	}
}

// settleFrames is how long to let a paste RENDER before calling it a fragment, scaled
// by how much was pasted.
//
// The fixed budget was the bug: PasteSettle is 3 frames (~900ms) whether the payload is
// "1" or three paragraphs. A TUI redraws a long paste progressively, so a big message
// could still be arriving when the deadline passed — the guard read the partial draft,
// called it a fragment, and (correctly, by its own rule) refused to press Enter. The
// user saw exactly that: a long message landing with its tail missing and no submit.
// "Sometimes", because it is a race with rendering.
//
// Scaling only ever makes us WAIT LONGER before giving up: confirmPaste still returns
// the instant the draft holds the delivery, so a short paste is as fast as it ever was,
// and nothing is submitted that would not have been submitted before.
func settleFrames(base int, text string) int {
	if base <= 0 {
		base = 1
	}
	// One extra frame per settleCharsPerFrame characters, capped so a pathological
	// payload can't stall a delivery for minutes.
	extra := len(text) / settleCharsPerFrame
	if extra > settleMaxExtraFrames {
		extra = settleMaxExtraFrames
	}
	return base + extra
}

const (
	// settleCharsPerFrame: how many pasted characters buy one more render frame. Sized
	// against a real terminal: a few hundred characters is roughly one more redraw.
	settleCharsPerFrame = 400
	// settleMaxExtraFrames caps the added wait (~6s at a 300ms poll) — past that the
	// draft is not merely slow, and the caller is better served by a reported failure
	// than an unbounded stall.
	settleMaxExtraFrames = 20
	// pasteStallFrames: consecutive frames with NO further draft growth before a
	// still-unmatched draft is called a fragment (a busy pane renders progressively, so
	// a couple of static frames — not one — is the real "it stopped arriving" signal).
	pasteStallFrames = 3
	// pasteStallCeiling caps how long the growth-tracking can extend the settle window
	// beyond the base budget (~6s more at a 300ms poll), so a pane that dribbles output
	// forever still fails in bounded time rather than hanging the send.
	pasteStallCeiling = 20
	// renderMotionFrames: how many consecutive STILL frames prove the whole pane is quiet
	// (nothing left rendering) before an unmatched draft is called a fragment. Sized to span
	// a ~1s footer clock at the ~300ms poll cadence — Codex draws its working state (an
	// elapsed-time counter + spinner) in the status footer BELOW the input box, which ticks
	// about every 3-4 frames, so fewer still-frames than this can just be a gap between ticks,
	// not a quiet pane. Deliberately larger than pasteStallFrames: draft-growth (stall) and
	// whole-frame motion (renderStall) are different signals with different windows.
	renderMotionFrames = 6
)

// clearedForRetry clears a fragmented draft and reports whether the box is now
// demonstrably EMPTY — the only state in which re-pasting cannot duplicate anything,
// because a paste appends to whatever the box already holds.
//
// The bar is this high because ClearDraft (C-u) is not the "empty the box" it was
// assumed to be. On a real Claude Code pane it kills only the line the cursor sits
// on: a C-u against a three-line draft leaves two lines, and a second C-u (or
// Escape) against what's left does nothing at all. The old guard re-pasted without
// looking — so the retry CONCATENATED the instruction onto the leftover, which is how
// one dispatched message ended up on screen two and three times. An unclearable draft
// now fails the delivery, with the box in the evidence for the caller to read.
func clearedForRetry(io IO, opts Opts, text string) bool {
	if io.ClearDraft == nil {
		return false
	}
	// C-u is destructive. Only a stable, nonempty, strict prefix of the
	// current paste is eligible on the legacy retry path.
	_, first, ok := SplitInputRegion(io.Capture())
	if !ok || first == "" || first == text || !strings.HasPrefix(text, first) {
		return false
	}
	if io.Sleep != nil {
		io.Sleep()
	}
	_, second, ok := SplitInputRegion(io.Capture())
	if !ok || second != first || held(io) != "" || (io.InMode != nil && io.InMode()) || io.ClearDraft() != nil {
		return false
	}
	for i := 0; ; i++ {
		_, draft, structured := SplitInputRegion(io.Capture())
		if !structured {
			return false
		}
		if normalizeSpace(draft) == "" {
			return true
		}
		if i >= opts.PasteSettle {
			return false
		}
		io.Sleep()
	}
}

// draftHolds reports whether the pane's draft already holds the delivery.

func stableCollapsedDraft(io IO, text string) bool {
	if io.CaptureColor == nil && io.Capture == nil {
		return false
	}
	read := io.CaptureColor
	if read == nil {
		read = io.Capture
	}
	for i := 0; i < 2; i++ {
		draft, structured := DraftOfColored(read())
		if !structured || !codexPasteChipMatches(draft, text) {
			return false
		}
		if i == 0 && io.Sleep != nil {
			io.Sleep()
		}
	}
	return true
}

// exitCopyMode drops the pane out of tmux copy/view-mode before a write, but only
// when the injected IO can both sense and exit it (optional fields). A pane in a mode
// eats paste-buffer/Enter as navigation, so an un-cancelled scroll silently swallows
// a whole delivery — this makes the write land instead.
func exitCopyMode(io IO) {
	if io.InMode != nil && io.ExitMode != nil && io.InMode() {
		_ = io.ExitMode()
	}
}

// draftHasDelivery reports whether the draft holds the FULL delivery — either both
// the leading fingerprint (head) AND the trailing fingerprint (tail) of the literal
// text, or a TUI's collapsed-paste placeholder ("[Pasted text +N lines]"), which
// stands in for a large paste the agent folded. A head-only match is NOT enough: a
// long/multi-line paste can render its head a frame before its tail, and submitting
// on the head alone sends a truncated draft that the fallback then misreads as
// landed (the "task tail severed" bug). Requiring the tail too waits the paste out.
// A mere prefix (the "cl" fragment) matches neither head nor tail. Because this same
// predicate gates the swallowed-Enter re-submit, a draft that has been submitted
// (now empty) or mangled no longer satisfies it — so Enter is never re-sent blindly.
// draftIsOurs reports whether the box holds this delivery and nothing else, the only box
// an Enter may be pressed on (DraftIsExactly says why a head and a tail are not enough):
// the text itself, matched whole; or the chip the TUI folded the paste into, alone —
// Claude Code's "[Pasted text #N +M lines]" or Codex's "[Pasted Content N chars]" exactly
// as it read when our paste was confirmed and only while it has stayed in the box
// (ourChip; "" otherwise); or, for a payload ending in image paths, the image chips that
// replaced them with the rest of the text whole.
//
// Any chip used to pass for ours. If our message had already gone and the user then
// pasted a block of their own, the box held one chip, and the retry submitted it (%6's
// review of #1338). What is left: a later chip with the same number AND line count as
// ours, which a chip's text cannot tell apart.
func draftIsOurs(draft, text, ourChip string) bool {
	if SubmissionDraftMatches(draft, text) || (ourChip != "" && strings.TrimSpace(draft) == ourChip) {
		return true
	}
	rest, images := stripImagePathLines(text)
	if len(images) == 0 || !looksAttachmentChip(draft) {
		return false
	}
	left := strings.TrimSpace(imageChip.ReplaceAllString(draft, " "))
	if strings.TrimSpace(rest) == "" {
		return left == ""
	}
	return SubmissionDraftMatches(left, rest)
}

// chipLanded reports a Claude Code folded paste that left the box and now shows in the
// history: our chip, one more time than before the paste, under an empty box. A submitted
// folded paste shows only as its chip, so without this a delivery that went was read as
// failed, and a caller retrying it sent it twice (%6's review of #1338). Codex is not read
// this way: its chip reaches the history before the turn runs, so a Codex fold lands only
// with a started turn (codexStartedFromFold).
func chipLanded(history, draft, before, chip string) bool {
	return collapsedPasteChip.MatchString(chip) && strings.TrimSpace(draft) == "" &&
		strings.Count(history, chip) > strings.Count(before, chip)
}

var (
	collapsedPasteChip = regexp.MustCompile(`(?i)^\[pasted text #\d+[^\]]*\]$`)
	imageChip          = regexp.MustCompile(`(?i)\[image #\d+\]`)
)

func draftHasDelivery(draft, text string) bool {
	if codexPasteChipMatches(draft, text) || looksCollapsedPaste(draft) {
		return true
	}
	if ContainsHead(draft, text) && ContainsTail(draft, text) {
		return true
	}
	// Wrap-tolerant head+tail: a long run with no break points (a no-space CJK line)
	// is WRAPPED by the composer, and the break reads back from the capture as a space
	// that never existed in the text — so a head or tail fingerprint straddling the
	// wrap point misses (the CJK long-message "Not sent, then truncated+re-pasted"
	// bug). Retry the same head+tail match with ALL whitespace stripped from both
	// sides, which recovers a fingerprint split by a wrap (same technique the image
	// paths below already use). Space-free matching can't fabricate a match: a 40-rune
	// fingerprint reappearing verbatim is the delivery, not coincidence.
	if containsSpaceless(draft, NormalizeHead(text)) && containsSpaceless(draft, NormalizeTail(text)) {
		return true
	}
	// Attachment-aware: a pasted image PATH lands in one of two shapes. Claude Code
	// usually FOLDS it into an "[Image #N]" chip, so the path text is never in the draft
	// verbatim (the "uploaded image never sends" bug). But it also sometimes keeps the
	// path LITERAL — and a long path WRAPS in the input box, so normalizeSpace injects a
	// space the path never had and the whole-text head/tail check above misses its tail
	// (the "text + image, everything is in the box but Not-sent" report). So when the
	// only lines the head/tail match is missing are image paths, the images count as
	// placed if the draft shows a chip OR holds every path literally (matched
	// whitespace-free, wrap-tolerant); any remaining prose must still match head+tail.
	rest, images := stripImagePathLines(text)
	if len(images) == 0 || !(looksAttachmentChip(draft) || draftHoldsImagePaths(draft, images)) {
		return false
	}
	if strings.TrimSpace(rest) == "" {
		return true
	}
	return ContainsHead(draft, rest) && ContainsTail(draft, rest)
}

// containsSpaceless reports whether haystack contains needle once ALL whitespace is
// stripped from both. It recovers a fingerprint the composer split with a wrap-induced
// space (a no-space CJK line breaks mid-run, and the break reads back as a space). An
// empty needle never matches.
func containsSpaceless(haystack, needle string) bool {
	n := stripAllSpace(needle)
	if n == "" {
		return false
	}
	return strings.Contains(stripAllSpace(haystack), n)
}

// stripAllSpace removes every whitespace rune (unlike normalizeSpace, which only
// collapses runs) so a wrap-inserted space between two runs that were adjacent in the
// text disappears.
func stripAllSpace(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

// looksCollapsedPaste reports whether a draft shows a folded large-paste placeholder.
func looksCollapsedPaste(draft string) bool {
	low := strings.ToLower(draft)
	return strings.Contains(low, "[pasted text") || strings.Contains(low, "pasted text #")
}

// FoldedPasteMatches diagnoses Codex's byte or character count. A match
// proves neither ownership nor submission and cannot authorize any input.
func FoldedPasteMatches(draft, text string) bool { return codexPasteChipMatches(draft, text) }

func codexPasteChipMatches(draft, text string) bool {
	chip := strings.TrimSpace(draft)
	return chip == "[Pasted Content "+strconv.Itoa(len(text))+" chars]" ||
		chip == "[Pasted Content "+strconv.Itoa(utf8.RuneCountInString(text))+" chars]"
}

// A new folded chip in the transcript plus Codex's active-turn indicator is
// evidence that the turn started even when its hook is silent. The before frame
// excludes a same-sized chip left by an older turn.
func codexStartedFromFold(history, draft, screen, before, text string) bool {
	if strings.TrimSpace(draft) != "" || strings.Contains(before, "• Working") ||
		!strings.Contains(screen, "• Working") {
		return false
	}
	for _, n := range []int{len(text), utf8.RuneCountInString(text)} {
		chip := "[Pasted Content " + strconv.Itoa(n) + " chars]"
		if strings.Contains(history, chip) && !strings.Contains(before, chip) {
			return true
		}
	}
	return false
}

// looksAttachmentChip reports whether the draft shows an attachment placeholder —
// what Claude Code renders in place of a pasted image path ("[Image #1]").
func looksAttachmentChip(draft string) bool {
	return strings.Contains(strings.ToLower(draft), "[image #")
}

// imageExts are the path suffixes an agent TUI folds into an attachment chip on
// paste — the formats the phone's photo/screenshot flow produces.
var imageExts = []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".heic", ".heif"}

// stripImagePathLines splits the lines that are bare image paths (the shape the mobile
// composer appends after the typed body: one absolute path per line) from the rest of
// the prose, returning the prose and the image paths (nil = none).
func stripImagePathLines(text string) (rest string, images []string) {
	var kept []string
	for _, line := range strings.Split(text, "\n") {
		if isImagePathLine(line) {
			images = append(images, strings.TrimSpace(line))
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n"), images
}

// draftHoldsImagePaths reports whether every image path is present in the draft as
// LITERAL text (Claude keeps a pasted path literal on some panes instead of folding it
// into an [Image #N] chip). Matched WHITESPACE-FREE: a long path WRAPS in the input box
// and normalizeSpace turns the wrap into a space the path never had — stripping all
// whitespace from both sides recovers the wrapped path (paths have no interior spaces).
func draftHoldsImagePaths(draft string, paths []string) bool {
	if len(paths) == 0 {
		return false
	}
	ns := removeAllSpace(draft)
	for _, p := range paths {
		if !strings.Contains(ns, removeAllSpace(p)) {
			return false
		}
	}
	return true
}

// removeAllSpace strips every whitespace rune (not merely collapsing runs, as
// normalizeSpace does) — for matching a token that must not contain spaces (a path)
// against a draft where a line wrap injected one.
func removeAllSpace(s string) string {
	var b strings.Builder
	for _, r := range s {
		if !unicode.IsSpace(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// isImagePathLine reports whether a single line is nothing but a path to an image
// file — no spaces beyond the path itself, an image extension at the end.
func isImagePathLine(line string) bool {
	t := strings.ToLower(strings.TrimSpace(line))
	if t == "" || strings.ContainsAny(t, " \t") {
		return false
	}
	for _, ext := range imageExts {
		if strings.HasSuffix(t, ext) {
			return true
		}
	}
	return false
}

// HeadsMatch rejects empty or partial event summaries.
func HeadsMatch(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return a == b
}

// backoff returns the minimum seconds between the nth and (n+1)th Enter: 1, 2, 4,
// capped at 4 — a bounded exponential so a genuinely swallowed Enter recovers fast
// without hammering.
func backoff(attempt int) int64 {
	switch {
	case attempt <= 1:
		return 1
	case attempt == 2:
		return 2
	default:
		return 4
	}
}

// evidenceTail returns the last ~12 non-empty lines of a capture — the on-screen
// proof attached to a failed delivery so a caller (and HQ) can see what happened.
// clampEvidence bounds a draft quoted back in a refusal. The draft is the USER's own
// unsubmitted text, so the refusal shows enough to recognize it ("that's my sentence")
// without echoing a whole paragraph into a log or a phone toast.
func clampEvidence(draft string) string {
	d := normalizeSpace(draft)
	const n = 60
	if len([]rune(d)) > n {
		return string([]rune(d)[:n]) + "…"
	}
	return d
}

// EvidenceTail is the exported form, for a failure raised OUTSIDE this package that
// wants the same bounded proof. The bound is the point: a 200-line scrollback dump
// buries the one-line verdict it is supposed to support, which is exactly how a `✗ NOT
// delivered` line printed on stderr got read as a normal startup log.
func EvidenceTail(capture string) string { return evidenceTail(capture) }

func evidenceTail(capture string) string {
	lines := strings.Split(strings.TrimRight(capture, "\n"), "\n")
	const n = 12
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func ownedPaste(draft, text string) bool {
	return draftIsOurs(draft, text, "") || collapsedPasteChip.MatchString(strings.TrimSpace(draft)) || codexPasteChipMatches(draft, text)
}

func freshHistory(history, before, text string, composer bool) bool {
	if composer && len([]rune(text)) <= headRunes && !strings.Contains(text, "\n") {
		// Short commands are common substrings of unrelated output. Require
		// a complete echo with an optional speaker or prompt marker.
		count := func(frame string) int {
			total := 0
			for _, line := range strings.Split(frame, "\n") {
				row := strings.TrimSpace(line)
				for _, marker := range []string{"", "› ", "❯ ", "> ", "▌ ", "me: ", "you: "} {
					if row == marker+strings.TrimSpace(text) {
						total++
						break
					}
				}
			}
			return total
		}
		return count(history) > count(before)
	}
	needle := withoutSpace(text)
	return needle != "" && strings.Count(withoutSpace(history), needle) > strings.Count(withoutSpace(before), needle)
}

// StableCommand checks both frames immediately before an automated Enter.
func StableCommand(io IO, text string) bool {
	return stableCommand(io, text, DraftOfColored, 0)
}

// StableRotationCommand tolerates initial blank frames only for an HQ reset.
// Once text is visible, two consecutive exact observations are mandatory.
func StableRotationCommand(io IO, text string, agy bool) bool {
	if text != "/exit" && text != "/clear" {
		return StableCommand(io, text)
	}
	if agy && text == "/clear" {
		return stableCommand(io, text, agyResetDraft, 4)
	}
	return stableCommand(io, text, DraftOfColored, 4)
}

func stableCommand(io IO, text string, readDraft func(string) (string, bool), blanks int) bool {
	if io.CaptureColor == nil {
		return false
	}
	seen := false
	for frame := 0; ; frame++ {
		if frame > 0 && io.Sleep != nil {
			io.Sleep()
		}
		raw := io.CaptureColor()
		d, ok := readDraft(raw)
		if !ok || prompt.WaitingOptions(raw) != nil || (io.InMode != nil && io.InMode()) || held(io) != "" {
			return false
		}
		if !seen && frame < blanks && strings.TrimSpace(d) == "" {
			continue
		}
		matches := strings.TrimSpace(d) == strings.TrimSpace(text)
		if !strings.HasPrefix(text, "/") {
			matches = SubmissionDraftMatches(d, text)
		}
		if !matches {
			return false
		}
		if seen {
			return true
		}
		seen = true
	}
}
