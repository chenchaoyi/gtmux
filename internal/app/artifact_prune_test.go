package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/artifact"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestACD004_DoctorAndCLIPruneConversationPreviews(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	work := t.TempDir()
	pinnedSrc := filepath.Join(work, "pinned.md")
	if err := os.WriteFile(pinnedSrc, []byte("pinned-content"), 0600); err != nil {
		t.Fatal(err)
	}
	pinned, err := artifact.Add(pinnedSrc, "sess-1", "")
	if err != nil {
		t.Fatal(err)
	}

	iterSrc := filepath.Join(work, "mockup.html")
	// Create two >55 MiB total superseded automatic copies? Per-file limit is 30 MiB;
	// four 26 MiB superseded copies exceed the 100 MiB reclaimable recommendation threshold.
	chunk := bytes.Repeat([]byte("a"), 26<<20)
	for i := 0; i < 5; i++ {
		body := append([]byte{byte('0' + i)}, chunk...)
		if err := os.WriteFile(iterSrc, body, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := artifact.Linked(iterSrc, "sess-1", ""); err != nil {
			t.Fatal(i, err)
		}
	}

	footprint := measureStateStorage(state.Dir())
	if footprint.unclassified != 0 || footprint.working <= 100<<20 {
		t.Fatalf("expected artifacts to be classified under working storage, got working=%d unclassified=%d", footprint.working, footprint.unclassified)
	}

	row := rowArtifacts()
	if row.status != stRec || !strings.Contains(row.note, "gtmux artifact prune") {
		t.Fatalf("expected stRec with prune guidance, got status=%v value=%q note=%q", row.status, row.value, row.note)
	}

	fs := &fixState{yes: true}
	if applied := fs.stepArtifactPrune(); applied != 1 {
		t.Fatalf("expected stepArtifactPrune to apply once, got %d (errs=%v)", applied, fs.errs)
	}

	afterRow := rowArtifacts()
	if afterRow.status != stInfo {
		t.Fatalf("expected stInfo after doctor prune, got status=%v value=%q note=%q", afterRow.status, afterRow.value, afterRow.note)
	}
	if _, err := artifact.Get(pinned.ID); err != nil {
		t.Fatalf("pinned deliverable must survive doctor prune: %v", err)
	}

	// Verify CLI `gtmux artifact prune --json` reclaims any newly superseded automatic copy.
	if err := os.WriteFile(iterSrc, []byte("small-next"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := artifact.Linked(iterSrc, "sess-1", ""); err != nil {
		t.Fatal(err)
	}
	rOut, wOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	origStdout := os.Stdout
	os.Stdout = wOut
	rc := cmdArtifact([]string{"prune", "--json"})
	_ = wOut.Close()
	os.Stdout = origStdout
	if rc != 0 {
		t.Fatalf("cmdArtifact prune --json returned %d", rc)
	}
	var pruned artifact.PruneResult
	if err := json.NewDecoder(rOut).Decode(&pruned); err != nil {
		t.Fatal(err)
	}
	_ = rOut.Close()
	if pruned.Removed != 1 {
		t.Fatalf("expected CLI prune to remove 1 superseded copy, got %+v", pruned)
	}
}
