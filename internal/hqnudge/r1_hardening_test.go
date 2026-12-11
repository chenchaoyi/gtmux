package hqnudge

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestR1H006_LegacyWakeTransientProbeCacheScopeAndLogLevels(t *testing.T) {
	t.Run("transient_empty_identity_allows_remaining_polls_while_mismatch_aborts", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		f := &fake{}
		x := f.io()
		target := validTargetHex("1111")
		payload := "» ◆ gtmux·goal-changed demo:0.0 (%7) · #abcdef"
		f.draft = payload

		calls := 0
		x.identity = func(string) string {
			calls++
			if calls == 1 {
				return "" // transient tmux stall on poll 0
			}
			return target
		}
		if !waitExactWakeDraft(x, "%hq", target, payload, 4) {
			t.Fatal("waitExactWakeDraft aborted on transient empty identity probe instead of retrying")
		}

		// A proven different target identity must abort immediately on poll 0.
		mismatchCalls := 0
		x.identity = func(string) string {
			mismatchCalls++
			return validTargetHex("2222")
		}
		if waitExactWakeDraft(x, "%hq", target, payload, 4) {
			t.Fatal("waitExactWakeDraft accepted a proven different target identity")
		}
		if mismatchCalls != 1 {
			t.Fatalf("expected immediate abort on proven mismatch (1 probe), got %d probes", mismatchCalls)
		}
	})

	t.Run("drain_hoists_hqpane_cache_scope", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		f := &fake{}
		x := f.io()
		// Exercise hqpane.Find multiple times inside x.identity during one drain.
		home := filepath.Join(os.Getenv("HOME"), ".config", "gtmux", "hq")
		_ = os.MkdirAll(home, 0o700)
		listCalls := 0
		prevLister := hqpane.SetListerForTest(func() []string {
			listCalls++
			return []string{"%hq\t" + home + "\t" + home + "\t" + home}
		})
		t.Cleanup(prevLister)

		target := validTargetHex("3333")
		x.identity = func(pane string) string {
			if hqpane.Find() != pane {
				return ""
			}
			return target
		}

		deliver(x, "%hq", "» ◆ gtmux·goal-changed demo:0.0 (%7) │ goal:\"cached\"")
		if len(f.sent) != 1 {
			t.Fatalf("expected 1 delivered wake, got %d", len(f.sent))
		}
		if listCalls > 1 {
			t.Fatalf("expected drain to hoist hqpane.CacheScope (<=1 lister call), got %d calls", listCalls)
		}
	})

	t.Run("initial_legacy_uncertain_logs_warn_and_exhausted_rescue_logs_error", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		f := &fake{}
		x := f.io()
		now := int64(1_800_000_000)
		x.nowNano = func() int64 { return now * int64(time.Second) }
		target := validTargetHex("4444")
		x.identity = func(string) string { return target }
		// Paste lands in composer, Enter never clears it and ack never arrives.
		x.enter = func(string) error { return nil }
		x.captureFull = func(string) string { return "empty history" }

		// Initial parking with rescue budget remaining must log at warn (refused), not error.
		claimPath := filepath.Join(queueDir(), "0000000000000000001-1-op1.p1.txt"+sendingSuffix)
		_ = os.MkdirAll(queueDir(), 0o700)
		payload := "» ◆ gtmux·goal-changed demo:0.0 (%7) · #123456"
		_ = os.WriteFile(claimPath, []byte(payload), 0o600)
		rec := attemptRecord{
			ID:             "#123456",
			Payload:        payload,
			Since:          now - 5,
			Entries:        []string{identityOf(claimBase(filepath.Base(claimPath)))},
			Pane:           "%hq",
			Target:         target,
			RescueAttempts: 0,
		}
		recPath, err := writeAttempt(rec)
		if err != nil {
			t.Fatalf("writeAttempt: %v", err)
		}
		holdLegacyWake(x, rec, []string{claimPath})

		entries := readDiagEvents(t, "act.wake.outcome.unknown")
		if len(entries) == 0 {
			t.Fatalf("expected act.wake.outcome.unknown diag entry, got 0")
		}
		if entries[len(entries)-1].Level != "warn" || entries[len(entries)-1].Outcome != diag.Refused {
			t.Fatalf("initial .legacy-uncertain log = level:%q outcome:%q, want warn/refused",
				entries[len(entries)-1].Level, entries[len(entries)-1].Outcome)
		}

		// Exhaust final rescue attempt -> must log at error / diag.Failed.
		rec.RescueAttempts = legacyRescueMaxAttempts - 1
		rec.NextRescueAt = now * int64(time.Second)
		if err := updateAttemptFile(recPath, rec); err != nil {
			t.Fatalf("updateAttemptFile: %v", err)
		}
		f.draft = payload
		rescueStrandedLegacyAttempts(x, "%hq")

		entries = readDiagEvents(t, "act.wake.outcome.unknown")
		sawExhaustedError := false
		for _, e := range entries {
			reason, _ := e.Attrs["reason"].(string)
			if e.Level == "error" && e.Outcome == diag.Failed && strings.Contains(reason, "rescue-exhausted") {
				sawExhaustedError = true
			}
		}
		if !sawExhaustedError {
			t.Fatalf("expected error/failed diag entry with reason=rescue-exhausted, got %+v", entries)
		}
	})
}

func readDiagEvents(t *testing.T, event string) []diag.Entry {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(state.LogsDir(), "*.jsonl"))
	if err != nil {
		t.Fatalf("glob logs: %v", err)
	}
	var out []diag.Entry
	for _, p := range files {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open log %s: %v", p, err)
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 64*1024)
		for sc.Scan() {
			var e diag.Entry
			if json.Unmarshal(sc.Bytes(), &e) == nil && e.Event == event {
				out = append(out, e)
			}
		}
		_ = f.Close()
	}
	return out
}

func validTargetHex(prefix string) string {
	return prefix + strings.Repeat("a", 32-len(prefix))
}
