package hq

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/mine"
)

// TestFreshHQBootstrapAnchorsUnsetBaselines verifies HCA-001: initializing a
// brand-new HQ home anchors unset consumption, distill, self-check, and tick
// baselines to (now, latestSeq) and clears pre-HQ tick tally without overwriting
// already-initialized cursors on an existing HQ home.
func TestFreshHQBootstrapAnchorsUnsetBaselines(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := int64(20_000_000)

	// Simulate pre-HQ usage: historical events and pre-HQ tick outcomes exist,
	// while HQ has never run before.
	for i := 0; i < 5; i++ {
		events.Append(events.Record{
			Ts:       now - 86400 + int64(i),
			Event:    "Stop",
			State:    "idle",
			Pane:     "%10",
			Severity: events.SevNotable,
		})
	}
	hqwake.AddOutcome("done")
	hqwake.AddOutcome("gone")

	latestSeq := events.CurrentSeq()
	if latestSeq < 5 {
		t.Fatalf("expected >=5 historical events, got %d", latestSeq)
	}
	if hqwake.Consumed() != hqwake.WatermarkUnset {
		t.Fatalf("precondition: expected unset watermark, got %d", hqwake.Consumed())
	}
	if hqwake.TallyCount() != 2 {
		t.Fatalf("precondition: expected 2 pre-HQ tally outcomes, got %d", hqwake.TallyCount())
	}

	bootstrapHQBaselines(now, latestSeq)

	if got := hqwake.Consumed(); got != latestSeq {
		t.Errorf("consumed watermark = %d, want %d", got, latestSeq)
	}
	distillAt, distillSeq := readDistillMark()
	if distillAt != now || distillSeq != latestSeq {
		t.Errorf("distill mark = (%d, %d), want (%d, %d)", distillAt, distillSeq, now, latestSeq)
	}
	if got := readSelfCheckAt(); got != now {
		t.Errorf("self-check mark = %d, want %d", got, now)
	}
	if got := hqwake.TallyCount(); got != 0 {
		t.Errorf("pre-HQ tally count = %d, want 0 after bootstrap anchor", got)
	}
	if hqwake.TickDue(now, hqwake.Defaults()) {
		t.Errorf("tick must not be due immediately after fresh bootstrap")
	}

	// Simulate an existing HQ home whose cursors have moved independently, then
	// verify a repeat bootstrapHQBaselines call never clobbers them.
	hqwake.Consume(latestSeq + 10)
	writeDistillMark(now+100, latestSeq+8)
	writeSelfCheckAt(now + 200)
	hqwake.AddOutcome("done")

	bootstrapHQBaselines(now+9999, latestSeq+999)

	if got := hqwake.Consumed(); got != latestSeq+10 {
		t.Errorf("existing consumed watermark overwritten: got %d, want %d", got, latestSeq+10)
	}
	distillAt, distillSeq = readDistillMark()
	if distillAt != now+100 || distillSeq != latestSeq+8 {
		t.Errorf("existing distill mark overwritten: got (%d, %d), want (%d, %d)",
			distillAt, distillSeq, now+100, latestSeq+8)
	}
	if got := readSelfCheckAt(); got != now+200 {
		t.Errorf("existing self-check mark overwritten: got %d, want %d", got, now+200)
	}
	if got := hqwake.TallyCount(); got != 1 {
		t.Errorf("existing post-bootstrap tally cleared: got %d, want 1", got)
	}
}

// TestStartupCooldownDefersStandingSensors verifies HCA-002: during the 5-minute
// startup cooldown after HQ starts, standing/maintenance sensors defer cleanly
// without knocking or running background mining; once cooldown expires, normal
// evaluation resumes.
func TestStartupCooldownDefersStandingSensors(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t0 := int64(30_000_000)

	if err := os.MkdirAll(hqKnowledgeDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	hqwake.Consume(0)
	events.Append(events.Record{
		Ts:       t0 - 10,
		Event:    "Stop",
		State:    "idle",
		Pane:     "%16",
		Severity: events.SevNotable,
	})
	hqwake.AddOutcome("done")

	recordHQStarted(t0)

	// Inside the 5-minute cooldown window: every standing/maintenance sensor defers.
	inside := t0 + 60
	if !inStartupCooldown(inside) {
		t.Fatalf("expected inStartupCooldown(%d) == true", inside)
	}
	unreadSensorFor(testHQPane, inside)
	unreadSensorFor(testHQPane, inside+hqwake.Defaults().UnreadDebounceSec)
	hqSummaryTick(inside)
	distillSensor(inside)
	selfCheckSensor(inside)
	mineSensor(inside)

	if knocks := queuedWakes(t); len(knocks) != 0 {
		t.Fatalf("standing sensors must not enqueue wakes inside startup cooldown, got %v", knocks)
	}
	if got := mine.LastPassAt(mineDir()); got != 0 {
		t.Errorf("mineSensor must defer during startup cooldown, got LastPassAt=%d", got)
	}
	if got := hqwake.TallyCount(); got != 1 {
		t.Errorf("hqSummaryTick must not consume tally during cooldown, got %d", got)
	}

	// After the 5-minute cooldown expires: normal evaluation resumes.
	after := t0 + int64(hqStartupCooldown/time.Second) + 60
	if inStartupCooldown(after) {
		t.Fatalf("expected inStartupCooldown(%d) == false after 5m", after)
	}
	unreadSensorFor(testHQPane, after)
	unreadSensorFor(testHQPane, after+hqwake.Defaults().UnreadDebounceSec)
	if knocks := takeUnreadKnocks(t); len(knocks) != 1 {
		t.Fatalf("expected unreadSensor to resume after cooldown, got %d knocks: %v", len(knocks), knocks)
	}
	mineSensor(after)
	if got := mine.LastPassAt(mineDir()); got == 0 {
		t.Errorf("expected mineSensor to run once cooldown expired")
	}
}

// TestUnreadLongAbsenceSwitchesToSnapshotRebuild verifies HCA-003: a small fresh
// unread delta emits a normal `--since-seq` pull hint, while either >200 unconsumed
// events or an oldest unconsumed event >=6h old switches to snapshot rebuild+ack
// guidance even when there is no sequence gap.
func TestUnreadLongAbsenceSwitchesToSnapshotRebuild(t *testing.T) {
	// (a) Small fresh delta (<200 events, <6h old, no gap) -> ordinary pull.
	t.Run("small fresh delta pulls normally", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		now := int64(40_000_000)
		hqwake.Consume(0)
		for i := 0; i < 3; i++ {
			events.Append(events.Record{
				Ts:       now - 60 + int64(i),
				Event:    "Stop",
				State:    "idle",
				Pane:     "%21",
				Severity: events.SevNotable,
			})
		}
		tally := unreadScan(0, testHQPane)
		if tally.Gap {
			t.Fatalf("expected no sequence gap")
		}
		if unreadNeedsRebuild(tally, now) {
			t.Fatalf("small fresh delta must not trigger rebuild: %+v", tally)
		}
		line := unreadKnockLine(0, now, tally)
		if !strings.Contains(line, "pull: gtmux events --since-seq 0 --json") {
			t.Errorf("expected ordinary pull hint, got %q", line)
		}
	})

	// (b) >200 unconsumed events with no sequence gap -> snapshot rebuild+ack.
	t.Run("over 200 events triggers rebuild", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		now := int64(40_000_000)
		hqwake.Consume(0)
		for i := 0; i < unreadRebuildCountCap+5; i++ {
			events.Append(events.Record{
				Ts:       now - 30,
				Event:    "Stop",
				State:    "idle",
				Pane:     "%22",
				Severity: events.SevRoutine,
			})
		}
		tally := unreadScan(0, testHQPane)
		if tally.Gap {
			t.Fatalf("expected no sequence gap in count-cap test")
		}
		if !unreadNeedsRebuild(tally, now) {
			t.Fatalf("expected rebuild for %d unconsumed events", tally.N)
		}
		line := unreadKnockLine(0, now, tally)
		wantAck := "rebuild: gtmux digest --json → gtmux events --ack " + strconv.FormatInt(tally.MaxSeq, 10)
		if !strings.Contains(line, wantAck) {
			t.Errorf("line %q must contain %q", line, wantAck)
		}
		if strings.Contains(line, "--since-seq") {
			t.Errorf("rebuild line must not suggest raw --since-seq replay: %q", line)
		}
	})

	// (c) Small count whose oldest event is >=6h old with no gap -> snapshot rebuild+ack.
	t.Run("oldest event >=6h triggers rebuild", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		now := int64(40_000_000)
		hqwake.Consume(0)
		events.Append(events.Record{
			Ts:       now - 7*3600,
			Event:    "Stop",
			State:    "idle",
			Pane:     "%23",
			Severity: events.SevNotable,
		})
		events.Append(events.Record{
			Ts:       now - 10,
			Event:    "Stop",
			State:    "idle",
			Pane:     "%23",
			Severity: events.SevNotable,
		})
		tally := unreadScan(0, testHQPane)
		if tally.Gap {
			t.Fatalf("expected no sequence gap in age-cutoff test")
		}
		if tally.OldestTs != now-7*3600 {
			t.Fatalf("OldestTs = %d, want %d", tally.OldestTs, now-7*3600)
		}
		if !unreadNeedsRebuild(tally, now) {
			t.Fatalf("expected rebuild when oldest unread event is 7h old")
		}
		line := unreadKnockLine(0, now, tally)
		wantAck := "rebuild: gtmux digest --json → gtmux events --ack " + strconv.FormatInt(tally.MaxSeq, 10)
		if !strings.Contains(line, wantAck) {
			t.Errorf("line %q must contain %q", line, wantAck)
		}
	})
}

// TestAutoMineColdStartBoundsAndCandidateCap verifies HCA-005: automatic cold-start
// mining bounds its initial lookback to 24h (while warm passes keep the 30d window),
// and capAutoMinedCandidates retains the 15 newest candidates in deterministic order
// while uncapped (limit=0) manual passes preserve all candidates.
func TestAutoMineColdStartBoundsAndCandidateCap(t *testing.T) {
	if got := mineAutoWindow(0); got != 24*time.Hour {
		t.Errorf("cold-start automatic mine window = %v, want 24h", got)
	}
	if got := mineAutoWindow(1_700_000_000); got != mineDefaultWindow {
		t.Errorf("warm automatic mine window = %v, want %v", got, mineDefaultWindow)
	}

	// Build 25 synthetic candidates with varied non-monotonic timestamps.
	in := make([]mine.Candidate, 25)
	for i := range in {
		// Interleave newer and older timestamps so ordering preservation is tested.
		ts := int64(1000 + ((i * 7) % 25))
		in[i] = mine.Candidate{
			ID:   "c" + strconv.Itoa(i),
			At:   ts,
			Line: "lesson " + strconv.Itoa(i),
		}
	}

	// Manual CLI pass (limit=0) stays uncapped.
	if got := capAutoMinedCandidates(in, 0); len(got) != len(in) {
		t.Fatalf("manual uncapped pass returned %d candidates, want %d", len(got), len(in))
	}

	// Automatic pass caps to the 15 newest candidates (timestamps 1010..1024).
	capped := capAutoMinedCandidates(in, mineAutoCandidateCap)
	if len(capped) != mineAutoCandidateCap {
		t.Fatalf("capped count = %d, want %d", len(capped), mineAutoCandidateCap)
	}
	for _, c := range capped {
		if c.At < 1010 {
			t.Errorf("expected only the 15 newest candidates (At >= 1010), got %+v", c)
		}
	}

	// Verify deterministic original relative order is preserved across repeated runs.
	capped2 := capAutoMinedCandidates(in, mineAutoCandidateCap)
	for i := range capped {
		if capped[i].ID != capped2[i].ID {
			t.Fatalf("non-deterministic cap order at index %d: %s vs %s", i, capped[i].ID, capped2[i].ID)
		}
	}
}
