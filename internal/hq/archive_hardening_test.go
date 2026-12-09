package hq

import (
	"bytes"
	"errors"
	"fmt"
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

func TestHRR002AutomaticSnapshotToleratesAtomicWorkspaceWritesAndRetriesTransientChanges(t *testing.T) {
	root := seedMemory(t)
	wsPath := filepath.Join(root, "workspace", "records.json")
	if err := os.MkdirAll(filepath.Dir(wsPath), 0o700); err != nil {
		t.Fatal(err)
	}
	initialJSON := `{"schema":3,"revision":1,"matters":{},"messages":{},"reconciliations":{},"assessments":{},"intent_attempts":{},"observation_cursors":{},"changes":[]}`
	updatedJSON := `{"schema":3,"revision":2,"matters":{},"messages":{},"reconciliations":{},"assessments":{},"intent_attempts":{},"observation_cursors":{},"changes":[{"seq":1,"at":100,"kind":"update"}]}`
	if err := os.WriteFile(wsPath, []byte(initialJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	// Simulate hqworkspace atomically renaming a fresh records.json between
	// selectArchive and opening workspace/records.json during export.
	oldHook := archiveBeforeEntryOpen
	replaced := 0
	archiveBeforeEntryOpen = func(name string) {
		if name != "workspace/records.json" || replaced > 0 {
			return
		}
		replaced++
		tmp := filepath.Join(filepath.Dir(wsPath), ".records-atomic")
		if err := os.WriteFile(tmp, []byte(updatedJSON), 0o600); err == nil {
			_ = os.Rename(tmp, wsPath)
		}
	}
	t.Cleanup(func() { archiveBeforeEntryOpen = oldHook })

	snapPath, wrote, err := Snapshot(snapshotTime())
	if err != nil || !wrote {
		t.Fatalf("Snapshot() failed across atomic records.json rename: wrote=%v err=%v", wrote, err)
	}
	if replaced != 1 {
		t.Fatalf("expected atomic rename hook to trigger once, got %d", replaced)
	}
	a, err := readMemoryArchive(snapPath, "")
	if err != nil {
		t.Fatalf("readMemoryArchive failed: %v", err)
	}
	if got := string(a.files["workspace/records.json"].data); got != updatedJSON {
		t.Fatalf("snapshot did not capture atomic replacement cleanly: got %q", got)
	}

	// Verify transient errArchiveSourceChanged recovers within bounded retries.
	oldPublish := publishAutomaticSnapshotFn
	oldSleep := automaticSnapshotRetrySleep
	oldDelay := automaticSnapshotRetryDelay
	t.Cleanup(func() {
		publishAutomaticSnapshotFn = oldPublish
		automaticSnapshotRetrySleep = oldSleep
		automaticSnapshotRetryDelay = oldDelay
	})
	automaticSnapshotRetrySleep = func(time.Duration) {}
	automaticSnapshotRetryDelay = time.Millisecond
	calls := 0
	publishAutomaticSnapshotFn = func(now time.Time, c SnapshotPolicy) (string, bool, error) {
		calls++
		if calls < 3 {
			return "", false, fmt.Errorf("%w: notes/board.md", errArchiveSourceChanged)
		}
		return oldPublish(now, c)
	}
	if err := os.WriteFile(filepath.Join(root, "notes", "board.md"), []byte("updated board"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, wrote2, err := Snapshot(snapshotTime().Add(2 * time.Hour)); err != nil || !wrote2 {
		t.Fatalf("expected transient source-change retry to succeed: wrote=%v err=%v", wrote2, err)
	}
	if calls != 3 {
		t.Fatalf("expected 3 publish attempts (2 transient failures + 1 success), got %d", calls)
	}

	// Verify symlink replacement right before open still fails closed.
	archiveBeforeEntryOpen = func(name string) {
		if name != "notes/board.md" {
			return
		}
		board := filepath.Join(root, "notes", "board.md")
		_ = os.Remove(board)
		_ = os.Symlink(filepath.Join(root, "AGENTS.md"), board)
	}
	var swapped bytes.Buffer
	err = writeSelectedArchive(&swapped, root, true, nil)
	if !errors.Is(err, errArchiveSourceChanged) {
		t.Fatalf("expected symlink swap during export to fail with errArchiveSourceChanged, got %v", err)
	}
}
