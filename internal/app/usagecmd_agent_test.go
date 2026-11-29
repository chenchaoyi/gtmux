package app

import (
	"testing"
)

// USG-CMP-001: `gtmux usage --agent` rejects unknown or empty agent keys with exit code 2.
func TestUSGCMP001_CmdUsageAgentFilterValidation(t *testing.T) {
	if code := cmdUsage([]string{"--agent"}); code != 2 {
		t.Fatalf("cmdUsage(--agent) = %d, want 2", code)
	}
	if code := cmdUsage([]string{"--agent="}); code != 2 {
		t.Fatalf("cmdUsage(--agent=) = %d, want 2", code)
	}
	if code := cmdUsage([]string{"--agent", "not-an-agent"}); code != 2 {
		t.Fatalf("cmdUsage(--agent not-an-agent) = %d, want 2", code)
	}
}
