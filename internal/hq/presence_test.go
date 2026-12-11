package hq

import (
	"os"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
)

func TestPHP2001_PresenceEstimationAndIOHIDParser(t *testing.T) {
	cfg := DefaultPresenceConfig()
	base := int64(1_700_000_000)

	// 1. Initial active sample starts Available.
	s := EstimatePresence(PresenceSnapshot{}, PresenceSample{
		Now: base, HIDIdleSec: 5, HasHID: true, TmuxMinIdleSec: 5, HasTmux: true, ActiveWindowKey: "work:@1:%1",
	}, cfg)
	if s.State != PresenceAvailable {
		t.Fatalf("initial state = %s, want available", s.State)
	}

	// 2. Sustained same-window typing past DeepFocusHoldSec (180s) enters DeepFocus.
	s = EstimatePresence(s, PresenceSample{
		Now: base + 200, HIDIdleSec: 10, HasHID: true, TmuxMinIdleSec: 10, HasTmux: true, ActiveWindowKey: "work:@1:%1",
	}, cfg)
	if s.State != PresenceDeepFocus {
		t.Fatalf("sustained focus state = %s, want deep_focus", s.State)
	}

	// 3. Switching tmux windows triggers Breakpoint.
	s = EstimatePresence(s, PresenceSample{
		Now: base + 220, HIDIdleSec: 2, HasHID: true, TmuxMinIdleSec: 2, HasTmux: true, ActiveWindowKey: "work:@2:%4",
	}, cfg)
	if s.State != PresenceBreakpoint || s.BreakpointReason != "window-switch" {
		t.Fatalf("window switch = (%s, %s), want (breakpoint, window-switch)", s.State, s.BreakpointReason)
	}

	// 4. Idle past AwaySec (300s) enters Away.
	s = EstimatePresence(s, PresenceSample{
		Now: base + 600, HIDIdleSec: 360, HasHID: true, TmuxMinIdleSec: 360, HasTmux: true, ActiveWindowKey: "work:@2:%4",
	}, cfg)
	if s.State != PresenceAway {
		t.Fatalf("idle state = %s, want away", s.State)
	}

	// 5. Returning after >= 20m Away triggers Breakpoint (return-from-away).
	s = EstimatePresence(s, PresenceSample{
		Now: base + 2000, HIDIdleSec: 1, HasHID: true, TmuxMinIdleSec: 1, HasTmux: true, ActiveWindowKey: "work:@2:%4",
	}, cfg)
	if s.State != PresenceBreakpoint || s.BreakpointReason != "return-from-away" {
		t.Fatalf("return from away = (%s, %s), want (breakpoint, return-from-away)", s.State, s.BreakpointReason)
	}

	// 6. parseIOHIDIdleNS parses valid ioreg integer property and rejects malformed text.
	sampleOut := `
  |   "HIDIdleTime" = 123456789000
  |   "HIDPointerAccelerationType" = "HIDMouseAcceleration"
`
	if ns, ok := parseIOHIDIdleNS(sampleOut); !ok || ns != 123456789000 {
		t.Fatalf("parseIOHIDIdleNS valid = (%d, %t), want (123456789000, true)", ns, ok)
	}
	if _, ok := parseIOHIDIdleNS(`"HIDIdleTime" = { nested }`); ok {
		t.Fatal("parseIOHIDIdleNS accepted non-integer value")
	}
	if _, ok := parseIOHIDIdleNS(`"HIDIdleTime" = -5`); ok {
		t.Fatal("parseIOHIDIdleNS accepted negative idle time")
	}
}

func TestR3H005_PreserveAwayOnMissingSignalAndZeroWriteWhileAway(t *testing.T) {
	cfg := DefaultPresenceConfig()
	base := int64(1_700_000_000)

	// 1. Enter Away via HID idle.
	away := EstimatePresence(PresenceSnapshot{State: PresenceAvailable, StateSince: base}, PresenceSample{
		Now: base + 400, HIDIdleSec: 360, HasHID: true,
	}, cfg)
	if away.State != PresenceAway || away.StateSince != base+400 || away.AwaySince != base+40 {
		t.Fatalf("expected Away with StateSince=%d AwaySince=%d, got %+v", base+400, base+40, away)
	}

	// 2. Transient ioreg timeout (!HasHID && !HasTmux) after >=20m Away must preserve Away
	// (carrying AwaySince & StateSince) and MUST NOT fire HoldTriggerUserReturn.
	timeoutSnap := EstimatePresence(away, PresenceSample{
		Now: base + 2500, HasHID: false, HasTmux: false,
	}, cfg)
	if timeoutSnap.State != PresenceAway {
		t.Fatalf("missing signal while Away transitioned to %s (reason=%q), want away", timeoutSnap.State, timeoutSnap.BreakpointReason)
	}
	if timeoutSnap.AwaySince != away.AwaySince || timeoutSnap.StateSince != away.StateSince {
		t.Fatalf("missing signal clobbered timestamps: got (AwaySince=%d StateSince=%d), want (%d, %d)",
			timeoutSnap.AwaySince, timeoutSnap.StateSince, away.AwaySince, away.StateSince)
	}
	if fired, why := EvaluateHoldTriggerPredicate(hqworkspace.GoalHold{
		Kind:        "external",
		TriggerKind: hqworkspace.HoldTriggerUserReturn,
	}, HoldTriggerEnv{Presence: timeoutSnap}); fired {
		t.Fatalf("transient ioreg timeout spuriously fired HoldTriggerUserReturn (%s)", why)
	}

	// 3. Real active HID signal after timeout transitions to Breakpoint (return-from-away).
	returned := EstimatePresence(timeoutSnap, PresenceSample{
		Now: base + 2560, HIDIdleSec: 1, HasHID: true,
	}, cfg)
	if returned.State != PresenceBreakpoint || returned.BreakpointReason != "return-from-away" {
		t.Fatalf("real return after transient timeout = (%s, %s), want (breakpoint, return-from-away)",
			returned.State, returned.BreakpointReason)
	}

	// 4. Zero-write-when-Away in presenceSweep across >=60s ticks.
	t.Setenv("HOME", t.TempDir())
	prevHID, prevTmux := presenceReadHIDFn, presenceReadTmuxFn
	t.Cleanup(func() {
		presenceReadHIDFn, presenceReadTmuxFn = prevHID, prevTmux
	})
	hidIdle := int64(400)
	presenceReadHIDFn = func() (int64, bool) { return hidIdle, true }
	presenceReadTmuxFn = func() string { return "" }

	first := presenceSweep(base+1000, false)
	if first.State != PresenceAway {
		t.Fatalf("first sweep state = %s, want away", first.State)
	}
	fi1, err := os.Stat(presenceFilePath())
	if err != nil {
		t.Fatalf("presence.json missing after entering away: %v", err)
	}

	// Subsequent Away ticks past the 60s heartbeat window must NOT rewrite presence.json.
	hidIdle = 700
	second := presenceSweep(base+1300, false)
	if second.State != PresenceAway {
		t.Fatalf("second sweep state = %s, want away", second.State)
	}
	fi2, err := os.Stat(presenceFilePath())
	if err != nil {
		t.Fatalf("stat presence.json after steady away: %v", err)
	}
	if !os.SameFile(fi1, fi2) {
		t.Fatal("presenceSweep rewrote presence.json during steady Away (file replaced)")
	}
	if LoadPresence().UpdatedAt != base+1000 {
		t.Fatalf("persisted UpdatedAt changed during steady Away: got %d, want %d", LoadPresence().UpdatedAt, base+1000)
	}
}
