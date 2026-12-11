package events

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tinyCap points HOME at a temp dir and sets a tiny eventsCapMB so rotation is
// reachable in a test without writing 20 MB. Returns the cap in bytes.
func tinyCap(t *testing.T, mb int) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	// state.Dir() = HOME/.local/share/gtmux
	if err := os.MkdirAll(filepath.Join(home, ".config", "gtmux"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config", "gtmux", "config.json"),
		[]byte(`{"eventsCapMB":`+itoaTest(mb)+`}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAppendAndRead(t *testing.T) {
	tinyCap(t, 20)
	now := time.Now().Unix()
	Append(Record{Ts: now - 100, Event: "UserPromptSubmit", State: "working", Loc: "a:0.0", Agent: "Claude Code"})
	Append(Record{Ts: now - 10, Event: "Waiting", State: "waiting", Kind: "permission", Loc: "b:0.0"})

	all := Read(0, now)
	if len(all) != 2 {
		t.Fatalf("read all = %d, want 2", len(all))
	}
	if all[1].Kind != "permission" || all[1].State != "waiting" {
		t.Errorf("record 2 = %+v", all[1])
	}
	// --since window drops the old one
	recent := Read(60, now)
	if len(recent) != 1 || recent[0].Loc != "b:0.0" {
		t.Errorf("since 60s = %+v", recent)
	}
}

func TestAppendReportsUnwritableJournal(t *testing.T) {
	tinyCap(t, 20)
	if err := os.MkdirAll(Path(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := appendChecked(Record{Ts: time.Now().Unix(), Event: "Stop"}); err == nil {
		t.Fatal("an event path occupied by a directory must report the failed append")
	}
}

func TestAppendReportsUnwritableSequenceCounter(t *testing.T) {
	tinyCap(t, 20)
	if err := os.MkdirAll(seqPath(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := appendChecked(Record{Ts: time.Now().Unix(), Event: "Stop"}); err == nil {
		t.Fatal("an unavailable sequence counter must stop the append and report failure")
	}
}

func TestRotation(t *testing.T) {
	// cap 0 disables; use a 1-MB cap and write >1 MB to force a rotation.
	tinyCap(t, 1)
	now := time.Now().Unix()
	big := Record{Ts: now, Event: "Stop", State: "idle", Loc: "x:0.0", Agent: "Claude Code",
		Session: string(make([]byte, 400))} // ~fat line
	for i := 0; i < 4000; i++ { // ~4000 × ~450B ≈ 1.8 MB → crosses the 1 MB cap
		Append(big)
	}
	// The active file must be under the cap, and the rotated generation exists.
	fi, err := os.Stat(Path())
	if err != nil || fi.Size() >= (1<<20) {
		t.Fatalf("active file not rotated under cap: size=%d err=%v", fi.Size(), err)
	}
	if _, err := os.Stat(rotatedPath()); err != nil {
		t.Fatalf("rotated generation missing: %v", err)
	}
	// Read spans both generations (recent window still returns records).
	if len(Read(0, now)) == 0 {
		t.Error("Read across generations returned nothing")
	}
}

func TestCapZeroDisables(t *testing.T) {
	tinyCap(t, 0)
	Append(Record{Ts: 1, Event: "Stop", State: "idle"})
	if _, err := os.Stat(Path()); err == nil {
		t.Error("cap 0 should disable the log (no file written)")
	}
}

func TestFollowStreamsNewAndSurvivesRotation(t *testing.T) {
	tinyCap(t, 1)
	now := time.Now().Unix()
	Append(Record{Ts: now, Event: "old", State: "working", Loc: "seed"}) // pre-existing tail (skipped by follow)

	got := make(chan Record, 100)
	stop := make(chan struct{})
	go Follow(0, now, func(r Record) { got <- r }, stop)
	time.Sleep(300 * time.Millisecond) // let it open + seek to end

	Append(Record{Ts: now, Event: "new1", State: "working", Loc: "live1"})
	select {
	case r := <-got:
		if r.Event != "new1" {
			t.Fatalf("first followed = %q, want new1", r.Event)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("follow did not emit a new append")
	}

	// Force a rotation, then append — the follower must re-open and keep emitting.
	_ = os.Rename(Path(), rotatedPath())
	Append(Record{Ts: now, Event: "afterRotate", State: "idle", Loc: "live2"})
	select {
	case r := <-got:
		if r.Event != "afterRotate" {
			t.Fatalf("post-rotation followed = %q, want afterRotate", r.Event)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("follow did not survive rotation")
	}
	close(stop)
}

// Severity is a deterministic tier over lifecycle records: a wait and an "asking"
// turn-end are important; a "report" turn-end and session lifecycle are notable;
// prompt submissions and ticks are routine.
func TestSeverity(t *testing.T) {
	cases := []struct {
		name string
		r    Record
		want string
	}{
		{"waiting-needs-user", Record{Event: "Waiting", Kind: "permission"}, SevImportant},
		{"asking-turn-end", Record{Event: "Stop", Class: "asking"}, SevImportant},
		{"crashed-turn", Record{Event: "StopFailure"}, SevImportant},
		{"report-turn-end", Record{Event: "Stop", Class: "report"}, SevNotable},
		{"stop-no-class", Record{Event: "Stop"}, SevNotable},
		{"session-start", Record{Event: "SessionStart"}, SevNotable},
		{"precompact", Record{Event: "PreCompact"}, SevNotable},
		{"notification", Record{Event: "Notification"}, SevRoutine},
		{"waiting-no-kind", Record{Event: "Waiting"}, SevNotable},
		// A submitted INSTRUCTION is a fleet change, not chatter (hq-attention-stream):
		// it was routine while the playbook called `--severity important` "the attention
		// stream", so an HQ following its own playbook could not see what the user told
		// a session to do.
		{"instruction-submit", Record{Event: "UserPromptSubmit", Origin: OriginInstruction}, SevNotable},
		// A payload the user did not author (a harness block, our own wake line echoed
		// back) is not an act — and a legacy record has no origin at all, so it keeps
		// reading exactly as it did before the field existed.
		{"injected-submit", Record{Event: "UserPromptSubmit"}, SevRoutine},
	}
	for _, c := range cases {
		if got := Severity(c.r); got != c.want {
			t.Errorf("%s: Severity = %q, want %q", c.name, got, c.want)
		}
	}
}

// Severity ranks URGENCY, not relevance: an instruction is maximally relevant and yet
// nobody is blocked on HQ reading it, so it must NOT reach the escalation tier — that
// one is triaged first and survives `gtmux quiet`, and burying it buries the pane that
// is actually blocked.
func TestSeverity_InstructionIsNotAnEscalation(t *testing.T) {
	instr := Severity(Record{Event: "UserPromptSubmit", Origin: OriginInstruction})
	if SeverityRank(instr) >= SeverityRank(SevImportant) {
		t.Fatalf("an instruction must rank below the escalation tier; got %q", instr)
	}
	if SeverityRank(instr) <= SeverityRank(SevRoutine) {
		t.Fatalf("…and above routine, or a pull-side HQ cannot see it; got %q", instr)
	}
}

// Rank orders the tiers for "this level and above"; an empty/legacy value ranks routine.
func TestSeverityRank(t *testing.T) {
	if !(SeverityRank(SevRoutine) < SeverityRank(SevNotable) &&
		SeverityRank(SevNotable) < SeverityRank(SevImportant)) {
		t.Error("severity ranks must be routine < notable < important")
	}
	if SeverityRank("") != 0 || SeverityRank("bogus") != 0 {
		t.Error("an empty/unknown severity must rank as routine (0)")
	}
}

// Append stamps the tier at the source and round-trips it; an explicit value is kept.
func TestAppendStampsSeverity(t *testing.T) {
	tinyCap(t, 20)
	now := time.Now().Unix()
	Append(Record{Ts: now, Event: "Waiting", State: "waiting", Kind: "plan", Loc: "a:0.0"})
	Append(Record{Ts: now, Event: "UserPromptSubmit", State: "working", Loc: "b:0.0"})
	Append(Record{Ts: now, Event: "Stop", State: "idle", Loc: "c:0.0", Severity: SevImportant}) // explicit kept

	all := Read(0, now)
	if len(all) != 3 {
		t.Fatalf("read = %d, want 3", len(all))
	}
	if all[0].Severity != SevImportant {
		t.Errorf("waiting stamped %q, want important", all[0].Severity)
	}
	if all[1].Severity != SevRoutine {
		t.Errorf("prompt stamped %q, want routine", all[1].Severity)
	}
	if all[2].Severity != SevImportant {
		t.Errorf("explicit severity clobbered: %q", all[2].Severity)
	}
}

// A gtmux control record is bookkeeping, not fleet activity — the distinction the HQ
// maintenance sensors use to avoid feeding their own gates (hq-maintenance-triggers).
func TestIsControl(t *testing.T) {
	if !IsControl(Record{Event: "gtmux:distill"}) || !IsControl(Record{Event: "gtmux:self-check"}) {
		t.Error("gtmux:* records must classify as control")
	}
	for _, ev := range []string{"Stop", "Waiting", "UserPromptSubmit", "", "gtmux"} {
		if IsControl(Record{Event: ev}) {
			t.Errorf("%q must NOT classify as a control record", ev)
		}
	}
}

// A control record carries no pane/loc/state columns, so the shared formatter must render
// its tag + event + summary instead of a row of blanks — otherwise a maintenance trigger
// is in `gtmux events` but unreadable, which is no audit trail at all.
func TestFormatControlRecord(t *testing.T) {
	line := Format(Record{Ts: 1_700_000_000, Event: "gtmux:distill",
		Summary: "due (weekly) — distil the period into the KB", Severity: SevNotable})
	for _, want := range []string{"[CONTROL gtmux:distill]", "due (weekly)"} {
		if !strings.Contains(line, want) {
			t.Errorf("Format = %q, want it to contain %q", line, want)
		}
	}
	// An ordinary lifecycle record keeps the column layout untouched.
	if got := Format(Record{Ts: 1_700_000_000, Event: "Stop", State: "idle", Loc: "web:1.0",
		Agent: "claude", Pane: "%3"}); !strings.Contains(got, "web:1.0") ||
		strings.Contains(got, "CONTROL") {
		t.Errorf("lifecycle Format = %q, want the ordinary columns", got)
	}
}

func TestParseHelpers(t *testing.T) {
	if clock(0) != "--:--:--" {
		t.Error("clock(0)")
	}
	if pad("ab", 4) != "ab  " {
		t.Errorf("pad = %q", pad("ab", 4))
	}
}

func itoaTest(n int) string {
	if n == 0 {
		return "0"
	}
	b := []byte{}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// TestOverCeiling: the active log growing past ~2× cap (rotation not firing) is the
// self-check sensor's LLM-free "log broken" probe.
func TestOverCeiling(t *testing.T) {
	tinyCap(t, 1) // 1 MB cap → ceiling ~2 MB
	now := time.Now().Unix()
	if OverCeiling() {
		t.Error("empty log should not be over ceiling")
	}
	// A normal append (rotation keeps the active file small) stays under ceiling.
	Append(Record{Ts: now, Event: "Stop", State: "idle", Loc: "a:0.0"})
	if OverCeiling() {
		t.Error("a small active log should not be over ceiling")
	}
	// Simulate rotation failing: write a >2MB active file directly.
	big := make([]byte, 3<<20)
	for i := range big {
		big[i] = 'x'
	}
	if err := os.WriteFile(Path(), big, 0o644); err != nil {
		t.Fatal(err)
	}
	if !OverCeiling() {
		t.Error("a 3MB active file over a 1MB cap should be over ceiling")
	}
}

func TestR3H005_AppendStampsMissingTsAndPreservesExplicitTs(t *testing.T) {
	tinyCap(t, 20)
	before := time.Now().Unix()
	Append(Record{Event: "gtmux:audit:hq-notify", Pane: "%7", Summary: "suppressed:quiet · harm=medium · Build"})
	after := time.Now().Unix()
	const explicitTs = int64(1_700_000_123)
	Append(Record{Ts: explicitTs, Event: "gtmux:audit:hq-proposal", Summary: "approve p1 (approved)"})

	all := Read(0, after)
	if len(all) != 2 {
		t.Fatalf("read all = %d, want 2", len(all))
	}
	if all[0].Ts < before || all[0].Ts > after {
		t.Fatalf("missing Ts was not stamped defensively: got %d, want in [%d, %d]", all[0].Ts, before, after)
	}
	if all[1].Ts != explicitTs {
		t.Fatalf("explicit Ts was overwritten: got %d, want %d", all[1].Ts, explicitTs)
	}
	// Time-windowed Read must see the auto-stamped record.
	recent := Read(60, after)
	if len(recent) != 1 || recent[0].Event != "gtmux:audit:hq-notify" {
		t.Fatalf("windowed Read missed auto-stamped record: %+v", recent)
	}
}
