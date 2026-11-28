package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// UCP-001
func TestUCP001ReapFlagValidationAndSnoozeClear(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	oldLang := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(oldLang) })

	for _, lang := range []string{"en", "zh"} {
		i18n.SetLang(lang)
		var errOut string
		out := captureStdout(t, func() {
			errOut = captureStderr(t, func() {
				if rc := cmdReap([]string{"--help"}); rc != 0 {
					t.Fatalf("%s: reap --help rc=%d, want 0", lang, rc)
				}
			})
		})
		if out == "" || errOut != "" {
			t.Fatalf("%s: reap --help stdout=%q stderr=%q", lang, out, errOut)
		}

		errOut = captureStderr(t, func() {
			if rc := cmdReap([]string{"%1", "--for", "2h"}); rc != 2 {
				t.Fatalf("%s: reap --for without --snooze rc=%d, want 2", lang, rc)
			}
		})
		if !strings.Contains(errOut, "--snooze") {
			t.Fatalf("%s: expected --snooze hint, got %q", lang, errOut)
		}

		for _, bad := range [][]string{
			{"%1", "--snooze", "--for"},
			{"%1", "--snooze", "--for="},
			{"%1", "--snooze", "--for", "invalid"},
			{"%1", "--snooze", "--for=-5m"},
			{"%1", "-x"},
		} {
			errOut = captureStderr(t, func() {
				if rc := cmdReap(bad); rc != 2 {
					t.Fatalf("%s: reap %v rc=%d, want 2", lang, bad, rc)
				}
			})
			if errOut == "" {
				t.Fatalf("%s: reap %v produced empty stderr", lang, bad)
			}
		}
	}

	i18n.SetLang("en")
	if err := dispatch.AddTask(dispatch.Task{
		ID:          "task-ucp-1",
		Pane:        "%99",
		Session:     "work",
		SnoozeUntil: 4102444800,
	}); err != nil {
		t.Fatal(err)
	}
	out := captureStdout(t, func() {
		if rc := cmdReap([]string{"task-ucp-1", "--snooze", "--for", "0", "--json"}); rc != 0 {
			t.Fatalf("reap --snooze --for 0 rc=%d, want 0", rc)
		}
	})
	got, ok := dispatch.LoadTask("task-ucp-1")
	if !ok || got.SnoozeUntil != 0 {
		t.Fatalf("expected SnoozeUntil=0 after --for 0, got %+v (ok=%v, out=%s)", got, ok, out)
	}
}

// UCP-001
func TestUCP001OverviewParsesFlagsBeforeTmuxCheck(t *testing.T) {
	oldBin := tmux.Bin
	tmux.Bin = ""
	t.Cleanup(func() { tmux.Bin = oldBin })
	oldLang := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(oldLang) })

	for _, lang := range []string{"en", "zh"} {
		i18n.SetLang(lang)
		out := captureStdout(t, func() {
			if rc := cmdOverview([]string{"--help"}); rc != 0 {
				t.Fatalf("%s: overview --help rc=%d, want 0", lang, rc)
			}
		})
		if !strings.Contains(out, "gtmux overview") {
			t.Fatalf("%s: overview --help output=%q", lang, out)
		}

		errOut := captureStderr(t, func() {
			if rc := cmdOverview([]string{"--bogus"}); rc != 2 {
				t.Fatalf("%s: overview --bogus rc=%d, want 2", lang, rc)
			}
		})
		if !strings.Contains(errOut, "--bogus") {
			t.Fatalf("%s: overview --bogus stderr=%q", lang, errOut)
		}
	}
}

// UCP-001
func TestUCP001UnknownSubcommandsAndOptionsExitTwo(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	oldLang := i18n.Lang()
	i18n.SetLang("en")
	t.Cleanup(func() { i18n.SetLang(oldLang) })

	checkHelp := func(name string, fn func() int) {
		t.Helper()
		var errOut string
		out := captureStdout(t, func() {
			errOut = captureStderr(t, func() {
				if rc := fn(); rc != 0 {
					t.Fatalf("%s --help rc=%d, want 0", name, rc)
				}
			})
		})
		if out == "" || errOut != "" {
			t.Fatalf("%s --help stdout=%q stderr=%q", name, out, errOut)
		}
	}
	checkHelp("awake", func() int { return cmdServerMode("awake", []string{"--help"}) })
	checkHelp("config", func() int { return cmdConfig([]string{"lang", "--help"}) })
	checkHelp("pair", func() int { return cmdPair([]string{"--help"}) })
	checkHelp("share", func() int { return cmdShare([]string{"--help"}) })
	checkHelp("quiet", func() int { return cmdQuiet([]string{"--help"}) })
	checkHelp("install", func() int { return cmdInstall([]string{"--help"}) })
	checkHelp("uninstall", func() int { return cmdUninstall([]string{"--help"}) })
	checkHelp("whatsnew", func() int { return runWhatsnew([]string{"--help"}, nil) })

	i18n.SetLang("zh")
	zhCfg := captureStdout(t, func() { _ = cmdConfig([]string{"--help"}) })
	if strings.Contains(zhCfg, "生效值;") || strings.Contains(zhCfg, "不同;") || strings.Contains(zhCfg, "LANG;") || strings.Contains(zhCfg, "语言;") {
		t.Fatalf("Chinese config usage still contains ASCII semicolons:\n%s", zhCfg)
	}
	zhPair := captureStdout(t, func() { _ = cmdPair([]string{"--help"}) })
	if strings.Contains(zhPair, "`gtmux attach <host>`)") {
		t.Fatalf("Chinese pair usage still contains ASCII closing paren:\n%s", zhPair)
	}
	i18n.SetLang("en")

	badCalls := []struct {
		name string
		fn   func() int
	}{
		{"awake bad", func() int { return cmdServerMode("awake", []string{"bad"}) }},
		{"config bad", func() int { return cmdConfig([]string{"bad-key"}) }},
		{"pair bad", func() int { return cmdPair([]string{"bad"}) }},
		{"pair missing port", func() int { return cmdPair([]string{"--port"}) }},
		{"pair zero port", func() int { return cmdPair([]string{"--port", "0"}) }},
		{"pair high port", func() int { return cmdPair([]string{"--port=70000"}) }},
		{"pair missing label", func() int { return cmdPair([]string{"--label"}) }},
		{"share bad", func() int { return cmdShare([]string{"bad"}) }},
		{"share missing port", func() int { return cmdShare([]string{"--port"}) }},
		{"share zero port", func() int { return cmdShare([]string{"--port", "0"}) }},
		{"share high port", func() int { return cmdShare([]string{"--port=70000"}) }},
		{"share missing label", func() int { return cmdShare([]string{"new", "--label"}) }},
		{"share missing view", func() int { return cmdShare([]string{"new", "--view"}) }},
		{"share missing type", func() int { return cmdShare([]string{"new", "--type"}) }},
		{"share missing expires", func() int { return cmdShare([]string{"new", "--expires"}) }},
		{"share unknown flag", func() int { return cmdShare([]string{"--bogus"}) }},
		{"quiet bad", func() int { return cmdQuiet([]string{"bad"}) }},
		{"quiet extra", func() int { return cmdQuiet([]string{"on", "extra"}) }},
		{"install unknown target", func() int { return cmdInstall([]string{"bogus"}) }},
		{"install cloudflared bad flag", func() int { return installCloudflared([]string{"--bogus"}) }},
		{"uninstall cloudflared", func() int { return cmdUninstall([]string{"cloudflared"}) }},
		{"uninstall refresh-owned", func() int { return cmdUninstall([]string{"refresh-owned"}) }},
		{"uninstall unknown target", func() int { return cmdUninstall([]string{"bogus"}) }},
		{"whatsnew invalid since", func() int { return runWhatsnew([]string{"--since", "not-semver"}, nil) }},
		{"whatsnew invalid since eq", func() int { return runWhatsnew([]string{"--since=1.2"}, nil) }},
		{"agents unknown flag", func() int { return cmdAgents([]string{"--bogus"}) }},
		{"panes unknown flag", func() int { return cmdPanes([]string{"--bogus"}) }},
		{"doctor unknown flag", func() int { return cmdDoctor([]string{"--bogus"}) }},
		{"devices unknown flag", func() int { return cmdDevices([]string{"--bogus"}) }},
		{"devices missing port", func() int { return cmdDevices([]string{"--port"}) }},
		{"knowledge lint unknown flag", func() int { return Run([]string{"knowledge", "lint", "--bogus"}) }},
	}
	for _, tc := range badCalls {
		var rc int
		errOut := captureStderr(t, func() {
			_ = captureStdout(t, func() { rc = tc.fn() })
		})
		if rc != 2 {
			t.Errorf("%s: rc=%d, want 2 (stderr=%q)", tc.name, rc, errOut)
		}
		if errOut == "" {
			t.Errorf("%s: expected error message on stderr", tc.name)
		}
	}
}

// UCP-001
func TestUCP001HelpExitsZeroBeforeEnvironmentGatesAndSendKeyError(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	oldLang := i18n.Lang()
	i18n.SetLang("en")
	t.Cleanup(func() { i18n.SetLang(oldLang) })

	oldBin := tmux.Bin
	tmux.Bin = ""
	t.Cleanup(func() { tmux.Bin = oldBin })

	for _, tc := range []struct {
		name string
		fn   func() int
	}{
		{"spawn", func() int { return cmdSpawn([]string{"--help"}) }},
		{"send", func() int { return cmdSend([]string{"--help"}) }},
		{"follow", func() int { return cmdFollow([]string{"--help"}) }},
		{"transcript", func() int { return cmdTranscript([]string{"--help"}) }},
		{"new", func() int { return cmdNew([]string{"--help"}) }},
		{"adopt", func() int { return cmdAdopt([]string{"--help"}) }},
		{"restore", func() int { return cmdRestore([]string{"--help"}) }},
		{"app", func() int { return cmdApp([]string{"--help"}) }},
	} {
		var errOut string
		out := captureStdout(t, func() {
			errOut = captureStderr(t, func() {
				if rc := tc.fn(); rc != 0 {
					t.Fatalf("%s --help rc=%d, want 0", tc.name, rc)
				}
			})
		})
		if out == "" || errOut != "" {
			t.Fatalf("%s --help stdout=%q stderr=%q", tc.name, out, errOut)
		}
		if tc.name == "spawn" && (!strings.Contains(out, "--matter") || !strings.Contains(out, "--timeout")) {
			t.Fatalf("spawn --help missing --matter or --timeout:\n%s", out)
		}
	}

	// Missing goal in spawn must write usage ONLY to stderr so stdout stays clean for --json callers.
	var spawnErr string
	spawnOut := captureStdout(t, func() {
		spawnErr = captureStderr(t, func() {
			if rc := cmdSpawn([]string{"--json"}); rc != 2 {
				t.Fatalf("spawn --json (no goal) rc=%d, want 2", rc)
			}
		})
	})
	if spawnOut != "" || !strings.Contains(spawnErr, "--matter") {
		t.Fatalf("spawn usage leaked to stdout=%q or missed --matter in stderr=%q", spawnOut, spawnErr)
	}

	for _, bad := range [][]string{
		{"--pane"},
		{"--worktree"},
		{"--model"},
		{"--agent"},
		{"--cwd"},
		{"--title"},
		{"--matter"},
		{"--goal-file"},
		{"--timeout"},
		{"--timeout", "notadur", "fix bug"},
		{"--timeout=0s", "fix bug"},
	} {
		errOut := captureStderr(t, func() {
			if rc := cmdSpawn(bad); rc != 2 {
				t.Fatalf("spawn %v rc=%d, want 2", bad, rc)
			}
		})
		if errOut == "" {
			t.Fatalf("spawn %v wrote nothing to stderr", bad)
		}
	}

	for _, tc := range []struct {
		name string
		fn   func() int
	}{
		{"follow bad home-id", func() int { return cmdFollow([]string{"sid", "--home-id", "bad home!"}) }},
		{"transcript bad home-id", func() int { return cmdTranscript([]string{"sid", "--home-id", "bad home!"}) }},
	} {
		errOut := captureStderr(t, func() {
			if rc := tc.fn(); rc != 2 {
				t.Fatalf("%s rc=%d, want 2", tc.name, rc)
			}
		})
		if !strings.Contains(errOut, "--home-id") {
			t.Fatalf("%s stderr=%q, want --home-id error", tc.name, errOut)
		}
	}

	// Stub tmux.Bin so cmdSend reaches the disallowed-key check and names both the key and allowed list.
	fakeTmux := filepath.Join(t.TempDir(), "tmux")
	if err := os.WriteFile(fakeTmux, []byte("#!/bin/sh\nprintf '%%1\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	tmux.Bin = fakeTmux
	keyErr := captureStderr(t, func() {
		if rc := cmdSend([]string{"%1", "--key", "F12"}); rc != 2 {
			t.Fatalf("send disallowed key rc=%d, want 2", rc)
		}
	})
	if !strings.Contains(keyErr, "F12") || !strings.Contains(keyErr, "Enter Escape Tab BSpace Space") {
		t.Fatalf("disallowed key error missing key name or allowed list: %q", keyErr)
	}
}

// UCP-001
func TestUCP001HelpCatalogAliasesJSONAndDoctorCopy(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	oldLang := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(oldLang) })

	for alias, canon := range map[string]string{
		"ov":          "overview",
		"dr":          "doctor",
		"ag":          "agents",
		"dg":          "digest",
		"st":          "status",
		"menubar":     "app",
		"upgrade":     "update",
		"server-mode": "awake",
	} {
		c := findCommand(alias)
		if c == nil || c.Name != canon {
			t.Fatalf("findCommand(%q) = %+v, want %q", alias, c, canon)
		}
		i18n.SetLang("en")
		txt := commandHelpText(alias)
		if !strings.HasPrefix(txt, "gtmux "+canon) {
			t.Fatalf("commandHelpText(%q) = %q, want prefix gtmux %s", alias, txt, canon)
		}
	}

	i18n.SetLang("en")
	rawJSON := captureStdout(t, func() {
		if rc := usageJSON(); rc != 0 {
			t.Fatalf("usageJSON rc=%d", rc)
		}
	})
	var parsed helpJSON
	if err := json.Unmarshal([]byte(rawJSON), &parsed); err != nil {
		t.Fatalf("unmarshal help JSON: %v", err)
	}
	byName := map[string]commandJSON{}
	for _, c := range parsed.Cmds {
		byName[c.Name] = c
		for _, f := range c.Flags {
			if f.Summary == "" || f.SummaryZH == "" {
				t.Errorf("%s flag %q missing summary (%q) or summary_zh (%q)", c.Name, f.Name, f.Summary, f.SummaryZH)
			}
		}
	}
	foundToken := false
	for _, f := range byName["attach"].Flags {
		if f.Name == "--token TOKEN" {
			foundToken = true
			if !strings.Contains(f.SummaryZH, "令牌") {
				t.Errorf("attach --token summary_zh=%q, want token translation", f.SummaryZH)
			}
		}
	}
	if !foundToken {
		t.Fatal("attach --token TOKEN missing from help JSON")
	}
	for _, f := range byName["knowledge"].Flags {
		if strings.HasPrefix(f.Name, "add ") && f.Required {
			t.Errorf("knowledge add should not be marked Required: %+v", f)
		}
	}
	for _, f := range byName["doctor"].Flags {
		if f.Name == "--with-events" && (len(f.Requires) != 1 || f.Requires[0] != "--bundle") {
			t.Errorf("doctor --with-events Requires=%v, want [--bundle]", f.Requires)
		}
	}

	// Verify all 5 Storage rows resolve descriptions in both languages and have no stray spaces.
	storageRows := [][2]string{
		{"data layout", "数据目录布局"},
		{"HQ wake delivery", "HQ 唤醒投递"},
		{"cache staging", "缓存暂存"},
		{"terminal input queue", "终端发送队列"},
		{"Project material in HQ", "HQ 内的项目过程材料"},
	}
	for _, pair := range storageRows {
		i18n.SetLang("en")
		var buf bytes.Buffer
		_ = writeDoctorJSON(&buf, []dsection{{"Storage", []dcheck{{stOK, pair[0], "ok", ""}}}}, time.Unix(100, 0))
		if !strings.Contains(buf.String(), `"description":"`) {
			t.Errorf("EN storage row %q missing description: %s", pair[0], buf.String())
		}
		i18n.SetLang("zh")
		buf.Reset()
		_ = writeDoctorJSON(&buf, []dsection{{"数据目录", []dcheck{{stOK, pair[1], "ok", ""}}}}, time.Unix(100, 0))
		if !strings.Contains(buf.String(), `"description":"`) {
			t.Errorf("ZH storage row %q missing description: %s", pair[1], buf.String())
		}
	}
	for _, p := range doctorPurposes {
		if strings.Contains(p.purposeZH, "此服务器 ") || strings.Contains(p.purposeZH, "这台计算机 ") {
			t.Errorf("stray space in doctorPurposes[%s]: %q", p.keyEN, p.purposeZH)
		}
	}
}
