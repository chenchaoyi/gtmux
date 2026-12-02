package dispatchbridge

import (
	"testing"

	"github.com/chenchaoyi/gtmux/internal/agentclient"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
)

func TestHQAD001AgentKeyUnwrapsEnvAndTerminalClients(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cases := []struct {
		cmd  string
		want string
	}{
		{`'env' 'PATH=/opt/bin:/usr/bin' 'DSH_HOME=/tmp/.dsh' 'DSH_TUI_NO_LAUNCHPAD=1' '/opt/bin/dst' '--backend' 'dsh' '.'`, "dsh"},
		{`HTTPS_PROXY=http://127.0.0.1:7890 env DSH_HOME=/tmp/.dsh dst --backend dsh .`, "dsh"},
		{`dst`, "dsh"},
		{`dsh`, "dsh"},
		{`agy --model gemini`, "agy"},
		{`codex --no-alt-screen`, "codex"},
		{`claude --resume abc`, "claude"},
	}
	for _, tc := range cases {
		if got := agentKey(tc.cmd); got != tc.want {
			t.Errorf("agentKey(%q) = %q, want %q", tc.cmd, got, tc.want)
		}
	}
	wrapped := `'env' 'DSH_HOME=/tmp/.dsh' 'DSH_TUI_NO_LAUNCHPAD=1' 'dst' '--backend' 'dsh' '.'`
	opts := DeliverOpts("%5", wrapped, false, dispatch.LoadTuning())
	if !opts.HasComposer || !opts.HookEquipped {
		t.Fatalf("DeliverOpts for wrapped dst: HasComposer=%v HookEquipped=%v, want both true", opts.HasComposer, opts.HookEquipped)
	}

	orig := dshReadyTarget
	t.Cleanup(func() { dshReadyTarget = orig })
	dshReadyTarget = func(pane string) (agentclient.Attachment, bool) {
		return agentclient.Attachment{Agent: "dsh", Pane: pane, InputReady: true}, true
	}
	if got := readyCommand("%5", "node", "dsh"); got != "dsh" {
		t.Fatalf("readyCommand(node, dsh) = %q, want dsh", got)
	}
}
