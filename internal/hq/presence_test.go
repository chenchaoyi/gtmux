package hq

import "testing"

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
