package state

import "testing"

// TestPerfGuardFrameAndCPUThrottleUnchangedWrites verifies SPR-005:
// repeated unchanged PaneFrameWorking and PaneCPUWorking polls inside the
// throttle interval perform zero redundant disk reads or truncates, while
// changes flush immediately and preserve accurate working/idle transitions.
func TestPerfGuardFrameAndCPUThrottleUnchangedWrites(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	// Warm initial baselines on disk.
	if PaneFrameWorking("%91", "static-screen", 1000) {
		t.Fatal("first frame observation must be idle")
	}
	if PaneCPUWorking("%91", 10.0, 1000) {
		t.Fatal("first cpu observation must be idle")
	}

	frBefore, fwBefore := perfFrameReads.Load(), perfFrameWrites.Load()
	crBefore, cwBefore := perfCPUReads.Load(), perfCPUWrites.Load()

	// Unchanged polls inside the 3s throttle window: 0 disk reads and 0 disk writes.
	for _, ts := range []int64{1001, 1002} {
		if PaneFrameWorking("%91", "static-screen", ts) {
			t.Fatalf("static frame at %d reported working", ts)
		}
		if PaneCPUWorking("%91", 10.0, ts) {
			t.Fatalf("static cpu at %d reported working", ts)
		}
	}
	if dr, dw := perfFrameReads.Load()-frBefore, perfFrameWrites.Load()-fwBefore; dr != 0 || dw != 0 {
		t.Fatalf("expected 0 frame disk reads/writes inside throttle window, got reads=%d writes=%d", dr, dw)
	}
	if dr, dw := perfCPUReads.Load()-crBefore, perfCPUWrites.Load()-cwBefore; dr != 0 || dw != 0 {
		t.Fatalf("expected 0 cpu disk reads/writes inside throttle window, got reads=%d writes=%d", dr, dw)
	}

	// Content change and active CPU rise must flush immediately and report working.
	fwBefore = perfFrameWrites.Load()
	cwBefore = perfCPUWrites.Load()
	if !PaneFrameWorking("%91", "new-screen", 1002) {
		t.Fatal("changed frame must report working")
	}
	if !PaneCPUWorking("%91", 12.0, 1003) {
		t.Fatal("rising cpu must report working")
	}
	if perfFrameWrites.Load()-fwBefore != 1 {
		t.Fatal("changed frame did not flush immediately")
	}
	if perfCPUWrites.Load()-cwBefore != 1 {
		t.Fatal("changed cpu did not flush immediately")
	}
}
