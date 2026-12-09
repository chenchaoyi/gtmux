package hq

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPHP2002_ActionLeaseMutualExclusionAndYieldIntegration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	realRepo := filepath.Join(home, "repo-real")
	if err := os.MkdirAll(realRepo, 0o700); err != nil {
		t.Fatal(err)
	}
	symRepo := filepath.Join(home, "repo-link")
	if err := os.Symlink(realRepo, symRepo); err != nil {
		t.Fatal(err)
	}

	if k1, k2 := CanonicalActionLeaseKey(realRepo, "main", "Reap"), CanonicalActionLeaseKey(symRepo, " main ", "reap"); k1 != k2 {
		t.Fatalf("symlinked repo keys diverged: %q vs %q", k1, k2)
	}

	lease, err := AcquireActionLease(realRepo, "main", "reap", 120)
	if err != nil {
		t.Fatalf("AcquireActionLease failed: %v", err)
	}
	defer func() { _ = lease.Release() }()

	if !IsActionLeaseHeld(symRepo, "main", "reap") {
		t.Fatal("IsActionLeaseHeld returned false while lease held")
	}
	if _, err := AcquireActionLease(symRepo, "main", "reap", 120); !errors.Is(err, ErrActionLeaseHeld) {
		t.Fatalf("contending acquire error = %v, want ErrActionLeaseHeld", err)
	}
	// Distinct branch or action kind does not collide.
	other, err := AcquireActionLease(realRepo, "feat/other", "reap", 120)
	if err != nil {
		t.Fatalf("distinct branch unexpectedly contended: %v", err)
	}
	_ = other.Release()

	// CheckCommanderYield fails closed when ActionLeaseHeld is true.
	v := CheckCommanderYield(
		YieldRequest{TargetPane: "%1", ObservedSeq: 10, PlannedAt: 1000, Now: 1005},
		YieldSnapshot{ComposerClear: true, ActionLeaseHeld: true},
	)
	if !v.Yield || v.Reason != "action-lease-held" {
		t.Fatalf("CheckCommanderYield = %+v, want Yield=true reason=action-lease-held", v)
	}

	if err := lease.Release(); err != nil {
		t.Fatalf("Release failed: %v", err)
	}
	if IsActionLeaseHeld(realRepo, "main", "reap") {
		t.Fatal("IsActionLeaseHeld remained true after release")
	}
	reacquired, err := AcquireActionLease(realRepo, "main", "reap", 120)
	if err != nil {
		t.Fatalf("re-acquire after release failed: %v", err)
	}
	_ = reacquired.Release()
}
