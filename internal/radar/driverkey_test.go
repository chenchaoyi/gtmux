package radar

import "testing"

// A Claude Code pane renames its foreground process to its version (e.g. "2.1.220"),
// so pane_current_command misses "claude". The driver key MUST still resolve via the
// process subtree, where the real argv "claude --resume …" lives — otherwise the send
// path treats a hook-equipped agent as hook-less and skips the receipt verification.
func TestDriverKeyFromSubtree_ClaudeRenamedProcess(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	profiles := LoadProfiles()
	// pane pid 100 (bash) → 200 (the claude process; comm reads "2.1.220" but its
	// snapshotProcs argv is the real "claude --resume …") → 300 (an MCP node child).
	procs := map[int]procInfo{
		100: {ppid: 1, command: "-/bin/bash"},
		200: {ppid: 100, command: "claude --resume 5ae5923b-f831"},
		300: {ppid: 200, command: "npm exec @playwright/mcp@latest"},
	}
	if got := driverKeyFromSubtree(100, procs, profiles); got != "claude" {
		t.Fatalf("driverKeyFromSubtree = %q, want \"claude\"", got)
	}
}

func TestDriverKeyFromSubtree_PlainShellIsEmpty(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	procs := map[int]procInfo{
		100: {ppid: 1, command: "-/bin/bash"},
		200: {ppid: 100, command: "vim notes.md"},
	}
	if got := driverKeyFromSubtree(100, procs, LoadProfiles()); got != "" {
		t.Fatalf("driverKeyFromSubtree = %q, want \"\" for a non-agent pane", got)
	}
}

func TestLivePaneAgentsFromMatchesExpectedAgentsAndRejectsShells(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	raw := "" +
		"%1\tDiting:0.0\t100\tagy\n" +
		"%7\tMP:0.0\t200\t2.1.340\n" +
		"%11\tSite:0.0\t300\tgtmux\n" +
		"%12\tIdle:0.0\t400\tbash\n" +
		"%13\tOther:0.0\t500\tvim\n"
	procs := map[int]procInfo{
		100: {ppid: 1, command: "-zsh"},
		101: {ppid: 100, command: "/usr/local/bin/agy --resume abc"},
		200: {ppid: 1, command: "-bash"},
		201: {ppid: 200, command: "claude --resume def"},
		300: {ppid: 1, command: "-bash"},
		301: {ppid: 300, command: "/opt/homebrew/bin/gtmux codex -- resume ghi"},
		400: {ppid: 1, command: "-bash"},
		401: {ppid: 400, command: "/usr/local/bin/agy --resume stale-background"},
		500: {ppid: 1, command: "-bash"},
		501: {ppid: 500, command: "vim notes.md"},
	}
	got := livePaneAgentsFrom(raw, procs, LoadProfiles())
	want := map[string]string{
		"%1":  "agy",
		"%7":  "claude",
		"%11": "codex",
		"%12": "", // foreground is still bash, so restore must never treat it as live
		"%13": "",
	}
	for pane, wantKey := range want {
		entry, ok := got[pane]
		if !ok {
			t.Fatalf("missing pane %s in snapshot: %+v", pane, got)
		}
		if entry.DriverKey != wantKey {
			t.Fatalf("pane %s DriverKey = %q, want %q (entry=%+v)", pane, entry.DriverKey, wantKey, entry)
		}
	}
}
