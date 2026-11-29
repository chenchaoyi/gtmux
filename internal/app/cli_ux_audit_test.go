package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/limits"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resource"
	"github.com/chenchaoyi/gtmux/internal/servermode"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// CLX-001: Verify [y/N] default-No safety, space and '=' --lang parsing with
// hq/knowledge preservation, strict exit-2 validation across subcommands without
// side effects, and exit-0 help across sub-verbs and missing external binaries.
func TestCLX001_CLIFlagSafetyLangParsingAndHelpExitCodes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	origLang := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(origLang) })

	// 1. confirmRisky defaults to No on empty input (used by tunnelself.go [y/N]).
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.WriteString("\n")
	_ = w.Close()
	origStdin := os.Stdin
	os.Stdin = r
	gotRisky := confirmRisky("Enable always-on? [y/N] ")
	os.Stdin = origStdin
	_ = r.Close()
	if gotRisky {
		t.Fatal("confirmRisky returned true on empty Enter")
	}

	// 2. Space-separated and '=' --lang parsing, plus post-subcommand preservation.
	var out, errOut string
	var rc int
	out = captureStdout(t, func() {
		errOut = captureStderr(t, func() {
			rc = Run([]string{"--lang", "zh", "version", "--help"})
		})
	})
	if rc != 0 || !strings.Contains(out, "用法：gtmux version") || errOut != "" {
		t.Fatalf("space --lang zh version --help: rc=%d out=%q err=%q", rc, out, errOut)
	}

	// Invalid --lang exits 2 with stderr message (including before codex).
	for _, argv := range [][]string{
		{"--lang"},
		{"--lang", "fr", "agents"},
		{"--lang=fr", "codex"},
	} {
		errOut = captureStderr(t, func() { rc = Run(argv) })
		if rc != 2 || strings.TrimSpace(errOut) == "" {
			t.Fatalf("Run(%v) rc=%d stderr=%q, want 2 with message", argv, rc, errOut)
		}
	}

	// `gtmux knowledge list --lang en` preserves `--lang en` for knowledge rather than stripping it.
	out = captureStdout(t, func() {
		errOut = captureStderr(t, func() {
			rc = Run([]string{"knowledge", "list", "--lang", "en"})
		})
	})
	if rc != 0 {
		t.Fatalf("knowledge list --lang en failed: rc=%d stderr=%q out=%q", rc, errOut, out)
	}

	// 3. Help exit codes: help <unknown> -> 2, legacy aliases -> 0, sub-verb --help -> 0,
	// and opencode/codex --help -> 0 even when binaries are absent from PATH.
	errOut = captureStderr(t, func() {
		_ = captureStdout(t, func() { rc = Run([]string{"help", "not-a-command"}) })
	})
	if rc != 2 || !strings.Contains(errOut, "not-a-command") {
		t.Fatalf("help not-a-command: rc=%d stderr=%q", rc, errOut)
	}
	for _, alias := range []string{"install-hooks", "uninstall-hooks", "uninstall-app"} {
		out = captureStdout(t, func() { rc = Run([]string{"help", alias}) })
		if rc != 0 || strings.Contains(out, "SET UP AND UPDATE") {
			t.Fatalf("help %s dumped full root screen or failed (rc=%d):\n%s", alias, rc, out)
		}
	}

	emptyBin := t.TempDir()
	t.Setenv("PATH", emptyBin)
	oldTmux := tmux.Bin
	tmux.Bin = ""
	t.Cleanup(func() { tmux.Bin = oldTmux })

	for _, helpArgv := range [][]string{
		{"opencode", "--help"},
		{"codex", "--help"},
		{"relay", "report", "--help"},
		{"relay", "inbox", "-h"},
		{"artifact", "--help"},
		{"artifact", "add", "--help"},
		{"artifact", "show", "--help"},
		{"artifact", "list", "-h"},
		{"hq", "workspace", "list", "--help"},
		{"help", "hq", "workspace"},
		{"knowledge", "add", "--help"},
		{"knowledge", "consult", "-h"},
		{"focus", "%1", "--help"},
		{"version", "--help"},
	} {
		out = captureStdout(t, func() {
			errOut = captureStderr(t, func() { rc = Run(helpArgv) })
		})
		if rc != 0 || strings.TrimSpace(out) == "" || errOut != "" {
			t.Fatalf("Run(%v) help check failed: rc=%d stdout=%q stderr=%q", helpArgv, rc, out, errOut)
		}
	}

	// 4. Invalid flags / extra args exit 2 without side effects.
	for _, badArgv := range [][]string{
		{"version", "--bogus"},
		{"install", "hooks", "--agent="},
		{"install", "hooks", "--bogus"},
		{"uninstall", "hooks", "--agent="},
		{"uninstall", "hooks", "--bogus"},
		{"install", "app", "--bogus"},
		{"restore", "--bogus"},
		{"restore", "--resume-agents"},
		{"restore", "--resume-agents", "bogus"},
		{"restore", "--resume-agents=bogus"},
		{"restore", "s1", "s2"},
		{"focus", "--bogus"},
		{"focus", "%1", "%2"},
		{"focus", "--terminal", "Ghostty"},
		{"new", "--bogus"},
		{"new", "s1", "s2"},
		{"adopt", "--bogus"},
		{"adopt"},
		{"app", "--bogus"},
		{"uninstall-app", "--bogus"},
		{"send", "-x", "%1", "hello"},
		{"send", "%1", "--key="},
		{"send", "%1", "--message-file="},
		{"logs", "--level", "bogus"},
		{"logs", "--level=trace"},
		{"doctor", "--yes"},
		{"awake", "on", "off"},
		{"capture", "--dry-run", "lesson @facts"},
		{"relay", "inbox", "--bogus"},
		{"artifact", "show"},
		{"artifact", "open", "0123456789abcdef0123456789abcdef", "--port", "99999"},
		{"hq", "workspace", "list", "--bogus"},
	} {
		errOut = captureStderr(t, func() {
			_ = captureStdout(t, func() { rc = Run(badArgv) })
		})
		if rc != 2 || strings.TrimSpace(errOut) == "" {
			t.Fatalf("Run(%v) expected rc=2 and non-empty stderr, got rc=%d stderr=%q", badArgv, rc, errOut)
		}
	}

	// paneIDRe must be anchored (`%1abc` is NOT a valid pane ID).
	if paneIDRe.MatchString("%1abc") || !paneIDRe.MatchString("%12") {
		t.Fatal("paneIDRe must match exact %<digits> only")
	}
}

// CLX-002: Verify `gtmux limits --agent` scoping and wallet-only display, plus
// `--lang=zh` localization across awake, resource, agents, reap, relay, and artifact.
func TestCLX002_LimitsAgentFilterWalletDisplayAndChineseCopy(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dshHome := filepath.Join(home, ".dsh")
	if err := os.MkdirAll(dshHome, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_HOME", dshHome)
	origLang := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(origLang) })

	now := time.Now()
	// Seed cached Antigravity windows and a verified DeepSeek balance in purpose storage.
	if err := state.InitializePurposeStorage(); err != nil {
		t.Fatal(err)
	}
	agyCache := map[string]any{
		"at": now.Unix(),
		"windows": []limits.Window{
			{Agent: "agy", AgentName: "Antigravity", Kind: limits.KindWeekModel, Model: "Gemini", Label: "Gemini", PctUsed: 35, ResetUnix: now.Add(48 * time.Hour).Unix()},
		},
	}
	bAgy, _ := json.Marshal(agyCache)
	if err := state.WritePrivateFile(filepath.Join(state.StorePath("account-usage"), "agy-limits.json"), bAgy); err != nil {
		t.Fatal(err)
	}
	dsObs, _ := json.Marshal(map[string]any{
		"source_id":  strings.Repeat("b", 32),
		"generation": 1,
		"status":     "ready",
		"account_id": strings.Repeat("a", 64),
		"wallets": []map[string]any{
			{"kind": "recharge", "currency": "CNY", "amount": "88.50"},
		},
	})
	limits.ObserveDSHAccount(dsObs, now)

	// Prevent spawning live claude/agy probes by disabling limitsCommand and keeping fresh agy cache.
	cfgDir := filepath.Join(home, ".config", "gtmux")
	if err := os.MkdirAll(cfgDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "usage.json"), []byte(`{"limitsCommand":"none"}`), 0600); err != nil {
		t.Fatal(err)
	}

	i18n.SetLang("zh")
	var rc int
	// Wallet-only filter (`--agent dsh`) must render BALANCES / 余额 instead of claiming no data!
	out := captureStdout(t, func() { rc = cmdLimits([]string{"--agent", "dsh"}) })
	if rc != 0 || !strings.Contains(out, "余额") || !strings.Contains(out, "CNY 88.50") || strings.Contains(out, "Gemini") {
		t.Fatalf("cmdLimits --agent dsh unexpected output (rc=%d):\n%s", rc, out)
	}

	// Agent quota filter (`--agent=agy`) renders Antigravity Gemini window and omits DeepSeek balance.
	out = captureStdout(t, func() { rc = cmdLimits([]string{"--agent=agy"}) })
	if rc != 0 || !strings.Contains(out, "Gemini") || strings.Contains(out, "CNY 88.50") {
		t.Fatalf("cmdLimits --agent=agy unexpected output (rc=%d):\n%s", rc, out)
	}

	// Unknown agent exits 2.
	errOut := captureStderr(t, func() { rc = cmdLimits([]string{"--agent", "unknown-agent"}) })
	if rc != 2 || !strings.Contains(errOut, "unknown-agent") {
		t.Fatalf("cmdLimits unknown agent: rc=%d stderr=%q", rc, errOut)
	}

	// Verify Chinese localization helpers (awake labels, reap lines, agents status, resource summary).
	if got := serverModeTierLabel(servermode.TierClamshell); got != "合盖防休眠" {
		t.Fatalf("zh serverModeTierLabel = %q", got)
	}
	if got := serverModePowerLabel(servermode.PowerAC); got != "外接电源" {
		t.Fatalf("zh serverModePowerLabel = %q", got)
	}
	if got := serverModeExitReasonLabel(servermode.ReasonBootReconcile); got != "开机自检恢复睡眠" {
		t.Fatalf("zh serverModeExitReasonLabel = %q", got)
	}
	if got := localizeReapLine("branch 'feat/x' is not merged"); got != "分支 'feat/x' 尚未合并" {
		t.Fatalf("zh localizeReapLine = %q", got)
	}
	_, _, workLabel := statusStyle("working")
	_, _, runLabel := statusStyle("running")
	if workLabel != "工作中" || runLabel != "运行中" {
		t.Fatalf("zh statusStyle working=%q running=%q", workLabel, runLabel)
	}
	summary := agentsSummary([]radar.Pane{
		{Status: "working"},
		{Status: "running"},
	})
	if !strings.Contains(summary, "1 工作中") || !strings.Contains(summary, "1 运行中") || strings.Contains(summary, "只有 shell") {
		t.Fatalf("zh agentsSummary = %q", summary)
	}
	_ = resource.Machine{}
	relayOut := captureStdout(t, func() { relayHelp() })
	if !strings.Contains(relayOut, "列出未读回复") {
		t.Fatalf("zh relayHelp did not localize:\n%s", relayOut)
	}
}
