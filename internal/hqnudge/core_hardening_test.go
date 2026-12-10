package hqnudge

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// CQH-002: enqueueKeyed updates an existing queued generation atomically with 0600 mode.
func TestCQH002EnqueueKeyedAtomicPrivateWrite(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	prevUmask := syscall.Umask(0)
	defer syscall.Umask(prevUmask)

	f := &fake{}
	x := f.io()
	x.nowNano = func() int64 { return 100 }
	enqueueKeyed(x, "atomic-key", "» gtmux·tick │ v1", 0)

	field := keyField("atomic-key")
	name := pendingKey(field)
	if name == "" {
		t.Fatal("expected pending keyed wake file")
	}
	p := filepath.Join(queueDir(), name)
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}

	enqueueKeyed(x, "atomic-key", "» gtmux·tick │ v2", 0)
	after, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if after.Mode().Perm() != 0o600 {
		t.Fatalf("queued wake mode = %o, want 0600", after.Mode().Perm())
	}
	if os.SameFile(before, after) {
		t.Fatal("enqueueKeyed updated in place instead of atomic replacement")
	}
	b, err := os.ReadFile(p)
	if err != nil || !strings.Contains(string(b), "v2") {
		t.Fatalf("queued wake content = %q err=%v, want v2", string(b), err)
	}
}

// CQH-010: repairStranded settles directly when waitAckConfirmed succeeds after Enter,
// without recursing into repairStranded (and without re-checking ackConfirmed).
func TestCQH010RepairStrandedSettlesDirectlyWithoutRecursing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	f := &fake{swallow: true}
	deliver(f.io(), "%hq", "» ◆ gtmux·waiting  %14 needs a decision")
	if _, ok := readRepair(); !ok {
		t.Fatal("expected active repair state after swallowed Enter")
	}

	// Allow the Enter repair to succeed, then make subsequent captures disappear
	// right after confirmation: a recursive repairStranded would see ackConfirmed==false
	// and wrongly park the already-confirmed wake instead of settling it.
	f.swallow = false
	f.nano += int64(enterRepairBackoff)
	x := f.io()
	ackReads := 0
	origCapture := x.capture
	x.capture = func(pane string) string {
		if len(f.sent) > 0 {
			ackReads++
			if ackReads <= 2 {
				return origCapture(pane)
			}
			// Simulate screen scrolling past the batch ID after initial confirmation.
			return "scrolled-away-output\n"
		}
		return origCapture(pane)
	}

	repairStranded(x, "%hq")

	if _, ok := readRepair(); ok {
		t.Fatal("expected repair.json to be removed after direct settlement")
	}
	if legacyUncertainCount() != 0 {
		t.Fatalf("expected 0 parked legacy-uncertain claims after direct settlement, got %d", legacyUncertainCount())
	}
	if queuedCount(t) != 0 {
		t.Fatalf("expected empty queue after direct settlement, got %d", queuedCount(t))
	}
	if f.enters < 2 {
		t.Fatalf("expected repair Enter to fire, enters=%d", f.enters)
	}
	_ = time.Second
}
