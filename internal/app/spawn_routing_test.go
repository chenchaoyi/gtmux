package app

import (
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/routing"
)

func TestMER002_SpawnLaunchAndOneshotEffortRouting(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	// Interactive launch command preserves bare codex auto-review and adds translated effort.
	got := agentLaunchCommandWithProfile(routing.Profile{
		Agent:  "codex",
		Model:  "gpt-5.4",
		Effort: "high",
	})
	if !strings.Contains(got, "-m gpt-5.4") || !strings.Contains(got, `model_reasoning_effort="high"`) || !strings.Contains(got, "--approve-for-me") {
		t.Fatalf("codex spawn command = %q", got)
	}

	// Bare agentLaunchCommand stays backwards-compatible.
	if bare := agentLaunchCommand("claude", "sonnet"); bare != "claude --model sonnet" {
		t.Fatalf("bare claude launch command = %q", bare)
	}

	// Oneshot command passes effort and extra args through to oneshot-run.
	cmd, _, err := oneshotCommandWithProfile(routing.Profile{
		Agent:     "claude",
		Model:     "opus",
		Effort:    "high",
		ExtraArgs: []string{"--fallback-model", "sonnet"},
	}, "audit the diff")
	if err != nil {
		t.Fatalf("oneshotCommandWithProfile failed: %v", err)
	}
	for _, want := range []string{"--agent claude", "--model 'opus'", "--effort 'high'", "--extra-arg '--fallback-model'", "--extra-arg 'sonnet'"} {
		if !strings.Contains(cmd, want) {
			t.Fatalf("oneshot cmd %q missing %q", cmd, want)
		}
	}

	// Unsupported explicit effort refuses with exit 2 before any tmux side effects.
	if rc := spawnRun([]string{"--agent", "kimi", "--effort", "high", "check status"}); rc != 2 {
		t.Fatalf("kimi --effort high rc = %d, want 2", rc)
	}
	if rc := spawnRun([]string{"--agent", "dsh", "--effort", "high", "check status"}); rc != 2 {
		t.Fatalf("dsh --effort high rc = %d, want 2", rc)
	}
	if rc := spawnRun([]string{"--preset", "does-not-exist", "check status"}); rc != 2 {
		t.Fatalf("unknown --preset rc = %d, want 2", rc)
	}
}
