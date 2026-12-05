package hq

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestArchiveHardeningExcludesStrayArchivesAndCleansPartialSnapshots(t *testing.T) {
	// Managed HQ files stay protected; stray archives/media/DS_Store outside or inside notes are excluded.
	for _, keep := range []string{
		"AGENTS.md",
		"LOCAL.md",
		"notes/board.md",
		"knowledge/pitfalls/a.md",
		"workspace/snapshot.json",
	} {
		if !automaticFile(keep, nil) {
			t.Errorf("expected managed file %q to be included", keep)
		}
	}
	for _, drop := range []string{
		".DS_Store",
		"notes/.DS_Store",
		"notes/export.tgz",
		"notes/export.tar",
		"stray-backup.tar.gz",
		"stray-build.ipa",
		"stray.log",
	} {
		if automaticFile(drop, nil) {
			t.Errorf("expected stray/archive file %q to be excluded", drop)
		}
		if !automaticFile(drop, []string{drop}) {
			t.Errorf("expected explicit include override for %q to work", drop)
		}
	}

	seedMemory(t)
	autoDir := automaticDir()
	first, wrote, err := Snapshot(snapshotTime())
	if err != nil || !wrote {
		t.Fatalf("Snapshot() failed: wrote=%v err=%v", wrote, err)
	}
	if _, err := os.Stat(first + ".json"); err != nil {
		t.Fatalf("expected committed snapshot receipt for %s: %v", first, err)
	}

	// Simulate a receipt write failure on the next snapshot: the uncommitted .tar.gz
	// must be cleaned up so it cannot permanently consume automatic recovery budget.
	if err := os.WriteFile(filepath.Join(MemoryRoot(), "notes", "delta.md"), []byte("change"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldWrite := writeSnapshotJSONFn
	writeSnapshotJSONFn = func(path string, v any) error {
		return errors.New("simulated receipt write failure")
	}
	t.Cleanup(func() { writeSnapshotJSONFn = oldWrite })

	if _, wrote2, err := Snapshot(snapshotTime().Add(2 * time.Hour)); err == nil || wrote2 {
		t.Fatalf("expected simulated failure, got wrote=%v err=%v", wrote2, err)
	}
	entries, err := os.ReadDir(autoDir)
	if err != nil {
		t.Fatal(err)
	}
	tarCount := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tar.gz") {
			tarCount++
		}
	}
	if tarCount != 1 {
		t.Fatalf("expected failed partial snapshot archive to be cleaned up, leaving 1 committed .tar.gz, got %d", tarCount)
	}
}
