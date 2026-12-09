package prompt

import (
	"strings"
	"testing"
)

func TestCodexFolderAccessRemainsActionableWaiting(t *testing.T) {
	codexTrust := strings.Join([]string{
		"Folder access",
		"Trust this folder?",
		"",
		"  › 1. Trust and continue",
		"    2. Back to Agent Command Center",
	}, "\n")

	if !IsStartupGate(codexTrust, "codex") {
		t.Fatal("expected IsStartupGate(codex) to recognize Codex folder access gate")
	}
	opts := WaitingOptions(codexTrust)
	if len(opts) != 2 {
		t.Fatalf("WaitingOptions on Codex folder access = %+v, want 2 actionable options", opts)
	}
	if actionable := ActionableWaitingOptions(codexTrust); len(actionable) != 2 {
		t.Fatalf("ActionableWaitingOptions on Codex folder access = %+v, want 2", actionable)
	}

	claudeGate := strings.Join([]string{
		"Do you trust the files in this folder?",
		"",
		"  ❯ 1. Yes, proceed",
		"    2. No, exit",
	}, "\n")
	if !IsStartupGate(claudeGate, "claude") {
		t.Fatal("expected IsStartupGate to recognize Claude default trust gate")
	}
	if opts := WaitingOptions(claudeGate); opts != nil {
		t.Fatalf("Claude default startup gate should stay excluded from WaitingOptions, got %+v", opts)
	}
}
