package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestIAC001ComponentPreview(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "CLAUDE_CONFIG_DIR", "OPENCODE_CONFIG_DIR", "PATH"} {
		t.Setenv(key, home)
	}
	for _, inst := range agentInstallers {
		if inst.envDir != "" {
			t.Setenv(inst.envDir, filepath.Join(home, inst.key))
		}
	}
	t.Setenv("KIMI_CODE_HOME", filepath.Join(home, "kimi"))
	path := claudeSettingsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	seed := `{"keep":"custom","hooks":{"Stop":[{"hooks":[{"command":"gtmux hook"}]}]}}`
	if err := os.WriteFile(path, []byte(seed), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"install", "status", "--json"}, {"uninstall", "--dry-run", "--json"}, {"uninstall", "all", "--dry-run", "--json"}} {
		var code int
		data := captureStdout(t, func() { code = Run(args) })
		var r componentInventory
		if err := json.Unmarshal([]byte(data), &r); err != nil || code != 0 || !slices.Equal(r.Hooks, []string{"claude"}) || !slices.Contains(r.Retain, "records") {
			t.Fatalf("%v: %s %v", args, data, err)
		}
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != seed {
		t.Fatal("preview modified settings")
	}
	if _, err := os.Stat(filepath.Join(home, ".local")); !os.IsNotExist(err) {
		t.Fatal("preview initialized runtime storage")
	}
	if rc := uninstallHooks([]string{"--agent", "auto"}); rc != 0 {
		t.Fatal(rc)
	}
	obj, err := loadJSONObject(path)
	if err != nil || obj["keep"] != "custom" || len(registeredHookAgents()) != 0 {
		t.Fatal(obj, err)
	}
	if _, err := os.Stat(agentInstallers["codex"].configPath()); !os.IsNotExist(err) {
		t.Fatal("created unrelated settings")
	}
	legacy, global := kiroInstaller(false).configPath(), kiroInstaller(true).configPath()
	for _, tc := range []struct{ path, seed string }{
		{legacy, `{"name":"mine","hooks":[{"action":{"command":"gtmux hook --agent kiro Stop"}},{"action":{"command":"other"}}]}`},
		{global, `{"version":"custom","hooks":[{"action":{"command":"other"}}]}`},
	} {
		if err := os.MkdirAll(filepath.Dir(tc.path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(tc.path, []byte(tc.seed), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before, _ := os.ReadFile(global)
	if !slices.Equal(registeredHookAgents(), []string{"kiro"}) || uninstallHooks([]string{"--agent", "auto"}) != 0 {
		t.Fatal("missed migrated Kiro hooks")
	}
	after, _ := os.ReadFile(global)
	profile, _ := os.ReadFile(legacy)
	if string(after) != string(before) || !strings.Contains(string(profile), "other") || strings.Contains(string(profile), "gtmux hook") {
		t.Fatal("changed unrelated global file or failed to remove legacy handler")
	}

}

func TestIAC002ForeignContent(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ key, seed string }{
		{"agy", `{"gtmux":{"enabled":false,"Stop":[{"command":"gtmux hook --agent agy Stop"},{"command":"keep"}],"PostToolUse":[{"matcher":"*","hooks":[{"command":"gtmux hook --agent agy PostToolUse"},{"command":"other"}]}]}}`},
		{"copilot", `{"keep":true,"version":1,"hooks":{"Stop":[{"bash":"gtmux hook --agent copilot Stop"}]}}`},
		{"kiro", `{"keep":true,"hooks":{"stop":[{"command":"gtmux hook --agent kiro Stop"}]}}`},
		{"codex", `{"keep":true,"hooks":{"Stop":[{"unrecognized":true},{"hooks":[{"command":"gtmux hook --agent codex Stop"},{"command":"other"}]}]}}`},
	} {
		path := filepath.Join(dir, tc.key+".json")
		if err := os.WriteFile(path, []byte(tc.seed), 0600); err != nil {
			t.Fatal(err)
		}
		if err := updateAgentSettings(agentInstallers[tc.key], path, "", false); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(data), "keep") || strings.Contains(string(data), "gtmux hook") {
			t.Fatalf("%s: %s %v", tc.key, data, err)
		}
		if tc.key == "agy" && (!strings.Contains(string(data), "other") || !strings.Contains(string(data), "enabled")) {
			t.Fatal("foreign grouped hook or policy removed")
		}
		if tc.key == "codex" && (!strings.Contains(string(data), "unrecognized") || !strings.Contains(string(data), "other")) {
			t.Fatal("foreign nested entries removed")
		}
	}
}

func TestIAC003ReadOnlyDiscovery(t *testing.T) {
	source := callerIdentity{Pane: "%88", PanePID: "private-pid", Session: "private-session"}
	c := localConnection{bound: source, hq: func() string { return "%90" }, caller: func() (callerIdentity, bool) { return source, true }}
	session := connectTestTools(t, c)
	text := callAgentTool(t, session, "context", noArgs{}, false)
	if !strings.Contains(text, `"role":"agent"`) || !strings.Contains(text, `"can_relay":false`) || strings.Contains(text, "private") {
		t.Fatal(text)
	}
	if result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "gtmux_hq_report", Arguments: hqMessage{ID: "absent", Body: "no"}}); err == nil && !result.IsError {
		t.Fatal("read-only session accepted a write")
	}
	if out := discoverAgent(callerIdentity{}, false, "", true); out.CanRelay || out.Role != "unbound" {
		t.Fatal(out)
	}
	panes := []radar.Pane{{Agent: "private", Task: "secret", Status: "working"}, {Status: "waiting"}, {Status: "idle"}, {Status: "running"}, {}}
	if counts := summarizeAgents(panes); counts != (agentCounts{Working: 1, Waiting: 1, Idle: 1, Running: 1}) {
		t.Fatal(counts)
	}
}
