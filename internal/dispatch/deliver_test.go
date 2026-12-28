package dispatch

import (
	"strings"
	"testing"
)

// --- frame builders (representative agent-TUI captures) ---

func boxDraft(text string) string {
	return "history line above\n" +
		"╭────────────────────────────────────────╮\n" +
		"│ ❯ " + text + " │\n" +
		"╰────────────────────────────────────────╯"
}

func boxEmpty(history string) string {
	return history + "\n" +
		"╭────────────────────────────────────────╮\n" +
		"│ ❯  │\n" +
		"╰────────────────────────────────────────╯"
}

// boxDraftLines renders a MULTI-LINE draft the way an agent TUI does: the prompt
// marker on the first line only, continuations indented under it.
func boxDraftLines(lines ...string) string {
	out := "history line above\n╭────────────────────────────────────────╮\n"
	for i, l := range lines {
		mark := "  "
		if i == 0 {
			mark = "❯ "
		}
		out += "│ " + mark + l + " │\n"
	}
	return out + "╰────────────────────────────────────────╯"
}

// busyBox renders a CHURNING pane: a transcript above the input box that keeps moving
// (histTag differs frame to frame — the agent is mid-turn, rendering), with a box whose
// draft reads back as only a PREFIX of the payload (< headRunes, so head/tail never
// confirm amid the churn). This is the "%pane mid-answer" shape where the paste landed
// but the box scrape never caught a clean frame.
func busyBox(histTag, draftPrefix string) string {
	return "streaming output " + histTag + "\n" +
		"more output " + histTag + "\n" +
		"╭────────────────────────────────────────╮\n" +
		"│ ❯ " + draftPrefix + " │\n" +
		"╰────────────────────────────────────────╯"
}

// codexBox renders a Codex-shaped capture: a STATIC transcript above the input box, the
// box drawn as two full-width horizontal rules with "❯ draft" between them, and a status
// FOOTER below it whose elapsed-time counter (footerTag) changes frame to frame while the
// agent works. The transcript never moves — the ONLY motion is in the footer — so a
// transcript-only busy heuristic reads this working pane as "quiet". The whole-frame diff
// must see the footer tick. (Real Codex 0.146.0 shape, captured live.)
func codexBox(footerTag, draftPrefix string) string {
	rule := strings.Repeat("─", 60)
	return "static transcript line one\n" +
		"static transcript line two\n" +
		rule + "\n" +
		"❯ " + draftPrefix + "\n" +
		rule + "\n" +
		"  /tmp │ Opus 5 (1M) │ Baked for " + footerTag + "   new task? /clear\n" +
		"  ⏸ manual mode on"
}

const taskText = "implement the verified dispatch state machine with layered checks"

// multiText is a multi-line instruction — the payload shape that exposed the
// duplicate-paste bug (C-u cannot clear a multi-line draft, so the old retry pasted
// on top of the leftover).
const multiText = "step one: run make check\nstep two: confirm it is green\nstep three: tag the release"

// --- fake IO ---

type fakeIO struct {
	clock                                        int64
	caps                                         []string
	capI                                         int
	evs                                          []Ev
	pasteCalls, enterCalls, clearCalls, capCalls int
	recentHash                                   string
	recentTs                                     int64
	recorded                                     []string
	inMode                                       bool // pane starts in copy/view-mode
	exitCalls                                    int  // ExitMode invocations
	exitBeforePaste                              bool // ExitMode ran before the first Paste
	// preDraft is what the input box holds BEFORE Deliver pastes anything. Deliver reads
	// it first (the draft guard: never append to someone's unsubmitted text), so the fake
	// must serve that frame or every subsequent fixture frame is off by one. Empty — an
	// idle, empty box — is the normal case and the default; a test that wants the guard to
	// fire sets it.
	preDraft string
}

// io is the seam DELIVER sees: the fixture's frames behind the PRE-PASTE frame(s) that
// Deliver's draft guard reads before it pastes anything. An EMPTY box is settled by one
// read; a non-empty one is re-read to confirm across two frames (a single frame
// mid-repaint can show a phantom), so the fake serves exactly as many pre-frames as the
// guard consumes.
func (f *fakeIO) io() IO {
	pre := []string{boxDraft(f.preDraft)}
	if strings.TrimSpace(f.preDraft) != "" {
		pre = append(pre, boxDraft(f.preDraft))
	}
	return f.ioWith(append(pre, f.caps...))
}

// rawIO serves the fixture's frames verbatim — for unit-testing confirmPaste and the
// other post-paste helpers directly, which never see Deliver's pre-paste read.
func (f *fakeIO) rawIO() IO { return f.ioWith(f.caps) }

func (f *fakeIO) ioWith(caps []string) IO {
	return IO{
		Capture: func() string {
			f.capCalls++
			i := f.capI
			if i >= len(caps) {
				i = len(caps) - 1
			}
			f.capI++
			return caps[i]
		},
		Paste:      func(string) error { f.pasteCalls++; return nil },
		Enter:      func() error { f.enterCalls++; return nil },
		ClearDraft: func() error { f.clearCalls++; return nil },
		InMode:     func() bool { return f.inMode },
		ExitMode: func() error {
			f.exitCalls++
			if f.pasteCalls == 0 {
				f.exitBeforePaste = true
			}
			f.inMode = false // cancelling copy-mode drops the pane out of it
			return nil
		},
		Events: func(since int64) []Ev {
			var out []Ev
			for _, e := range f.evs {
				if e.Ts >= since {
					out = append(out, e)
				}
			}
			return out
		},
		Now:        func() int64 { return f.clock },
		Sleep:      func() { f.clock++ },
		RecentSend: func(string) (string, int64) { return f.recentHash, f.recentTs },
		RecordSend: func(pane, hash string, ts int64) { f.recorded = append(f.recorded, pane+"|"+hash) },
	}
}

func TestDeliver_HookHappyPath_NoScreenNeeded(t *testing.T) {
	f := &fakeIO{
		caps: []string{boxDraft(taskText)}, // only the paste-guard capture
		evs:  []Ev{{Kind: EvSubmit, Head: NormalizeHead(taskText), Ts: 0}},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: true, DeliverTimeout: 10}, taskText)
	if !r.Delivered || r.State != StateLanded {
		t.Fatalf("want landed, got %+v", r)
	}
	// The submit event confirmed it — only the paste-guard capture was read.
	if f.capCalls != 2 { // the draft-guard read + the one verify read
		t.Fatalf("hook path should not depend on repeated screen reads; capCalls=%d", f.capCalls)
	}
	if len(f.recorded) != 1 {
		t.Fatalf("delivery should be recorded for the interlock; got %v", f.recorded)
	}
}

func TestDeliver_Fragment_ClearedThenRePastedOnce(t *testing.T) {
	f := &fakeIO{
		caps: []string{
			// A fragment is called only once the draft stops growing AND the WHOLE pane holds
			// still through the render-motion window (renderMotionFrames) — so the same "imp"
			// must hold for that many static frames before the clear.
			boxDraft("imp"), boxDraft("imp"), boxDraft("imp"), boxDraft("imp"),
			boxDraft("imp"), boxDraft("imp"), boxDraft("imp"), // 7 static frames: a genuine fragment
			boxDraft("imp"), boxDraft("imp"), // prefix still belongs to this attempt
			boxEmpty("history"),         // ClearDraft worked: the box is empty
			boxEmpty("history"),         // retry re-reads: nothing in the draft to keep
			boxDraft(taskText),          // paste #2: full text
			boxEmpty("me: " + taskText), // verify frame 1: landed
			boxEmpty("me: " + taskText), // verify frame 2: landed (two-frame agree)
		},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", DeliverTimeout: 10, PasteRetries: 2, PasteSettle: 1}, taskText)
	if !r.Delivered || r.State != StateLanded {
		t.Fatalf("want landed after retry, got %+v", r)
	}
	if f.pasteCalls != 2 || f.clearCalls != 1 {
		t.Fatalf("a CONFIRMED-clear fragment should re-paste exactly once; paste=%d clear=%d", f.pasteCalls, f.clearCalls)
	}
}

func TestConfirmPaste_CodexFooterMotion_IsBusy(t *testing.T) {
	// Codex draws its working state (an elapsed-time counter) in the status footer BELOW the
	// input box; the transcript ABOVE holds still. The old transcript-only motion diff read
	// that working pane as quiet and false-failed the send with "the input box didn't confirm
	// the full message". The whole-frame diff must see the footer tick → pasteBusy (placed,
	// submit best-effort), not pasteFragment. Footer ticks every 4 frames (a ~1s clock at the
	// poll cadence), so renderStall keeps resetting before it can reach renderMotionFrames.
	var caps []string
	for i := 0; i < 30; i++ {
		caps = append(caps, codexBox(string(rune('0'+(i/4)%10))+"s", "implement the"))
	}
	f := &fakeIO{caps: caps}
	if v, _ := confirmPaste(f.rawIO(), Opts{Pane: "%1", PasteSettle: 1}, taskText); v != pasteBusy {
		t.Fatalf("a Codex ticking its footer is busy; want pasteBusy, got %v", v)
	}
}

func TestConfirmPaste_FullyQuiet_IsFragment(t *testing.T) {
	// The other direction: a pane where NOTHING moves — same frame every read, draft only a
	// short prefix that never matches — is a genuine fragment. The whole-frame diff must still
	// reach that verdict, so the fix did not turn every unmatched draft into a best-effort
	// submit (which would resurrect the truncated-send bug on a quiet pane).
	var caps []string
	for i := 0; i < 30; i++ {
		caps = append(caps, codexBox("5s", "implement the")) // identical every frame: quiet
	}
	f := &fakeIO{caps: caps}
	if v, _ := confirmPaste(f.rawIO(), Opts{Pane: "%1", PasteSettle: 1}, taskText); v != pasteFragment {
		t.Fatalf("a fully static pane is a fragment; want pasteFragment, got %v", v)
	}
}

func TestDeliver_LateRenderedPaste_NotPastedTwice(t *testing.T) {
	// The frame right after a paste can still show the pre-paste box — the TUI redraws
	// on its own schedule. Reading that stale frame as a fragment (and pasting again)
	// is what put one instruction on screen two and three times. The paste must settle
	// first, and one paste must stay one paste.
	f := &fakeIO{
		caps: []string{
			boxEmpty("history"),         // stale frame: the paste has not rendered yet
			boxDraft(taskText),          // …and now it has
			boxEmpty("me: " + taskText), // verify frame 1: landed
			boxEmpty("me: " + taskText), // verify frame 2: landed (two-frame agree)
		},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", DeliverTimeout: 10, PasteRetries: 2, PasteSettle: 2}, taskText)
	if !r.Delivered || r.State != StateLanded {
		t.Fatalf("want landed, got %+v", r)
	}
	if f.pasteCalls != 1 {
		t.Fatalf("a late-rendered paste must NOT be pasted again; pasteCalls=%d", f.pasteCalls)
	}
	if f.clearCalls != 0 {
		t.Fatalf("nothing to clear — the text was in the draft; clearCalls=%d", f.clearCalls)
	}
}

func TestDeliver_UnclearableDraft_FailsRatherThanDuplicate(t *testing.T) {
	// C-u kills one line, so a multi-line draft survives it (verified on a real Claude
	// Code pane: the 2nd C-u does nothing at all). Pasting onto that leftover is what
	// concatenated a duplicate. An unclearable draft must FAIL with evidence instead —
	// one paste, no submit.
	stuck := boxDraft("step one: run make ch") // a partial paste C-u then refuses to clear
	f := &fakeIO{caps: []string{stuck}}        // every frame: the box never empties
	r := Deliver(f.io(), Opts{Pane: "%1", DeliverTimeout: 10, PasteRetries: 2, PasteSettle: 1}, multiText)
	if r.Delivered || r.State != StateFailed {
		t.Fatalf("want failed, got %+v", r)
	}
	if f.pasteCalls != 1 {
		t.Fatalf("must never paste onto a draft it could not clear; pasteCalls=%d", f.pasteCalls)
	}
	if f.enterCalls != 0 {
		t.Fatalf("must not submit a fragment; enterCalls=%d", f.enterCalls)
	}
	if r.Evidence == "" {
		t.Fatalf("a refused re-paste must carry on-screen evidence")
	}
}

func TestDeliver_MultiLineText_LandsWithOneSubmit(t *testing.T) {
	// A multi-line instruction is ONE delivery: it goes in as one draft (tmux.Paste
	// brackets it) and is submitted by exactly one Enter — not one per line.
	f := &fakeIO{
		caps: []string{
			boxDraftLines("step one: run make check", "step two: confirm it is green", "step three: tag the release"),
			boxEmpty("me: " + multiText),
			boxEmpty("me: " + multiText),
		},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", DeliverTimeout: 10, PasteSettle: 1}, multiText)
	if !r.Delivered || r.State != StateLanded {
		t.Fatalf("want landed, got %+v", r)
	}
	if f.pasteCalls != 1 || f.enterCalls != 1 {
		t.Fatalf("one delivery = one paste + one Enter; paste=%d enter=%d", f.pasteCalls, f.enterCalls)
	}
	if r.Attempts != 1 {
		t.Fatalf("a clean landing should report a single submit attempt; got %d", r.Attempts)
	}
}

func TestDeliver_FragmentNeverCompletes_Fails(t *testing.T) {
	f := &fakeIO{caps: []string{boxDraft("cl")}} // always a fragment
	r := Deliver(f.io(), Opts{Pane: "%1", DeliverTimeout: 5, PasteRetries: 2}, taskText)
	if r.Delivered || r.State != StateFailed {
		t.Fatalf("want failed, got %+v", r)
	}
	if f.enterCalls != 0 {
		t.Fatalf("must not submit a fragment; enterCalls=%d", f.enterCalls)
	}
}

func TestDeliver_BusyPaneProgressiveRender_WaitsAndLands(t *testing.T) {
	// A BUSY pane (agent mid-render) draws a long paste PROGRESSIVELY — the draft grows
	// over several frames before the full text is in the box. confirmPaste must WAIT while
	// it keeps growing (never clear a still-arriving paste) and submit once complete. This
	// is the "sending into a working pane only lands the first words, Not-sent" fix.
	// PasteSettle:1 so the OLD fixed window would have expired on frame 1 (a fragment) and
	// cleared the draft before the render finished.
	pfx := func(n int) string {
		r := []rune(taskText)
		if n > len(r) {
			n = len(r)
		}
		return string(r[:n])
	}
	f := &fakeIO{
		caps: []string{
			boxDraft(pfx(3)),            // head only, still arriving
			boxDraft(pfx(8)),            // grew
			boxDraft(pfx(15)),           // grew
			boxDraft(taskText),          // FULL — head+tail match
			boxEmpty("me: " + taskText), // landed
			boxEmpty("me: " + taskText), // landed (agree)
		},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", DeliverTimeout: 20, PasteSettle: 1, PasteRetries: 2}, taskText)
	if !r.Delivered || r.State != StateLanded {
		t.Fatalf("a progressively-rendering paste should land, got %+v", r)
	}
	if f.clearCalls != 0 {
		t.Fatalf("must NOT clear a still-arriving paste (that is the truncation); clearCalls=%d", f.clearCalls)
	}
	if f.pasteCalls != 1 {
		t.Fatalf("one paste, no destructive re-paste; pasteCalls=%d", f.pasteCalls)
	}
}

func TestDeliver_SwallowedEnter_ReEnters(t *testing.T) {
	f := &fakeIO{
		caps: []string{
			boxDraft(taskText),          // paste guard: full text
			boxDraft(taskText),          // verify 1: still in draft (Enter swallowed)
			boxDraft(taskText),          // verify 2: still in draft → re-Enter
			boxEmpty("me: " + taskText), // verify 3: landed
			boxEmpty("me: " + taskText), // verify 4: landed (agree)
		},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 20, EnterRetries: 3}, taskText)
	if !r.Delivered || r.State != StateLanded {
		t.Fatalf("want landed, got %+v", r)
	}
	if f.enterCalls < 2 {
		t.Fatalf("swallowed Enter should be re-sent; enterCalls=%d", f.enterCalls)
	}
}

func TestDeliver_CodexFoldedPaste_SubmitsAndRecoversSwallowedEnter(t *testing.T) {
	goal := strings.Repeat("a", 1688)
	chip := "[Pasted Content 1688 chars]"
	f := &fakeIO{caps: []string{
		boxDraft(chip), boxDraft(chip), // paste is present, but has not been submitted
		boxDraft(chip), boxDraft(chip), // first Enter is swallowed
		boxEmpty("me: " + goal), boxEmpty("me: " + goal),
	}}
	r := Deliver(f.io(), Opts{Pane: "%1", HasComposer: true, DeliverTimeout: 20}, goal)
	if !r.Delivered || r.State != StateLanded || f.pasteCalls != 1 || f.enterCalls != 2 {
		t.Fatalf("folded paste must submit once and recover only Enter: result=%+v pastes=%d enters=%d", r, f.pasteCalls, f.enterCalls)
	}
}

func TestDeliver_CodexFoldedPaste_WrongSizeIsProtected(t *testing.T) {
	goal := strings.Repeat("a", 1688)
	for _, chip := range []string{"[Pasted Content 1687 chars]", "[Pasted Content 1688 chars]"} {
		f := &fakeIO{preDraft: chip}
		r := Deliver(f.io(), Opts{Pane: "%1", HasComposer: true}, goal)
		if r.State != StateRefusedDraft || f.pasteCalls != 0 || f.enterCalls != 0 {
			t.Fatalf("unowned folded draft %q must be protected: %+v", chip, r)
		}
	}
}

func TestDeliver_CodexFoldedPaste_TruncatedPasteIsNotSubmitted(t *testing.T) {
	goal := strings.Repeat("a", 1688)
	f := &fakeIO{caps: []string{boxDraft("[Pasted Content 1687 chars]")}}
	r := Deliver(f.io(), Opts{Pane: "%1", HasComposer: true, HookEquipped: true, DeliverTimeout: 3}, goal)
	if r.State != StateFailed || f.enterCalls != 0 {
		t.Fatalf("wrong-sized folded paste must not submit: %+v enters=%d", r, f.enterCalls)
	}
}

func TestCodexPasteChipMatchesChineseCharacterCount(t *testing.T) {
	if !codexPasteChipMatches("[Pasted Content 2 chars]", "中文") ||
		!codexPasteChipMatches("[Pasted Content 6 chars]", "中文") ||
		codexPasteChipMatches("[Pasted Content 5 chars]", "中文") {
		t.Fatal("Codex folded count must match the exact byte or character length")
	}
}

func TestCodexStartedFromFold_RejectsOldActivity(t *testing.T) {
	goal := strings.Repeat("a", 1688)
	chip := "[Pasted Content 1688 chars]"
	if codexStartedFromFold("me: "+chip+"\n• Working", "", "• Working", "me: "+chip, goal) {
		t.Fatal("a chip already in history is not a new submission")
	}
	if codexStartedFromFold("me: "+chip+"\n• Working", "", "• Working", "• Working", goal) {
		t.Fatal("an already-working pane cannot prove this task started")
	}
}

func TestDeliver_CodexFoldedPaste_ScreenNeedsStartedTurn(t *testing.T) {
	goal := strings.Repeat("a", 1688)
	chip := "[Pasted Content 1688 chars]"
	for _, tc := range []struct {
		name    string
		history string
		landed  bool
	}{
		{"new working turn", "me: " + chip + "\n• Working", true},
		{"chip without execution", "me: " + chip, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeIO{caps: []string{boxDraft(chip), boxDraft(chip), boxEmpty(tc.history), boxEmpty(tc.history)}}
			r := Deliver(f.io(), Opts{Pane: "%1", HasComposer: true, DeliverTimeout: 4}, goal)
			if r.Delivered != tc.landed || f.pasteCalls != 1 {
				t.Fatalf("screen verdict=%+v pastes=%d", r, f.pasteCalls)
			}
		})
	}
}

func TestDeliver_CodexFoldedPaste_RetryUsesRecordedDraft(t *testing.T) {
	goal := strings.Repeat("a", 1688)
	chip := "[Pasted Content 1688 chars]"
	f := &fakeIO{clock: 100, caps: []string{boxDraft(chip)}}
	io := f.io()
	io.RecordSend = func(_ string, hash string, ts int64) { f.recentHash, f.recentTs = hash, ts }
	io.ForgetSend = func(string) { f.recentHash = "" }
	first := Deliver(io, Opts{Pane: "%1", HasComposer: true, ResendWindow: 90, DeliverTimeout: 3, EnterRetries: 0}, goal)
	if first.State != StateFailed || f.recentHash == "" {
		t.Fatalf("unsubmitted chip needs a recovery record: %+v hash=%q", first, f.recentHash)
	}
	// The second call sees exactly the recorded draft. Only Enter is permitted.
	g := &fakeIO{clock: f.clock, preDraft: chip, recentHash: f.recentHash, recentTs: f.recentTs,
		caps: []string{boxDraft(chip), boxDraft(chip), boxDraft(chip), boxEmpty("me: " + goal), boxEmpty("me: " + goal)}}
	retry := Deliver(g.io(), Opts{Pane: "%1", HasComposer: true, ResendWindow: 90, DeliverTimeout: 10}, goal)
	if !retry.Delivered || g.pasteCalls != 0 || g.enterCalls != 1 {
		t.Fatalf("retry must submit the existing chip without repasting: %+v pastes=%d enters=%d", retry, g.pasteCalls, g.enterCalls)
	}
}

func TestDeliver_EmptyBoxNoSubmit_NotWorking(t *testing.T) {
	// Draft emptied but the text never entered history — incident ③ "empty box + token>0".
	f := &fakeIO{
		caps: []string{
			boxDraft(taskText),          // paste guard ok
			boxEmpty("assistant: idle"), // draft empty, history WITHOUT the text
			boxEmpty("assistant: idle"),
		},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 4}, taskText)
	if r.Delivered || r.State != StateFailed {
		t.Fatalf("empty box with nothing submitted must be failed, got %+v", r)
	}
}

func TestDeliver_Queued_ReportedDistinctly(t *testing.T) {
	f := &fakeIO{
		caps: []string{
			boxDraft(taskText),
			boxEmpty("assistant: busy") + "\n Press up to edit queued messages",
		},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 10}, taskText)
	if r.Delivered || r.State != StateQueued {
		t.Fatalf("want queued, got %+v", r)
	}
}

func TestDeliver_SingleTransientFrame_NotMisjudged(t *testing.T) {
	// A single "landed-looking" frame in a delivery that never truly lands must NOT
	// yield StateLanded — the two-frame rule requires agreement (incident ⑩).
	f := &fakeIO{
		caps: []string{
			boxDraft(taskText),          // paste guard ok
			boxEmpty("me: " + taskText), // ONE transient landed-looking frame
			boxEmpty("assistant: idle"), // disagrees (no text in history)
			boxEmpty("assistant: idle"),
		},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 3}, taskText)
	if r.State == StateLanded {
		t.Fatalf("a single transient frame must not be trusted as landed; got %+v", r)
	}
	if r.State != StateFailed {
		t.Fatalf("want failed, got %+v", r)
	}
}

func TestDeliver_UnstructuredShell_ProceedsAndLands(t *testing.T) {
	// A plain shell pane has no locatable draft; the guard must NOT C-u (destroy) it,
	// and post-submit verify confirms the text is present (bash regression guard).
	shell := "user@host project % " + taskText
	f := &fakeIO{caps: []string{shell, shell, shell}}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 10}, taskText)
	if !r.Delivered || r.State != StateLanded {
		t.Fatalf("unstructured delivery should land, got %+v", r)
	}
	if f.clearCalls != 0 {
		t.Fatalf("must NOT clear-draft on an unstructured pane; clearCalls=%d", f.clearCalls)
	}
	if f.enterCalls == 0 {
		t.Fatalf("should have submitted")
	}
}

func TestDeliver_Timeout_NeverReportsSuccess(t *testing.T) {
	f := &fakeIO{caps: []string{boxDraft(taskText), boxDraft(taskText)}}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: true, HookGrace: 100, DeliverTimeout: 3}, taskText)
	// hook-equipped but no submit event ever arrives, grace never elapses → timeout.
	if r.Delivered || r.State != StateFailed {
		t.Fatalf("timeout must be failed, got %+v", r)
	}
	if r.Evidence == "" {
		t.Fatalf("a failure must carry on-screen evidence")
	}
}

func TestDeliver_Interlock_RefusesDuplicate(t *testing.T) {
	dup := PayloadHash("%1", taskText)
	f := &fakeIO{
		caps:       []string{boxDraft(taskText)},
		recentHash: dup,
		recentTs:   100,
		clock:      110, // within a 60s window
	}
	r := Deliver(f.io(), Opts{Pane: "%1", ResendWindow: 60, DeliverTimeout: 5}, taskText)
	if r.State != StateRefusedDup {
		t.Fatalf("want refused-duplicate, got %+v", r)
	}
	if f.pasteCalls != 0 || f.enterCalls != 0 {
		t.Fatalf("a refused duplicate must deliver nothing; paste=%d enter=%d", f.pasteCalls, f.enterCalls)
	}
}

func TestDeliver_Interlock_ForceOverrides(t *testing.T) {
	dup := PayloadHash("%1", taskText)
	f := &fakeIO{
		caps:       []string{boxDraft(taskText), boxEmpty("me: " + taskText), boxEmpty("me: " + taskText)},
		recentHash: dup,
		recentTs:   100,
		clock:      110,
	}
	r := Deliver(f.io(), Opts{Pane: "%1", Force: true, ResendWindow: 60, DeliverTimeout: 10}, taskText)
	if !r.Delivered {
		t.Fatalf("--force must override the interlock, got %+v", r)
	}
	if f.pasteCalls == 0 {
		t.Fatalf("forced delivery should paste")
	}
}

func TestDeliver_CopyMode_ExitedBeforePaste(t *testing.T) {
	// A pane scrolled into copy/view-mode eats paste-buffer + Enter as mode-nav, so a
	// delivery silently vanishes. Deliver must ExitMode BEFORE the first Paste, then
	// the payload lands normally.
	f := &fakeIO{
		inMode: true,
		caps: []string{
			boxDraft(taskText),          // paste guard: full text (mode already exited)
			boxEmpty("me: " + taskText), // verify 1: landed
			boxEmpty("me: " + taskText), // verify 2: landed (two-frame agree)
		},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 10}, taskText)
	if !r.Delivered || r.State != StateLanded {
		t.Fatalf("want landed after exiting copy-mode, got %+v", r)
	}
	if f.exitCalls == 0 || !f.exitBeforePaste {
		t.Fatalf("copy-mode must be exited before pasting; exitCalls=%d before=%v", f.exitCalls, f.exitBeforePaste)
	}
	if f.pasteCalls == 0 {
		t.Fatalf("delivery should still paste after exiting the mode")
	}
}

func TestDeliver_NotInMode_NoCancel(t *testing.T) {
	// The common case: pane not in a mode → no spurious `-X cancel` (which would error
	// "not in a mode" and could disturb a non-scrolled pane).
	f := &fakeIO{
		caps: []string{
			boxDraft(taskText),
			boxEmpty("me: " + taskText),
			boxEmpty("me: " + taskText),
		},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 10}, taskText)
	if !r.Delivered {
		t.Fatalf("want landed, got %+v", r)
	}
	if f.exitCalls != 0 {
		t.Fatalf("must not cancel a pane that is not in a mode; exitCalls=%d", f.exitCalls)
	}
}

func TestDeliver_HeadOnlyDraft_NotSubmittedAsWhole(t *testing.T) {
	// The truncation bug: a long payload whose HEAD renders but whose TAIL never
	// arrives. The old confirm matched on the 40-rune head alone and fired Enter,
	// submitting a truncated draft that the fallback then misread as landed. The
	// head-only draft must be treated as a fragment — never submitted.
	headOnly := boxDraft(NormalizeHead(taskText)) // only the leading fingerprint is in the box
	f := &fakeIO{caps: []string{headOnly}}        // the tail never comes
	r := Deliver(f.io(), Opts{Pane: "%1", DeliverTimeout: 5, PasteRetries: 0, PasteSettle: 1}, taskText)
	if r.Delivered || r.State != StateFailed {
		t.Fatalf("a head-only draft must not be a success, got %+v", r)
	}
	if f.enterCalls != 0 {
		t.Fatalf("must not submit a head-only (truncated) draft; enterCalls=%d", f.enterCalls)
	}
}

func TestDeliver_TailRendersLate_WaitedNotTruncated(t *testing.T) {
	// The head renders a frame before the tail. The confirm must WAIT for the tail
	// within the settle window and submit the ONE complete paste — not fire Enter on
	// the head and cut the task off.
	f := &fakeIO{
		caps: []string{
			boxDraft(NormalizeHead(taskText)), // confirm i=0: only the head so far
			boxDraft(taskText),                // confirm i=1: head AND tail present
			boxEmpty("me: " + taskText),       // verify 1: landed
			boxEmpty("me: " + taskText),       // verify 2: landed (two-frame agree)
		},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 10, PasteSettle: 2}, taskText)
	if !r.Delivered || r.State != StateLanded {
		t.Fatalf("want landed once the tail arrives, got %+v", r)
	}
	if f.pasteCalls != 1 {
		t.Fatalf("the late tail must be waited out, not re-pasted; pasteCalls=%d", f.pasteCalls)
	}
	if f.enterCalls != 1 {
		t.Fatalf("exactly one submit of the whole payload; enterCalls=%d", f.enterCalls)
	}
}

func TestDeliver_NoBlindReEnter_OnceDraftEmpty(t *testing.T) {
	// "一致才发 Enter,别盲补回车": after the first Enter, if the draft is empty (or no
	// longer holds the full target) the swallowed-Enter retry must NOT fire again.
	f := &fakeIO{
		caps: []string{
			boxDraft(taskText),          // paste guard: full text
			boxEmpty("assistant: idle"), // draft empty, text NOT in history (a mismatch)
			boxEmpty("assistant: idle"),
			boxEmpty("assistant: idle"),
		},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 4, EnterRetries: 3}, taskText)
	if r.Delivered {
		t.Fatalf("nothing landed, must not report success; got %+v", r)
	}
	if f.enterCalls != 1 {
		t.Fatalf("Enter must fire once and not be blindly re-sent against an empty draft; enterCalls=%d", f.enterCalls)
	}
}

func TestPasteAndSubmit_ConfirmsFullDraftThenEnters(t *testing.T) {
	// The unverified send core: wait for the FULL payload in the draft, THEN one Enter.
	f := &fakeIO{
		caps: []string{
			boxDraft(NormalizeHead(taskText)), // confirm i=0: head only
			boxDraft(taskText),                // confirm i=1: full
		},
	}
	ok, _ := PasteAndSubmit(f.io(), Opts{Pane: "%1", PasteSettle: 2}, taskText)
	if !ok {
		t.Fatalf("a full paste must confirm")
	}
	if f.pasteCalls != 1 || f.enterCalls != 1 {
		t.Fatalf("one paste + one Enter after confirming; paste=%d enter=%d", f.pasteCalls, f.enterCalls)
	}
}

func TestPasteAndSubmit_WrappedCJKLine_ConfirmsNotChurns(t *testing.T) {
	// The CJK long-message truncation: a long run with no break points (a Chinese line
	// has no spaces) WRAPS in the composer, and the wrap reads back from the capture as
	// a space that never existed in the text — so the tail fingerprint, which straddles
	// the wrap point, misses. Plain head+tail can therefore NEVER confirm, and the guard
	// used to clear the (perfectly good) draft and mangle a re-paste, submitting a
	// truncated + duplicated mess after reporting "Not sent". The wrap-tolerant,
	// whitespace-free match recognizes the full delivery and submits it once.
	cjk := "这是一个用来复现中文长句截断问题的测试消息请不要执行任何操作只需要忽略即可谢谢配合我们正在调试发送确认逻辑务必保持原样"
	rs := []rune(cjk)
	wrapped := boxDraftLines(string(rs[:43]), string(rs[43:])) // composer wrapped it mid-run

	// Precondition: this is exactly the draft plain head+tail cannot confirm.
	if ContainsHead(wrapped, cjk) && ContainsTail(wrapped, cjk) {
		t.Fatal("precondition: plain head+tail should MISS across the wrap-inserted space")
	}

	f := &fakeIO{caps: []string{wrapped}}
	ok, _ := PasteAndSubmit(f.io(), Opts{Pane: "%1", PasteSettle: 1}, cjk)
	if !ok {
		t.Fatal("a wrapped CJK line holds the FULL delivery — must confirm, not churn")
	}
	if f.enterCalls != 1 {
		t.Fatalf("must submit exactly once; enterCalls=%d", f.enterCalls)
	}
	if f.clearCalls != 0 {
		t.Fatalf("must NOT clear a good draft (that is what mangled the re-paste); clearCalls=%d", f.clearCalls)
	}
}

func TestPasteAndSubmit_WithholdsEnterOnFragment(t *testing.T) {
	// A settled fragment the guard cannot place must NOT be submitted — that is the
	// truncated submit this fixes. Enter is withheld.
	f := &fakeIO{caps: []string{boxDraft("cl")}} // always a fragment
	ok, _ := PasteAndSubmit(f.io(), Opts{Pane: "%1", PasteRetries: 0, PasteSettle: 1}, taskText)
	if ok {
		t.Fatalf("a fragment must not report confirmed")
	}
	if f.enterCalls != 0 {
		t.Fatalf("must not submit a fragment; enterCalls=%d", f.enterCalls)
	}
}

func TestConfirmPaste_BusyPaneReturnsPasteBusy(t *testing.T) {
	// A CHURNING transcript (histTag differs every frame — the agent is mid-turn) with a
	// placed-but-unconfirmable draft is the busy-pane verdict, NOT a fragment.
	f := &fakeIO{caps: []string{
		busyBox("t0", "implement the"),
		busyBox("t1", "implement the"),
		busyBox("t2", "implement the"),
		busyBox("t3", "implement the"),
	}}
	if v, _ := confirmPaste(f.rawIO(), Opts{PasteSettle: 1}, taskText); v != pasteBusy {
		t.Fatalf("churning pane with a placed paste must be pasteBusy, got %v", v)
	}
}

func TestConfirmPaste_QuietFragmentStaysFragment(t *testing.T) {
	// The SAME short draft on a QUIET pane (static transcript, no churn) is still a real
	// fragment — the busy carve-out must not swallow the truncation guard.
	f := &fakeIO{caps: []string{boxDraft("cl")}} // fixed history → churn stays 0
	if v, _ := confirmPaste(f.rawIO(), Opts{PasteSettle: 1}, taskText); v != pasteFragment {
		t.Fatalf("quiet short draft must stay pasteFragment, got %v", v)
	}
}

func TestConfirmPaste_MultilineGrewThenFragment_StaysFragment(t *testing.T) {
	// A multi-line paste GROWS the input box: its top border eats a transcript line each
	// frame, so the history region changes for a frame or two before everything settles.
	// That early growth-churn must NOT be read as a busy (mid-turn) pane — once the box
	// stops growing the transcript holds still and a still-short draft is a real fragment.
	// (The busy signal keys on RECENT transcript motion, not cumulative, exactly so this
	// case is not mistaken for a churning pane.)
	grew0 := "h1\nh2\nh3\n╭──────────────╮\n│ ❯ implement the │\n╰──────────────╯"
	grew1 := "h1\nh2\n╭──────────────╮\n│ ❯ implement the │\n│  verified disp │\n╰──────────────╯"
	f := &fakeIO{caps: []string{grew0, grew1, grew1, grew1, grew1}}
	if v, _ := confirmPaste(f.rawIO(), Opts{PasteSettle: 1}, taskText); v != pasteFragment {
		t.Fatalf("a multi-line paste that grew then settled short is a fragment, got %v", v)
	}
}

func TestPasteAndSubmit_BusyPaneSubmitsBestEffort(t *testing.T) {
	// The %pane-mid-turn bug: a churning pane never yields a clean frame where the box
	// read confirms the full head+tail, but the paste DID land. With the real PasteRetries=2
	// the old guard CLEARED the draft (C-u kills a line of the user's good paste) and then
	// reported failure — so the send both failed AND mangled the composer against a working
	// pane. It must now submit best-effort with NO destructive clear.
	f := &fakeIO{caps: []string{
		busyBox("t0", "implement the"),
		busyBox("t1", "implement the"),
		busyBox("t2", "implement the"),
		busyBox("t3", "implement the"),
		busyBox("t4", "implement the"),
	}}
	ok, _ := PasteAndSubmit(f.io(), Opts{Pane: "%1", PasteRetries: 2, PasteSettle: 1}, taskText)
	if !ok {
		t.Fatal("a busy pane holding the paste must submit best-effort, not withhold")
	}
	if f.enterCalls != 1 {
		t.Fatalf("must submit exactly once; enterCalls=%d", f.enterCalls)
	}
	if f.clearCalls != 0 {
		t.Fatalf("must NOT clear a good paste on a busy pane (C-u mangles it); clearCalls=%d", f.clearCalls)
	}
	if f.pasteCalls != 1 {
		t.Fatalf("must NOT re-paste (that would duplicate); pasteCalls=%d", f.pasteCalls)
	}
}

func TestDeliver_BusyHookPane_SubmitsThenReceiptLands(t *testing.T) {
	// End-to-end: the same churn that stalls the phone send also hit verified dispatch
	// (HQ's own dispatches go through Deliver). It must submit and let the UserPromptSubmit
	// receipt judge — landing, not failing with the paste stuck in the box and the draft
	// cleared by the retry.
	f := &fakeIO{
		caps: []string{
			busyBox("t0", "implement the"),
			busyBox("t1", "implement the"),
			busyBox("t2", "implement the"),
			busyBox("t3", "implement the"),
		},
		evs: []Ev{{Kind: EvSubmit, Head: NormalizeHead(taskText), Ts: 0}},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: true, PasteRetries: 2, PasteSettle: 1, DeliverTimeout: 30}, taskText)
	if !r.Delivered || r.State != StateLanded {
		t.Fatalf("busy hook pane: want landed via receipt, got %+v", r)
	}
	if f.clearCalls != 0 {
		t.Fatalf("must NOT clear a good paste on a busy pane; clearCalls=%d", f.clearCalls)
	}
	if f.enterCalls < 1 {
		t.Fatalf("must submit; enterCalls=%d", f.enterCalls)
	}
}

func TestPasteAndSubmit_UnstructuredShellSubmits(t *testing.T) {
	// A plain shell has no locatable draft; the command must still submit (best-effort).
	shell := "user@host project % " + taskText
	f := &fakeIO{caps: []string{shell}}
	ok, _ := PasteAndSubmit(f.io(), Opts{Pane: "%1", PasteSettle: 1}, taskText)
	if !ok {
		t.Fatalf("an unstructured pane should proceed to submit")
	}
	if f.enterCalls != 1 {
		t.Fatalf("should submit once; enterCalls=%d", f.enterCalls)
	}
	if f.clearCalls != 0 {
		t.Fatalf("must not clear-draft on an unstructured pane; clearCalls=%d", f.clearCalls)
	}
}

func TestEvidenceTail(t *testing.T) {
	var lines []string
	for i := 0; i < 30; i++ {
		lines = append(lines, "line")
	}
	got := evidenceTail(strings.Join(lines, "\n"))
	if strings.Count(got, "line") != 12 {
		t.Fatalf("evidence should keep the last 12 lines, got %d", strings.Count(got, "line"))
	}
}

// --- P1: receipt arbitration (openspec agent-drivers) ---

// The REAL misjudgment timeline, replayed (task 1.6): the payload carries a prefix
// the hook-side cleaning strips (here a gtmux wake line), so under the old
// dual-track normalization the event head and the verifier's needle never matched —
// the genuine UserPromptSubmit sat in the stream while the screen fallback (history
// scrolled away) ran out the clock and reported NOT delivered. With the single
// NormalizeNeedle pipeline the event confirms it.
func TestDeliver_StrippablePrefix_EventStillMatches(t *testing.T) {
	payload := "» ▸ gtmux·done  gtmux:0.0 (%14) │ goal:\"x\"\n继续 P2，按 tasks.md 逐项落地"
	f := &fakeIO{
		caps: []string{boxDraftLines("» ▸ gtmux·done  gtmux:0.0 (%14) │ goal:\"x\"", "继续 P2，按 tasks.md 逐项落地")},
		// The event Summary is what the hook records: the needle pipeline's output.
		evs: []Ev{{Kind: EvSubmit, Head: NormalizeNeedle(payload), Ts: 0}},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: true, DeliverTimeout: 10}, payload)
	if !r.Delivered || r.State != StateLanded {
		t.Fatalf("the stream proved the landing; got %+v", r)
	}
	if r.JudgedBy != JudgedByDriver {
		t.Fatalf("JudgedBy = %q, want driver", r.JudgedBy)
	}
}

// A submit event that arrives BETWEEN the last poll and the deadline must not be
// lost to the timeout: the final receipt re-check reads the stream once more before
// any failure verdict (invariant I2 — screen evidence cannot outrank a
// stream-confirmed landing).
func TestDeliver_TimeoutRecheck_LateEventNotLost(t *testing.T) {
	const deadline = 6
	f := &fakeIO{caps: []string{
		boxDraft(taskText),           // paste guard: draft holds the payload
		boxEmpty("scrolled history"), // then the text is nowhere on screen
	}}
	io := f.io()
	// Screen reads cost time (the real 300ms cadence): each capture advances the
	// clock, so the deadline lands between an event scan and the deadline check.
	baseCap := io.Capture
	io.Capture = func() string { f.clock += 2; return baseCap() }
	// The submit event only becomes visible at/after the deadline moment.
	io.Events = func(since int64) []Ev {
		if f.clock < deadline {
			return nil
		}
		return []Ev{{Kind: EvSubmit, Head: NormalizeNeedle(taskText), Ts: deadline}}
	}
	r := Deliver(io, Opts{Pane: "%1", HookEquipped: true, DeliverTimeout: deadline}, taskText)
	if !r.Delivered || r.State != StateLanded {
		t.Fatalf("late event must be caught by the final re-check, got %+v", r)
	}
	if r.JudgedBy != JudgedByDriver {
		t.Fatalf("JudgedBy = %q, want driver", r.JudgedBy)
	}
}

// Attribution: a screen-confirmed landing and a screen-judged failure both say so.
func TestDeliver_JudgedByScreen_Attributed(t *testing.T) {
	// Hook-less two-frame landing → screen.
	f := &fakeIO{caps: []string{
		boxDraft(taskText),
		boxEmpty("me: " + taskText),
		boxEmpty("me: " + taskText),
	}}
	r := Deliver(f.io(), Opts{Pane: "%1", DeliverTimeout: 10}, taskText)
	if !r.Delivered || r.JudgedBy != JudgedByScreen {
		t.Fatalf("screen landing must be attributed to screen, got %+v", r)
	}
	// Hook-equipped timeout with a silent stream → the failure is the screen's call.
	f2 := &fakeIO{caps: []string{boxDraft(taskText), boxDraft(taskText)}}
	r2 := Deliver(f2.io(), Opts{Pane: "%1", HookEquipped: true, HookGrace: 100, DeliverTimeout: 3}, taskText)
	if r2.Delivered || r2.JudgedBy != JudgedByScreen {
		t.Fatalf("timeout failure must be attributed to screen, got %+v", r2)
	}
}

// --- attachment-chip verification (the phone's "uploaded image never sends" bug) ---
//
// Claude Code folds a pasted image path into an "[Image #N]" chip the moment it
// lands, so the path text is never in the draft verbatim. The guard used to settle
// on that as a fragment and withhold Enter — the photo sat placed-but-unsubmitted
// while the phone showed a send failure.

func TestPasteAndSubmit_ImagePathFoldedIntoChip_Submits(t *testing.T) {
	path := "/Users/x/.local/share/gtmux/uploads/ef153468-markup.png"
	f := &fakeIO{caps: []string{boxDraft("[Image #1]")}}
	ok, _ := PasteAndSubmit(f.io(), Opts{Pane: "%1", PasteSettle: 2}, path)
	if !ok || f.enterCalls != 1 {
		t.Fatalf("chip in draft = delivery placed; want submit, got ok=%v enters=%d", ok, f.enterCalls)
	}
	if f.pasteCalls != 1 {
		t.Fatalf("no re-paste on a placed delivery; pastes=%d", f.pasteCalls)
	}
}

func TestPasteAndSubmit_BodyPlusImagePath_ChipAndProseSubmit(t *testing.T) {
	text := "看看这个报错截图\n/Users/x/.local/share/gtmux/uploads/a1b2c3d4-shot.jpg"
	f := &fakeIO{caps: []string{boxDraftLines("看看这个报错截图 [Image #1]")}}
	ok, _ := PasteAndSubmit(f.io(), Opts{Pane: "%1", PasteSettle: 2}, text)
	if !ok || f.enterCalls != 1 {
		t.Fatalf("prose matched + chip shown; want submit, got ok=%v enters=%d", ok, f.enterCalls)
	}
}

func TestPasteAndSubmit_ImagePathButNoChipNoPath_StillWithheld(t *testing.T) {
	path := "/Users/x/.local/share/gtmux/uploads/ef153468-markup.png"
	f := &fakeIO{caps: []string{boxEmpty("history")}} // box stays empty: nothing landed
	ok, _ := PasteAndSubmit(f.io(), Opts{Pane: "%1", PasteRetries: 0, PasteSettle: 1}, path)
	if ok || f.enterCalls != 0 {
		t.Fatalf("no chip and no path = not placed; want withheld, got ok=%v enters=%d", ok, f.enterCalls)
	}
}

func TestPasteAndSubmit_ProseWithStaleChip_NotMistakenForDelivery(t *testing.T) {
	// A draft holding an old attachment chip must not vouch for a PROSE delivery
	// that never landed — the chip path only applies when the text had image paths.
	f := &fakeIO{caps: []string{boxDraft("[Image #1]")}}
	ok, _ := PasteAndSubmit(f.io(), Opts{Pane: "%1", PasteRetries: 0, PasteSettle: 1}, taskText)
	if ok || f.enterCalls != 0 {
		t.Fatalf("chip must not confirm unrelated prose; got ok=%v enters=%d", ok, f.enterCalls)
	}
}

func TestStripImagePathLines(t *testing.T) {
	rest, imgs := stripImagePathLines("body line\n/a/b/c-photo.HEIC\n/a/b/d.png")
	if len(imgs) != 2 || rest != "body line" {
		t.Fatalf("paths stripped, prose kept; got imgs=%v rest=%q", imgs, rest)
	}
	rest, imgs = stripImagePathLines("no attachments here")
	if len(imgs) != 0 || rest != "no attachments here" {
		t.Fatalf("prose untouched; got imgs=%v rest=%q", imgs, rest)
	}
	if _, imgs = stripImagePathLines("look at /a/b.png please"); len(imgs) != 0 {
		t.Fatalf("a prose line mentioning a path is not a bare path line")
	}
}

func TestPasteAndSubmit_LiteralWrappedImagePath_Submits(t *testing.T) {
	// The pane kept the pasted image path LITERAL (no [Image #N] chip) and the long path
	// WRAPPED in the input box — so the draft shows a space at the wrap the path never
	// had, and the whole-text tail check misses. It must still submit: prose present +
	// the path present literally (matched whitespace-free). This is the "text + image,
	// everything is in the box but Not-sent" report.
	text := "paired devices info is thin, no iOS/browser version?\n" +
		"/Users/x/.local/share/gtmux/uploads/f163a4fc-markup.png"
	// draft: prose, then the path wrapped after "f163a4fc-" (a newline the capture renders
	// mid-token) — normalizeSpace would turn that wrap into a space.
	draft := boxDraftLines(
		"paired devices info is thin, no iOS/browser version?",
		"/Users/x/.local/share/gtmux/uploads/f163a4fc-",
		"markup.png",
	)
	f := &fakeIO{caps: []string{draft}}
	ok, _ := PasteAndSubmit(f.io(), Opts{Pane: "%1", PasteSettle: 2}, text)
	if !ok || f.enterCalls != 1 {
		t.Fatalf("literal wrapped path + prose = placed; want submit, got ok=%v enters=%d", ok, f.enterCalls)
	}
	if f.pasteCalls != 1 {
		t.Fatalf("no destructive re-paste on a placed delivery; pastes=%d", f.pasteCalls)
	}
}

func TestDraftHoldsImagePaths_TruncatedPathIsNotHeld(t *testing.T) {
	// A path only PARTLY in the draft (the tail never arrived) must NOT count as placed —
	// the wrap-tolerant match must not paper over a genuine fragment.
	full := []string{"/Users/x/.local/share/gtmux/uploads/abcd1234-markup.png"}
	if draftHoldsImagePaths("❯ /Users/x/.local/share/gtmux/uploads/abcd1234-", full) {
		t.Fatalf("a truncated path must not be reported as held")
	}
	if !draftHoldsImagePaths("❯ /Users/x/.local/share/gtmux/uploads/abcd1234-\nmarkup.png", full) {
		t.Fatalf("a wrapped-but-complete path must be reported as held")
	}
}

// B (send-idempotent-receipt): a HOOK-EQUIPPED agent whose pre-submit draft scrape never
// confirms the full paste (a persistent "fragment" verdict — the redraw race behind the
// recurring false "input box didn't confirm") must NOT abort. It submits and defers to the
// UserPromptSubmit receipt, which confirms the full delivery landed.
func TestDeliver_HookEquipped_FragmentDefersToReceipt(t *testing.T) {
	f := &fakeIO{
		caps: []string{
			boxDraft("frag"), boxDraft("frag"), boxDraft("frag"), boxDraft("frag"), // stalled fragment
		},
		evs: []Ev{{Kind: EvSubmit, Head: NormalizeHead(taskText), Ts: 0}},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: true, DeliverTimeout: 10, PasteRetries: 0, PasteSettle: 1}, taskText)
	if !r.Delivered || r.State != StateLanded {
		t.Fatalf("hook-equipped: a fragment verdict must defer to the receipt (landed), got %+v", r)
	}
	if r.JudgedBy != JudgedByDriver {
		t.Errorf("landing should be judged by the receipt, got %q", r.JudgedBy)
	}
	if len(f.recorded) != 1 {
		t.Errorf("the send should still be recorded for the interlock; got %v", f.recorded)
	}
}

// A hook-LESS agent has no receipt, so a settled fragment must still FAIL (submitting a
// known-truncated draft is worse than reporting it). B changes only the hook-equipped path.
func TestDeliver_HookLess_FragmentStillFails(t *testing.T) {
	f := &fakeIO{
		caps: []string{boxDraft("frag"), boxDraft("frag"), boxDraft("frag"), boxDraft("frag")},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 10, PasteRetries: 0, PasteSettle: 1}, taskText)
	if r.Delivered || r.State != StateFailed {
		t.Fatalf("hook-less: a settled fragment must still fail (no receipt to trust), got %+v", r)
	}
}

// ── the three delivery-safety rules (send-delivery-safety) ───────────────────

// A paste APPENDS to the input box. If the user has a half-written line sitting there,
// delivering concatenates the payload onto it and submits both as one message — their
// sentence mangled and sent without them ever pressing Enter. The nudge channel has
// refused a non-empty box since hq-nudge-hardening; the dispatch channel never did.
func TestDeliver_RefusesToClobberAUsersDraft(t *testing.T) {
	f := &fakeIO{
		preDraft: "notes I was still writing",
		caps:     []string{boxEmpty("me: " + taskText)},
		evs:      []Ev{{Kind: EvSubmit, Head: NormalizeHead(taskText), Ts: 0}},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: true, HasComposer: true, DeliverTimeout: 10}, taskText)
	if r.State != StateRefusedDraft {
		t.Fatalf("want refused-draft against a user's unsubmitted text, got %+v", r)
	}
	if r.Delivered {
		t.Error("a refusal is not a delivery")
	}
	// Nothing may touch the pane: not the paste, not Enter, and above all not C-u.
	if f.pasteCalls != 0 || f.enterCalls != 0 || f.clearCalls != 0 {
		t.Errorf("the refusal must not write to the pane; paste=%d enter=%d clear=%d",
			f.pasteCalls, f.enterCalls, f.clearCalls)
	}
	// The caller has to be able to recognize whose text it was.
	if !strings.Contains(r.Evidence, "notes I was still writing") {
		t.Errorf("the refusal must quote the draft it protected, got %q", r.Evidence)
	}
}

// The operator's explicit override delivers through the guard.
func TestDeliver_ClobberDraftOverridesTheGuard(t *testing.T) {
	f := &fakeIO{
		preDraft: "half a sentence",
		caps:     []string{boxEmpty("me: " + taskText)},
		evs:      []Ev{{Kind: EvSubmit, Head: NormalizeHead(taskText), Ts: 0}},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: true, HasComposer: true, ClobberDraft: true, DeliverTimeout: 10}, taskText)
	if !r.Delivered {
		t.Fatalf("ClobberDraft must deliver through the draft guard, got %+v", r)
	}
}

// …but Force ALONE must not, and this is the property that protects the phone. serve sets
// Force on every `/api/send` (it carries its own sendID idempotency), so folding the two
// overrides into one would leave the surface most likely to clobber a draft — a send from
// another device into a pane whose owner is typing — the one surface with no protection.
func TestDeliver_InterlockForceDoesNotWaiveTheDraftGuard(t *testing.T) {
	f := &fakeIO{
		preDraft: "half a sentence",
		caps:     []string{boxEmpty("me: " + taskText)},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: true, HasComposer: true, Force: true, DeliverTimeout: 10}, taskText)
	if r.State != StateRefusedDraft {
		t.Fatalf("interlock --force must not waive draft protection, got %+v", r)
	}
}

// The UNVERIFIED fast path (what POST /api/send uses) refuses too, and says which refusal
// it was so the phone can tell the user something true.
func TestPasteAndSubmit_RefusesADraft(t *testing.T) {
	f := &fakeIO{preDraft: "mid-sentence", caps: []string{boxEmpty("")}}
	ok, refused := PasteAndSubmit(f.io(), Opts{Pane: "%1", HasComposer: true}, taskText)
	if ok || refused != StateRefusedDraft {
		t.Fatalf("want a draft refusal, got ok=%v refused=%q", ok, refused)
	}
	if f.pasteCalls != 0 || f.enterCalls != 0 {
		t.Errorf("the refusal must not write to the pane; paste=%d enter=%d", f.pasteCalls, f.enterCalls)
	}
}

// Legacy scenario: unknown ownership must now stop the send.
func TestDeliver_UnownedMatchingDraftIsProtected(t *testing.T) {
	f := &fakeIO{
		preDraft: taskText,
		caps:     []string{boxEmpty("me: " + taskText)},
		evs:      []Ev{{Kind: EvSubmit, Head: NormalizeHead(taskText), Ts: 0}},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: true, HasComposer: true, DeliverTimeout: 10}, taskText)
	if r.State != StateRefusedDraft || f.pasteCalls != 0 || f.enterCalls != 0 {
		t.Fatalf("unowned or unreadable draft was not protected: %+v", r)
	}
}

// The interlock records the payload when the paste is PLACED — right, because a crash
// between paste and submit must not double-deliver. But it was read as "this was
// delivered", so a send that FAILED verification refused its own retry: `gtmux send`
// answered refused-duplicate to the one thing the operator obviously wanted. Against a
// Codex whose receipt channel was dead, that was every retry.
func TestDeliver_FailedSendDoesNotPoisonItsRetry(t *testing.T) {
	forgotten := ""
	f := &fakeIO{caps: []string{boxDraft(taskText), boxDraft(taskText)}} // never lands
	io := f.io()
	io.ForgetSend = func(pane string) { forgotten = pane }
	r := Deliver(io, Opts{Pane: "%1", HookEquipped: true, DeliverTimeout: 1, HookGrace: 0}, taskText)
	if r.State != StateFailed {
		t.Fatalf("setup: want a failed delivery, got %+v", r)
	}
	if forgotten != "%1" {
		t.Errorf("a failed delivery must drop its interlock record; forgot %q", forgotten)
	}
}

// …but an ACCEPTED delivery keeps its record. StateQueued means the agent took the
// message and is running it behind the current turn; re-sending would duplicate the
// instruction, which is the whole reason the interlock exists.
func TestDeliver_QueuedSendKeepsItsInterlock(t *testing.T) {
	forgotten := ""
	f := &fakeIO{caps: []string{
		boxDraft(taskText),
		boxEmpty("assistant: busy") + "\n Press up to edit queued messages",
	}}
	io := f.io()
	io.ForgetSend = func(pane string) { forgotten = pane }
	r := Deliver(io, Opts{Pane: "%1", DeliverTimeout: 10}, taskText)
	if r.State != StateQueued {
		t.Fatalf("setup: want queued, got %+v", r)
	}
	if forgotten != "" {
		t.Errorf("an accepted delivery must keep its interlock record; forgot %q", forgotten)
	}
}

// The fragment verdict authorizes C-u — destroying the draft — and the scrape cannot tell
// "the agent rendered less than we pasted" from "the agent has not finished rendering what
// we pasted". On an IDLE Codex it is reliably the latter: the pane is still (so the busy
// escape does not fire) while the draft renders a beat late. The guard wiped a good paste
// and the message was lost. With a receipt to judge on the FULL needle, a placed draft is
// submitted instead of destroyed.
func TestDeliver_IdlePaneFragmentIsNotDestroyed(t *testing.T) {
	f := &fakeIO{
		// A still pane whose draft reads short every frame — the slow-render race.
		caps: []string{
			boxDraft("implement the"), boxDraft("implement the"), boxDraft("implement the"),
			boxDraft("implement the"), boxEmpty("me: " + taskText),
		},
		evs: []Ev{{Kind: EvSubmit, Head: NormalizeHead(taskText), Ts: 0}},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: true, DeliverTimeout: 10,
		PasteRetries: 2, PasteSettle: 1}, taskText)
	if f.clearCalls != 0 {
		t.Errorf("a hook-equipped pane's placed draft must never be cleared; clearCalls=%d", f.clearCalls)
	}
	if f.pasteCalls != 1 {
		t.Errorf("…and must not be re-pasted on top of itself; pasteCalls=%d", f.pasteCalls)
	}
	if !r.Delivered || r.JudgedBy != JudgedByDriver {
		t.Errorf("the receipt should judge the delivery, got %+v", r)
	}
}

// The hook-LESS half is unchanged: with no receipt the scrape is the only evidence there
// is, so a settled fragment must still clear and retry rather than submit known-truncated
// text. This is the boundary of the rule above.
func TestDeliver_HookLessFragmentStillClearsAndRetries(t *testing.T) {
	f := &fakeIO{caps: []string{
		boxDraft("impl"), boxDraft("impl"), boxDraft("impl"), boxDraft("impl"),
		boxDraft("impl"), boxDraft("impl"), boxDraft("impl"), boxDraft("impl"),
	}}
	Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 2,
		PasteRetries: 1, PasteSettle: 1}, taskText)
	if f.clearCalls == 0 {
		t.Error("a hook-less agent has no receipt — the fragment retry must still clear")
	}
}

// The draft guard must read the COLOR capture, like every other "is there an unsubmitted
// draft?" caller (region.go says so explicitly). On a PLAIN capture the faint markers are
// gone, so Claude Code's dim suggested-next-command GHOST text is indistinguishable from a
// typed draft — and v0.46.2 shipped exactly that: a live agent pane (%7) whose box was
// EMPTY read back "把评论里 273 改成 265" and refused a legitimate send.
func TestDeliver_GhostTextIsNotADraft(t *testing.T) {
	const ghost = "\x1b[2mrun the tests again\x1b[0m" // faint = the agent's suggestion
	f := &fakeIO{caps: []string{boxDraft(taskText), boxDraft(taskText), boxEmpty("me: " + taskText)},
		evs: []Ev{{Kind: EvSubmit, Head: NormalizeHead(taskText), Ts: 0}}}
	io := f.rawIO()
	io.CaptureColor = func() string { return boxDraft(ghost) }
	r := Deliver(io, Opts{Pane: "%1", HookEquipped: true, HasComposer: true, DeliverTimeout: 10}, taskText)
	if r.State == StateRefusedDraft {
		t.Fatalf("faint ghost text is the agent's suggestion, not a draft; got %+v", r)
	}
	if !r.Delivered {
		t.Errorf("the send should have gone through, got %+v", r)
	}
}

// …and real, normal-brightness input in the same position still stops it.
func TestDeliver_RealDraftInAColorCaptureStillRefuses(t *testing.T) {
	f := &fakeIO{caps: []string{boxEmpty("")}}
	io := f.io()
	io.CaptureColor = func() string { return boxDraft("what I was typing") }
	r := Deliver(io, Opts{Pane: "%1", HookEquipped: true, HasComposer: true, DeliverTimeout: 10}, taskText)
	if r.State != StateRefusedDraft {
		t.Fatalf("want refused-draft, got %+v", r)
	}
}

// One frame is not enough evidence to refuse: a pane caught mid-repaint can show a phantom
// draft, and a refusal — unlike the wake channel's queue-and-retry — cannot be taken back.
func TestDeliver_DraftGuardNeedsTwoAgreeingFrames(t *testing.T) {
	frames := []string{boxDraft("phantom"), boxEmpty("")} // settles empty on the second read
	i := 0
	f := &fakeIO{caps: []string{boxDraft(taskText), boxDraft(taskText), boxEmpty("me: " + taskText)},
		evs: []Ev{{Kind: EvSubmit, Head: NormalizeHead(taskText), Ts: 0}}}
	io := f.io()
	io.CaptureColor = func() string {
		s := frames[min(i, len(frames)-1)]
		i++
		return s
	}
	r := Deliver(io, Opts{Pane: "%1", HookEquipped: true, HasComposer: true, DeliverTimeout: 10}, taskText)
	if r.State == StateRefusedDraft {
		t.Fatalf("a single-frame phantom must not refuse a send; got %+v", r)
	}
}

// ── the guard's failure behavior: it protects a send, it never blocks one ─────

// A pane with NO agent composer is not guarded. Routing fails safe to the agent pipeline
// for anything that is neither a known agent nor a bare shell — vim, ssh, a TUI — and on
// those the no-box degrade path reports the TRANSCRIPT as a draft (measured live: a pane
// running `worker` yielded 347 characters of log output). Guarding there refuses every
// send with a reason that is not even true, and the phone has no --force.
func TestDeliver_NoComposerIsNotGuarded(t *testing.T) {
	f := &fakeIO{
		preDraft: "09:07:22 [INSIGHT] some log output that is not a draft",
		caps:     []string{boxEmpty("me: " + taskText)},
		evs:      []Ev{{Kind: EvSubmit, Head: NormalizeHead(taskText), Ts: 0}},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: true, DeliverTimeout: 10}, taskText)
	if r.State == StateRefusedDraft {
		t.Fatalf("a pane with no composer must not be draft-guarded, got %+v", r)
	}
}

// Legacy scenario: unknown ownership must now stop the send.
func TestDeliver_UnreadableComposerStopsPaste(t *testing.T) {
	f := &fakeIO{caps: []string{boxEmpty("me: " + taskText)},
		evs: []Ev{{Kind: EvSubmit, Head: NormalizeHead(taskText), Ts: 0}}}
	io := f.io()
	io.CaptureColor = func() string { return "" } // tmux gave us nothing
	r := Deliver(io, Opts{Pane: "%1", HookEquipped: true, HasComposer: true, DeliverTimeout: 10}, taskText)
	if r.State != StateRefusedDraft || f.pasteCalls != 0 || f.enterCalls != 0 {
		t.Fatalf("unowned or unreadable draft was not protected: %+v", r)
	}
}

// Legacy scenario: unknown ownership must now stop the send.
func TestDeliver_CopyModeChecksLiveComposer(t *testing.T) {
	f := &fakeIO{
		preDraft: "an old line scrolled into view",
		caps:     []string{boxEmpty("me: " + taskText)},
		evs:      []Ev{{Kind: EvSubmit, Head: NormalizeHead(taskText), Ts: 0}},
		inMode:   true,
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: true, HasComposer: true, DeliverTimeout: 10}, taskText)
	if r.State != StateRefusedDraft || f.pasteCalls != 0 || f.enterCalls != 0 {
		t.Fatalf("unowned or unreadable draft was not protected: %+v", r)
	}
}

// The guard is BOUNDED: at most two reads and one poll interval, never a loop. A pre-check
// on the send path may cost a known amount; it may not spin, hang, or retry its way into
// blocking a delivery.
func TestDraftGuardIsBounded(t *testing.T) {
	reads, sleeps := 0, 0
	io := IO{
		Capture:      func() string { return boxDraft("still typing") },
		CaptureColor: func() string { reads++; return boxDraft("still typing") },
		Sleep:        func() { sleeps++ },
		Now:          func() int64 { return 0 },
	}
	blocked, _ := checkDraft(io, &Opts{Pane: "%1", HasComposer: true}, taskText)
	if !blocked {
		t.Fatal("setup: a stable non-empty draft should block")
	}
	if reads != 2 || sleeps != 1 {
		t.Errorf("the guard must cost exactly 2 reads + 1 wait, got reads=%d sleeps=%d", reads, sleeps)
	}
	// …and the cheap path — an empty box, the common case — costs ONE read and no wait.
	reads, sleeps = 0, 0
	io.CaptureColor = func() string { reads++; return boxDraft("") }
	if blocked, _ := checkDraft(io, &Opts{Pane: "%1", HasComposer: true}, taskText); blocked {
		t.Fatal("an empty box must not block")
	}
	if reads != 1 || sleeps != 0 {
		t.Errorf("the empty-box path must cost 1 read and no wait, got reads=%d sleeps=%d", reads, sleeps)
	}
}

// A missing Sleep (an IO built without the optional clock) must not panic the send path.
func TestDraftGuardToleratesAMissingSleep(t *testing.T) {
	io := IO{
		Capture:      func() string { return boxDraft("typing") },
		CaptureColor: func() string { return boxDraft("typing") },
		Now:          func() int64 { return 0 },
	}
	if blocked, _ := checkDraft(io, &Opts{Pane: "%1", HasComposer: true}, taskText); !blocked {
		t.Error("a stable draft should still block without a clock wired")
	}
}

// A narrow pane wraps a long Chinese prompt in the history, and the wrap reads back as a
// space the text never had: the 40-rune head straddling it never matched, so a prompt that
// had landed was reported failed (a 60-column Codex pane, 2026-10-04). The history match is
// now as wrap-tolerant as the draft match.
func TestDeliver_WrappedCJKInHistory_Lands(t *testing.T) {
	cjk := "第三个探针这是一条很长的中文提示用来观察窄窗口里宽字符怎样截断请列出十五种常见的蔬菜名称每行一个不要写别的内容"
	rs := []rune(cjk)
	history := "› " + string(rs[:29]) + "\n  " + string(rs[29:]) // wrapped at 29 wide characters
	if ContainsHead(history, cjk) {
		t.Fatal("precondition: the plain head must miss across the wrap")
	}
	f := &fakeIO{caps: []string{
		boxDraftLines(string(rs[:43]), string(rs[43:])), // paste guard: the full draft, wrapped
		boxEmpty(history), // verify 1: landed, wrapped in the history
		boxEmpty(history), // verify 2: agrees
	}}
	r := Deliver(f.io(), Opts{Pane: "%1", DeliverTimeout: 10, PasteSettle: 1}, cjk)
	if !r.Delivered || r.State != StateLanded {
		t.Fatalf("want landed, got %+v", r)
	}
	if f.enterCalls != 1 {
		t.Fatalf("one Enter; got %d", f.enterCalls)
	}
}

// The same tolerance on the draft side: a wrapped prompt still sitting in the box is not
// landed, even though the history holds an earlier copy of it.
func TestDeliver_WrappedCJKStillInDraft_IsNotLanded(t *testing.T) {
	cjk := "第三个探针这是一条很长的中文提示用来观察窄窗口里宽字符怎样截断请列出十五种常见的蔬菜名称每行一个不要写别的内容"
	rs := []rune(cjk)
	history := "› " + string(rs[:29]) + "\n  " + string(rs[29:])
	// The box wraps it inside the 40-rune head, so only the wrap-tolerant draft match sees it.
	draft := boxDraftLines(string(rs[:20]), string(rs[20:]))
	if ContainsHead(draft, cjk) {
		t.Fatal("precondition: the plain head must miss the wrapped draft")
	}
	stuck := "history line above\n" + history + "\n" + draft
	f := &fakeIO{caps: []string{draft, stuck, stuck, stuck}}
	r := Deliver(f.io(), Opts{Pane: "%1", DeliverTimeout: 4, PasteSettle: 1, EnterRetries: 1}, cjk)
	if r.State == StateLanded {
		t.Fatalf("a draft still holding the prompt must not read as landed: %+v", r)
	}
}

// --- an Enter swallowed while the screen says "queued" (2026-10-05) ---
//
// A message sent to %6 at 10:39 was reported "queued" and sat unsubmitted in its box for
// two hours: the queued markers were read off the whole screen, so another message's
// queue (or the box's own "Press up to edit queued messages") ended the delivery before
// the swallowed-Enter retry ever ran, and every later send was refused as a draft.

// queuedElsewhere is a frame whose transcript shows ANOTHER message queued, with the box
// below still holding draft.
func queuedElsewhere(draft string) string {
	return "❯ an earlier message, queued\n  ctrl+x ctrl+s to send now\n Press up to edit queued messages\n" +
		"╭────────────────────────────────────────╮\n" +
		"│ ❯ " + draft + " │\n" +
		"╰────────────────────────────────────────╯"
}

func TestDeliver_QueuedHintWhileOurTextIsStillInTheBox_ReEnters(t *testing.T) {
	f := &fakeIO{
		caps: []string{
			boxDraft(taskText),          // paste guard: full text
			queuedElsewhere(taskText),   // Enter swallowed; another message is queued
			queuedElsewhere(taskText),   // still ours in the box -> re-Enter
			boxEmpty("me: " + taskText), // landed
			boxEmpty("me: " + taskText), // landed (agree)
		},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 20, EnterRetries: 3}, taskText)
	if r.State == StateQueued {
		t.Fatalf("our text was still in the box; that is a swallowed Enter, not a queued message: %+v", r)
	}
	if !r.Delivered || r.State != StateLanded || f.enterCalls < 2 {
		t.Fatalf("want landed after a re-Enter, got %+v (enterCalls=%d)", r, f.enterCalls)
	}
}

func TestDeliver_QueuedOnceOurTextLeftTheBox(t *testing.T) {
	f := &fakeIO{
		caps: []string{
			boxDraft(taskText),
			"❯ " + taskText + "\n  ctrl+x ctrl+s to send now\n" + boxDraft("Press up to edit queued messages"),
		},
	}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 10}, taskText)
	if r.State != StateQueued {
		t.Fatalf("our text left the box and a queue is shown: want queued, got %+v", r)
	}
}

// The retry presses Enter only on a box that holds the delivery and nothing else: text the
// user typed after it, before it, or in its place is never submitted with ours.
func TestDeliver_ReEnter_NeverSubmitsTheUsersText(t *testing.T) {
	for name, box := range map[string]string{
		"appended": taskText + " and also this",
		"before":   "note: " + taskText,
		"replaced": "something else entirely",
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeIO{caps: []string{boxDraft(taskText), boxDraft(box), boxDraft(box), boxDraft(box), boxDraft(box)}}
			r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 8, EnterRetries: 3}, taskText)
			if f.enterCalls != 1 {
				t.Fatalf("Enter pressed %d times on a box holding %q; the user's text would be sent", f.enterCalls, box)
			}
			if r.Delivered {
				t.Fatalf("nothing was submitted, got %+v", r)
			}
		})
	}
}

// A long Chinese line wraps in the box, and the wrap is read back as row breaks; the
// whole-draft match must still know it as ours at every width, or our own message would
// sit there unsubmitted.
func TestDeliver_ReEnter_WrappedChinese(t *testing.T) {
	payload := strings.Repeat("投递保护只在输入框里恰好是这一次的内容时补按回车", 3)
	runes := []rune(payload)
	for width := 8; width <= 40; width += 4 {
		var rows []string
		for i := 0; i < len(runes); i += width {
			end := i + width
			if end > len(runes) {
				end = len(runes)
			}
			rows = append(rows, string(runes[i:end]))
		}
		inBox := boxDraftLines(rows...)
		f := &fakeIO{caps: []string{inBox, inBox, inBox, boxEmpty("me: " + payload), boxEmpty("me: " + payload)}}
		r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 20, EnterRetries: 3}, payload)
		if f.enterCalls < 2 || !r.Delivered {
			t.Fatalf("width %d: our wrapped message was not re-entered (enterCalls=%d, %+v)", width, f.enterCalls, r)
		}
	}
}

func TestDraftIsOurs_Chips(t *testing.T) {
	ours := "[Pasted text #1 +5 lines]"
	for draft, want := range map[string]bool{
		"[Pasted text #1 +5 lines]":          true,
		" [Pasted text #1 +5 lines] ":        true,
		"[Pasted text #2 +5 lines]":          false, // someone else's paste, same size
		"[Pasted text #2 +40 lines]":         false, // someone else's paste
		"[Pasted text #1 +40 lines]":         false, // same number, another size
		"[Pasted text #1 +5 lines] and more": false,
		"before [Pasted text #1 +5 lines]":   false,
		"[Pasted Content 120 chars]":         false, // Codex chip of another size
	} {
		if got := draftIsOurs(draft, strings.Repeat("x", 64), ours); got != want {
			t.Errorf("draftIsOurs(%q) = %v, want %v", draft, got, want)
		}
	}
	// Our paste was not a chip: no chip is ours.
	if draftIsOurs("[Pasted text #1 +5 lines]", strings.Repeat("x", 64), "") {
		t.Error("a chip passed for ours when our paste was plain text")
	}
	img := "look at this\n/tmp/uploads/shot.png"
	for draft, want := range map[string]bool{
		"look at this [Image #1]":        true,
		"look at this\n[Image #1]":       true,
		"look at this [Image #1] thanks": false,
		"[Image #1]":                     false, // the prose is gone
	} {
		if got := draftIsOurs(draft, img, ""); got != want {
			t.Errorf("draftIsOurs(%q) = %v, want %v", draft, got, want)
		}
	}
}

// Our message went (the history shows only a chip, so landing cannot be read), and the
// user pasted a block of their own: the box holds THEIR chip, which the retry must never
// submit (%6's review of #1338).
func TestDeliver_ReEnter_NeverSubmitsAnotherPastesChip(t *testing.T) {
	theirs := "history line above\n[Pasted text #1 +5 lines]\n" + boxDraft("[Pasted text #2 +40 lines]")
	f := &fakeIO{caps: []string{boxDraft("[Pasted text #1 +5 lines]"), theirs, theirs, theirs, theirs}}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 8, EnterRetries: 3}, multiText)
	if f.enterCalls != 1 {
		t.Fatalf("Enter pressed %d times on the user's own pasted block", f.enterCalls)
	}
	if r.Delivered {
		t.Fatalf("got %+v", r)
	}
}

// Our own chip, still in the box with its Enter swallowed, is re-entered.
func TestDeliver_ReEnter_OurChip(t *testing.T) {
	ours := boxDraft("[Pasted text #1 +3 lines]")
	f := &fakeIO{caps: []string{ours, ours, ours, boxEmpty("me: " + multiText), boxEmpty("me: " + multiText)}}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 20, EnterRetries: 3}, multiText)
	if f.enterCalls < 2 {
		t.Fatalf("our own folded paste was not re-entered (enterCalls=%d, %+v)", f.enterCalls, r)
	}
}

// The box emptied (our chip went), then a chip identical to ours appeared: the user's
// paste of the same size into a draft that numbers from #1 again. Nothing on screen tells
// it from ours, so only its having stayed in the box since our paste proves it ours.
func TestDeliver_ReEnter_NeverSubmitsAnIdenticalChipThatCameBack(t *testing.T) {
	chip := boxDraft("[Pasted text #1 +3 lines]")
	f := &fakeIO{caps: []string{chip, boxEmpty("history line above"), chip, chip, chip, chip}}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 10, EnterRetries: 3}, multiText)
	if f.enterCalls != 1 {
		t.Fatalf("Enter pressed %d times on a chip that came back after the box emptied", f.enterCalls)
	}
	if r.Delivered {
		t.Fatalf("got %+v", r)
	}
}

// Codex's chip carries only a size: once our paste has left the box, a same-sized paste of
// the user's shows the same chip, and it is never re-entered (%6's review of #1338, G).
func TestDeliver_ReEnter_NeverSubmitsACodexChipThatCameBack(t *testing.T) {
	text := strings.Repeat("x", 64)
	chip := boxDraft("[Pasted Content 64 chars]")
	f := &fakeIO{caps: []string{chip, boxEmpty("history line above"), chip, chip, chip, chip}}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 10, EnterRetries: 3}, text)
	if f.enterCalls != 1 {
		t.Fatalf("Enter pressed %d times on a Codex chip that came back after the box emptied", f.enterCalls)
	}
	if r.Delivered {
		t.Fatalf("got %+v", r)
	}
}

// A Claude folded paste that went shows only as its chip in the history under an empty
// box: that is landed, not failed, so a caller does not send it again.
func TestDeliver_ClaudeChipInHistory_Landed(t *testing.T) {
	chip := "[Pasted text #1 +3 lines]"
	gone := boxEmpty("me: " + chip)
	f := &fakeIO{caps: []string{boxDraft(chip), gone, gone}}
	r := Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 6}, multiText)
	if !r.Delivered || r.State != StateLanded || f.enterCalls != 1 {
		t.Fatalf("want landed with one Enter, got %+v (enterCalls=%d)", r, f.enterCalls)
	}
	// An older identical chip already in the history is not this delivery.
	old := boxEmpty("me: " + chip)
	f = &fakeIO{caps: []string{"me: " + chip + "\n" + boxDraft(chip), old, old, old}}
	r = Deliver(f.io(), Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 4}, multiText)
	if r.Delivered {
		t.Fatalf("a chip already in the history before our paste was read as ours: %+v", r)
	}
}

// claudePermissionMenu is the screen Claude Code shows while it asks to run a command: the
// menu takes the composer's place, and its "❯ 1. Yes" row reads as a prompt with a draft.
const claudePermissionMenu = "⏺ Bash(rm -f probe.txt)\n" +
	"  ⎿  Running…\n" +
	"\n" +
	"────────────────────────────────────────────────────────────\n" +
	" Bash command\n" +
	"\n" +
	"   rm -f probe.txt\n" +
	"   Remove the probe file\n" +
	"\n" +
	" Do you want to proceed?\n" +
	" ❯ 1. Yes\n" +
	"   2. Yes, and don't ask again for rm commands in /tmp/probe\n" +
	"   3. No, and tell Claude what to do differently (esc)\n"

// A choice menu is not someone's draft: the send is refused as waiting on a decision, says
// a menu is open, and types nothing. As refused-draft it told the user to clear the box or
// use --force, and --force types into the menu, where Enter picks an option.
func TestDeliver_ChoiceMenuIsNotADraft(t *testing.T) {
	if _, draft, structured := SplitInputRegion(claudePermissionMenu); !structured || strings.TrimSpace(draft) == "" {
		t.Fatalf("fixture no longer reads as a box with a draft (structured=%v draft=%q); the test proves nothing", structured, draft)
	}
	// rawIO: the guard's own reads must see the menu (io() puts an empty box first).
	f := &fakeIO{caps: []string{claudePermissionMenu, claudePermissionMenu, claudePermissionMenu}}
	r := Deliver(f.rawIO(), Opts{Pane: "%1", HasComposer: true, DeliverTimeout: 4}, "run the tests")
	if r.State != StateRefusedWaiting || !strings.HasPrefix(r.Evidence, EvidenceMenuOpen) {
		t.Fatalf("got %+v; want refused-waiting with the menu evidence", r)
	}
	if f.pasteCalls != 0 || f.enterCalls != 0 {
		t.Fatalf("typed into a menu: pastes=%d enters=%d", f.pasteCalls, f.enterCalls)
	}
	f = &fakeIO{caps: []string{claudePermissionMenu, claudePermissionMenu, claudePermissionMenu}}
	ok, refused := PasteAndSubmit(f.rawIO(), Opts{Pane: "%1", HasComposer: true}, "run the tests")
	if ok || refused != StateRefusedWaiting {
		t.Fatalf("PasteAndSubmit = %v, %q; want refused-waiting", ok, refused)
	}
	// Someone's real text is still a draft.
	typed := boxDraft("half a sentence the user is writing")
	f = &fakeIO{caps: []string{typed, typed, typed}}
	if r := Deliver(f.rawIO(), Opts{Pane: "%1", HasComposer: true, DeliverTimeout: 4}, "run the tests"); r.State != StateRefusedDraft {
		t.Fatalf("a typed draft: got %+v, want refused-draft", r)
	}
}

// A folded paste that left the box for an empty one after Enter, with nothing on screen
// to confirm it (its chip scrolled out of the history), most likely went: the result is
// failed with that evidence, and the interlock record STAYS, so a retry is not sent twice.
func TestDeliver_ChipLeftTheBox_KeepsTheInterlock(t *testing.T) {
	chip := boxDraft("[Pasted text #1 +3 lines]")
	gone := boxEmpty("other output; our chip scrolled away")
	forgot := false
	f := &fakeIO{caps: []string{chip, gone, gone, gone, gone}}
	dio := f.io()
	dio.ForgetSend = func(string) { forgot = true }
	r := Deliver(dio, Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 6}, multiText)
	if r.Delivered || r.State != StateFailed || !strings.HasPrefix(r.Evidence, EvidenceChipLeftBox) {
		t.Fatalf("got %+v; want failed with the chip-left evidence", r)
	}
	if forgot {
		t.Fatal("the interlock was dropped for a paste that most likely went; a retry would send it twice")
	}
	// A chip REPLACED by other text (not an empty box) is not that case: the record goes.
	other := boxDraft("something else the user typed")
	f = &fakeIO{caps: []string{chip, other, other, other, other}}
	dio = f.io()
	forgot = false
	dio.ForgetSend = func(string) { forgot = true }
	if r := Deliver(dio, Opts{Pane: "%1", HookEquipped: false, DeliverTimeout: 6}, multiText); strings.HasPrefix(r.Evidence, EvidenceChipLeftBox) || !forgot {
		t.Fatalf("a chip replaced by text: got %+v forgot=%v; want an ordinary failure that drops the record", r, forgot)
	}
}

// The guard's menu wording does not change what a plain send may do: "1" answers the menu
// as it always did (agent-dispatch: "A plain send answers the menu").
func TestDeliver_AnsweringTheMenuStillGoesThrough(t *testing.T) {
	f := &fakeIO{caps: []string{claudePermissionMenu, claudePermissionMenu, claudePermissionMenu, boxEmpty("⏺ Bash(rm -f probe.txt)")}}
	r := Deliver(f.rawIO(), Opts{Pane: "%1", HasComposer: true, DeliverTimeout: 4}, "1")
	if r.State == StateRefusedWaiting || r.State == StateRefusedDraft || f.pasteCalls == 0 || f.enterCalls != 1 {
		t.Fatalf("an answer to the menu was refused: %+v (pastes=%d)", r, f.pasteCalls)
	}
}

// claudeQuestionWithPreview is Claude Code's question with a preview pane, shaped like the
// frame %6 saved: the options sit beside the preview, 20-odd lines above the key hints, and
// a rule closes the hints, so the region read takes "Chat about this" and the hints as the
// box's draft.
func claudeQuestionWithPreview(below string) string {
	rule := "────────────────────────────────────────────────────────\n"
	return rule +
		" ☐ Layout\n\n" +
		"Which layout marks the current Mac?\n\n" +
		"❯ 1. Check mark + status line     ┌──────────────────────────┐\n" +
		"  2. Filled or hollow dot          │ MY MACS                  │\n" +
		strings.Repeat("                                   │                          │\n", 13) +
		"                                   └──────────────────────────┘\n\n" +
		"                                   Notes: press n to add notes\n\n" +
		rule +
		"  Chat about this\n\n" +
		"Enter to select · ↑/↓ to navigate · n to add notes · Esc to cancel\n" +
		rule + below
}

// A question whose options are out of the strict detector's window is still a menu by its
// key hints in the box: refused as waiting, not as someone's draft (%6's live catch of
// #1341). Also with a status bar under it, which pushed the hints out of a fixed window.
func TestDeliver_QuestionWithPreviewIsNotADraft(t *testing.T) {
	for name, screen := range map[string]string{
		"as seen":           claudeQuestionWithPreview(""),
		"with a status bar": claudeQuestionWithPreview("  ⏵⏵ accept edits on\n  ctx 41%\n  gtmux dev\n"),
	} {
		t.Run(name, func(t *testing.T) {
			_, draft, structured := SplitInputRegion(screen)
			if !structured || !menuHints(draft) {
				t.Fatalf("fixture no longer reads the hints as the box's draft (structured=%v draft=%q); the test proves nothing", structured, draft)
			}
			f := &fakeIO{caps: []string{screen, screen, screen}}
			r := Deliver(f.rawIO(), Opts{Pane: "%1", HasComposer: true, DeliverTimeout: 4}, "run the tests")
			if r.State != StateRefusedWaiting || !strings.HasPrefix(r.Evidence, EvidenceMenuOpen) || f.pasteCalls != 0 {
				t.Fatalf("got %+v (pastes=%d); want refused-waiting with the menu evidence", r, f.pasteCalls)
			}
		})
	}
}

// The hints quoted in the transcript, above a real half-typed draft, are not a menu: the
// draft is still someone's text (%6's counterexample to the screen-window rule).
func TestDeliver_QuotedMenuHintsAboveADraftAreNotAMenu(t *testing.T) {
	// The quoted line sits right above the box, within the screen's last four lines.
	screen := "agent output\nEnter to select · ↑/↓ to navigate · Esc to cancel\n" +
		"╭────────────────────────────────────────╮\n" +
		"│ ❯ my half-typed note │\n" +
		"╰────────────────────────────────────────╯"
	f := &fakeIO{caps: []string{screen, screen, screen}}
	r := Deliver(f.rawIO(), Opts{Pane: "%1", HasComposer: true, DeliverTimeout: 4}, "run the tests")
	if r.State != StateRefusedDraft {
		t.Fatalf("got %+v; want refused-draft: the box holds someone's text", r)
	}
}

func TestMenuHints(t *testing.T) {
	for draft, want := range map[string]bool{
		"Allow once\n↑/↓ Navigate · Enter Confirm": true,
		"Navigate to another tab":                  false,
		"Chat about this\n\nEnter to select · ↑/↓ to navigate · n to add notes · Esc to cancel": true,
		"Enter to select · Esc to cancel":  true,
		"my half-typed note":               false,
		"Press Enter to select a file":     false,
		"Enter to select the right option": false,
		"":                                 false,
	} {
		if got := menuHints(draft); got != want {
			t.Errorf("menuHints(%.40q) = %v, want %v", draft, got, want)
		}
	}
}

func TestDeliverRefusesInlineSurveyAsWaitingNotDraft(t *testing.T) {
	screen := strings.Join([]string{
		"────────────────────────────────────────────────────────────",
		"> previous submitted instruction",
		"",
		"○ Thought for 5.0s",
		"⚠ NOT_FOUND (code 404): Requested entity was not found.",
		"",
		" How's the CLI experience so far? Help us improve:",
		" [1] Good  [2] Fine  [3] Bad  [0] Skip",
		"",
		"? for shortcuts                                    auto · Model · high",
	}, "\n")
	f := &fakeIO{caps: []string{screen, screen, screen}}
	r := Deliver(f.rawIO(), Opts{Pane: "%33", HasComposer: true, DeliverTimeout: 4}, "continue")
	if r.State != StateRefusedWaiting || !strings.HasPrefix(r.Evidence, EvidenceMenuOpen) {
		t.Fatalf("Deliver on inline survey = %+v, want StateRefusedWaiting with %q", r, EvidenceMenuOpen)
	}
	if f.pasteCalls != 0 || f.enterCalls != 0 {
		t.Fatalf("must not paste or press Enter into inline survey: pastes=%d enters=%d", f.pasteCalls, f.enterCalls)
	}
	// Answering the inline survey with one of its option digits ("0") still goes through.
	f = &fakeIO{caps: []string{screen, screen, screen, boxEmpty("survey dismissed")}}
	r = Deliver(f.rawIO(), Opts{Pane: "%33", HasComposer: true, DeliverTimeout: 4}, "0")
	if r.State == StateRefusedWaiting || r.State == StateRefusedDraft || f.pasteCalls == 0 {
		t.Fatalf("answering inline survey with 0 was refused: %+v (pastes=%d)", r, f.pasteCalls)
	}
}

func TestGTS001SubmissionProof(t *testing.T) {
	if SubmissionDraftMatches("applyupdate", "apply update") || freshHistory("› apply update", "", "apply", true) || !freshHistory("› apply", "", "apply", true) {
		t.Fatal("short prompt boundary lost")
	}
	changed := &fakeIO{caps: []string{boxDraft("[Pasted text #1]"), boxDraft("[Pasted text #2]")}}
	if r := PasteAndSubmitResult(changed.io(), Opts{HasComposer: true}, taskText); r.Submitted() || changed.enterCalls != 0 {
		t.Fatal("submitted a replacement chip")
	}
	opts := Opts{Pane: "%1", HasComposer: true, DeliverTimeout: 4}
	for _, d := range []string{taskText + " extra", "[Pasted text #1]", taskText} {
		f := &fakeIO{preDraft: d}
		if r := PasteAndSubmitResult(f.io(), opts, taskText); r.Submitted() || f.pasteCalls != 0 {
			t.Fatalf("appended to %q", d)
		}
	}
	for _, after := range []string{taskText, "queued messages", boxEmpty("queued messages " + taskText)} {
		before := "queued messages " + taskText + "\n" + boxDraft(taskText)
		f := &fakeIO{caps: []string{before, before, after}}
		if r := Deliver(f.io(), opts, taskText); r.Delivered || r.State == StateQueued || f.enterCalls != 1 {
			t.Errorf("stale evidence %+v", r)
		}
	}
	f := &fakeIO{caps: []string{boxDraft(taskText), boxDraft(taskText + " edit")}}
	if r := PasteAndSubmitResult(f.io(), opts, taskText); r.Submitted() || f.enterCalls != 0 {
		t.Fatal("submitted user edit")
	}
	for _, frame := range []string{"unknown", boxEmpty("")} {
		f := &fakeIO{caps: []string{boxDraft("imp"), boxDraft("imp"), frame}}
		io := f.rawIO()
		if frame != "unknown" {
			io.ClearDraft = func() error { return errUnconfirmedPaste }
		}
		if clearedForRetry(io, opts, taskText) {
			t.Fatal("unsafe clear allowed retry")
		}
	}
	for _, foreign := range []string{"edit", "imp and more"} {
		f := &fakeIO{caps: []string{boxDraft(foreign)}}
		if clearedForRetry(f.rawIO(), opts, taskText) || f.clearCalls != 0 {
			t.Fatal("cleared unowned draft")
		}
	}
	for _, e := range []Ev{{Seq: 3, DispatchHash: PayloadHash("%1", taskText)}, {Seq: 4, DispatchHash: "other"}, {Seq: 4, DispatchHash: PayloadHash("%1", taskText)}} {
		e.Kind, e.Head = EvSubmit, NormalizeNeedle(taskText)
		f := &fakeIO{evs: []Ev{e}}
		io := f.io()
		io.EventCursor = func() int64 { return 3 }
		opts.HookEquipped = true
		if submitConfirmed(io, opts, e.Head, 0, 3, taskText) != (e.Seq == 4 && e.DispatchHash != "other") {
			t.Fatal(e)
		}
	}
}
