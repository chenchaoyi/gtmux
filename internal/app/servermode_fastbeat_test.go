package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/servermode"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// SMH-001: Verify fast-tick Server Mode heartbeat refreshes an owned state.json stamp
// independently of slow-tick evaluations while remaining a no-op when Server Mode is off.
func TestSMH001_FastHeartbeatRefreshesOwnedStampOnly(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	lastServerModeFastCheckUnix.Store(0)
	t.Cleanup(func() { lastServerModeFastCheckUnix.Store(0) })

	t0 := time.Unix(1_795_920_000, 0)

	// When Server Mode is off (no state.json), fast heartbeat creates nothing.
	if serverModeFastHeartbeat(t0) {
		t.Fatal("expected fast heartbeat to be false when server mode is off")
	}
	if _, ok := servermode.LoadState(); ok {
		t.Fatal("fast heartbeat created state.json when server mode was off")
	}

	// Write an owned Server Mode stamp.
	if err := os.MkdirAll(filepath.Dir(servermode.StatePath()), 0o755); err != nil {
		t.Fatal(err)
	}
	initial := servermode.Record{Tier: servermode.TierClamshell, Since: t0.Unix(), HeartbeatAt: t0.Unix()}
	b, _ := json.Marshal(initial)
	if err := state.WriteFile(servermode.StatePath(), b, 0o644); err != nil {
		t.Fatal(err)
	}

	// Within the 15s throttle window, no rewrite occurs.
	if serverModeFastHeartbeat(t0.Add(5 * time.Second)) {
		t.Fatal("expected fast heartbeat to throttle within 15s")
	}

	// Simulate a 150s SlowTickEval stall while fast tick fires every 20s: HeartbeatAt
	// advances and Record.Stale never trips.
	for step := 20; step <= 160; step += 20 {
		now := t0.Add(time.Duration(step) * time.Second)
		if !serverModeFastHeartbeat(now) {
			t.Fatalf("at +%ds: expected fast heartbeat to refresh state.json", step)
		}
		rec, ok := servermode.LoadState()
		if !ok || rec.Stale(now) || rec.HeartbeatAt != now.Unix() {
			t.Fatalf("at +%ds: rec=%+v ok=%v stale=%v", step, rec, ok, rec.Stale(now))
		}
	}
}
