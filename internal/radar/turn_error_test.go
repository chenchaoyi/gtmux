package radar

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

// TER-002: Radar propagates turn-outcome=error and turn-error marker to
// Pane.Errored and Pane.ErrorText on idle tmux panes even without a transcript
// error record, and prevents errored panes from claiming Latest.
func TestTER002_RadarPropagatesTurnErrorMarkerWithoutTranscriptError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AGY_HOME", t.TempDir())

	now := time.Now().Unix()
	const paneID = "%7"
	const errMsg = "NOT_FOUND (code 404): Requested entity was not found."

	if err := state.Touch(state.FinishedPath(paneID)); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteMarker(state.TurnOutcomePath(paneID), "error"); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteMarker(state.TurnErrorPath(paneID), errMsg); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteMarker(state.LastFinishedPath(), paneID); err != nil {
		t.Fatal(err)
	}

	origCapture := paneCapture
	paneCapture = func(id string) string {
		if id == paneID {
			return "⚠ NOT_FOUND (code 404): Requested entity was not found.\n────────────────────────────\n> █\n"
		}
		return ""
	}
	defer func() { paneCapture = origCapture }()

	line := strings.Join([]string{
		paneID, "Objectionable media website", "0", "0",
		"agy", "agy", "0", strconv.FormatInt(now-10, 10), "4242", t.TempDir(), "0", "", "1",
	}, "\t")

	withFixture(t, []string{line}, func() {
		panes := GatherAgents()
		if len(panes) != 1 {
			t.Fatalf("GatherAgents len = %d, want 1", len(panes))
		}
		p := panes[0]
		if p.Status != "idle" {
			t.Fatalf("Status = %q, want idle", p.Status)
		}
		if !p.Errored {
			t.Fatalf("Errored = false, want true (end_reason=%q)", p.EndReason)
		}
		if p.EndReason != "error" {
			t.Fatalf("EndReason = %q, want error", p.EndReason)
		}
		if !strings.Contains(p.ErrorText, "NOT_FOUND (code 404)") {
			t.Fatalf("ErrorText = %q, want 404 summary", p.ErrorText)
		}
		if p.Latest {
			t.Fatal("Latest = true on errored pane, want false")
		}
	})
}
