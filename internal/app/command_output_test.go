package app

import (
	"strings"
	"testing"
)

func TestCCR002ExtractCommandOutputDiffsAndCleansPaneOutput(t *testing.T) {
	before := strings.Join([]string{
		"• Ran 4 commands (+3 · ls)",
		"────────────────────────────",
		"> ",
		"────────────────────────────",
	}, "\n")
	after := strings.Join([]string{
		"• Ran 4 commands (+3 · ls)",
		"\x1b[1m> /rename gtmux general dev\x1b[0m",
		"  \x1b[32m└ Conversation renamed to: gtmux general dev\x1b[0m",
		"────────────────────────────",
		"> ",
		"? for shortcuts",
	}, "\n")

	got := extractCommandOutput(before, after, "/rename gtmux general dev")
	want := "Conversation renamed to: gtmux general dev"
	if got != want {
		t.Fatalf("extractCommandOutput = %q, want %q", got, want)
	}

	// Identical before/after produces empty output (never echoes stale screen).
	if same := extractCommandOutput(before, before, "/status"); same != "" {
		t.Fatalf("identical pane captures should yield empty output, got %q", same)
	}

	// Long output is bounded cleanly to 6 lines.
	many := []string{"• Ran 4 commands (+3 · ls)", "> /status"}
	for i := 0; i < 12; i++ {
		many = append(many, "  └ line item "+strings.Repeat("x", 10))
	}
	bounded := extractCommandOutput(before, strings.Join(many, "\n"), "/status")
	if lines := strings.Split(bounded, "\n"); len(lines) != 6 {
		t.Fatalf("bounded lines = %d, want 6 (%q)", len(lines), bounded)
	}
}
