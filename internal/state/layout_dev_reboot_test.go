package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// STM-001: Persisted storage journals and active purpose terminal-input cutover
// records survive APFS st_dev renumbering across OS reboots while still failing
// closed when an inode or file mode changes.
func TestSTM001_StorageLayoutSurvivesRebootDevRenumbering(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	before := layoutFixture(t, "events.jsonl", "event-1\n")
	layoutFixture(t, "uploads/pic.png", "png-bytes")
	layoutFixture(t, "terminal-input/pending", "keep")

	if err := ChangeStorageLayout(true, layoutWritersStopped); err != nil {
		t.Fatal(err)
	}
	if err := ChangeWorkflowLayout(true, layoutWritersStopped); err != nil {
		t.Fatal(err)
	}

	// Simulate an APFS reboot renumbering the recorded Marker.Dev in workflow-grouped phase.
	rewriteJournalDev := func(fakeDev uint64) {
		t.Helper()
		p := filepath.Join(Dir(), layoutTransition)
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if m, ok := doc["Marker"].(map[string]any); ok {
			m["Dev"] = fakeDev
		}
		if bm, ok := doc["BaseMarker"].(map[string]any); ok {
			bm["Dev"] = fakeDev
		}
		out, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if err := WritePrivateFile(p, out); err != nil {
			t.Fatal(err)
		}
	}

	rewriteJournalDev(99999991)
	if err := CheckStorageLayout(); err != nil {
		t.Fatalf("workflow-grouped CheckStorageLayout failed after simulated APFS st_dev change: %v", err)
	}
	if err := CheckPurposeSource(); err != nil {
		t.Fatalf("CheckPurposeSource failed after simulated APFS st_dev change: %v", err)
	}
	if err := ChangePurposeLayout(true, layoutWritersStopped); err != nil {
		t.Fatalf("ChangePurposeLayout forward failed after simulated APFS st_dev change: %v", err)
	}

	// Simulate another reboot after purpose categories are active: both the layout
	// journal and terminal-input-cutover.json carry the pre-reboot st_dev.
	rewriteJournalDev(88888882)
	cutoverPath := filepath.Join(Dir(), purposeInputRecord)
	rawCutover, err := os.ReadFile(cutoverPath)
	if err != nil {
		t.Fatal(err)
	}
	var cutover inputGenerationRecord
	if err := json.Unmarshal(rawCutover, &cutover); err != nil {
		t.Fatal(err)
	}
	cutover.Directory["dev"] = "88888882"
	cutover.Marker["dev"] = "88888882"
	rewrittenCutover, err := json.Marshal(cutover)
	if err != nil {
		t.Fatal(err)
	}
	if err := WritePrivateFile(cutoverPath, rewrittenCutover); err != nil {
		t.Fatal(err)
	}

	if err := CheckStorageLayout(); err != nil {
		t.Fatalf("purpose-active CheckStorageLayout failed after simulated APFS st_dev change: %v", err)
	}
	if !PurposeInputAdmitted(Dir(), cutover.Token) {
		t.Fatal("PurposeInputAdmitted rejected valid purpose layout after simulated APFS st_dev change")
	}
	wantLayoutContents(t, StorePath("events.jsonl"), "event-1\n", before)

	// Mutating the recorded Inode MUST still fail closed.
	p := filepath.Join(Dir(), layoutTransition)
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["Marker"].(map[string]any)["Inode"] = uint64(4242424242)
	tampered, _ := json.Marshal(doc)
	if err := WritePrivateFile(p, tampered); err != nil {
		t.Fatal(err)
	}
	if err := CheckStorageLayout(); err == nil {
		t.Fatal("expected CheckStorageLayout to fail when Marker.Inode is altered")
	}
}
