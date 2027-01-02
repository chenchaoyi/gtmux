package hqnudge

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/driver"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestHWR001_PrePasteGuardRaceReturnsClaimCleanly(t *testing.T) {
	for _, mode := range []string{"busy", "draft"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			f := &fake{}
			x := f.io()
			busy := false
			captureCalls := 0
			x.busy = func(string) bool { return busy }
			origCapture := x.capture
			x.capture = func(pane string) string {
				captureCalls++
				// Captures 1-2: drain() two-frame reach; Capture 3: deliverPayload() single-frame pre-paste check.
				// Trip the guard right before deliverPayload() runs its own pre-paste check.
				if captureCalls == 3 {
					if mode == "busy" {
						busy = true
					} else {
						f.draft = "user started typing"
					}
				}
				return origCapture(pane)
			}

			deliver(x, "%hq", "» ◆ gtmux·goal-changed  demo:0.0 (%7) │ goal:\"keep going\"")
			if f.pastes != 0 || f.enters != 0 {
				t.Fatalf("pre-paste race must not touch terminal: pastes=%d enters=%d", f.pastes, f.enters)
			}
			if queuedCount(t) != 1 || legacyUncertainCount() != 0 || claimCount(t) != 0 {
				t.Fatalf("pre-paste race must return claim cleanly: queued=%d uncertain=%d claims=%d",
					queuedCount(t), legacyUncertainCount(), claimCount(t))
			}
			if readFailCount() != 0 {
				t.Fatalf("pre-paste abort must not increment failCount: fails=%d", readFailCount())
			}
			if files, err := os.ReadDir(attemptsDir()); err == nil && len(files) != 0 {
				t.Fatalf("pre-paste abort must clean up attempt record: %d left", len(files))
			}

			// Clear the guard and verify the returned entry delivers cleanly on the next drain.
			busy = false
			f.draft = ""
			x.capture = origCapture
			drain(x, "%hq")
			if f.pastes != 1 || f.enters != 1 || len(f.sent) != 1 || queuedCount(t) != 0 || legacyUncertainCount() != 0 {
				t.Fatalf("returned entry did not deliver cleanly: pastes=%d enters=%d sent=%d queued=%d uncertain=%d",
					f.pastes, f.enters, len(f.sent), queuedCount(t), legacyUncertainCount())
			}
		})
	}
}

func TestHWR002_PasteRenderAndAckSettleWindowsConfirmOnFirstAttempt(t *testing.T) {
	t.Run("delayed_paste_render", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		f := &fake{}
		x := f.io()
		pendingRender := ""
		pollsAfterPaste := 0
		origPaste := x.paste
		x.paste = func(pane, text string) error {
			f.pastes++
			pendingRender = text
			pollsAfterPaste = 0
			return nil
		}
		origCapture := x.capture
		x.capture = func(pane string) string {
			if pendingRender != "" {
				pollsAfterPaste++
				// Simulate TUI taking 3 capture frames to ingest bracketed paste and repaint composer.
				if pollsAfterPaste >= 3 {
					f.draft = pendingRender
					pendingRender = ""
				}
			}
			return origCapture(pane)
		}
		_ = origPaste

		deliver(x, "%hq", "» ◆ gtmux·goal-changed  demo:0.0 (%7) │ goal:\"delayed paste\"")
		if f.pastes != 1 || f.enters != 1 || len(f.sent) != 1 {
			t.Fatalf("delayed paste render must confirm on first attempt: pastes=%d enters=%d sent=%v",
				f.pastes, f.enters, f.sent)
		}
		if queuedCount(t) != 0 || stuckCount(t) != 0 || legacyUncertainCount() != 0 || readFailCount() != 0 {
			t.Fatalf("expected clean state: queued=%d stuck=%d uncertain=%d fails=%d",
				queuedCount(t), stuckCount(t), legacyUncertainCount(), readFailCount())
		}
	})

	t.Run("delayed_post_enter_ack", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		f := &fake{ackBlind: true}
		x := f.io()
		ackPolls := 0
		x.receipt = func(_, _ string, _ int64) driver.Verdict {
			ackPolls++
			// Receipt arrives on the 2nd post-Enter poll after composer already cleared.
			if ackPolls >= 2 {
				return driver.Confirmed
			}
			return driver.NoEvidence
		}

		deliver(x, "%hq", "» ▸ gtmux·done  demo:0.0 (%9) │ finished")
		if f.pastes != 1 || f.enters != 1 || len(f.sent) != 1 {
			t.Fatalf("delayed ack must confirm on first attempt: pastes=%d enters=%d sent=%v",
				f.pastes, f.enters, f.sent)
		}
		if queuedCount(t) != 0 || stuckCount(t) != 0 || legacyUncertainCount() != 0 || readFailCount() != 0 {
			t.Fatalf("expected clean state: queued=%d stuck=%d uncertain=%d fails=%d",
				queuedCount(t), stuckCount(t), legacyUncertainCount(), readFailCount())
		}
	})
}

func TestHWR003_BusyAfterPasteParksForEnterRepairAndUnblocksQueue(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	f := &fake{}
	x := f.io()
	busy := false
	x.busy = func(string) bool { return busy }
	origPaste := x.paste
	x.paste = func(pane, text string) error {
		if err := origPaste(pane, text); err != nil {
			return err
		}
		// HQ flips busy immediately after paste lands, before Enter can be sent.
		busy = true
		return nil
	}

	deliver(x, "%hq", "» ◆ gtmux·goal-changed  demo:0.0 (%7) │ first")
	if f.pastes != 1 || f.enters != 0 {
		t.Fatalf("busy after paste must not press Enter while busy: pastes=%d enters=%d", f.pastes, f.enters)
	}
	if stuckCount(t) != 1 || legacyUncertainCount() != 0 {
		t.Fatalf("busy after paste with exact draft must park .stuck for enter-repair: stuck=%d uncertain=%d",
			stuckCount(t), legacyUncertainCount())
	}
	if _, ok := readRepair(); !ok {
		t.Fatal("expected enter-repair record to be persisted")
	}

	// Queue a second wake while HQ is still busy; drain must wait without abandoning.
	enqueue(x, "» ▸ gtmux·done  demo:0.0 (%8) │ second")
	f.nano += int64(enterRepairBackoff)
	drain(x, "%hq")
	if f.enters != 0 || stuckCount(t) != 1 || legacyUncertainCount() != 0 {
		t.Fatalf("drain while still busy must hold repair cleanly: enters=%d stuck=%d uncertain=%d",
			f.enters, stuckCount(t), legacyUncertainCount())
	}

	// HQ returns idle: repair sends Enter-only, settles first wake, then yields before the next wake.
	busy = false
	x.paste = origPaste
	f.nano += int64(enterRepairBackoff)
	drain(x, "%hq")
	if len(f.sent) != 1 || queuedCount(t) != 1 {
		t.Fatal("repair must yield before the next batch")
	}
	x.busy = func(string) bool { return true }
	drain(x, "%hq")
	if f.pastes != 1 {
		t.Fatal("pasted during the recovered turn")
	}
	x.busy = nil
	drain(x, "%hq")
	if len(f.sent) != 2 || f.pastes != 2 || f.enters != 2 {
		t.Fatalf("expected repair Enter + second wake delivery: sent=%d pastes=%d enters=%d",
			len(f.sent), f.pastes, f.enters)
	}
	if !strings.Contains(f.sent[0], "first") || !strings.Contains(f.sent[1], "second") {
		t.Fatalf("unexpected delivery order: %q", f.sent)
	}
	if queuedCount(t) != 0 || stuckCount(t) != 0 || legacyUncertainCount() != 0 || readFailCount() != 0 {
		t.Fatalf("expected completely drained queue: queued=%d stuck=%d uncertain=%d fails=%d",
			queuedCount(t), stuckCount(t), legacyUncertainCount(), readFailCount())
	}
}

func TestHWR004_StrandedLegacyUncertainAndMidPasteCrashOrphanSelfHeal(t *testing.T) {
	t.Run("exhausted_fast_repair_rescues_after_cooldown", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		f := &fake{swallow: true}
		x := f.io()
		deliver(x, "%hq", "» ◆ gtmux·goal-changed  demo:0.0 (%7) │ stranded-batch")
		for i := 0; i < enterRepairMaxAttempts; i++ {
			f.nano += int64(enterRepairBackoff)
			drain(x, "%hq")
		}
		if _, ok := readRepair(); ok || legacyUncertainCount() != 1 || stuckCount(t) != 0 {
			t.Fatalf("precondition: expected exhausted repair parked as .legacy-uncertain; uncertain=%d stuck=%d",
				legacyUncertainCount(), stuckCount(t))
		}
		pastesBeforeRescue := f.pastes
		entersBeforeRescue := f.enters

		// Enqueue another wake behind the stranded draft.
		enqueue(x, "» ▸ gtmux·done  demo:0.0 (%12) │ queued-behind")

		// TUI recovers, but before cooldown expires rescue must wait.
		f.swallow = false
		f.nano += int64(5 * time.Second)
		drain(x, "%hq")
		if f.enters != entersBeforeRescue || legacyUncertainCount() != 1 {
			t.Fatalf("rescue must honor backoff cooldown: enters=%d (before %d) uncertain=%d",
				f.enters, entersBeforeRescue, legacyUncertainCount())
		}

		// Once cooldown elapses, rescue sends Enter-only, settles the stranded batch, and yields to the busy hook.
		f.nano += int64(legacyRescueBackoff(0))
		drain(x, "%hq")
		if len(f.sent) != 1 || queuedCount(t) != 1 {
			t.Fatal("repair must yield before the next batch")
		}
		x.busy = func(string) bool { return true }
		drain(x, "%hq")
		if f.pastes != 1 {
			t.Fatal("pasted during the recovered turn")
		}
		x.busy = nil
		drain(x, "%hq")
		if len(f.sent) != 2 {
			t.Fatalf("expected rescued batch + queued wake delivered, got sent=%q", f.sent)
		}
		if !strings.Contains(f.sent[0], "stranded-batch") || !strings.Contains(f.sent[1], "queued-behind") {
			t.Fatalf("unexpected delivery payloads: %q", f.sent)
		}
		if f.pastes != pastesBeforeRescue+1 {
			t.Fatalf("rescue must be Enter-only (one new paste only for queued-behind): pastes=%d before=%d",
				f.pastes, pastesBeforeRescue)
		}
		if queuedCount(t) != 0 || legacyUncertainCount() != 0 || claimCount(t) != 0 || readFailCount() != 0 {
			t.Fatalf("expected clean state after rescue: queued=%d uncertain=%d claims=%d fails=%d",
				queuedCount(t), legacyUncertainCount(), claimCount(t), readFailCount())
		}
	})

	t.Run("mid_paste_crash_orphan_self_heals", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		f := &fake{}
		x := f.io()
		origPaste := x.paste
		x.paste = func(pane, text string) error {
			if err := origPaste(pane, text); err != nil {
				return err
			}
			panic("simulated crash after paste before enter")
		}
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("expected simulated crash")
				}
			}()
			deliver(x, "%hq", "» ◆ gtmux·waiting  demo:0.0 (%9) │ crash-after-paste")
		}()
		if f.pastes != 1 || f.enters != 0 || f.draft == "" || claimCount(t) != 1 {
			t.Fatalf("precondition failed: pastes=%d enters=%d draft=%q claims=%d",
				f.pastes, f.enters, f.draft, claimCount(t))
		}

		// Age the orphaned .sending claim past orphanClaimAge and enqueue a follow-up wake.
		for _, e := range readQueue() {
			if strings.HasSuffix(e.Name(), sendingSuffix) {
				stampAge(t, e.Name(), 2*time.Minute)
			}
		}
		x = f.io()
		f.nano += int64(2 * time.Minute)
		enqueue(x, "» ▸ gtmux·done  demo:0.0 (%10) │ after-crash")

		drain(x, "%hq")
		if len(f.sent) != 1 || queuedCount(t) != 1 {
			t.Fatal("repair must yield before the next batch")
		}
		x.busy = func(string) bool { return true }
		drain(x, "%hq")
		if f.pastes != 1 {
			t.Fatal("pasted during the recovered turn")
		}
		x.busy = nil
		drain(x, "%hq")
		if len(f.sent) != 2 {
			t.Fatalf("expected mid-paste crash orphan to self-heal and unblock queue, sent=%q", f.sent)
		}
		if !strings.Contains(f.sent[0], "crash-after-paste") || !strings.Contains(f.sent[1], "after-crash") {
			t.Fatalf("unexpected deliveries: %q", f.sent)
		}
		if f.pastes != 2 || queuedCount(t) != 0 || legacyUncertainCount() != 0 || claimCount(t) != 0 {
			t.Fatalf("expected zero re-paste and clean queue: pastes=%d queued=%d uncertain=%d claims=%d",
				f.pastes, queuedCount(t), legacyUncertainCount(), claimCount(t))
		}
	})
}

func seedStrandedLegacyUncertain(t *testing.T) (*fake, string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	f := &fake{swallow: true}
	deliver(f.io(), "%hq", "» ◆ gtmux·waiting  %14 needs a decision")
	for i := 0; i < enterRepairMaxAttempts; i++ {
		f.nano += int64(enterRepairBackoff)
		drain(f.io(), "%hq")
	}
	if legacyUncertainCount() != 1 || f.draft == "" {
		t.Fatalf("setup failed: uncertain=%d draft=%q", legacyUncertainCount(), f.draft)
	}
	id := strings.TrimSpace(idOf(t, f.draft))
	return f, id
}

func TestHWR005_RescuePreservesAllSafetyGuardsAndBoundedRetry(t *testing.T) {

	t.Run("edited_draft_never_rescued", func(t *testing.T) {
		for name, edit := range map[string]func(string) string{
			"appended":  func(d string) string { return d + " extra user words" },
			"prepended": func(d string) string { return "hold on: " + d },
			"replaced":  func(d string) string { return strings.Replace(d, "decision", "review", 1) },
		} {
			t.Run(name, func(t *testing.T) {
				f, _ := seedStrandedLegacyUncertain(t)
				f.swallow = false
				f.draft = edit(f.draft)
				typed := f.draft
				entersBefore := f.enters
				f.nano += int64(time.Hour)
				drain(f.io(), "%hq")
				if f.enters != entersBefore || f.pastes != 1 || f.draft != typed || len(f.sent) != 0 {
					t.Fatalf("edited draft was submitted or altered: enters=%d (before %d) pastes=%d draft=%q sent=%v",
						f.enters, entersBefore, f.pastes, f.draft, f.sent)
				}
			})
		}
	})

	t.Run("changed_target_never_rescued", func(t *testing.T) {
		f, _ := seedStrandedLegacyUncertain(t)
		f.swallow = false
		entersBefore := f.enters
		x := f.io()
		x.identity = func(string) string { return strings.Repeat("b", 32) }
		f.nano += int64(time.Hour)
		drain(x, "%hq")
		if f.enters != entersBefore || len(f.sent) != 0 {
			t.Fatalf("changed target must never be rescued: enters=%d (before %d) sent=%v",
				f.enters, entersBefore, f.sent)
		}
	})

	t.Run("paste_error_empty_box_never_rescued", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		f := &fake{pasteErr: errors.New("tmux error")}
		deliver(f.io(), "%hq", "» ▸ gtmux·done  %14")
		f.pasteErr = nil
		f.nano += int64(time.Hour)
		drain(f.io(), "%hq")
		if f.pastes != 1 || f.enters != 0 || legacyUncertainCount() != 1 {
			t.Fatalf("empty box after paste error must never enter or replay: pastes=%d enters=%d uncertain=%d",
				f.pastes, f.enters, legacyUncertainCount())
		}
	})

	t.Run("guarded_windows_hold_rescue", func(t *testing.T) {
		for _, guard := range []string{"busy", "copy-mode", "rotation-handoff"} {
			t.Run(guard, func(t *testing.T) {
				f, _ := seedStrandedLegacyUncertain(t)
				f.swallow = false
				entersBefore := f.enters
				x := f.io()
				if guard == "busy" {
					x.busy = func(string) bool { return true }
				}
				if guard == "copy-mode" {
					f.inMode = true
				}
				f.nano += int64(time.Hour)
				if guard == "rotation-handoff" {
					nowSec := x.nowNano() / int64(time.Second)
					b, err := json.Marshal(map[string]any{
						"Pane":         "%hq",
						"Agent":        "agy",
						"Retiring":     "old-session",
						"Input":        "/new",
						"CreatedAt":    nowSec,
						"SentAt":       nowSec,
						"ReserveBrief": true,
					})
					if err != nil {
						t.Fatal(err)
					}
					if err := state.WritePrivateFile(state.WorkflowPath("hqwake", "rotate-pending.json"), b); err != nil {
						t.Fatal(err)
					}
				}
				drain(x, "%hq")
				if f.enters != entersBefore || len(f.sent) != 0 {
					t.Fatalf("guard %s failed to hold rescue: enters=%d (before %d) sent=%v",
						guard, f.enters, entersBefore, f.sent)
				}
			})
		}
	})

	t.Run("bounded_rescue_attempts_and_late_receipt", func(t *testing.T) {
		f, id := seedStrandedLegacyUncertain(t)
		entersBefore := f.enters
		for i := 0; i < legacyRescueMaxAttempts+3; i++ {
			f.nano += int64(5 * time.Minute)
			drain(f.io(), "%hq")
		}
		if f.enters != entersBefore+legacyRescueMaxAttempts {
			t.Fatalf("rescue enters = %d, want exactly %d bounded attempts",
				f.enters-entersBefore, legacyRescueMaxAttempts)
		}
		if f.pastes != 1 || legacyUncertainCount() != 1 {
			t.Fatalf("exhausted rescue must never re-paste and must retain original: pastes=%d uncertain=%d",
				f.pastes, legacyUncertainCount())
		}

		// Late receipt (e.g. user eventually pressed Enter) settles cleanly without re-pasting.
		f.swallow = false
		f.draft = ""
		f.receipt = confirmOnly(id)
		drain(f.io(), "%hq")
		if f.pastes != 1 || legacyUncertainCount() != 0 || queuedCount(t) != 0 {
			t.Fatalf("late receipt after exhausted rescue must settle cleanly: pastes=%d uncertain=%d queued=%d",
				f.pastes, legacyUncertainCount(), queuedCount(t))
		}
	})
}

func TestHRR001DrainSkipsBoxEmptyWhenBusyWithoutRecoveryState(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	f := &fake{}
	x := f.io()
	captures := 0
	sleeps := 0
	x.busy = func(string) bool { return true }
	x.capture = func(pane string) string {
		captures++
		return f.capture(pane)
	}
	x.captureColor = func(pane string) string {
		captures++
		return f.capture(pane)
	}
	x.sleep = func() { sleeps++ }

	enqueue(x, "» · gtmux·tick │ queued while HQ is mid-turn")
	drain(x, "%hq")
	if captures != 0 || sleeps != 0 || f.pastes != 0 || f.enters != 0 {
		t.Fatalf("busy drain without recovery state should skip boxEmpty: captures=%d sleeps=%d pastes=%d enters=%d",
			captures, sleeps, f.pastes, f.enters)
	}
	if queuedCount(t) != 1 {
		t.Fatalf("queued wake must stay intact while HQ is busy, got %d", queuedCount(t))
	}

	// Once an attempt record exists, active recovery state must NOT be skipped.
	if err := state.WritePrivateFile(filepath.Join(attemptsDir(), "abc123.json"), []byte(`{"id":"abc123"}`)); err != nil {
		t.Fatal(err)
	}
	if !hasActiveRecoveryState(x, "%hq") {
		t.Fatal("expected attempt record to report active recovery state")
	}
}

func TestCHQ003ExhaustedLegacyUncertainDoesNotKeepPendingOrRecoveryActive(t *testing.T) {
	f, id := seedStrandedLegacyUncertain(t)
	if !hasPendingFor(f.io(), "%hq") || !hasActiveRecoveryState(f.io(), "%hq") {
		t.Fatal("rescuable .legacy-uncertain must report Pending and active recovery for matching pane/target")
	}
	for i := 0; i < legacyRescueMaxAttempts; i++ {
		f.nano += int64(5 * time.Minute)
		drain(f.io(), "%hq")
	}
	if legacyUncertainCount() != 1 {
		t.Fatalf("expected exhausted parked file to stay archived, got %d", legacyUncertainCount())
	}
	if hasPendingFor(f.io(), "%hq") || Pending() {
		t.Fatal("exhausted .legacy-uncertain must NOT keep Pending() true and suppress unread")
	}
	if hasActiveRecoveryState(f.io(), "%hq") {
		t.Fatal("exhausted .legacy-uncertain must NOT keep hasActiveRecoveryState() true and spin busy turns")
	}
	// A late receipt still settles the exhausted parked file cleanly.
	f.swallow = false
	f.draft = ""
	f.receipt = confirmOnly(id)
	drain(f.io(), "%hq")
	if legacyUncertainCount() != 0 {
		t.Fatalf("late receipt must still settle exhausted parked file, got %d", legacyUncertainCount())
	}
}

// C2HQ-004: Orphaned cross-session .legacy-uncertain files from a rotated or dead HQ
// session must NOT keep Pending/hasActiveRecoveryState true or spin drain tmux probes,
// while remaining untouched on disk.
func TestC2HQ004_OrphanedCrossSessionLegacyUncertainIgnored(t *testing.T) {
	f, _ := seedStrandedLegacyUncertain(t)
	// Matching active pane & target still reports actionable pending recovery.
	if !hasPendingFor(f.io(), "%hq") || !hasActiveRecoveryState(f.io(), "%hq") {
		t.Fatal("expected matching active pane/target to report pending recovery")
	}

	// Rotated session on the same pane (different target identity).
	rotated := f.io()
	rotated.identity = func(string) string { return strings.Repeat("b", 32) }
	captures := 0
	rotated.capture = func(pane string) string {
		captures++
		return f.capture(pane)
	}
	rotated.captureColor = func(pane string) string {
		captures++
		return f.capture(pane)
	}
	if hasPendingFor(rotated, "%hq") {
		t.Fatal("orphaned .legacy-uncertain from rotated HQ session must NOT report Pending")
	}
	if hasActiveRecoveryState(rotated, "%hq") {
		t.Fatal("orphaned .legacy-uncertain from rotated HQ session must NOT keep recovery active")
	}
	// Different pane ID with same identity must also be ignored.
	if hasPendingFor(f.io(), "%other") || hasActiveRecoveryState(f.io(), "%other") {
		t.Fatal("orphaned .legacy-uncertain from another pane must NOT report Pending or recovery")
	}
	// Public Pending() / PendingFor() with no matching live HQ pane must return false.
	origFind := findHQPane
	findHQPane = func() string { return "" }
	t.Cleanup(func() { findHQPane = origFind })
	if Pending() || PendingFor("%other") {
		t.Fatal("Pending/PendingFor must return false for orphaned dead-session .legacy-uncertain")
	}

	// Draining the rotated HQ session must skip without probing tmux captures,
	// and must leave the dead-session .legacy-uncertain file preserved on disk.
	drain(rotated, "%hq")
	if captures != 0 {
		t.Fatalf("drain spun %d tmux captures on orphaned cross-session .legacy-uncertain", captures)
	}
	if legacyUncertainCount() != 1 {
		t.Fatalf("orphaned dead-session .legacy-uncertain must remain preserved on disk, got %d", legacyUncertainCount())
	}
}

// HQWTTL-001: Auto-retire stale cross-session and exhausted .legacy-uncertain wake files
// after legacyUncertainRetireTTL (24h), audit via DropExpiredDeadSession, prune orphaned
// attempt records, and clear issueUnknownLegacyInput in ReadHealth while preserving
// fresh (<24h) dead-session files and active-session rescuable files.
func TestHQWTTL001_AutoRetireStaleLegacyUncertainAfterTTL(t *testing.T) {
	hasLegacyIssue := func(h Health) bool {
		for _, iss := range h.Issues {
			if iss.Reason == issueUnknownLegacyInput {
				return true
			}
		}
		return false
	}

	t.Run("rotated_session_retires_after_24h_and_clears_health", func(t *testing.T) {
		f, _ := seedStrandedLegacyUncertain(t)
		initialHealth := ReadHealth(f.io().nowNano() / int64(time.Second))
		if initialHealth.Uncertain != 1 || !hasLegacyIssue(initialHealth) {
			t.Fatalf("precondition: expected Uncertain=1 and %s, got %+v", issueUnknownLegacyInput, initialHealth)
		}

		rotated := f.io()
		rotated.identity = func(string) string { return strings.Repeat("b", 32) }
		captures := 0
		rotated.capture = func(pane string) string {
			captures++
			return f.capture(pane)
		}
		rotated.captureColor = func(pane string) string {
			captures++
			return f.capture(pane)
		}

		// Before 24h TTL: preserved on disk with zero tmux captures; health still flags it.
		f.nano += int64(legacyUncertainRetireTTL - time.Minute)
		drain(rotated, "%hq")
		if captures != 0 || legacyUncertainCount() != 1 {
			t.Fatalf("before 24h TTL must preserve dead-session file with 0 captures: captures=%d uncertain=%d",
				captures, legacyUncertainCount())
		}
		if got := auditRecords(t, events.AuditEventWakeDropped); len(got) != 0 {
			t.Fatalf("expected 0 dropped audits before TTL, got %v", got)
		}
		preHealth := ReadHealth(rotated.nowNano() / int64(time.Second))
		if preHealth.Uncertain != 1 || !hasLegacyIssue(preHealth) {
			t.Fatalf("expected %s to remain before TTL, got %+v", issueUnknownLegacyInput, preHealth)
		}

		// Past 24h TTL: auto-retired with 0 captures, audited, attempt JSON removed, health cleared.
		f.nano += int64(2 * time.Minute)
		drain(rotated, "%hq")
		if captures != 0 {
			t.Fatalf("TTL retirement must not spin tmux captures, got %d", captures)
		}
		if legacyUncertainCount() != 0 {
			t.Fatalf("expected dead-session .legacy-uncertain retired after 24h, got %d", legacyUncertainCount())
		}
		if files, err := os.ReadDir(attemptsDir()); err == nil && len(files) != 0 {
			t.Fatalf("expected orphaned attempt record removed after TTL retirement, left=%d", len(files))
		}
		dropped := auditRecords(t, events.AuditEventWakeDropped)
		if len(dropped) != 1 || !strings.HasPrefix(dropped[0].Summary, events.DropExpiredDeadSession+": ") {
			t.Fatalf("expected 1 %s audit record, got %+v", events.DropExpiredDeadSession, dropped)
		}
		postHealth := ReadHealth(rotated.nowNano() / int64(time.Second))
		if postHealth.Uncertain != 0 || hasLegacyIssue(postHealth) || len(postHealth.Issues) != 0 {
			t.Fatalf("expected ReadHealth cleared after retiring last dead-session wake, got %+v", postHealth)
		}
	})

	t.Run("different_pane_retires_after_24h", func(t *testing.T) {
		f, _ := seedStrandedLegacyUncertain(t)
		f.nano += int64(legacyUncertainRetireTTL + time.Minute)
		captures := 0
		x := f.io()
		x.capture = func(pane string) string {
			captures++
			return f.capture(pane)
		}
		x.captureColor = func(pane string) string {
			captures++
			return f.capture(pane)
		}
		drain(x, "%other")
		if captures != 0 || legacyUncertainCount() != 0 {
			t.Fatalf("expected different-pane dead-session file retired with 0 captures: captures=%d uncertain=%d",
				captures, legacyUncertainCount())
		}
		dropped := auditRecords(t, events.AuditEventWakeDropped)
		if len(dropped) != 1 || !strings.HasPrefix(dropped[0].Summary, events.DropExpiredDeadSession+": ") {
			t.Fatalf("expected 1 %s audit record, got %+v", events.DropExpiredDeadSession, dropped)
		}
		postHealth := ReadHealth(x.nowNano() / int64(time.Second))
		if postHealth.Uncertain != 0 || hasLegacyIssue(postHealth) {
			t.Fatalf("expected ReadHealth cleared after different-pane retirement, got %+v", postHealth)
		}
	})

	t.Run("exhausted_active_session_retires_after_24h", func(t *testing.T) {
		f, _ := seedStrandedLegacyUncertain(t)
		for i := 0; i < legacyRescueMaxAttempts; i++ {
			f.nano += int64(5 * time.Minute)
			drain(f.io(), "%hq")
		}
		if legacyUncertainCount() != 1 {
			t.Fatalf("precondition: expected 1 exhausted .legacy-uncertain, got %d", legacyUncertainCount())
		}
		f.nano += int64(legacyUncertainRetireTTL + time.Minute)
		drain(f.io(), "%hq")
		if legacyUncertainCount() != 0 {
			t.Fatalf("expected exhausted .legacy-uncertain retired after 24h, got %d", legacyUncertainCount())
		}
		dropped := auditRecords(t, events.AuditEventWakeDropped)
		if len(dropped) != 1 || !strings.HasPrefix(dropped[0].Summary, events.DropExpiredDeadSession+": ") {
			t.Fatalf("expected 1 %s audit record, got %+v", events.DropExpiredDeadSession, dropped)
		}
		postHealth := ReadHealth(f.io().nowNano() / int64(time.Second))
		if postHealth.Uncertain != 0 || hasLegacyIssue(postHealth) {
			t.Fatalf("expected ReadHealth cleared after exhausted retirement, got %+v", postHealth)
		}
	})

	t.Run("active_session_rescuable_not_retired_past_24h", func(t *testing.T) {
		f, _ := seedStrandedLegacyUncertain(t)
		f.nano += int64(legacyUncertainRetireTTL + time.Hour)
		if retired := retireStaleLegacyUncertain(f.io(), "%hq"); retired != 0 || legacyUncertainCount() != 1 {
			t.Fatalf("active-session rescuable .legacy-uncertain must NOT be retired: retired=%d uncertain=%d",
				retired, legacyUncertainCount())
		}
		// Transient empty tmux identity probe must also preserve same-pane rescuable file.
		transient := f.io()
		transient.identity = func(string) string { return "" }
		if retired := retireStaleLegacyUncertain(transient, "%hq"); retired != 0 || legacyUncertainCount() != 1 {
			t.Fatalf("transient empty identity probe must NOT retire rescuable file: retired=%d uncertain=%d",
				retired, legacyUncertainCount())
		}
		health := ReadHealth(f.io().nowNano() / int64(time.Second))
		if health.Uncertain != 1 || !hasLegacyIssue(health) {
			t.Fatalf("expected health to keep reporting active rescuable file, got %+v", health)
		}
	})

	t.Run("mixed_queue_retires_only_expired_dead_session_keeps_health_for_active", func(t *testing.T) {
		f, _ := seedStrandedLegacyUncertain(t)
		nowSec := f.io().nowNano() / int64(time.Second)
		oldSince := nowSec - int64((legacyUncertainRetireTTL+time.Hour)/time.Second)
		oldBase := "1699900000000000000-9-deadbeefdeadbeefdeadbeefdeadbeef.p0.txt"
		oldParked := filepath.Join(queueDir(), oldBase+legacyUncertainSuffix)
		oldLine := "» ◆ gtmux·waiting  old:0.0 (%99) │ stale dead session"
		if err := state.WritePrivateFile(oldParked, []byte(oldLine)); err != nil {
			t.Fatal(err)
		}
		if _, err := writeAttempt(attemptRecord{
			ID:      "#dead01",
			Payload: oldLine + " · #dead01",
			Since:   oldSince,
			Entries: []string{identityOf(oldBase)},
			Pane:    "%old",
			Target:  strings.Repeat("c", 32),
		}); err != nil {
			t.Fatal(err)
		}

		if retired := retireStaleLegacyUncertain(f.io(), "%hq"); retired != 1 {
			t.Fatalf("expected exactly 1 expired dead-session wake retired, got %d", retired)
		}
		if _, err := os.Lstat(oldParked); !os.IsNotExist(err) {
			t.Fatalf("expected expired dead-session file removed, err=%v", err)
		}
		if legacyUncertainCount() != 1 {
			t.Fatalf("expected active-session .legacy-uncertain preserved, got %d", legacyUncertainCount())
		}
		dropped := auditRecords(t, events.AuditEventWakeDropped)
		if len(dropped) != 1 || !strings.Contains(dropped[0].Summary, "stale dead session") {
			t.Fatalf("expected drop audit for expired dead-session file only, got %+v", dropped)
		}
		health := ReadHealth(f.io().nowNano() / int64(time.Second))
		if health.Uncertain != 1 || !hasLegacyIssue(health) {
			t.Fatalf("expected %s to stay active while active .legacy-uncertain remains, got %+v", issueUnknownLegacyInput, health)
		}
	})
}

func TestSAC002DrainAvoidsRedundantPrePasteSleepsWhileKeepingDraftGuard(t *testing.T) {
	t.Run("drain_uses_single_pre_paste_sleep_and_fast_recheck", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		f := &fake{}
		x := f.io()
		sleeps := 0
		captures := 0
		prePasteSleeps := -1
		prePasteCaptures := -1

		origCapture := x.capture
		x.capture = func(pane string) string {
			captures++
			return origCapture(pane)
		}
		x.captureColor = nil
		origSleep := x.sleep
		x.sleep = func() {
			sleeps++
			if origSleep != nil {
				origSleep()
			}
		}
		origPaste := x.paste
		x.paste = func(pane, text string) error {
			prePasteSleeps = sleeps
			prePasteCaptures = captures
			return origPaste(pane, text)
		}

		deliver(x, "%hq", "» ◆ gtmux·goal-changed  demo:0.0 (%7) │ goal:\"fast drain\"")
		if f.pastes != 1 || f.enters != 1 || len(f.sent) != 1 {
			t.Fatalf("expected clean delivery: pastes=%d enters=%d sent=%v", f.pastes, f.enters, f.sent)
		}
		if prePasteSleeps != 1 {
			t.Fatalf("pre-paste sleeps = %d, want 1 (two-frame reach in drain only, no redundant pre-paste sleeps)", prePasteSleeps)
		}
		if prePasteCaptures != 3 {
			t.Fatalf("pre-paste captures = %d, want 3 (2 in drain reach + 1 fast pre-paste recheck)", prePasteCaptures)
		}
	})

	t.Run("direct_deliverPayload_without_precheck_keeps_two_frame_boxEmpty", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		f := &fake{}
		x := f.io()
		sleeps := 0
		captures := 0
		prePasteSleeps := -1
		prePasteCaptures := -1

		origCapture := x.capture
		x.capture = func(pane string) string {
			captures++
			return origCapture(pane)
		}
		x.captureColor = nil
		x.sleep = func() { sleeps++ }
		origPaste := x.paste
		x.paste = func(pane, text string) error {
			prePasteSleeps = sleeps
			prePasteCaptures = captures
			return origPaste(pane, text)
		}

		enqueue(x, "» ▸ gtmux·done  demo:0.0 (%9) │ direct drainInto")
		drainInto(x, "%hq")
		if f.pastes != 1 || f.enters != 1 || len(f.sent) != 1 {
			t.Fatalf("direct drainInto failed: pastes=%d enters=%d sent=%v", f.pastes, f.enters, f.sent)
		}
		if prePasteSleeps != 1 || prePasteCaptures != 2 {
			t.Fatalf("direct drainInto without precheck must run full two-frame boxEmpty: prePasteSleeps=%d prePasteCaptures=%d (want 1, 2)",
				prePasteSleeps, prePasteCaptures)
		}
	})
}
