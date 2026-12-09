package hqnudge

import (
	"testing"
	"time"
)

// TestPerfGuardObserveWakeEvidenceThrottlesEmptyPrune verifies SPR-006:
// when the accepted-wake directory is empty, ObserveWakeEvidence throttles
// terminal-archive pruning to once per 60s instead of running every 3s.
func TestPerfGuardObserveWakeEvidenceThrottlesEmptyPrune(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	oldPrune := pruneTerminalWakeEvidenceFn
	t.Cleanup(func() { pruneTerminalWakeEvidenceFn = oldPrune })

	prunes := 0
	pruneTerminalWakeEvidenceFn = func(time.Time) { prunes++ }

	base := time.Unix(1796688000, 0)
	// 10 fast ticks at 3s cadence (0s..27s): prune must run at most once.
	for i := range 10 {
		ObserveWakeEvidence(base.Add(time.Duration(i*3) * time.Second))
	}
	if prunes != 1 {
		t.Fatalf("expected 1 empty-dir prune inside 60s window, got %d", prunes)
	}

	// Advancing past 60s allows the next bounded prune pass.
	ObserveWakeEvidence(base.Add(61 * time.Second))
	if prunes != 2 {
		t.Fatalf("expected 2nd prune after 60s window elapsed, got %d", prunes)
	}
}
