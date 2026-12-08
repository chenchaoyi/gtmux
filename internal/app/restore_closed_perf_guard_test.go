package app

import (
	"errors"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/tmux"
)

func TestPerfGuardRestoreClosedHookPacedAfterVerification(t *testing.T) {
	origRun := restoreClosedHookRun
	origBin := tmux.Bin
	t.Cleanup(func() {
		restoreClosedHookRun = origRun
		tmux.Bin = origBin
		restoreClosedHookMu.Lock()
		restoreClosedHookBinary = ""
		restoreClosedHookVerifiedAt = time.Time{}
		restoreClosedHookMu.Unlock()
	})
	tmux.Bin = "/usr/bin/tmux"

	calls := 0
	fail := true
	restoreClosedHookRun = func(args ...string) (string, error) {
		calls++
		if fail {
			return "", errors.New("no tmux server")
		}
		return restoreClosedHook + " run-shell -b \"...\"", nil
	}

	now := time.Unix(1_700_000_000, 0)
	// Failed check must NOT be cached — next slow tick retries immediately.
	if maybeInstallRestoreClosedHook("/usr/local/bin/gtmux", now) {
		t.Fatal("expected false when tmux server is down")
	}
	if calls != 1 {
		t.Fatalf("calls after first failure = %d, want 1", calls)
	}
	now = now.Add(20 * time.Second)
	fail = false
	if !maybeInstallRestoreClosedHook("/usr/local/bin/gtmux", now) {
		t.Fatal("expected true once tmux server answers")
	}
	if calls != 2 {
		t.Fatalf("calls after recovery = %d, want 2", calls)
	}

	// Next 10 slow ticks inside 5m perform zero redundant `tmux show-hooks` forks.
	for i := 0; i < 10; i++ {
		now = now.Add(20 * time.Second)
		if !maybeInstallRestoreClosedHook("/usr/local/bin/gtmux", now) {
			t.Fatal("expected cached verification")
		}
	}
	if calls != 2 {
		t.Fatalf("calls inside recheck window = %d, want 2 (0 redundant)", calls)
	}

	// Advancing past 5 minutes re-verifies once.
	now = now.Add(restoreClosedHookRecheckInterval)
	if !maybeInstallRestoreClosedHook("/usr/local/bin/gtmux", now) {
		t.Fatal("expected re-verification after interval")
	}
	if calls != 3 {
		t.Fatalf("calls after interval expiry = %d, want 3", calls)
	}
}
