package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/hostplatform"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// claudeHook is one Claude Code hook gtmux registers: the event + (PreToolUse
// only) a tool-name matcher regex.
type claudeHook struct {
	event   string
	matcher string
}

// hookEvents are the Claude Code hooks gtmux registers. Stop/Notification fire
// notifications; UserPromptSubmit is state-only; PermissionRequest is the precise
// "a tool needs your approval" event (a Read/Bash "Do you want to proceed? 1/2/3"),
// which does NOT come through Notification — without it those prompts wrongly read
// as "finished". PreToolUse/PostToolUse are SCOPED via a matcher to the always-
// blocking plan/question tools, so they fire only when you're actually asked — not
// on every (auto-approved) tool call. The wait clears when the agent resumes
// working (approved) or on the next UserPromptSubmit/Stop. (Contract — do not rename.)
var hookEvents = []claudeHook{
	{event: "Stop"},
	// StopFailure = the turn DIED on an agent/API error (hq-perception-v2): sensed
	// as a `crash` (severity important) so a dead turn never reads as a finish.
	{event: "StopFailure"},
	{event: "Notification"},
	{event: "UserPromptSubmit"},
	{event: "PermissionRequest"},
	{event: "Elicitation"},
	{event: "ElicitationResult"},
	{event: "PostToolUseFailure"},
	// Session lifecycle: a start (startup/resume/clear/compact) or end voids the
	// pane's turn state, so gtmux clears its active/waiting markers — a session that
	// ends cleanly (or a pane id reused across a tmux restart) can't leave a phantom
	// "working"/"needs you" behind (source-side complement to the staleness guard).
	{event: "SessionStart"},
	{event: "SessionEnd"},
	// Compaction: the agent says outright whether a turn is carrying on through one.
	// gtmux used to learn this only by inference — a compaction also announces a
	// SessionStart, which voided the turn and left a working pane reading "idle".
	// PostCompact re-arms it when the compaction was automatic (mid-turn) and touches
	// nothing when it was a typed `/compact` (no turn, so nothing would ever end one);
	// PreCompact is state-neutral and makes a `/compact` confirmable from the event
	// stream.
	{event: "PreCompact"},
	{event: "PostCompact"},
	{event: "PreToolUse", matcher: "ExitPlanMode|AskUserQuestion"},
	// PostToolUse is registered UNSCOPED, unlike PreToolUse. A PermissionRequest for a
	// Read or a Bash writes a waiting mark, and the event that clears it is the tool
	// FINISHING once you approve — which a matcher scoped to the plan/question tools
	// never delivers. Measured 2026-09-03: %7 asked at 09:48:33, was answered, and sat
	// as needs-you until the 15-minute staleness guard expired, because its main thread
	// was idle behind a background agent and produced no Stop either. codex hit the same
	// wall and was widened for the same reason.
	//
	// The volume this admits does not reach the journal: a Resumed that cleared nothing
	// is not recorded (hook.journalWorthy), and the HQ wake was already gated on it.
	{event: "PostToolUse"},
}

const lsregister = "/System/Library/Frameworks/CoreServices.framework/" +
	"Frameworks/LaunchServices.framework/Support/lsregister"

func homeDir() string { return state.Home() }

// legacyFocusAppPath is the retired one-shot click target (GtmuxFocus.app). The
// menu-bar app (com.gtmux.menubar) is the notification target now; uninstall
// still cleans this up for anyone migrating from an older install.
func legacyFocusAppPath() string { return filepath.Join(homeDir(), "Applications", "GtmuxFocus.app") }

func claudeSettingsPath() string { return filepath.Join(homeDir(), ".claude", "settings.json") }

func peonPingConfigPath() string {
	return filepath.Join(homeDir(), ".claude", "hooks", "peon-ping", "config.json")
}

// cmdInstallHooks implements `gtmux install-hooks [--yes]`: cache the Claude
// icon and register `gtmux hook` in ~/.claude/settings.json. Idempotent and
// reversible (see cmdUninstallHooks). Notification clicks activate the menu-bar
// app (com.gtmux.menubar), which jumps to last-finished — so it nudges you to
// install Gtmux.app if it's missing.
func cmdInstallHooks(args []string) int {
	if hasHelpFlag(args) {
		commandHelp("install")
		return 0
	}
	return diag.DidRC("act.install.hooks", hookAgentArg(args), installHooks(args), "installed an agent's hooks")
}

// hookAgentArg is the agent an install or uninstall of hooks names; Claude Code when it
// names none.
func hookAgentArg(args []string) string {
	for i, a := range args {
		if a == "--agent" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return "claude"
}

func hasHelpFlag(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

func installHooks(args []string) int {
	yes := false
	agent := "claude"
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-y" || a == "--yes":
			yes = true
		case a == "-h" || a == "--help":
			commandHelp("install")
			return 0
		case a == "--agent":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				i18n.Sae("gtmux install hooks: --agent requires an agent key", "gtmux install hooks: --agent 需要指定 agent")
				return 2
			}
			agent = args[i+1]
			i++
		case strings.HasPrefix(a, "--agent="):
			val := strings.TrimPrefix(a, "--agent=")
			if strings.TrimSpace(val) == "" {
				i18n.Sae("gtmux install hooks: --agent requires an agent key", "gtmux install hooks: --agent 需要指定 agent")
				return 2
			}
			agent = val
		default:
			i18n.Sae("gtmux install hooks: unknown option '"+a+"'", "gtmux install hooks: 未知选项 '"+a+"'")
			return 2
		}
	}

	if agent == "auto" {
		return installDetectedHooks(detectedHookAgents(), args, hookSelectionDisabled, installHooks)
	}
	if manifest, ok := agents.For(agent); ok {
		agent = manifest.Key
	}
	if agent == "codex" {
		// Codex takes the additive hooks-system path (hooks.json + features.hooks),
		// which coexists with any existing `notify` — see installCodexHooks.
		return installCodexHooks(yes)
	}
	if agent == "kimi" {
		// Kimi's hooks live inside the user's OWN config.toml, so it takes the
		// managed-block path rather than a JSON merge — see installKimiHooks.
		return installKimiHooks(true)
	}
	if inst, ok := selectedAgentInstaller(agent); ok {
		return installAgentHooks(inst, yes)
	}
	if agent != "claude" {
		i18n.Sae("unsupported agent: "+agent+" (try: auto, "+strings.Join(installableHookAgentKeys(), ", ")+")",
			"不支持的 agent："+agent+"（可选：auto、"+strings.Join(installableHookAgentKeys(), "、")+"）")
		return 1
	}
	bin := selfPath()

	prepareHookDesktop()

	// 2. Register the hook in ~/.claude/settings.json.
	if err := updateSettings(claudeSettingsPath(), bin, true); err != nil {
		i18n.Sae("failed to update ~/.claude/settings.json: "+err.Error(), "更新 ~/.claude/settings.json 失败："+err.Error())
		return 1
	}
	i18n.Say("✓ registered 'gtmux hook' in ~/.claude/settings.json (Stop · Notification · UserPromptSubmit · PermissionRequest · Session start/end · plan/question)",
		"✓ 已在 ~/.claude/settings.json 注册 'gtmux hook'（Stop · Notification · UserPromptSubmit · PermissionRequest · Session 开始/结束 · 计划/提问）")

	// 3. peon-ping coexistence.
	handlePeonPing(yes)

	// The menu-bar app delivers notifications now (no terminal-notifier). Without
	// it installed, the hook still tracks state but no banners are posted.
	if hostplatform.Current().MenuBar && installedAppPath() == "" {
		i18n.Say("• install the menu-bar app to get desktop notifications: `gtmux install app` (or `gtmux doctor --fix`)",
			"• 安装菜单栏 app 才能收到桌面通知：`gtmux install app`（或 `gtmux doctor --fix`）")
	}

	i18n.Say("Done. Claude Code loads the hooks when it next starts, so restart it where it is already running.",
		"完成。Claude Code 下次启动时才会加载 hook，已经在跑的那些重启一下。")
	i18n.Say("→ run `gtmux doctor` to finish setup: set-titles (focus/restore need it) and restore-after-reboot.",
		"→ 跑 `gtmux doctor` 完成其余配置：set-titles（focus/restore 需要）和重启后恢复。")
	return 0
}

// cmdUninstallHooks implements `gtmux uninstall-hooks`: de-register from
// settings.json. Leaves cached icon/state and the menu-bar app alone (use
// uninstall-app for that); cleans up any legacy GtmuxFocus.app.
func cmdUninstallHooks(args []string) int {
	if hasHelpFlag(args) {
		return uninstallHooks(args)
	}
	return diag.DidRC("act.uninstall.hooks", hookAgentArg(args), uninstallHooks(args), "removed an agent's hooks")
}

func uninstallHooks(args []string) int {
	agent := "claude"
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-y" || a == "--yes":
			// Accepted for symmetry with install hooks --yes.
		case a == "-h" || a == "--help":
			commandHelp("uninstall")
			return 0
		case a == "--agent":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				i18n.Sae("gtmux uninstall hooks: --agent requires an agent key", "gtmux uninstall hooks: --agent 需要指定 agent")
				return 2
			}
			agent = args[i+1]
			i++
		case strings.HasPrefix(a, "--agent="):
			val := strings.TrimPrefix(a, "--agent=")
			if strings.TrimSpace(val) == "" {
				i18n.Sae("gtmux uninstall hooks: --agent requires an agent key", "gtmux uninstall hooks: --agent 需要指定 agent")
				return 2
			}
			agent = val
		default:
			i18n.Sae("gtmux uninstall hooks: unknown option '"+a+"'", "gtmux uninstall hooks: 未知选项 '"+a+"'")
			return 2
		}
	}
	if agent == "auto" {
		rc := 0
		for _, key := range registeredHookAgents() {
			if r := uninstallHooks([]string{"--agent", key}); r != 0 {
				rc = r
			}
		}
		return rc
	}
	if manifest, ok := agents.For(agent); ok {
		agent = manifest.Key
	}
	if agent == "kimi" {
		return installKimiHooks(false)
	}
	if agent == "kiro" {
		// The global adapter also cleans both legacy profile formats.
		return uninstallAgentHooks(kiroInstaller(true))
	}
	if inst, ok := selectedAgentInstaller(agent); ok {
		if agent == "codex" {
			rc, _ := shellRCPath()
			if err := configureCodexTerminal(rc, "", false); err != nil {
				i18n.Sae(err.Error(), err.Error())
				return 1
			}
		}
		return uninstallAgentHooks(inst)
	}
	if agent != "claude" {
		i18n.Sae("unsupported agent: "+agent, "不支持的 agent："+agent)
		return 1
	}
	if err := updateSettings(claudeSettingsPath(), "", false); err != nil {
		i18n.Sae("failed to update ~/.claude/settings.json: "+err.Error(), "更新 ~/.claude/settings.json 失败："+err.Error())
		return 1
	}
	i18n.Say("✓ de-registered 'gtmux hook' from ~/.claude/settings.json", "✓ 已从 ~/.claude/settings.json 注销 'gtmux hook'")

	// Remove the legacy one-shot click target if present (best-effort).
	if _, err := os.Stat(legacyFocusAppPath()); err == nil {
		runQuiet(lsregister, "-u", legacyFocusAppPath())
		_ = os.RemoveAll(legacyFocusAppPath())
	}
	i18n.Say("Restart Claude Code where it is already running to drop the hooks.", "已经在跑的 Claude Code 重启一下，hook 才会真的去掉。")
	return 0
}

// handlePeonPing offers to disable peon-ping's desktop notifications and tab-title
// management so gtmux owns both. terminal_tab_title=false is critical: focus
// relies on tmux set-titles owning the tab title.
func handlePeonPing(yes bool) {
	cfg := peonPingConfigPath()
	if _, err := os.Stat(cfg); err != nil {
		return
	}
	if !yes && !confirm(i18n.Tr(
		"peon-ping detected. Disable its desktop_notifications and terminal_tab_title so gtmux owns notifications + tab titles? [Y/n] ",
		"检测到 peon-ping。关闭它的 desktop_notifications 和 terminal_tab_title，让 gtmux 接管通知与 tab 标题？[Y/n] ")) {
		i18n.Say("• left peon-ping unchanged. For focus to work, set terminal_tab_title=false there yourself.",
			"• 未改动 peon-ping，为使 focus 生效，请自行将其 terminal_tab_title 设为 false。")
		return
	}
	m, err := loadJSONObject(cfg)
	if err != nil {
		i18n.Sae("• could not read peon-ping config: "+err.Error(), "• 无法读取 peon-ping 配置："+err.Error())
		return
	}
	backupFile(cfg)
	m["desktop_notifications"] = false
	m["terminal_tab_title"] = false
	if err := writeJSONObject(cfg, m); err != nil {
		i18n.Sae("• could not update peon-ping config: "+err.Error(), "• 无法更新 peon-ping 配置："+err.Error())
		return
	}
	i18n.Say("✓ disabled peon-ping desktop_notifications + terminal_tab_title", "✓ 已关闭 peon-ping 的 desktop_notifications 与 terminal_tab_title")
}

// updateSettings rewrites the hooks block of a Claude settings.json. When
// install is true it ensures exactly one gtmux-hook entry per event (using the
// absolute bin path); when false it removes every gtmux-hook entry. Other hooks
// and unknown top-level keys are preserved, and the file is backed up first.
func updateSettings(path, bin string, install bool) error {
	m, err := loadJSONObject(path)
	if err != nil {
		return err
	}
	if value, exists := m["hooks"]; exists {
		if _, valid := value.(map[string]any); !valid {
			return fmt.Errorf("hooks must be an object")
		}
	}
	hooks := asObject(m["hooks"])
	if !install {
		if !stripHookCommands(hooks, formatNested) {
			return nil
		}
		backupFile(path)
		if len(hooks) == 0 {
			delete(m, "hooks")
		}
		return writeJSONObject(path, m)
	}
	backupFile(path)
	cmd := bin + " hook"
	events := append([]claudeHook(nil), hookEvents...)
	// Remove our optional old binding even when a downgraded CLI cannot load it.
	optional := "PostModelSwitch"
	optionalList := removeGtmuxEntries(asArray(hooks[optional]))
	if len(optionalList) == 0 {
		delete(hooks, optional)
	} else {
		hooks[optional] = optionalList
	}
	if supportsProfileHooks("claude", profileVersionProbe("claude")) {
		events = append(events, claudeHook{event: optional})
	}
	for _, h := range events {
		list := removeGtmuxEntries(asArray(hooks[h.event]))
		hooks[h.event] = append(list, map[string]any{
			"matcher": h.matcher,
			"hooks": []any{map[string]any{
				"type":    "command",
				"command": cmd,
				"async":   true,
			}},
		})
	}
	m["hooks"] = hooks
	return writeJSONObject(path, m)
}

// removeGtmuxEntries drops gtmux-hook commands from a settings hook list,
// dropping any entry left with no hooks. Preserves all non-gtmux entries.
func removeGtmuxEntries(list []any) []any {
	kept, _ := removeNestedCommands(list)
	return kept
}

func removeNestedCommands(list []any) ([]any, bool) {
	changed := false
	out := make([]any, 0, len(list))
	for _, raw := range list {
		entry, ok := raw.(map[string]any)
		if !ok {
			out = append(out, raw)
			continue
		}
		inner := asArray(entry["hooks"])
		if len(inner) == 0 {
			out = append(out, raw)
			continue
		}
		kept := make([]any, 0, len(inner))
		for _, h := range inner {
			hm, ok := h.(map[string]any)
			if !ok || !isGtmuxHookCommand(asString(hm["command"])) {
				kept = append(kept, h)
			}
		}
		if len(kept) == len(inner) {
			out = append(out, raw)
			continue
		}
		changed = true
		if len(kept) == 0 {
			continue // whole entry was gtmux's — drop it
		}
		entry["hooks"] = kept
		out = append(out, entry)
	}
	return out, changed
}

// isGtmuxHookCommand matches our registered command regardless of install path,
// so reinstalling (even from a moved binary) replaces rather than duplicates and
// uninstall reliably removes it. Matches "<anything>/gtmux hook …" and bare
// "gtmux hook …" by basename — covering both Claude's plain `gtmux hook` and the
// per-agent `gtmux hook --agent <key> <event>` form. Not a brittle string suffix.
func isGtmuxHookCommand(cmd string) bool {
	f := strings.Fields(cmd)
	return len(f) >= 2 && f[1] == "hook" && filepath.Base(f[0]) == "gtmux"
}

// --- small generic JSON-object helpers (preserve unknown fields) ---

func loadJSONObject(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return map[string]any{}, nil
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	// `null` unmarshals into a nil map with no error, and every caller writes into the map
	// it gets back: a settings file that says null crashed `doctor --fix` and the hook install.
	if m == nil {
		return nil, fmt.Errorf("%s: %w", path, errNotJSONObject)
	}
	return m, nil
}

// errNotJSONObject is a settings file whose top level is valid JSON but not an object.
var errNotJSONObject = errors.New("not a JSON object")

func writeJSONObject(path string, m map[string]any) error {
	if err := state.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return state.WriteForeign(path, append(b, '\n'), 0o644)
}

// backupFile copies path to path.gtmux.bak when it exists (a single rolling backup).
func backupFile(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	_ = state.WriteForeign(path+".gtmux.bak", b, 0o644)
}

func asObject(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func asArray(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	return nil
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// confirm prompts on a TTY (Enter = default yes); off a TTY it returns false so
// callers fall back to a printed recommendation rather than mutating silently.
// EOF with no input (e.g. Ctrl-D at the prompt) must NOT count as a yes — otherwise
// an input that never answered would silently auto-confirm a mutating action.
func confirm(prompt string) bool { return promptConfirm(prompt, true) }

// confirmRisky is confirm with the default flipped to NO — for a destructive
// choice (e.g. replacing a value the user set), where Enter must not assent.
func confirmRisky(prompt string) bool { return promptConfirm(prompt, false) }

func promptConfirm(prompt string, defaultYes bool) bool {
	if !isTTY() {
		return false
	}
	fmt.Print(prompt)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	return answer(line, err, defaultYes)
}

// answerYes interprets a default-yes prompt answer (kept for its callers/tests).
func answerYes(line string, readErr error) bool { return answer(line, readErr, true) }

// answer interprets a prompt answer: Enter (empty, no error) = the default;
// "y"/"yes" = yes; anything else = no. A read error with no input (EOF on a
// redirected stdin) is NEVER a yes — the guard against silent auto-confirm.
func answer(line string, readErr error, defaultYes bool) bool {
	s := strings.TrimSpace(strings.ToLower(line))
	if readErr != nil && s == "" {
		return false
	}
	if s == "" {
		return defaultYes
	}
	return s == "y" || s == "yes"
}

// runQuiet runs a command discarding its output; returns its error.
func runQuiet(bin string, args ...string) error {
	return exec.Command(bin, args...).Run()
}
