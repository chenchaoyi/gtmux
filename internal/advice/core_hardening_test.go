package advice

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/state"
)

// CQH-008: FromHQHome resolves symlinks and accepts HQ subdirectories while rejecting
// sibling prefix directories; GiveWithHarm, RecordOmission, and Mark serialize under flock.
func TestCQH008FromHQHomeSymlinkSubtreeAndFlockSerialization(t *testing.T) {
	t.Run("from_hq_home_symlink_and_subtree", func(t *testing.T) {
		base := t.TempDir()
		realHome := filepath.Join(base, "real-home")
		hqDir := filepath.Join(realHome, ".config", "gtmux", "hq")
		notesDir := filepath.Join(hqDir, "notes")
		siblingDir := filepath.Join(realHome, ".config", "gtmux", "hq-other")
		for _, d := range []string{notesDir, siblingDir} {
			if err := os.MkdirAll(d, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		linkHome := filepath.Join(base, "link-home")
		if err := os.Symlink(realHome, linkHome); err != nil {
			t.Fatal(err)
		}
		t.Setenv("HOME", linkHome)
		t.Setenv("GTMUX_HQ_HOME", "")

		origWD, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chdir(origWD) })

		// Physical HQ root matches symlinked HOME -> HQHome.
		if err := os.Chdir(hqDir); err != nil {
			t.Fatal(err)
		}
		if !FromHQHome() {
			t.Fatalf("FromHQHome() = false from physical HQ root %s (HQHome=%s)", hqDir, state.HQHome())
		}

		// Subdirectory beneath HQ root matches.
		if err := os.Chdir(notesDir); err != nil {
			t.Fatal(err)
		}
		if !FromHQHome() {
			t.Fatalf("FromHQHome() = false from HQ subdir %s", notesDir)
		}

		// Sibling directory sharing the same string prefix must NOT match.
		if err := os.Chdir(siblingDir); err != nil {
			t.Fatal(err)
		}
		if FromHQHome() {
			t.Fatalf("FromHQHome() = true from sibling directory %s", siblingDir)
		}
	})

	t.Run("concurrent_give_omission_and_mark_have_unique_ids_and_no_deadlock", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		t.Setenv("GTMUX_HQ_HOME", "")

		const workers = 12
		var wg sync.WaitGroup
		ids := make(chan string, workers*2)
		errs := make(chan error, workers*3)

		for i := 0; i < workers; i++ {
			wg.Add(1)
			idx := i
			go func() {
				defer wg.Done()
				id1, err := GiveWithHarm(fmt.Sprintf("advice-%d", idx), "why", "hygiene", HarmMedium, 1000+int64(idx))
				if err != nil {
					errs <- err
					return
				}
				ids <- id1
				if err := Mark(id1, Taken, "applied", 1100+int64(idx)); err != nil {
					errs <- err
				}
				id2, err := RecordOmission(fmt.Sprintf("omission-%d", idx), "missed alert", "hygiene", HarmHigh, 1200+int64(idx))
				if err != nil {
					errs <- err
					return
				}
				ids <- id2
			}()
		}
		wg.Wait()
		close(ids)
		close(errs)

		for err := range errs {
			t.Fatalf("concurrent advice operation error: %v", err)
		}

		seen := map[string]bool{}
		for id := range ids {
			if seen[id] {
				t.Fatalf("duplicate advice ID allocated under concurrency: %s", id)
			}
			seen[id] = true
		}
		if len(seen) != workers*2 {
			t.Fatalf("unique IDs = %d, want %d", len(seen), workers*2)
		}

		live, err := List()
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if len(live) != workers*2 {
			t.Fatalf("List len = %d, want %d", len(live), workers*2)
		}
		taken, omissions := 0, 0
		for _, a := range live {
			switch a.Outcome {
			case Taken:
				taken++
			case Omission:
				omissions++
			default:
				t.Fatalf("unexpected outcome %q for %s", a.Outcome, a.ID)
			}
		}
		if taken != workers || omissions != workers {
			t.Fatalf("outcomes: taken=%d omissions=%d, want %d each", taken, omissions, workers)
		}
	})
}
