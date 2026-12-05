package hqnudge

import "testing"

// TestWakeAgentMatchesAndReceiptResolution verifies CSW-001: Claude Code's
// semver-renamed process and runtime-wrapped agents resolve to their canonical
// driver keys while bare shells and unrelated commands never match.
func TestWakeAgentMatchesAndReceiptResolution(t *testing.T) {
	noProbe := func() bool { return false }
	yesProbe := func() bool { return true }

	if !wakeAgentMatchesWith("claude", "2.1.237", noProbe, noProbe) {
		t.Fatal("claude semver foreground process must match claude live record")
	}
	if !wakeAgentMatchesWith("claude", "claude", noProbe, noProbe) {
		t.Fatal("literal claude foreground process must match")
	}
	if !wakeAgentMatchesWith("claude", "node", yesProbe, noProbe) {
		t.Fatal("ForegroundClaude probe must match claude live record")
	}
	if !wakeAgentMatchesWith("agy", "node", noProbe, noProbe) {
		t.Fatal("node-wrapped agy live record must match")
	}
	if !wakeAgentMatchesWith("opencode", "bun", noProbe, noProbe) {
		t.Fatal("bun-wrapped opencode live record must match")
	}
	if !wakeAgentMatchesWith("kimi", "python3", noProbe, noProbe) {
		t.Fatal("python3-wrapped kimi live record must match")
	}
	for _, bad := range []string{"", "zsh", "-zsh", "bash", "vim", "git"} {
		if wakeAgentMatchesWith("claude", bad, noProbe, noProbe) {
			t.Errorf("claude must not match %q", bad)
		}
		if wakeAgentMatchesWith("agy", bad, noProbe, noProbe) {
			t.Errorf("agy must not match %q", bad)
		}
	}

	if got := resolveReceiptAgent("2.1.237", "claude", false, "", noProbe, noProbe); got != "claude" {
		t.Errorf("resolveReceiptAgent(claude semver) = %q, want claude", got)
	}
	if got := resolveReceiptAgent("node", "agy", false, "", noProbe, noProbe); got != "agy" {
		t.Errorf("resolveReceiptAgent(node+agy) = %q, want agy", got)
	}
	if got := resolveReceiptAgent("2.1.237", "", false, "", noProbe, noProbe); got != "claude" {
		t.Errorf("resolveReceiptAgent(bare semver) = %q, want claude", got)
	}
	if got := resolveReceiptAgent("zsh", "claude", false, "", noProbe, noProbe); got != "zsh" {
		t.Errorf("resolveReceiptAgent(shell) = %q, want zsh (no false claude receipt)", got)
	}
}
