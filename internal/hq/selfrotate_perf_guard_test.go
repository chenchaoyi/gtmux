package hq

import (
	"testing"

	"github.com/chenchaoyi/gtmux/internal/hqwake"
)

// TestPerfGuardSelfRotatePacingGateSkipsProbes verifies SPR-001:
// when rotateState.CheckedAt is within SelfRotateCheckSec, selfRotateSensor
// performs zero tmux/usage/transcript probes; once the window expires, probes run.
func TestPerfGuardSelfRotatePacingGateSkipsProbes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	oldFind, oldRef, oldCtx, oldFirst := selfRotateFindPane, selfRotateSessionRef, selfRotateCtxFrac, selfRotateFirstMsg
	t.Cleanup(func() {
		selfRotateFindPane, selfRotateSessionRef, selfRotateCtxFrac, selfRotateFirstMsg = oldFind, oldRef, oldCtx, oldFirst
	})

	var findCalls, refCalls, ctxCalls, firstCalls int
	selfRotateFindPane = func() string { findCalls++; return "%2" }
	selfRotateSessionRef = func(string) (string, string) { refCalls++; return "claude", "sess-perf" }
	selfRotateCtxFrac = func(string, string) float64 { ctxCalls++; return 0.1 }
	selfRotateFirstMsg = func(string, string) int64 { firstCalls++; return 1000 }

	cfg := hqwake.Load()
	const base = int64(2000)
	writeRotateState(rotateState{Session: "sess-perf", Agent: "claude", StartedAt: 1000, CheckedAt: base})

	// 14 slow ticks (every 20s) inside SelfRotateCheckSec (300s): 0 probes allowed.
	for i := int64(1); i < cfg.SelfRotateCheckSec/20; i++ {
		selfRotateSensor(base + i*20)
	}
	if findCalls != 0 || refCalls != 0 || ctxCalls != 0 || firstCalls != 0 {
		t.Fatalf("gated selfRotateSensor ran probes before window elapsed: find=%d ref=%d ctx=%d first=%d",
			findCalls, refCalls, ctxCalls, firstCalls)
	}

	// Once SelfRotateCheckSec elapses, probes must run once.
	selfRotateSensor(base + cfg.SelfRotateCheckSec)
	if findCalls != 1 || refCalls != 1 || ctxCalls != 1 || firstCalls != 1 {
		t.Fatalf("expired selfRotateSensor did not probe once: find=%d ref=%d ctx=%d first=%d",
			findCalls, refCalls, ctxCalls, firstCalls)
	}
}
