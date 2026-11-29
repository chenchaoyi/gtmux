package servermode

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/state"
)

// STM-002: GuardStatus detects when sleepguard.sh watches a pre-migration
// server-mode path, and Revoke writes stand-down markers to both the active
// path and any existing owned legacy path inside state.Dir() without recreating
// removed legacy directories.
func TestSTM002_GuardTracksPurposePathTransition(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	guardTmp := t.TempDir()
	origPlist, origScript := guardPlist, guardScript
	guardPlist = filepath.Join(guardTmp, "com.gtmux.sleepguard.plist")
	guardScript = filepath.Join(guardTmp, "sleepguard.sh")
	t.Cleanup(func() {
		guardPlist = origPlist
		guardScript = origScript
	})

	legacyDir := StateDir()
	legacyState := StatePath()
	legacyRevoke := RevokePath()
	if err := state.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(guardPlist, []byte(GuardPlist(legacyDir)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(guardScript, []byte(GuardScript(legacyState, legacyRevoke)), 0o755); err != nil {
		t.Fatal(err)
	}

	if g := GuardStatus(); !g.Installed || !g.Healthy {
		t.Fatalf("pre-migration GuardStatus = %+v, want Installed && Healthy", g)
	}

	// Transition storage to purpose categories while leaving sleepguard.sh on the legacy path.
	stopped := func() error { return nil }
	if err := state.ChangeStorageLayout(true, stopped); err != nil {
		t.Fatal(err)
	}
	if err := state.ChangeWorkflowLayout(true, stopped); err != nil {
		t.Fatal(err)
	}
	if err := state.ChangePurposeLayout(true, stopped); err != nil {
		t.Fatal(err)
	}

	if g := GuardStatus(); !g.Installed || g.Healthy {
		t.Fatalf("stale-path GuardStatus after purpose migration = %+v, want Installed && !Healthy", g)
	}

	// Revoke must write the active path without recreating the removed legacy directory
	// (which would violate checkActivePurposeRoutes).
	if err := Revoke(); err != nil {
		t.Fatal(err)
	}
	if !fileExists(RevokePath()) {
		t.Fatalf("expected active revoke marker at %s", RevokePath())
	}
	if _, err := os.Lstat(legacyDir); !os.IsNotExist(err) {
		t.Fatalf("Revoke recreated removed legacy directory %s: %v", legacyDir, err)
	}
	if err := state.CheckStorageLayout(); err != nil {
		t.Fatalf("CheckStorageLayout failed after Revoke: %v", err)
	}

	// If the legacy directory still exists (e.g. before migration completes), Revoke writes both.
	if err := os.MkdirAll(legacyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Revoke(); err != nil {
		t.Fatal(err)
	}
	if !fileExists(legacyRevoke) {
		t.Fatalf("expected legacy revoke marker at %s when legacy directory exists", legacyRevoke)
	}
	ClearRevoke()
	if fileExists(legacyRevoke) || fileExists(RevokePath()) {
		t.Fatal("ClearRevoke left a revoke marker behind")
	}
	_ = os.Remove(legacyDir)

	// Updating sleepguard.sh to the new StatePath/RevokePath restores Healthy=true.
	if err := os.WriteFile(guardScript, []byte(GuardScript(StatePath(), RevokePath())), 0o755); err != nil {
		t.Fatal(err)
	}
	if g := GuardStatus(); !g.Installed || !g.Healthy {
		t.Fatalf("refreshed GuardStatus = %+v, want Installed && Healthy", g)
	}
}
