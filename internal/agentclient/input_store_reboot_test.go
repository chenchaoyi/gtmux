package agentclient

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/state"
)

// STM-001: agentclient resolveInputStore survives APFS st_dev renumbering across
// reboots while rejecting altered inodes or zeroed device fields.
func TestSTM001_InputStoreSurvivesRebootDevRenumbering(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := state.InitializePurposeStorage(); err != nil {
		t.Fatal(err)
	}
	root := state.Dir()
	wantDir := filepath.Join(root, "sessions", "terminal-input")
	if got := InputDir(); got != wantDir {
		t.Fatalf("initial InputDir() = %q, want %q", got, wantDir)
	}

	// Rewrite persisted Dev in both .storage-layout-transition.json and terminal-input-cutover.json.
	jPath := filepath.Join(root, ".storage-layout-transition.json")
	jRaw, err := os.ReadFile(jPath)
	if err != nil {
		t.Fatal(err)
	}
	var jDoc map[string]any
	if err := json.Unmarshal(jRaw, &jDoc); err != nil {
		t.Fatal(err)
	}
	jDoc["Marker"].(map[string]any)["Dev"] = uint64(77777771)
	jDoc["BaseMarker"].(map[string]any)["Dev"] = uint64(77777771)
	jBytes, _ := json.Marshal(jDoc)
	if err := state.WritePrivateFile(jPath, jBytes); err != nil {
		t.Fatal(err)
	}

	cPath := filepath.Join(root, "terminal-input-cutover.json")
	cRaw, err := os.ReadFile(cPath)
	if err != nil {
		t.Fatal(err)
	}
	var cDoc map[string]any
	if err := json.Unmarshal(cRaw, &cDoc); err != nil {
		t.Fatal(err)
	}
	cDoc["directory"].(map[string]any)["dev"] = "77777771"
	cDoc["marker"].(map[string]any)["dev"] = "77777771"
	cBytes, _ := json.Marshal(cDoc)
	if err := state.WritePrivateFile(cPath, cBytes); err != nil {
		t.Fatal(err)
	}

	if got := InputDir(); got != wantDir {
		t.Fatalf("post-reboot InputDir() = %q, want %q", got, wantDir)
	}

	// Altered directory inode or zero dev must fail closed.
	origIno := cDoc["directory"].(map[string]any)["ino"]
	cDoc["directory"].(map[string]any)["ino"] = "999999999"
	badIno, _ := json.Marshal(cDoc)
	if err := state.WritePrivateFile(cPath, badIno); err != nil {
		t.Fatal(err)
	}
	if got := InputDir(); got != "" {
		t.Fatalf("altered inode must fail closed, got %q", got)
	}

	cDoc["directory"].(map[string]any)["ino"] = origIno
	cDoc["directory"].(map[string]any)["dev"] = "0"
	badDev, _ := json.Marshal(cDoc)
	if err := state.WritePrivateFile(cPath, badDev); err != nil {
		t.Fatal(err)
	}
	if got := InputDir(); got != "" {
		t.Fatalf("zero dev must fail closed, got %q", got)
	}
}
