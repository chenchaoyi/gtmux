package state

import (
	"path/filepath"
	"testing"
)

// TestBackgroundMarker round-trips the background-work marker: write count+label,
// read it back, and clear it. A count <= 0 clears instead of writing.
func TestBackgroundMarker(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	if got, want := BackgroundPath("%9"), filepath.Join(home, ".local", "share", "gtmux", "bg", "%9"); got != want {
		t.Fatalf("BackgroundPath = %q, want %q", got, want)
	}

	// Absent marker → zero.
	if n, label := ReadBackground("%9"); n != 0 || label != "" {
		t.Fatalf("absent marker = (%d, %q), want (0, \"\")", n, label)
	}

	if err := WriteBackground("%9", 2, "npm run dev"); err != nil {
		t.Fatal(err)
	}
	if n, label := ReadBackground("%9"); n != 2 || label != "npm run dev" {
		t.Fatalf("marker = (%d, %q), want (2, %q)", n, label, "npm run dev")
	}

	// A tab in the label must not corrupt the "<count>\t<label>" encoding.
	if err := WriteBackground("%9", 1, "a\tb"); err != nil {
		t.Fatal(err)
	}
	if n, label := ReadBackground("%9"); n != 1 || label != "a b" {
		t.Fatalf("tab-sanitized marker = (%d, %q), want (1, %q)", n, label, "a b")
	}

	// count <= 0 clears.
	if err := WriteBackground("%9", 0, "x"); err != nil {
		t.Fatal(err)
	}
	if n, _ := ReadBackground("%9"); n != 0 {
		t.Fatalf("count 0 should clear, got %d", n)
	}

	// ClearBackground removes an existing marker.
	_ = WriteBackground("%9", 3, "go test")
	ClearBackground("%9")
	if n, _ := ReadBackground("%9"); n != 0 {
		t.Fatalf("ClearBackground should remove the marker, got %d", n)
	}
}

// BG-SUB-001: Structured background items round-trip via WriteBackgroundItems /
// ReadBackgroundDetail while preserving legacy ReadBackground compatibility.
func TestBGSUB001_StructuredBackgroundItems(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	items := []BackgroundItem{
		{Kind: "subagent", Label: "Web and CLI Settings Auditor", Detail: "Reading file · 1m50s"},
		{Kind: "subagent", Label: "macOS Preferences UX Auditor", Detail: "Reading file · 1m51s"},
		{Kind: "task", Label: "npm run dev"},
	}
	if err := WriteBackgroundItems("%12", 3, "macOS Preferences UX Auditor", items); err != nil {
		t.Fatal(err)
	}
	n, label, got := ReadBackgroundDetail("%12")
	if n != 3 || label != "macOS Preferences UX Auditor" || len(got) != 3 {
		t.Fatalf("ReadBackgroundDetail = (%d, %q, %+v), want 3 items", n, label, got)
	}
	if got[0].Kind != "subagent" || got[0].Label != "Web and CLI Settings Auditor" || got[0].Detail != "Reading file · 1m50s" {
		t.Fatalf("got[0] = %+v", got[0])
	}
	if got[2].Kind != "task" || got[2].Label != "npm run dev" {
		t.Fatalf("got[2] = %+v", got[2])
	}
	// Legacy reader still returns count + label cleanly.
	if rn, rlabel := ReadBackground("%12"); rn != 3 || rlabel != "macOS Preferences UX Auditor" {
		t.Fatalf("ReadBackground on JSON marker = (%d, %q)", rn, rlabel)
	}
	// Legacy TSV marker still decodes via ReadBackgroundDetail.
	if err := WriteBackground("%13", 2, "go test ./..."); err != nil {
		t.Fatal(err)
	}
	if ln, llabel, litems := ReadBackgroundDetail("%13"); ln != 2 || llabel != "go test ./..." || len(litems) != 0 {
		t.Fatalf("ReadBackgroundDetail on legacy TSV = (%d, %q, %+v)", ln, llabel, litems)
	}
	// count <= 0 clears structured marker.
	if err := WriteBackgroundItems("%12", 0, "", nil); err != nil {
		t.Fatal(err)
	}
	if cn, _, citems := ReadBackgroundDetail("%12"); cn != 0 || len(citems) != 0 {
		t.Fatalf("cleared marker = (%d, %+v), want empty", cn, citems)
	}
}

// PBI-003: Dead-pane and orphan marker reapers remove bg, usagewarn, usagewarn-gate,
// and turn-error markers so reused pane IDs never inherit stale state.
func TestPBI003_ReapersCleanStaleBgUsageWarnAndTurnError(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	_ = WriteBackground("%99", 2, "stale")
	_ = WriteMarker(UsageWarnPath("%99"), "ctx 95%")
	_ = WriteMarker(StorePath("usagewarn-gate", "%99"), "123456")
	_ = WriteMarker(TurnErrorPath("%99"), "old crash")

	ReapOrphanTurnMarkers(map[string]bool{"%1": true})
	for name, path := range map[string]string{
		"bg":             BackgroundPath("%99"),
		"usagewarn":      UsageWarnPath("%99"),
		"usagewarn-gate": StorePath("usagewarn-gate", "%99"),
		"turn-error":     TurnErrorPath("%99"),
	} {
		if Exists(path) {
			t.Fatalf("ReapOrphanTurnMarkers left dead pane %s marker at %s", name, path)
		}
	}

	_ = WriteMarker(StorePath("usagewarn-gate", "%98"), "123456")
	_ = WriteMarker(TurnErrorPath("%98"), "old crash")
	ReapDeadPaneState(map[string]bool{"%1": true})
	if Exists(StorePath("usagewarn-gate", "%98")) || Exists(TurnErrorPath("%98")) {
		t.Fatal("ReapDeadPaneState left usagewarn-gate or turn-error marker behind")
	}
}
