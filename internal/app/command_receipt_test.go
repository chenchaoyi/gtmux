package app

import "testing"

func TestCHQ002ExtractCommandOutputStripsFooterAndGuardsEmptyBefore(t *testing.T) {
	// Persistent status bar / footer identical in before and after must be stripped.
	before := "prev line 1\nprev line 2\nclaude-opus-4-6 · 42% ctx · main\n"
	after := "prev line 1\nprev line 2\n❯ /cost\nTotal cost: $0.14\nclaude-opus-4-6 · 42% ctx · main\n"
	if got := extractCommandOutput(before, after, "/cost"); got != "Total cost: $0.14" {
		t.Fatalf("extractCommandOutput with footer = %q, want %q", got, "Total cost: $0.14")
	}

	// Empty before capture with no command echo must NOT dump ancient scrollback.
	scrollback := "ancient log line A\nancient log line B\nready\n"
	if got := extractCommandOutput("", scrollback, "/compact"); got != "" {
		t.Fatalf("extractCommandOutput with empty before and no echo = %q, want empty", got)
	}

	// Empty before capture WITH an explicit command echo still extracts lines after the echo.
	echoed := "ancient log line A\n❯ /cost\nSession cost: $0.08\n"
	if got := extractCommandOutput("", echoed, "/cost"); got != "Session cost: $0.08" {
		t.Fatalf("extractCommandOutput with empty before + echo = %q, want %q", got, "Session cost: $0.08")
	}
}
