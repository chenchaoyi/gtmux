package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/relay"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMACON001SkillLifecycle(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".agents", "skills", "gtmux")
	run := func(op string, preview bool, state, act string) {
		t.Helper()
		r, err := manageSkill(home, op, preview)
		if err != nil || r.State != state || r.Action != act || r.Preview != preview {
			t.Fatalf("%s: %+v %v", op, r, err)
		}
	}
	run("install", true, "absent", "install")
	run("status", false, "absent", "none")
	if _, err := os.Stat(filepath.Join(home, ".agents")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("preview changed home")
	}
	run("install", false, "installed", "install")
	run("install", false, "installed", "none")
	run("uninstall", true, "installed", "remove")
	data, err := os.ReadFile(filepath.Join(path, skillFile))
	if err != nil || string(data) != string(skillBody) || !strings.Contains(string(data), "gtmux context --json") {
		t.Fatal("missing guide")
	}
	run("uninstall", false, "absent", "remove")
	run("uninstall", false, "absent", "none")
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("managed directory left behind")
	}
}

func TestMACON002SkillConflicts(t *testing.T) {
	for _, mode := range []string{"foreign", "modified", "parent-link", "file-link", "other-file"} {
		t.Run(mode, func(t *testing.T) {
			home, other := t.TempDir(), t.TempDir()
			path := filepath.Join(home, ".agents", "skills", "gtmux")
			file := filepath.Join(path, skillFile)
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			if mode == "parent-link" {
				check(os.Symlink(other, filepath.Join(home, ".agents")))
			} else if mode == "foreign" {
				check(os.MkdirAll(path, 0700))
				check(os.WriteFile(file, skillBody, 0600))
			} else {
				_, err := manageSkill(home, "install", false)
				check(err)
				switch mode {
				case "modified":
					check(os.WriteFile(file, []byte("mine"), 0600))
				case "file-link":
					target := filepath.Join(other, "copy")
					check(os.Rename(file, target))
					check(os.Symlink(target, file))
				case "other-file":
					extra := filepath.Join(path, "notes")
					check(os.WriteFile(extra, []byte("mine"), 0600))
					_, err = manageSkill(home, "uninstall", false)
					check(err)
					data, err := os.ReadFile(extra)
					check(err)
					if string(data) != "mine" {
						t.Fatal("unrelated file changed")
					}
					return
				}
			}
			for _, op := range []string{"install", "uninstall"} {
				r, err := manageSkill(home, op, false)
				if err == nil || r.State != "conflict" {
					t.Fatalf("%s %+v %v", op, r, err)
				}
			}
			if mode == "parent-link" {
				entries, err := os.ReadDir(other)
				check(err)
				if len(entries) != 0 {
					t.Fatal("followed symlink")
				}
			} else {
				data, err := os.ReadFile(file)
				check(err)
				if mode == "modified" && string(data) != "mine" {
					t.Fatal("overwrote edits")
				}
			}
		})
	}
}

func connectTestTools(t *testing.T, c localConnection) *mcp.ClientSession {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	t.Cleanup(cancel)
	a, b := mcp.NewInMemoryTransports()
	server, err := c.server().Connect(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	client, err := mcp.NewClient(&mcp.Implementation{Name: "fixture", Version: "1"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func callAgentTool(t *testing.T, client *mcp.ClientSession, name string, args any, fail bool) string {
	t.Helper()
	res, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "gtmux_" + name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(res)
	if err != nil || res.IsError != fail {
		t.Fatalf("%s %s %v", name, data, err)
	}
	return string(data)
}

func TestMACON003ContextIsolation(t *testing.T) {
	id := callerIdentity{Pane: "%490", PanePID: "12345", Session: "private-session"}
	var changed atomic.Bool
	c := localConnection{bound: id, enabled: true, hq: func() string { return "%42" }, caller: func() (callerIdentity, bool) {
		source := id
		if changed.Load() {
			source.PanePID = "999"
		}
		return source, true
	}}
	client := connectTestTools(t, c)
	text := callAgentTool(t, client, "context", noArgs{}, false)
	for _, s := range []string{id.Pane, id.PanePID, id.Session, "%42"} {
		if strings.Contains(text, s) {
			t.Fatalf("private data in %s", text)
		}
	}
	if !strings.Contains(text, `"can_relay":true`) {
		t.Fatal(text)
	}
	changed.Store(true)
	callAgentTool(t, client, "hq_inbox", noArgs{}, true)
	if text = callAgentTool(t, client, "context", noArgs{}, false); !strings.Contains(text, `"can_relay":false`) {
		t.Fatal(text)
	}
	c.enabled = false
	readonly := connectTestTools(t, c)
	tools, err := readonly.ListTools(t.Context(), nil)
	if err != nil || len(tools.Tools) != 2 || tools.Tools[0].Name != "gtmux_context" || tools.Tools[1].Name != "gtmux_overview" {
		t.Fatalf("unexpected tools %v %v", tools, err)
	}
}

func TestMACON004ScopedRelay(t *testing.T) {
	id := callerIdentity{Agent: "codex", HomeID: "fixture-home", ThreadID: "private-thread", Session: "fixture"}
	c := localConnection{bound: id, enabled: true, hq: func() string { return "" }, caller: func() (callerIdentity, bool) { return id, true }}
	client := connectTestTools(t, c)
	in := hqMessage{ID: "test-1234", Body: "private report"}
	for range 2 {
		text := callAgentTool(t, client, "hq_report", in, false)
		if strings.Contains(text, in.Body) || !strings.Contains(text, "pending") {
			t.Fatal(text)
		}
	}
	in.Body = "changed"
	callAgentTool(t, client, "hq_report", in, true)
	callAgentTool(t, client, "hq_report", hqMessage{ID: "large", Body: strings.Repeat("a", 65537)}, true)
	if rows := relay.List(); len(rows) != 1 || rows[0].Body != "private report" {
		t.Fatalf("replay changed rows: %d", len(rows))
	}
	_, _, err := relay.Put(relay.Request{ID: "foreign-id", Kind: "report", Agent: "codex", HomeID: "different", ThreadID: id.ThreadID, Session: "other", Body: "another", For: "hq"})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{in.ID, "foreign-id"} {
		if _, err := relay.Claim(key); err != nil {
			t.Fatal(err)
		}
		if _, err := relay.Resolve(key, "response-"+key); err != nil {
			t.Fatal(err)
		}
	}
	text := callAgentTool(t, client, "hq_inbox", noArgs{}, false)
	if !strings.Contains(text, in.ID) || strings.Contains(text, "foreign-id") || strings.Contains(text, "response-") {
		t.Fatal(text)
	}
	callAgentTool(t, client, "hq_read", map[string]string{"id": "foreign-id"}, true)
	if text = callAgentTool(t, client, "hq_read", map[string]string{"id": in.ID}, false); !strings.Contains(text, "response-"+in.ID) {
		t.Fatal(text)
	}
	own, _ := relay.Get(in.ID)
	foreign, _ := relay.Get("foreign-id")
	if own.FetchedAt == 0 || foreign.FetchedAt != 0 {
		t.Fatal("incorrect read receipts")
	}
}

func TestMACON005UninstallArgs(t *testing.T) {
	for _, tc := range []struct{ args, hooks, app []string }{
		{nil, []string{"--agent", "auto"}, nil},
		{[]string{"--agent", "codex", "-y"}, []string{"--agent", "codex", "-y"}, []string{"-y"}},
		{[]string{"--yes", "--agent=auto"}, []string{"--yes", "--agent=auto"}, []string{"--yes"}},
	} {
		hooks, app := allRemovalArgs(tc.args)
		if !slices.Equal(hooks, tc.hooks) || !slices.Equal(app, tc.app) {
			t.Fatal(hooks, app)
		}
	}
}

func TestMACON006CustomCommands(t *testing.T) {
	for _, format := range []agentHookFormat{formatFlat, formatNested, formatCopilot} {
		key := "command"
		if format == formatCopilot {
			key = "bash"
		}
		custom := []string{"gtmux hook && notify", "gtmux hook --agent codex Stop;notify", "gtmux hook Stop|tee", "echo before;/bin/gtmux hook", "gtmux hook\nnotify"}
		list := []any{}
		for _, cmd := range append(slices.Clone(custom), "gtmux hook", "/bin/gtmux hook Stop", "/old/gtmux hook --agent codex Stop") {
			list = append(list, map[string]any{key: cmd})
		}
		if format == formatNested {
			list = []any{map[string]any{"hooks": list}}
		}
		events := map[string]any{"Stop": list}
		if !stripHookCommands(events, format) || stripHookCommands(events, format) {
			t.Fatalf("not idempotent: %v", events)
		}
		left := asArray(events["Stop"])
		if format == formatNested && len(left) == 1 {
			left = asArray(asObject(left[0])["hooks"])
		}
		var got []string
		for _, v := range left {
			got = append(got, asString(asObject(v)[key]))
		}
		if !slices.Equal(got, custom) {
			t.Errorf("format %v retained %q", format, got)
		}
	}
}

func TestMACON007SkillReadback(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".agents", "skills", "gtmux")
	if _, err := manageSkill(home, "install", false); err != nil {
		t.Fatal(err)
	}
	write := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("mine"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("notes")
	for _, step := range []struct{ op, state, action string }{
		{"uninstall", "absent", "remove"}, {"status", "unmanaged", "keep"}, {"uninstall", "unmanaged", "keep"},
	} {
		got, err := manageSkill(home, step.op, step.op == "status")
		if err != nil || got.State != step.state || got.Action != step.action {
			t.Fatalf("%s: %+v %v", step.op, got, err)
		}
	}
	if _, err := manageSkill(home, "install", false); !errors.Is(err, os.ErrExist) {
		t.Fatal("unowned directory reused")
	}
	for _, file := range []string{skillReceipt, skillFile} {
		write(file)
		for _, op := range []string{"status", "uninstall"} {
			got, err := manageSkill(home, op, false)
			if !errors.Is(err, os.ErrExist) || got.State != "conflict" {
				t.Fatalf("%s: %+v %v", op, got, err)
			}
		}
		if err := os.Remove(filepath.Join(dir, file)); err != nil {
			t.Fatal(err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, "notes")); err != nil || string(data) != "mine" {
		t.Fatal("lost notes")
	}
}

func TestMACON008PreserveAgyPolicy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hooks.json")
	inst := agentInstallers["agy"]
	initial := `{"gtmux":{"enabled":false,"Stop":[{"command":"custom"},{"command":"/old/gtmux hook --agent agy Stop"}],"PostToolUse":[{"matcher":"*","hooks":[{"command":"custom tool"}]}]}}`
	if err := os.WriteFile(path, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}
	for _, install := range []bool{true, true, false} {
		if err := updateAgyHooks(inst, path, "/new/gtmux", install); err != nil {
			t.Fatal(err)
		}
		m, err := loadJSONObject(path)
		if err != nil {
			t.Fatal(err)
		}
		entry := asObject(m[agyHookName])
		want := 1
		if install {
			want++
		}
		stop, tool := asArray(entry["Stop"]), asArray(entry["PostToolUse"])
		if entry["enabled"] != false || len(stop) != want || len(tool) != want || asObject(stop[0])["command"] != "custom" ||
			asObject(asArray(asObject(tool[0])["hooks"])[0])["command"] != "custom tool" {
			t.Fatalf("unexpected bindings: %+v", entry)
		}
		if install && !strings.HasPrefix(asString(asObject(stop[1])["command"]), "/new/gtmux hook ") {
			t.Fatal("old command retained")
		}
	}
	bad := `{"gtmux":{"Stop":{"command":"custom"}}}`
	if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
		t.Fatal(err)
	}
	if err := updateAgyHooks(inst, path, "gtmux", true); err == nil {
		t.Error("invalid list accepted")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != bad {
		t.Fatal("changed malformed entry")
	}
}
