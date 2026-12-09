package app

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/artifact"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/hostplatform"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/knowledge"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// doctor --fix (Layer 2) walks the recommended fixes ONE AT A TIME: each step
// explains what it will change and WHY, then asks before doing it (`--yes` applies
// all without prompting; off a TTY every step is skipped rather than mutating
// silently). It folds in the Claude-hook setup that used to need a separate
// `gtmux install-hooks`. It is conservative and reversible:
//   - tmux.conf edits live in a clearly MARKED managed block (your own lines are
//     never touched), and the file is backed up to .gtmux.bak before the first
//     edit of the run;
//   - it MERGES (never drops) managed lines across runs and only writes an option
//     the running tmux is actually missing, so it won't clobber a value you set;
//   - plugins are cloned (non-destructive); TPM wiring is added only when your
//     config has none, with the `run` line placed last so TPM loads correctly;
//   - things it can't do safely (install tmux, install the app, Codex's
//     single-slot notify) are printed as guidance, not forced.

const (
	fixBlockBegin = "# >>> gtmux managed (gtmux doctor --fix) >>>"
	fixBlockEnd   = "# <<< gtmux managed <<<"
)

type pluginSpec struct{ name, repo string }

var fixPlugins = []pluginSpec{
	{"tpm", "https://github.com/tmux-plugins/tpm"},
	{"tmux-resurrect", "https://github.com/tmux-plugins/tmux-resurrect"},
	{"tmux-continuum", "https://github.com/tmux-plugins/tmux-continuum"},
}

// fixState threads the config path, the consent flag, a one-shot backup latch,
// and the running exit code across the steps.
type fixState struct {
	confPath string
	yes      bool
	backedUp bool
	rc       int
	errs     []string
	// bin is the gtmux path written into an agent's hooks config. Empty means this
	// binary — the seam exists so a test exercises the REAL "is this gtmux's hook?"
	// predicate rather than a copy of it (a test binary is not named gtmux).
	bin string
}

func (s *fixState) recordErr(msg string) {
	s.rc = 1
	if msg != "" {
		s.errs = append(s.errs, msg)
	}
}

func (s *fixState) hookBin() string {
	if s.bin != "" {
		return s.bin
	}
	return selfPath()
}

// doctorFix runs the step-by-step fixer. yes applies every step without prompting.
func doctorFix(yes bool, progress func(string)) int {
	if tmux.Bin == "" {
		i18n.Sae("tmux is not installed. Install it with your system package manager, then re-run.",
			"tmux 未安装，请先通过系统包管理器安装，再重新运行。")
		return 1
	}
	if err := tmuxOptionsError(); err != nil {
		i18n.Sae("Cannot read live tmux settings: "+tmuxErrorText(err)+"\nStart tmux or run doctor from a terminal with access to its socket, then retry. No fixes were applied.",
			"无法读取当前 tmux 设置："+tmuxErrorText(err)+"\n请启动 tmux，或在能访问其 socket 的终端重试。本次未应用修复。")
		return 1
	}
	i18n.Say("gtmux doctor --fix: I'll explain each change and ask before doing it (Ctrl-C to stop).",
		"gtmux doctor --fix，每个改动我都会先解释并征求确认（Ctrl-C 退出）。")

	s := &fixState{confPath: tmuxConfPath(), yes: yes}
	applied := 0
	applied += s.applied("locale", s.stepLocale)
	if hostplatform.Current().DesktopFocus {
		applied += s.applied("set-titles", s.stepSetTitles)
		applied += s.applied("pane-ids-in-tabs", s.stepPaneIDsInTabs)
	}
	applied += s.applied("pane-titles", s.stepPaneTitles)
	applied += s.applied("hyperlinks", s.stepHyperlinks)
	applied += s.applied("restore-settings", s.stepRestoreSettings)
	applied += s.applied("tmux-plugins", s.stepPlugins)
	applied += s.applied("resurrect-autosave", s.stepAutoSave)
	applied += s.applied("claude-hook", s.stepClaudeHook)
	applied += s.applied("claude-tui", s.stepClaudeTUI)
	applied += s.applied("codex-hook", s.stepCodexHook)
	applied += s.applied("codex-terminal", s.stepCodexTerminal)
	applied += s.applied("kimi-hook", s.stepKimiHook)
	for _, key := range additionalHookAgents {
		key := key
		applied += s.applied(key+"-hook", func() int { return s.stepAgentHook(key) })
	}
	applied += s.applied("knowledge-sync", s.stepKnowledgeSync)
	applied += s.applied("cloudflared", s.stepCloudflared)
	applied += s.applied("app", s.stepAppInstall)
	applied += s.applied("cache-staging", s.stepCacheStaging)
	applied += s.applied("artifact-cache", s.stepArtifactPrune)
	applied += s.applied("recovery-scaffold", s.stepRecoveryScaffold)
	applied += s.applied("retired-icons", s.stepRetiredIcons)
	applied += s.applied("legacy-profile-locks", s.stepLegacyProfileLocks)
	applied += s.applied("housekeeping", s.stepHousekeep)
	applied += s.applied("credential-backups", s.stepCredentialBackups)

	fmt.Println()
	return s.finish(applied, doctorSectionsWithProgress(progress))
}

// Remaining checks may be skipped configuration fixes, failed fixes, or work
// such as HQ maintenance. Their presence does not imply they are unfixable.
func (s *fixState) finish(applied int, sections []dsection) int {
	remaining := advisoryRemaining(sections)
	for _, r := range remaining {
		if r.status == stMiss {
			s.rc = 1
		}
	}
	switch {
	case s.rc != 0:
		i18n.Say("Fix finished with errors; see details below:",
			"修复未全部完成，请查看以下问题：")
		if len(s.errs) > 0 {
			fmt.Println()
			fmt.Printf("  %s%s (%d)%s\n", i18n.Bold, i18n.Tr("Failed repair steps", "失败的修复步骤"), len(s.errs), i18n.Reset)
			for _, e := range s.errs {
				fmt.Printf("    ✗  %s\n", e)
			}
		}
		renderDoctorFindings(os.Stdout, sections)
	case applied == 0 && len(remaining) == 0:
		i18n.Say("Nothing to fix, everything's already set.", "没什么要修的，都配好了。")
	case applied == 0:
		enRemaining := fmt.Sprintf("No fixes applied. %d items still need attention:", len(remaining))
		if len(remaining) == 1 {
			enRemaining = "No fixes applied. 1 item still needs attention:"
		}
		i18n.Say(enRemaining, fmt.Sprintf("本次未应用修复，还有 %d 项未处理：", len(remaining)))
		renderDoctorFindings(os.Stdout, sections)
	case len(remaining) == 0:
		i18n.Say("Done. Re-run `gtmux doctor` to confirm.", "完成，重新跑 `gtmux doctor` 确认。")
	default:
		enRemaining := fmt.Sprintf("Fixes applied. %d items still need attention:", len(remaining))
		if len(remaining) == 1 {
			enRemaining = "Fixes applied. 1 item still needs attention:"
		}
		i18n.Say(enRemaining, fmt.Sprintf("已应用修复，还有 %d 项未处理：", len(remaining)))
		renderDoctorFindings(os.Stdout, sections)
	}
	return s.rc
}

// advisoryRemaining returns every recommended/blocking row after the fix pass,
// regardless of whether it is a configuration issue or a separate action.
func advisoryRemaining(secs []dsection) []dcheck {
	var out []dcheck
	for _, sec := range secs {
		for _, r := range sec.rows {
			if r.status == stRec || r.status == stMiss {
				out = append(out, r)
			}
		}
	}
	return out
}

// ask prints a step heading + explanation and returns whether to apply it.
// applied runs one step and records it when it changed something, so every change
// `doctor --fix` made is in `gtmux logs` under the step's name.
func (s *fixState) applied(name string, step func() int) int {
	n := step()
	if n > 0 {
		diag.Did("act.doctor.fix", name, diag.OK, "doctor --fix applied a step", "unattended", s.yes)
	}
	return n
}

func (s *fixState) ask(title, detail string) bool {
	fmt.Printf("\n%s%s%s\n", i18n.Bold, title, i18n.Reset)
	if detail != "" {
		fmt.Printf("%s%s%s\n", i18n.Dim, detail, i18n.Reset)
	}
	if s.yes {
		return true
	}
	if !confirm(i18n.Tr("  apply? [Y/n] ", "  应用？[Y/n] ")) {
		i18n.Say("  skipped.", "  已跳过。")
		return false
	}
	return true
}

// applyConf backs up once, merges `lines` into the managed block, writes it, and
// live-applies `live` (so the change takes effect now). Returns 1 on success.
func (s *fixState) applyConf(lines []string, live [][]string) int {
	conf := ""
	if b, err := os.ReadFile(s.confPath); err == nil {
		conf = string(b)
	}
	if err := state.MkdirAll(filepath.Dir(s.confPath), 0o755); err != nil {
		i18n.Sae("  ✗ "+err.Error(), "  ✗ "+err.Error())
		s.rc = 1
		return 0
	}
	if !s.backedUp {
		backupFile(s.confPath) // .gtmux.bak (no-op if the file doesn't exist yet)
		s.backedUp = true
	}
	merged := mergeManagedLines(conf, lines)
	if err := state.WriteForeign(s.confPath, []byte(upsertManagedBlock(conf, merged)), 0o644); err != nil {
		i18n.Sae("  ✗ write "+tildeify(s.confPath)+": "+err.Error(), "  ✗ 写入 "+tildeify(s.confPath)+"："+err.Error())
		s.rc = 1
		return 0
	}
	failed := false
	for _, c := range live {
		if _, err := tmux.Run(c...); err != nil {
			failed = true
			i18n.Sae("  ✗ live tmux command failed ("+strings.Join(c, " ")+"): "+tmuxErrorText(err),
				"  ✗ 当前 tmux 命令失败（"+strings.Join(c, " ")+"）："+tmuxErrorText(err))
		}
	}
	if failed {
		s.rc = 1
		i18n.Sae("  Saved to "+tildeify(s.confPath)+", but live settings were not fully applied. Resolve the error, reload the config, and re-run doctor.",
			"  已保存到 "+tildeify(s.confPath)+"，但未全部在当前 tmux 生效。请处理错误、重载配置，再运行 doctor。")
		return 0
	}
	i18n.Say("  ✓ updated "+tildeify(s.confPath), "  ✓ 已更新 "+tildeify(s.confPath))
	return 1
}

// stepLocale injects a UTF-8 LANG into the tmux SERVER environment (managed
// block + live), so shells started in NEW panes inherit UTF-8 and stop rendering 中文
// file names as ? (and the agent glyphs the radar reads stop getting mangled). The
// service-manager-started serve/tunnel daemons are not tmux's children and keep their own
// environment. It does NOT touch your shell rc; the CURRENT
// pane keeps its old env (can't be changed retroactively), so we print the manual
// one-liner for it. Only offered when the locale new panes start with isn't UTF-8 and
// LANG is what decides it: when LC_ALL or LC_CTYPE is set it outranks LANG, so setting
// LANG would change nothing, and the step says which one to change instead of clearing
// a variable the user set (%12, 2026-10-06).
func (s *fixState) stepLocale() int {
	loc := effectiveLocale()
	if !loc.known || isUTF8Locale(loc.value) {
		return 0
	}
	if loc.from == "LC_ALL" || loc.from == "LC_CTYPE" {
		i18n.Say("  locale: "+loc.from+"="+loc.value+" outranks LANG, so setting LANG would not help; change "+loc.from+" where it is set",
			"  字符集："+loc.from+"="+loc.value+" 优先于 LANG，设置 LANG 没有用；请在设置它的地方改 "+loc.from)
		return 0
	}
	val := tmux.DefaultUTF8Locale()
	detail := i18n.Tr(
		"  Add to "+tildeify(s.confPath)+" (+ apply live):\n      set-environment -g LANG "+val+
			"\n  Why: your locale isn't UTF-8, so 中文 file names show as ? and the agent\n  glyphs the radar reads get mangled. New tmux panes will inherit UTF-8.\n  Note: this pane won't change; run:  export LANG="+val,
		"  写入 "+tildeify(s.confPath)+"（并立即生效）：\n      set-environment -g LANG "+val+
			"\n  原因：你的 locale 不是 UTF-8，中文文件名显示为 ?，雷达读取的 agent 图标也会乱。\n  新建的 tmux pane 将继承 UTF-8。\n  注意：当前 pane 不会变，执行：export LANG="+val)
	if !s.ask(i18n.Tr("locale  (UTF-8 for 中文 / agent glyphs)", "字符集（中文 / agent 图标需 UTF-8）"), detail) {
		return 0
	}
	return s.applyConf(
		[]string{"set-environment -g LANG " + val},
		[][]string{{"set-environment", "-g", "LANG", val}})
}

func (s *fixState) stepSetTitles() int {
	if tmuxOpt("set-titles") == "on" && tmuxOpt("set-titles-string") == "#S — #W" {
		return 0
	}
	detail := i18n.Tr(
		"  Add to "+tildeify(s.confPath)+" (+ apply live):\n      set -g set-titles on\n      set -g set-titles-string '#S — #W'\n  Why: focus/restore find a session's tab by this exact title.",
		"  写入 "+tildeify(s.confPath)+"（并立即生效）：\n      set -g set-titles on\n      set -g set-titles-string '#S — #W'\n  原因：focus/restore 靠这个确切标题找到会话的 tab。")
	if !s.ask(i18n.Tr("set-titles  (required for focus/restore)", "set-titles（focus/restore 必需）"), detail) {
		return 0
	}
	return s.applyConf(
		[]string{"set -g set-titles on", "set -g set-titles-string '#S — #W'"},
		[][]string{{"set", "-g", "set-titles", "on"}, {"set", "-g", "set-titles-string", "#S — #W"}})
}

// stepPaneIDsInTabs offers the two lines that put every pane's `%N` into its window's
// name — and so into the terminal tab, since set-titles-string is `#S — #W`.
//
// OPT-IN, and asked separately from the required fixes: `automatic-rename-format` is the
// user's own configuration. On the machine this was designed against it was already set
// to something better than gtmux would have guessed, which is exactly why gtmux SUGGESTS
// rather than writes, and why it refuses to touch a format that is not tmux's default.
func (s *fixState) stepPaneIDsInTabs() int {
	cur := strings.TrimSpace(tmuxOpt("automatic-rename-format"))
	if strings.Contains(cur, "#{pane_id}") && strings.Contains(tmuxHook("pane-exited"), "automatic-rename") {
		return 0 // already configured
	}
	// Keep whatever the window name is made of today and APPEND the ids, so a user who
	// has chosen their own format keeps it. Only an unset/default format is replaced.
	base := cur
	if windowNameIsDefault(base) {
		base = "#{b:pane_current_path}"
	}
	format := base
	if !strings.Contains(base, "#{pane_id}") {
		format = base + " #{P:#{pane_id} }"
	}
	detail := i18n.Tr(
		"  Add to "+tildeify(s.confPath)+" (+ apply live):\n"+
			"      set -g automatic-rename-format '"+format+"'\n"+
			"      set-hook -g pane-exited '"+paneIDsRefreshHook+"'\n"+
			"  Why: the tab then names the panes behind it, so a %N you see in gtmux can be\n"+
			"  found on screen. The hook matters too: adding a pane refreshes\n"+
			"  the name but closing one does not, so without it the tab keeps listing a pane\n"+
			"  that is gone.",
		"  写入 "+tildeify(s.confPath)+"（并立即生效）：\n"+
			"      set -g automatic-rename-format '"+format+"'\n"+
			"      set-hook -g pane-exited '"+paneIDsRefreshHook+"'\n"+
			"  原因：标签页从此会写出它背后的 pane，于是你在 gtmux 里看到的 %N 能在屏幕上找到。\n"+
			"  那个 hook 同样必需：新增 pane 会刷新窗口名，但关闭 pane 不会；少了它，\n"+
			"  标签会一直列着一个已经不存在的 pane。")
	if !s.ask(i18n.Tr("pane ids in tab titles  (optional, for a sense of the whole screen)",
		"标签页标题带 pane id（可选，看一眼就知道全局）"), detail) {
		return 0
	}
	n := s.applyConf(
		[]string{"set -g automatic-rename-format '" + format + "'",
			"set-hook -g pane-exited '" + paneIDsRefreshHook + "'"},
		[][]string{{"set", "-g", "automatic-rename-format", format},
			{"set-hook", "-g", "pane-exited", paneIDsRefreshHook}})
	if n > 0 {
		refreshWindowNames()
	}
	return n
}

// refreshWindowNames forces every auto-named window to recompute its name NOW.
//
// Without this the change is invisible until each window happens to see activity: measured
// on a real fleet right after applying, 2 of 12 windows carried ids and the rest still had
// their old names, which reads as "the fix did not work". Same toggle the pane-exited hook
// uses. A hand-renamed window (`automatic-rename` off) is deliberately left alone — turning
// it back on would discard the name its owner chose.
func refreshWindowNames() {
	for _, id := range tmux.Lines("list-windows", "-a", "-F", "#{?automatic-rename,#{window_id},}") {
		if id == "" {
			continue
		}
		_, _ = tmux.Run("set-window-option", "-t", id, "automatic-rename", "off")
		_, _ = tmux.Run("set-window-option", "-t", id, "automatic-rename", "on")
	}
}

// paneTitleMarker leads the snippet in BOTH shells, so "is it already installed" is one
// check rather than one per shell — and so a user who wants it gone can find it by name.
const paneTitleMarker = "# gtmux: pane titles — a plain pane says what it is for"

// paneTitleHook is the shell snippet that makes a plain pane say what it is for.
//
// Two hooks, not one: BEFORE a command runs the title becomes that command, and at each
// prompt it falls back to the directory. Only the pair survives — a preexec-only version
// leaves the last command's name up for hours after it finished, and most prompts already
// write `user@host: cwd` at every prompt, which is where the host-name titles come from.
//
// Gated on $TMUX. Outside tmux this would fight the terminal's own tab title, which gtmux
// itself matches on for `focus`; inside tmux, tmux owns the terminal title and this only
// sets the PANE's.
func paneTitleHook(shell string) (lines []string, name string) {
	if strings.Contains(shell, "zsh") {
		// add-zsh-hook, never bare preexec()/precmd() functions: defining those REPLACES
		// whatever the user (or oh-my-zsh) already had.
		return []string{
			paneTitleMarker,
			`if [ -n "$TMUX" ]; then`,
			`  autoload -Uz add-zsh-hook`,
			`  gtmux_pane_title_preexec() { print -rn -- $'\e]2;'"$1"$'\a' }`,
			`  gtmux_pane_title_precmd()  { print -rn -- $'\e]2;'"${PWD:t}"$'\a' }`,
			`  add-zsh-hook preexec gtmux_pane_title_preexec`,
			`  add-zsh-hook precmd  gtmux_pane_title_precmd`,
			`fi`,
		}, "zsh"
	}
	// The title write goes LAST in PROMPT_COMMAND, and that ordering is not cosmetic.
	// Measured on the commander's machine: with it first, the prompt title came out
	// `__ghostty_cwd_report`. Ghostty's shell integration also hooks PROMPT_COMMAND, and the
	// DEBUG trap fires for every command INSIDE it — so whatever ran last before the prompt
	// won, and that was the other integration's internal function. Running last means the
	// last thing the trap sees is our own printf, which then writes the directory.
	return []string{
		paneTitleMarker,
		`if [ -n "$TMUX" ]; then`,
		`  trap 'printf "\033]2;%s\007" "$BASH_COMMAND"' DEBUG`,
		`  PROMPT_COMMAND="${PROMPT_COMMAND:+$PROMPT_COMMAND;}"'printf "\033]2;%s\007" "${PWD##*/}"'`,
		`fi`,
	}, "bash"
}

// shellRCPath is the file the snippet goes in — the one a TMUX PANE actually sources.
//
// That is not the obvious file for bash. A tmux pane runs a LOGIN shell, and a login bash
// reads `.bash_profile` / `.bash_login` / `.profile` — the FIRST of those that exists —
// and never `.bashrc`. Measured: a pane whose `.bashrc` and `.bash_profile` each set a
// different title came up with the `.bash_profile` one. So writing the snippet to
// `.bashrc`, which is where every "set your shell title" recipe on the internet puts it,
// would have left the panes exactly as they were.
//
// The order matters as much as the file: bash stops at the first one it finds, so creating
// `.bash_profile` for someone who keeps their setup in `.profile` would SHADOW it. Only
// ever append to a file that already exists; create `.bash_profile` only when none do.
//
// zsh has no such trap — `.zshrc` is read by every interactive shell, login or not.
func shellRCPath() (path, shell string) {
	home := homeDir()
	if strings.Contains(os.Getenv("SHELL"), "zsh") {
		return filepath.Join(home, ".zshrc"), "zsh"
	}
	for _, name := range []string{".bash_profile", ".bash_login", ".profile"} {
		if p := filepath.Join(home, name); fileExists(p) {
			return p, "bash"
		}
	}
	return filepath.Join(home, ".bash_profile"), "bash"
}

// stepPaneTitles offers the shell hook that gives a plain pane a title worth reading.
//
// OPT-IN, and it writes to a SHELL RC — the most personal file gtmux touches — so it is
// asked separately, shows the exact lines first, backs the file up, and lands in a marked
// block the user can delete in one go.
func (s *fixState) stepPaneTitles() int {
	var plain, named int
	for _, p := range radar.GatherPanes() {
		if p.Tier == "agent" {
			continue
		}
		plain++
		if titleSaysSomething(p.Title, p.Command) {
			named++
		}
	}
	if plain == 0 || named == plain {
		return 0
	}
	rc, shell := shellRCPath()
	lines, _ := paneTitleHook(shell)
	// Installed already? Only skip when what is installed is what we would write NOW.
	// The first shipped snippet put the title write FIRST in PROMPT_COMMAND, which loses to
	// any other prompt integration; a version check that only asked "is the marker there"
	// would leave that block in place forever, on exactly the machines that hit the bug.
	verb := i18n.Tr("pane titles  (optional, name your plain panes)", "pane 标题（可选，让普通 pane 有名字）")
	if b, err := os.ReadFile(rc); err == nil && strings.Contains(string(b), paneTitleMarker) {
		if strings.Contains(string(b), lines[len(lines)-2]) {
			return 0 // already installed, and current
		}
		verb = i18n.Tr("pane titles  (update the snippet gtmux installed earlier)",
			"pane 标题（更新 gtmux 之前装的那段）")
	}
	detail := i18n.Tr(
		"  Add to "+tildeify(rc)+":\n      "+strings.Join(lines, "\n      ")+"\n"+
			"  Why: a shell writes no pane title, so gtmux falls back to the command and every\n"+
			"  row reads \"bash\", while the agent pane beside it reads what it is working on,\n"+
			"  because an agent does write one. This writes it for you: the command while it\n"+
			"  runs, the directory at the prompt. Takes effect in shells you start after this.",
		"  写入 "+tildeify(rc)+"：\n      "+strings.Join(lines, "\n      ")+"\n"+
			"  原因：shell 不写 pane 标题，gtmux 只能退回显示命令名，于是每行都是 \"bash\"，而旁边的\n"+
			"  agent pane 能显示它在做什么，因为 agent 会写。这段替你写：跑命令时显示命令，回到提示符\n"+
			"  时显示目录名。对之后新开的 shell 生效。")
	if !s.ask(verb, detail) {
		return 0
	}
	old := ""
	if b, err := os.ReadFile(rc); err == nil {
		old = string(b)
	}
	if err := state.MkdirAll(filepath.Dir(rc), 0o755); err != nil {
		i18n.Sae("  ✗ "+err.Error(), "  ✗ "+err.Error())
		s.rc = 1
		return 0
	}
	backupFile(rc)
	if err := state.WriteForeign(rc, []byte(upsertManagedBlock(old, lines)), 0o644); err != nil {
		i18n.Sae("  ✗ write "+tildeify(rc)+": "+err.Error(), "  ✗ 写入 "+tildeify(rc)+"："+err.Error())
		s.rc = 1
		return 0
	}
	i18n.Say("  ✓ updated "+tildeify(rc)+": new shells only, existing panes keep their titles",
		"  ✓ 已更新 "+tildeify(rc)+"：只对新开的 shell 生效，已有 pane 标题不变")
	return 1
}

// stepHyperlinks offers the one line that lets a link printed in a pane be clicked.
//
// Version-gated: `hyperlinks` exists from tmux 3.4, and writing it into an older config
// is a startup ERROR on a line the user did not write. gtmux offers only what the running
// tmux understands.
func (s *fixState) stepHyperlinks() int {
	if !tmuxAtLeast(tmuxVersion(), minHyperlinkTmux) {
		return 0 // this tmux has no such feature; nothing to offer
	}
	if strings.Contains(tmuxOptAll("terminal-features"), "hyperlinks") {
		return 0
	}
	line := "set -as terminal-features '" + hyperlinkFeature + "'"
	detail := i18n.Tr(
		"  Add to "+tildeify(s.confPath)+" (+ apply live):\n      "+line+"\n"+
			"  Why: a program prints a hyperlink as an OSC 8 escape, and tmux forwards it only\n"+
			"  to a terminal that claims the capability, and none claims it by default, so\n"+
			"  tmux drops it and the link renders as plain text. Ghostty and iTerm2 both handle\n"+
			"  OSC 8; only output printed after this takes effect carries a link.",
		"  写入 "+tildeify(s.confPath)+"（并立即生效）：\n      "+line+"\n"+
			"  原因：程序用 OSC 8 转义打印超链接，而 tmux 只把它转发给声明了该能力的终端；\n"+
			"  默认没有终端声明，于是 tmux 直接丢掉，链接就变成了普通文字。Ghostty 和 iTerm2 都支持\n"+
			"  OSC 8；只有生效之后打印的输出才带链接。")
	if !s.ask(i18n.Tr("clickable links  (optional)", "可点击的链接（可选）"), detail) {
		return 0
	}
	return s.applyConf([]string{line},
		[][]string{{"set", "-as", "terminal-features", hyperlinkFeature}})
}

func (s *fixState) stepRestoreSettings() int {
	var lines []string
	var live [][]string
	var bullets []string
	if tmuxOpt("@resurrect-capture-pane-contents") != "on" {
		lines = append(lines, "set -g @resurrect-capture-pane-contents 'on'")
		live = append(live, []string{"set", "-g", "@resurrect-capture-pane-contents", "on"})
		bullets = append(bullets, i18n.Tr("@resurrect-capture-pane-contents on, snapshot each pane's scrollback",
			"@resurrect-capture-pane-contents on，快照每个 pane 的 scrollback"))
	}
	if tmuxOpt("@continuum-restore") != "on" {
		lines = append(lines, "set -g @continuum-restore 'on'")
		live = append(live, []string{"set", "-g", "@continuum-restore", "on"})
		bullets = append(bullets, i18n.Tr("@continuum-restore on, auto-restore after a reboot",
			"@continuum-restore on，重启后自动恢复"))
	}
	if v, _ := strconv.Atoi(tmuxOpt("history-limit")); v < 10000 {
		lines = append(lines, "set -g history-limit 50000")
		live = append(live, []string{"set", "-g", "history-limit", "50000"})
		bullets = append(bullets, i18n.Tr("history-limit 50000, deeper scrollback to snapshot",
			"history-limit 50000，更深的 scrollback 可快照"))
	}
	if len(lines) == 0 {
		return 0
	}
	detail := "  " + strings.Join(bullets, "\n  ") + "\n  " +
		i18n.Tr("Written to "+tildeify(s.confPath)+" (+ applied live).", "写入 "+tildeify(s.confPath)+"（并立即生效）。")
	if !s.ask(i18n.Tr("restore & snapshot settings", "恢复与快照设置"), detail) {
		return 0
	}
	return s.applyConf(lines, live)
}

func (s *fixState) stepPlugins() int {
	var clones []pluginSpec
	for _, p := range fixPlugins {
		if pluginDir(p.name) == "" {
			clones = append(clones, p)
		}
	}
	conf := ""
	if b, err := os.ReadFile(s.confPath); err == nil {
		conf = string(b)
	}
	wire := !hasTPMWiring(conf)
	repairPlugins := missingManagedTPMPlugins(conf)
	if len(clones) == 0 && len(repairPlugins) == 0 {
		return 0
	}
	if len(clones) == 0 {
		detail := "  " + i18n.Tr(
			"Add missing tmux-resurrect / tmux-continuum @plugin declarations to the managed block in "+tildeify(s.confPath)+" (run line last).",
			"在 "+tildeify(s.confPath)+" 的托管块中补回缺失的 tmux-resurrect / tmux-continuum @plugin 声明（run 行置末）。",
		)
		if !s.ask(i18n.Tr("tmux plugin config (restore missing @plugin lines)", "tmux 插件配置（补全缺失的 @plugin 行）"), detail) {
			return 0
		}
		if s.applyConf(repairPlugins, nil) == 1 {
			i18n.Say("  • reload tmux to activate: tmux source "+tildeify(s.confPath)+"  (or restart tmux)",
				"  • 重载 tmux 生效：tmux source "+tildeify(s.confPath)+"  （或重启 tmux）")
			return 1
		}
		return 0
	}
	var names []string
	for _, c := range clones {
		names = append(names, c.name)
	}
	detail := "  " + i18n.Tr("git clone "+strings.Join(names, ", ")+" → "+tildeify(pluginBaseDir()),
		"git clone "+strings.Join(names, ", ")+" → "+tildeify(pluginBaseDir()))
	if wire {
		detail += "\n  " + i18n.Tr("and add TPM loader lines to "+tildeify(s.confPath)+" (run line last)",
			"并在 "+tildeify(s.confPath)+" 写入 TPM 加载行（run 行置末）")
	} else if len(repairPlugins) > 0 {
		detail += "\n  " + i18n.Tr("and restore missing @plugin lines in "+tildeify(s.confPath),
			"并补全 "+tildeify(s.confPath)+" 中缺失的 @plugin 行")
	}
	detail += "\n  " + i18n.Tr("Why: restore-after-reboot & scrollback snapshots need these plugins.",
		"原因：重启恢复与 scrollback 快照依赖这些插件。")
	if !s.ask(i18n.Tr("tmux plugins (TPM + resurrect + continuum)", "tmux 插件（TPM + resurrect + continuum）"), detail) {
		return 0
	}
	if _, err := exec.LookPath("git"); err != nil {
		msg := i18n.Tr(
			"tmux plugins: git is not installed in PATH — install git first, then re-run `gtmux doctor --fix`",
			"tmux 插件：未在 PATH 中找到 git，请先安装 git 后再重新运行 `gtmux doctor --fix`",
		)
		i18n.Sae("  ✗ "+msg, "  ✗ "+msg)
		s.recordErr(msg)
		return 0
	}
	base := pluginBaseDir()
	if err := state.MkdirAll(base, 0o755); err != nil {
		msg := "tmux plugins: " + err.Error()
		i18n.Sae("  ✗ "+err.Error(), "  ✗ "+err.Error())
		s.recordErr(msg)
		return 0
	}
	applied := 0
	for _, p := range clones {
		if err := runCaptureErr("git", "clone", "--depth", "1", p.repo, filepath.Join(base, p.name)); err != nil {
			msg := i18n.Tr("clone "+p.name+" failed: "+err.Error(), "克隆 "+p.name+" 失败："+err.Error())
			i18n.Sae("  ✗ "+msg, "  ✗ "+msg)
			s.recordErr(msg)
		} else {
			i18n.Say("  ✓ cloned "+p.name, "  ✓ 已克隆 "+p.name)
			applied = 1
		}
	}
	haveTPM := pluginDir("tpm") != ""
	if haveTPM {
		if wire {
			if s.applyConf(tpmWiringLines(), nil) == 1 {
				applied = 1
			}
		} else if len(repairPlugins) > 0 {
			if s.applyConf(repairPlugins, nil) == 1 {
				applied = 1
			}
		}
	}
	if applied > 0 {
		i18n.Say("  • reload tmux to activate: tmux source "+tildeify(s.confPath)+"  (or restart tmux)",
			"  • 重载 tmux 生效：tmux source "+tildeify(s.confPath)+"  （或重启 tmux）")
	}
	return applied
}

// runCaptureErr runs a command and includes the last non-empty stderr line in any error
// so failures such as network/TLS errors are actionable instead of an opaque exit code.
func runCaptureErr(bin string, args ...string) error {
	cmd := exec.Command(bin, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return nil
	}
	lines := strings.Split(stderr.String(), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if msg := strings.TrimSpace(lines[i]); msg != "" {
			return fmt.Errorf("%s (%w)", msg, err)
		}
	}
	return err
}

// stepAutoSave repairs a custom status-right that displaced continuum's save hook.
// The guard is evaluated when tmux sources the config, not when doctor writes it:
// TPM may already have injected the hook, and sourcing the file twice must not
// append another. Use the installed plugin's absolute path, as continuum does.
func (s *fixState) stepAutoSave() int {
	plugin := pluginDir("tmux-continuum")
	if plugin == "" || !tmux.ServerUp() || continuumTriggerCount(tmuxOpt("status-right")) != 0 {
		return 0
	}
	script := filepath.Join(plugin, "scripts", "continuum_save.sh")
	if fi, err := os.Stat(script); err != nil || fi.IsDir() {
		return 0
	}
	const condition = "#{m:*continuum_save*,#{status-right}}"
	appendCommand := "set -ag status-right " + strconv.Quote(" #("+script+")")
	line := "if-shell -F '" + condition + "' '' '" + appendCommand + "'"
	detail := i18n.Tr(
		"  Append continuum's save trigger to the existing status-right in "+tildeify(s.confPath)+" and apply it now.\n  The command checks for an existing trigger each time the config loads, so reloading cannot add a duplicate. The file is backed up first.",
		"  在 "+tildeify(s.confPath)+" 给现有状态栏补上 continuum 自动保存触发器，并立即生效。\n  每次加载配置都会先检查，重复加载不会添加第二份；写入前会备份配置。")
	if !s.ask(i18n.Tr("resurrect autosave", "resurrect 自动保存"), detail) {
		return 0
	}
	if s.applyConf([]string{line}, nil) == 0 {
		return 0
	}
	if _, err := tmux.Run("if-shell", "-F", condition, "", appendCommand); err != nil || continuumTriggerCount(tmuxOpt("status-right")) != 1 {
		i18n.Sae("  ✗ saved to tmux.conf, but could not arm autosave in the running tmux; source the config and re-run doctor",
			"  ✗ 已写入 tmux.conf，但当前 tmux 未启用自动保存；请重载配置后重新运行 doctor")
		s.rc = 1
		return 0
	}
	i18n.Say("  ✓ autosave armed", "  ✓ 自动保存已启用")
	return 1
}

func (s *fixState) stepClaudeHook() int {
	// Like the Codex and Kimi steps, do not create settings for an unused agent.
	if !agentHookPresent("claude") {
		return 0
	}
	if hookPolicyDisabled("claude", claudeSettingsPath()) {
		i18n.Sae("  ⚠ Claude Code hooks are disabled by settings; enable them in Claude Code first", "  ⚠ Claude Code 配置已禁用 hook；请先在 Claude Code 中启用")
		s.rc = 1
		return 0
	}
	// An INCOMPLETE install is fixable by exactly the same act as a missing one, and
	// doctor was sending it to the user as something only they could do. It isn't:
	// updateSettings replaces gtmux's entry per event and preserves every other tool's,
	// after a backup, and --fix asks before it writes. What genuinely cannot be automated
	// is the RESTART that loads it — that would end a live conversation — so the step
	// still says so rather than claiming the events are already flowing.
	missing := missingClaudeHookEvents()
	if claudeHookInstalled() && len(missing) == 0 {
		return 0
	}
	detail := i18n.Tr(
		"  Register `gtmux hook` in "+tildeify(claudeSettingsPath())+" (Stop · Notification · UserPromptSubmit).\n  Gives ⏸ needs-input + desktop notifications. (backed up first)",
		"  在 "+tildeify(claudeSettingsPath())+" 注册 `gtmux hook`（Stop · Notification · UserPromptSubmit）。\n  提供 ⏸ 需要输入 + 桌面通知。（会先备份）")
	if len(missing) > 0 {
		detail = i18n.Tr(
			"  Add the "+fmt.Sprint(len(missing))+" event(s) this hooks file predates ("+strings.Join(missing, ", ")+").\n  Other tools' hooks are preserved; the file is backed up first.",
			"  补上这份 hook 配置缺的 "+fmt.Sprint(len(missing))+" 个事件（"+strings.Join(missing, "、")+"）。\n  其它工具的 hook 原样保留，写入前先备份。")
	}
	if !s.ask(i18n.Tr("Claude Code hook", "Claude Code hook"), detail) {
		return 0
	}
	if err := updateSettings(claudeSettingsPath(), s.hookBin(), true); err != nil {
		i18n.Sae("  ✗ failed: "+err.Error(), "  ✗ 失败："+err.Error())
		s.rc = 1
		return 0
	}
	if rowClaudeHook().status != stOK {
		s.rc = 1
		return 0
	}
	i18n.Say("  ✓ installed. Restart Claude Code where it is running to load it", "  ✓ 已安装，在跑的 Claude Code 重启一下才会加载")
	return 1
}

// stepKimiHook wires gtmux into Kimi Code by appending a managed block to the user's
// own ~/.kimi-code/config.toml. Additive and reversible — everything else in that file
// is left byte for byte — so it is a normal [Y/n] step, safe under --yes. Only offered
// when Kimi is present, and (like Codex's) also when the block is there but predates
// events gtmux has since added.
func (s *fixState) stepKimiHook() int {
	if !agentHookPresent("kimi") {
		return 0
	}
	missing := missingKimiHookEvents()
	if missing != nil && len(missing) == 0 {
		return 0 // installed and complete
	}
	path := kimiConfigPath()
	title := i18n.Tr("Kimi Code hook  (a marked block in your config.toml)", "Kimi Code hook（在你的 config.toml 里加一块带标记的内容）")
	detail := i18n.Tr(
		"  Wire Kimi via its hooks, for precise per-event state. Appends one marked block at the\n  end of "+tildeify(path)+"; the rest of your config is untouched. (backed up first)",
		"  用 Kimi 的 hooks 接入，每个事件的状态都准。在 "+tildeify(path)+" 末尾追加一整块带标记的内容，\n  配置其余部分原样不动。（会先备份）")
	if missing != nil {
		title = i18n.Tr("Kimi Code hook  (add the events this block predates)", "Kimi Code hook（补上这块配置还没有的事件）")
		detail = i18n.Tr(
			"  Add the "+fmt.Sprint(len(missing))+" event(s) this block predates ("+strings.Join(missing, ", ")+").\n  Rewrites only gtmux's own block in "+tildeify(path)+". (backed up first)",
			"  补上这块配置还没有的 "+fmt.Sprint(len(missing))+" 个事件（"+strings.Join(missing, "、")+"）。\n  只重写 "+tildeify(path)+" 里 gtmux 自己那一块。（会先备份）")
	}
	if !s.ask(title, detail) {
		return 0
	}
	if err := updateKimiHooks(path, s.hookBin(), true); err != nil {
		i18n.Sae("  ✗ failed: "+err.Error(), "  ✗ 失败："+err.Error())
		s.rc = 1
		return 0
	}
	if rowKimiHook().status != stOK {
		s.rc = 1
		return 0
	}
	i18n.Say("  ✓ installed. Restart Kimi Code where it is running to load it", "  ✓ 已安装，在跑的 Kimi Code 重启一下才会加载")
	return 1
}

// stepCodexHook wires gtmux into Codex via its HOOKS SYSTEM (additive, precise),
// not the legacy single-slot `notify`. It writes gtmux's entries into
// ~/.codex/hooks.json (preserving foreign hooks) and enables features.hooks in
// config.toml, leaving any existing `notify` (e.g. computer-use) untouched. Since
// it's additive — no destructive replace — it's a normal [Y/n] step, safe under
// --yes. Only offered for a discoverable Codex CLI that is not already wired.
func (s *fixState) stepCodexHook() int {
	if !agentHookPresent("codex") {
		return 0
	}
	if hookPolicyDisabled("codex", agentInstallers["codex"].configPath()) {
		i18n.Sae("  ⚠ Codex hooks are disabled by settings; enable them in Codex first", "  ⚠ Codex 配置已禁用 hook；请先在 Codex 中启用")
		s.rc = 1
		return 0
	}
	// A wired hook still marked async (written by an older gtmux) is STALE: Codex 0.146.0
	// skips async hooks, so it never fires. Don't skip that case — reinstall it synchronously.
	stale := codexHooksWired() && codexHooksStale()
	// Same gap as Claude's: a wired file MISSING events gtmux now registers is fixable
	// by this very step, and was being reported as manual work.
	incomplete := codexHooksWired() && len(missingAgentHookEvents("codex")) > 0
	if codexHooksWired() && !stale && !incomplete {
		return 0
	}
	inst := agentInstallers["codex"]
	hooksPath := inst.configPath()
	cfgPath := codexConfigPath()
	title := i18n.Tr("Codex hook  (hooks system, coexists with your notify)", "Codex hook（hooks 系统，与你的 notify 并存）")
	detail := i18n.Tr(
		"  Wire Codex via its hooks system, for precise per-event state. It coexists with any\n  existing `notify` (e.g. computer-use), which is left untouched. Writes "+tildeify(hooksPath)+"\n  and enables features.hooks in "+tildeify(cfgPath)+". (backed up first)",
		"  用 Codex 的 hooks 系统接入，每个事件的状态都准，且与现有 `notify`（如 computer-use）并存、\n  保持不动。写入 "+tildeify(hooksPath)+" 并在 "+tildeify(cfgPath)+" 启用 features.hooks。（会先备份）")
	if stale {
		title = i18n.Tr("Codex hook  (upgrade legacy async configuration)", "Codex hook（升级旧版 async 配置）")
		detail = i18n.Tr(
			"  Your Codex hooks are marked async, and Codex 0.146.0 skips those, so they never fire.\n  Reinstall them synchronously (rewrites "+tildeify(hooksPath)+", replacing the async entries).",
			"  你的 Codex hooks 被标成 async，Codex 0.146.0 会跳过，永不触发。\n  重装为同步（重写 "+tildeify(hooksPath)+"，替换掉 async 条目）。")
	}
	if incomplete {
		missing := missingAgentHookEvents("codex")
		detail += i18n.Tr("\n  Missing or invalid events: "+strings.Join(missing, ", ")+". Review changed hooks in /hooks after restarting.", "\n  缺失或无效事件："+strings.Join(missing, "、")+"。重启后在 /hooks 中检查并信任变更。")
	}
	if !s.ask(title, detail) {
		return 0
	}
	if err := updateAgentSettings(inst, hooksPath, s.hookBin(), true); err != nil {
		i18n.Sae("  ✗ failed: "+err.Error(), "  ✗ 失败："+err.Error())
		s.rc = 1
		return 0
	}
	ensureCodexFeaturesHooks(cfgPath)
	// Report the ACTUAL end state — the entries are written, but wiring only counts if
	// features.hooks is enabled AND they are sync (Codex skips async). Don't claim success
	// blindly. The hooks.json changed, so Codex re-prompts to trust on next launch.
	if codexHooksWired() && !codexHooksStale() && len(missingAgentHookEvents("codex")) == 0 {
		i18n.Say("  ✓ wired Codex via the hooks system (sync). Restart Codex and review/trust the changed hooks in /hooks",
			"  ✓ 已用 hooks 系统接入 Codex（sync）。重启 Codex 并在 /hooks 中检查、信任变更后的 hooks")
	} else {
		s.rc = 1
		i18n.Sae("  ⚠ wrote the hooks, but couldn't enable features.hooks. Add `hooks = true` under [features] in "+tildeify(cfgPath)+", then restart Codex",
			"  ⚠ 已写入 hooks，但未能自动启用 features.hooks，请在 "+tildeify(cfgPath)+" 的 [features] 下加 `hooks = true`，再重启 Codex")
	}
	return 1
}

// insertTomlTopLevel inserts a top-level key line before the first [table] header
// (so it stays top-level), or appends it when there are no tables.
func insertTomlTopLevel(content, line string) string {
	if strings.TrimSpace(content) == "" {
		return line + "\n"
	}
	lines := strings.Split(content, "\n")
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "[") {
			out := append([]string{}, lines[:i]...)
			out = append(out, line)
			out = append(out, lines[i:]...)
			return strings.Join(out, "\n")
		}
	}
	return strings.TrimRight(content, "\n") + "\n" + line + "\n"
}

// stepCloudflared offers to install the optional tunnel client for remote phone
// access. It's optional, so it defaults to NO interactively (and is skipped, not
// forced, under --yes — installing a 40MB dependency nobody asked for would be
// presumptuous). `gtmux tunnel` also offers this on first run.

// stepAppInstall offers to install the menu-bar app (needed for desktop
// notifications) by running the official installer. Unlike the tmux/hook steps it
// installs official release assets (CLI + app) — the app is a signed bundle we can't
// assemble locally. No-op when it's already present.
func (s *fixState) stepAppInstall() int {
	if !hostplatform.Current().MenuBar {
		return 0
	}
	if installedAppPath() != "" {
		return 0
	}
	detail := i18n.Tr(
		"  Download and install the official release to add the menu-bar app.\n  Why: desktop notifications (the \"waiting on you\" alert) come from the app, and nothing else posts them.",
		"  下载并安装官方发布包装上菜单栏 app。\n  原因：桌面通知（\"等你输入\"提醒）由这个 app 负责发出，没有它就没有通知。")
	if !s.ask(i18n.Tr("menu-bar app  (for desktop notifications)", "菜单栏 app（桌面通知需要）"), detail) {
		return 0
	}
	if runInstaller(false, fetchLatestTag()) != 0 {
		s.rc = 1
		return 0
	}
	return 1
}

// --- config-path + managed-block helpers (pure; unit-tested) ---

func usesXDG() bool {
	return fileExists(filepath.Join(homeDir(), ".config", "tmux", "tmux.conf"))
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// tmuxConfPath is the config file --fix edits: the XDG file if present, else
// the classic ~/.tmux.conf (created if neither exists).
func tmuxConfPath() string {
	if usesXDG() {
		return filepath.Join(homeDir(), ".config", "tmux", "tmux.conf")
	}
	return filepath.Join(homeDir(), ".tmux.conf")
}

// pluginBaseDir is where TPM plugins are cloned, matching the config location.
func pluginBaseDir() string {
	if usesXDG() {
		return filepath.Join(homeDir(), ".config", "tmux", "plugins")
	}
	return filepath.Join(homeDir(), ".tmux", "plugins")
}

func tpmRunPath() string {
	if usesXDG() {
		return "~/.config/tmux/plugins/tpm/tpm"
	}
	return "~/.tmux/plugins/tpm/tpm"
}

func tpmWiringLines() []string {
	return []string{
		"set -g @plugin 'tmux-plugins/tpm'",
		"set -g @plugin 'tmux-plugins/tmux-resurrect'",
		"set -g @plugin 'tmux-plugins/tmux-continuum'",
		"run '" + tpmRunPath() + "'",
	}
}

// hasTPMWiring reports whether the config already loads TPM (so --fix must NOT
// add a second, conflicting wiring).
func hasTPMWiring(conf string) bool {
	return strings.Contains(conf, "tpm/tpm") || strings.Contains(conf, "@plugin")
}

// missingManagedTPMPlugins detects managed TPM blocks written by older versions where
// managedKey collapsed all @plugin lines onto one key, dropping tmux-resurrect and
// tmux-continuum. Untouched user configs outside our managed block return nil.
func missingManagedTPMPlugins(conf string) []string {
	managed := strings.Join(extractManagedLines(conf), "\n")
	if !strings.Contains(managed, "tmux-plugins/tpm") {
		return nil
	}
	var missing []string
	for _, line := range tpmWiringLines() {
		key := managedKey(line)
		if !strings.HasPrefix(key, "@plugin:") {
			continue
		}
		pkg := strings.TrimPrefix(key, "@plugin:")
		if !strings.Contains(conf, pkg) {
			missing = append(missing, line)
		}
	}
	return missing
}

// tildeify shortens $HOME to ~ for display.
func tildeify(p string) string {
	if h := homeDir(); h != "" && strings.HasPrefix(p, h) {
		return "~" + p[len(h):]
	}
	return p
}

// managedKey is the option/command a managed line sets, used to de-dupe across
// runs ("set -g X …" → "X"; "set -g @plugin 'a/b'" → "@plugin:a/b"; "run …" → "run").
func managedKey(line string) string {
	f := strings.Fields(line)
	if len(f) == 0 {
		return line
	}
	if f[0] == "run" {
		return "run"
	}
	if f[0] == "set" && len(f) >= 3 {
		if f[2] == "@plugin" && len(f) >= 4 {
			return "@plugin:" + strings.Trim(f[3], `'"`)
		}
		return f[2]
	}
	return line
}

// extractManagedLines returns the body lines of the existing managed block.
func extractManagedLines(conf string) []string {
	bi := strings.Index(conf, fixBlockBegin)
	ei := strings.Index(conf, fixBlockEnd)
	if bi < 0 || ei <= bi {
		return nil
	}
	var out []string
	for _, l := range strings.Split(conf[bi+len(fixBlockBegin):ei], "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

// mergeManagedLines unions the existing managed block with newLines (existing
// wins on key collision so we never duplicate), keeping the TPM run line last.
func mergeManagedLines(conf string, newLines []string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(lines []string) {
		for _, l := range lines {
			k := managedKey(l)
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, l)
		}
	}
	add(extractManagedLines(conf))
	add(newLines)

	var run string
	var rest []string
	for _, l := range out {
		if managedKey(l) == "run" {
			run = l
		} else {
			rest = append(rest, l)
		}
	}
	if run != "" {
		rest = append(rest, run)
	}
	return rest
}

// upsertManagedBlock replaces the managed block in conf with one holding exactly
// `lines`, or appends it (after a blank separator) when absent.
func upsertManagedBlock(conf string, lines []string) string {
	block := fixBlockBegin + "\n" + strings.Join(lines, "\n") + "\n" + fixBlockEnd
	bi := strings.Index(conf, fixBlockBegin)
	ei := strings.Index(conf, fixBlockEnd)
	if bi >= 0 && ei > bi {
		return conf[:bi] + block + conf[ei+len(fixBlockEnd):]
	}
	if conf == "" {
		return block + "\n"
	}
	return strings.TrimRight(conf, "\n") + "\n\n" + block + "\n"
}

// stepKnowledgeSync refreshes the machine-knowledge block in each agent's instruction
// file when one is missing or stale. A hand-edited block is never overwritten here.
func (s *fixState) stepKnowledgeSync() int {
	if _, err := os.Stat(knowledge.Dir()); err != nil {
		return 0
	}
	sts, err := knowledge.CarrierStatuses()
	if err != nil {
		return 0
	}
	var behind []string
	for _, st := range sts {
		if st.State != knowledge.SyncInSync && st.State != knowledge.SyncHandEdited {
			behind = append(behind, st.Agent)
		}
	}
	if len(behind) == 0 {
		return 0
	}
	title := i18n.Tr("Knowledge sync  (a marked block in each agent's instruction file)", "知识分发（每个 agent 指令文件里的一块带标记内容）")
	detail := i18n.Tr(
		"  Refresh the gtmux block for: "+strings.Join(behind, ", ")+".\n  It carries an index of what this machine learned (full text stays in "+tildeify(knowledge.MachinePath())+");\n  nothing outside gtmux's own block is touched, and a hand-edited block is left alone.",
		"  为 "+strings.Join(behind, "、")+" 刷新 gtmux 那一块。\n  块里只放本机知识的索引（全文在 "+tildeify(knowledge.MachinePath())+"）；\n  块外的内容一律不动，被手改过的块也不动。")
	if !s.ask(title, detail) {
		return 0
	}
	rep, err := knowledge.SyncMachine(false)
	if err != nil {
		i18n.Sae("  ✗ failed: "+err.Error(), "  ✗ 失败："+err.Error())
		s.rc = 1
		return 0
	}
	i18n.Say("  ✓ written: "+strings.Join(rep.Written, ", ")+". Agents load it on their next session",
		"  ✓ 已写入："+strings.Join(rep.Written, "、")+"，agent 下次开会话生效")
	return 1
}

func (s *fixState) stepArtifactPrune() int {
	now := time.Now()
	st, err := artifact.Inspect(now)
	if err != nil || st.ReclaimableFiles == 0 {
		return 0
	}
	if st.Files < artifact.MaxFiles*4/5 && st.Bytes < artifact.MaxStoredBytes*4/5 && st.ReclaimableBytes < 100<<20 {
		return 0
	}
	title := i18n.Tr("Conversation preview cache  (superseded or expired private copies)", "会话文件预览缓存（已被取代或过期的私有快照副本）")
	detail := fmt.Sprintf(i18n.Tr(
		"  Prune %d cached preview copies (%s) from %s.\n  Only superseded automatic copies and expired missing /tmp snapshots are removed;\n  explicit `gtmux artifact add` deliverables and original source files are never touched.",
		"  从 %s 清理 %d 份预览缓存副本（释放 %s）。\n  仅清理已被新版本取代的自动快照和源文件已不存在的过期 /tmp 副本；\n  显式 `gtmux artifact add` 固定的快照与原始源文件一律不动。"),
		st.ReclaimableFiles, humanBytes(st.ReclaimableBytes), tildeify(state.RootStorePath("artifacts")))
	if i18n.Lang() == "zh" {
		detail = fmt.Sprintf("  从 %s 清理 %d 份预览缓存副本（释放 %s）。\n  仅清理已被新版本取代的自动快照和源文件已不存在的过期 /tmp 副本；\n  显式 `gtmux artifact add` 固定的快照与原始源文件一律不动。",
			tildeify(state.RootStorePath("artifacts")), st.ReclaimableFiles, humanBytes(st.ReclaimableBytes))
	}
	if !s.ask(title, detail) {
		return 0
	}
	res, err := artifact.Prune(now)
	if err != nil {
		msg := i18n.Tr("conversation preview prune: ", "会话文件预览缓存清理：") + err.Error()
		i18n.Sae("  ✗ "+msg, "  ✗ "+msg)
		s.recordErr(msg)
		return 0
	}
	i18n.Say(fmt.Sprintf("  ✓ pruned %d preview copies (%s freed)", res.Removed, humanBytes(res.Freed)),
		fmt.Sprintf("  ✓ 已清理 %d 份预览副本（释放 %s）", res.Removed, humanBytes(res.Freed)))
	return 1
}
