package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/hostplatform"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/terminal"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// restoreLogf writes one line of restore's trace to the log store under component
// "restore". Unlike the rest of gtmux's tracing it is always on: restore runs rarely (at
// boot) but is exactly where post-reboot "my sessions came back wrong" bugs happen, and
// you can't rerun a boot to reproduce, so the trace has to already be there. It records
// every decision (the save picked, whether it had a layout, the resurrect outcome) and,
// critically, which conversation each pane was matched to and how (exact locator vs the
// CWD fallback, which can cross-wire sessions that share a dir). It had its own file,
// restore.log, until the store existed; `gtmux logs --component restore` reads it now.
func restoreLogf(event, format string, a ...any) {
	diag.For("restore").Info(event, fmt.Sprintf(format, a...))
}

// restoreTraceHint is where the full trace is read, for messages that point at it.
const restoreTraceHint = "gtmux logs --component restore --since 1d"

// execTmuxAttach replaces this process with `tmux attach -t <name>` (like bash exec).
func execTmuxAttach(name string) int {
	// Set the tab title NOW, before attaching, to match tmux's set-titles-string
	// ('#S — #W'). Why: when we reuse a tab that Ghostty RESTORED from a previous
	// run (macOS "reopen windows"), that tab carries the OLD session's title.
	// tmux does emit a fresh title on attach, but Ghostty re-applies the restored
	// title slightly later, clobbering it — and tmux caches what it "sent" so it
	// never re-emits (a plain `refresh-client` is a no-op). The tab ends up
	// labelled with a DIFFERENT session than the one running in it. Emitting the
	// OSC ourselves here — after restoration has settled, just before exec — wins
	// the race; tmux then keeps the title current as the active window changes.
	if isTTY() {
		title := name
		if t := tmux.Display(name, "#S — #W"); t != "" {
			title = t
		}
		fmt.Printf("\033]0;%s\007", title)
	}
	argv := []string{tmux.Bin, "attach", "-t", name}
	if err := syscall.Exec(tmux.Bin, argv, os.Environ()); err != nil {
		i18n.Sae("failed to attach", "接回失败")
		return 1
	}
	return 0 // unreachable
}

// ensureServer starts tmux (if down) and restores the last tmux-resurrect
// autosave. A throwaway detached session boots the server; once restored sessions
// appear it is dropped, else renamed to "main".
//
// We DRIVE tmux-resurrect explicitly (a direct subprocess, the server chosen by $TMUX,
// with a sane PATH; see driveResurrectRestore) rather than passively waiting for
// continuum's auto-restore hook —
// which is flaky and, for a large layout, slower than any fixed wait. The old
// code waited a fixed 10s; a real restore can take 30s+, so it gave up early,
// created a bare "main", and then continuum's next autosave overwrote the good
// save — losing every session. The guard below makes that unrecoverable case
// impossible: if a saved layout exists but didn't restore, we warn loudly and
// point at the save instead of pretending success.
func ensureServer() {
	if !ensureServerResult() {
		os.Exit(1)
	}
}

func ensureServerResult() bool {
	restoreLogf("restore.server", "ensureServer: begin serverUp=%v", tmux.ServerUp())
	if tmux.ServerUp() {
		// A server is already up. The classic post-reboot trap: a reopened
		// terminal tab (or anything) started an EMPTY server before `gtmux
		// restore` ran, so the boot+restore path below is skipped and the saved
		// layout never comes back. Recover it.
		recoverMissingSavedSessions()
		return true
	}
	// Fix a poisoned resurrect `last` BEFORE booting: starting the server triggers
	// continuum's auto-restore (@continuum-restore on), which reads `last`. If we
	// don't repair it first, both continuum and our own restore below would faithfully
	// restore an empty save. See sanitizeLast.
	sanitizeLast()
	boot := fmt.Sprintf("gtmux-boot-%d", os.Getpid())
	if !startBootServer(boot, restoreFromApp) {
		i18n.Sae("failed to start tmux", "启动 tmux 失败")
		return false
	}
	deferAutosaveForRestore(time.Now())

	save := resurrectLastSave()
	hadLayout := save != "" && saveHasLayout(save)
	script := resurrectRestoreScript()
	restoreLogf("restore.server", "ensureServer: boot=%s save=%q hadLayout=%v restoreScript=%q savedSessions=%v",
		boot, save, hadLayout, script, savedSessionNames(save))

	fmt.Print(renderRestoreSection(i18n.Tr("Workspace restore", "恢复工作区"), termWidth()))
	// A save that stopped updating (a disarmed continuum autosave) would otherwise
	// restore an ancient snapshot with no signal. Warn loudly before restoring it —
	// `w` is already localized, so pass it as both halves.
	if w := saveStalenessWarning(save, time.Now()); w != "" {
		i18n.Sae(w, w)
		restoreLogf("restore.server", "ensureServer: STALE-SAVE WARNING — %s", w)
	}
	// And always say WHICH moment is coming back. The 24h warning above is far too
	// coarse for the case that actually costs work: a save 37 minutes stale looks
	// perfectly healthy and still loses everything you did in those 37 minutes.
	if n := saveAgeNote(save, time.Now()); n != "" {
		i18n.Say(n, n)
		restoreLogf("restore.server", "ensureServer: %s", n)
	}

	if script != "" {
		i18n.Say("Restoring the workspace from your save… (tmux-resurrect)",
			"正在恢复存档工作区…（tmux-resurrect）")
		driveResurrectRestore(script, "") // direct subprocess w/ a sane PATH — NOT run-shell (see func doc)
		restored := waitForRestoredSessions(boot, 120*time.Second)
		restoreLogf("restore.server", "ensureServer: driven-restore restored=%v liveSessions=%v", restored, sessionNamesList())
		if restored {
			tmux.OK("kill-session", "-t", boot)
			// resurrect places the active window with `switch-client`, which does nothing
			// without an attached client — and we just restored headlessly. Replay it.
			restoreActiveSpots(save)
			afterRestore(save)
			fmt.Print(renderRestoreSection(i18n.Tr("Agent conversations", "接回 Agent 对话"), termWidth()))
			resumeAgents()
			return true
		}
	} else if hadLayout {
		// No tmux-resurrect script found, but a save exists — fall back to waiting
		// for continuum's auto-restore hook (best effort, longer than the old 10s).
		i18n.Say("tmux server not running. Waiting for continuum to restore the last save...",
			"tmux server 未运行，正在等待 continuum 恢复最近一次存档...")
		restored := waitForRestoredSessions(boot, 60*time.Second)
		restoreLogf("restore.server", "ensureServer: continuum-fallback restored=%v liveSessions=%v", restored, sessionNamesList())
		if restored {
			tmux.OK("kill-session", "-t", boot)
			afterRestore(save)
			fmt.Print(renderRestoreSection(i18n.Tr("Agent conversations", "接回 Agent 对话"), termWidth()))
			resumeAgents()
			return true
		}
	}

	// Nothing restored. If a real layout was saved, do NOT silently keep a bare
	// 'main' as if all is well — continuum would autosave it over the good save.
	// resurrect keeps timestamped saves, so the data is still there; tell the user.
	restoreLogf("restore.server", "ensureServer: NOTHING RESTORED (hadLayout=%v) → renaming boot to 'main'", hadLayout)
	tmux.OK("rename-session", "-t", boot, "main")
	if hadLayout {
		i18n.Sae("⚠ A saved layout exists but could not be restored. It was not overwritten. Save: "+save,
			"⚠ 存在存档但未能恢复，没有覆盖它。存档："+save)
		i18n.Sae("  Recover it before continuum autosaves: point .../resurrect/last at it and re-run, or restore manually.",
			"  请在 continuum 自动存档前恢复：把 .../resurrect/last 指向它后重试，或手动恢复。")
		return false
	}
	i18n.Say("No saved sessions found, so gtmux created a fresh session 'main'.",
		"没有找到存档，已新建 session 'main'。")
	return !hadLayout
}

// resurrectRestoreScript returns the tmux-resurrect restore.sh path ("" if not
// installed). driveResurrectRestore runs it with $TMUX naming the server, so its socket
// resolves without running it inside tmux.
func resurrectRestoreScript() string {
	home := state.Home()
	cands := []string{
		home + "/.tmux/plugins/tmux-resurrect/scripts/restore.sh",
		home + "/.config/tmux/plugins/tmux-resurrect/scripts/restore.sh",
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		cands = append(cands, xdg+"/tmux/plugins/tmux-resurrect/scripts/restore.sh")
	}
	for _, c := range cands {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c
		}
	}
	return ""
}

// driveResurrectRestore runs tmux-resurrect's restore.sh as a DIRECT subprocess —
// NOT via `tmux run-shell`. This is the fix for the recurring "Restore from the
// menu bar does nothing" bug:
//
// `run-shell` executes the script inside the tmux SERVER's process environment.
// After a reboot (or whenever the server was first started by a GUI/login launch),
// that environment usually has a minimal PATH with no Homebrew, so restore.sh's
// bare `tmux`/`tar`/`awk`/`sed` calls aren't found and it exits 127 — restoring
// NOTHING, silently. The same minimal PATH reaches us when gtmux itself is run by
// the menu-bar app. So we instead spawn restore.sh ourselves with a controlled
// env: $TMUX pointed at this server's socket (so resurrect's tmux_socket() targets
// the right server), and a PATH that starts with our resolved tmux binary's dir.
// restore.sh's output goes to the log store (component restore) for diagnosis.
func driveResurrectRestore(script, toolPath string) {
	socket := tmux.Display("", "#{socket_path}")
	pid := tmux.Display("", "#{pid}")
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", script)
	env := os.Environ()
	if socket != "" {
		env = append(env, "TMUX="+socket+","+pid+",0")
	}
	path := restorePATH()
	if toolPath != "" {
		path = toolPath + string(os.PathListSeparator) + path
	}
	env = append(env, "PATH="+path)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	restoreLogf("restore.resurrect", "driveResurrectRestore: script=%s exit=%v socket=%s\n--- restore.sh output ---\n%s--- end ---",
		script, err, socket, string(out))
}

// restorePATH builds a PATH robust enough for restore.sh even when gtmux was
// launched (e.g. by the menu-bar app) with a minimal PATH: our resolved tmux
// binary's dir first, then the standard Homebrew + system locations, then whatever
// we inherited — all de-duplicated.
func restorePATH() string {
	seen := map[string]bool{}
	var parts []string
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			parts = append(parts, p)
		}
	}
	if tmux.Bin != "" {
		add(filepath.Dir(tmux.Bin))
	}
	for _, p := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"} {
		add(p)
	}
	for _, p := range strings.Split(os.Getenv("PATH"), ":") {
		add(p)
	}
	return strings.Join(parts, ":")
}

// resurrectLastSave resolves the resurrect "last" save pointer ("" if none).
func resurrectLastSave() string {
	home := state.Home()
	cands := []string{}
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		cands = append(cands, xdg+"/tmux/resurrect/last")
	}
	cands = append(cands,
		home+"/.local/share/tmux/resurrect/last",
		home+"/.tmux/resurrect/last")
	for _, c := range cands {
		if _, err := os.Stat(c); err == nil { // follows the symlink
			return c
		}
	}
	return ""
}

// resurrectDir returns the tmux-resurrect data directory ("" if none exists),
// mirroring resurrectLastSave's candidate order.
func resurrectDir() string {
	home := state.Home()
	var cands []string
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		cands = append(cands, xdg+"/tmux/resurrect")
	}
	cands = append(cands,
		home+"/.local/share/tmux/resurrect",
		home+"/.tmux/resurrect")
	for _, c := range cands {
		if fi, err := os.Stat(c); err == nil && fi.IsDir() {
			return c
		}
	}
	return ""
}

// sanitizeLast guards against tmux-resurrect's "poisoned last" failure. resurrect's
// save_all repoints the `last` symlink to whatever it just dumped, checking only that
// the content CHANGED — never that it is non-empty. A save that races with the server
// losing its sessions (classically: jetsam killing them under memory pressure, since
// continuum runs the save in the background) writes a 0-byte file, and `last` ends up
// pointing at it. From then on every restore — continuum's auto-restore, gtmux's, a
// manual prefix+Ctrl-r — faithfully restores nothing.
//
// We run this BEFORE booting the server so the good pointer is in place for both
// continuum's auto-restore hook and our own restore. If `last` is missing or holds no
// layout, repoint it at the newest timestamped save that actually has one. Timestamped
// names (tmux_resurrect_YYYYMMDDTHHMMSS.txt) sort lexically by time, so a reverse sort
// puts the most recent first.
func sanitizeLast() {
	dir := resurrectDir()
	if dir == "" {
		return
	}
	last := filepath.Join(dir, "last")
	if saveHasLayout(last) { // os.Open follows the symlink; false if missing/empty
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var saves []string
	for _, e := range entries {
		if n := e.Name(); strings.HasPrefix(n, "tmux_resurrect_") && strings.HasSuffix(n, ".txt") {
			saves = append(saves, n)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(saves)))
	for _, n := range saves {
		if saveHasLayout(filepath.Join(dir, n)) {
			_ = os.Remove(last)
			if os.Symlink(n, last) == nil {
				i18n.Say("Repaired tmux-resurrect 'last' (it pointed at an empty save) → "+n,
					"已修复 tmux-resurrect 的 'last'（原先指向空存档） → "+n)
			}
			return
		}
	}
}

// saveHasLayout reports whether a resurrect save actually holds sessions (any
// window/pane lines) — i.e. losing it would lose real work.
func saveHasLayout(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if line := sc.Text(); strings.HasPrefix(line, "window\t") || strings.HasPrefix(line, "pane\t") {
			return true
		}
	}
	return false
}

// savedSessionNames returns the distinct session names recorded in a resurrect
// save (from its window/pane lines, where field 2 is the session name).
func savedSessionNames(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	seen := map[string]bool{}
	var out []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "window\t") && !strings.HasPrefix(line, "pane\t") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			continue
		}
		if name := fields[1]; name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// liveSessionNames is the set of session names in the running server.
func liveSessionNames() map[string]bool {
	m := map[string]bool{}
	for _, s := range tmux.Lines("list-sessions", "-F", "#{session_name}") {
		if n := strings.TrimSpace(s); n != "" {
			m[n] = true
		}
	}
	return m
}

// sessionNamesList is the running server's session names as a slice, for logging.
func sessionNamesList() []string {
	var out []string
	for _, s := range tmux.Lines("list-sessions", "-F", "#{session_name}") {
		if n := strings.TrimSpace(s); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// shouldRecover reports whether a running server is missing saved sessions that ought to
// be brought back.
//
// It used to require that ALL saved sessions be missing, which made the common case
// unrecoverable: after a reboot a terminal tab reopens and starts ONE of your sessions,
// so "some saved session is already live" was true, recovery was skipped, and every OTHER
// saved session stayed gone — permanently, since the next autosave then recorded their
// absence. That is how one particular session was lost on two consecutive days: it simply
// wasn't the one that happened to come back on its own.
//
// Recovering with sessions already live is safe: tmux-resurrect checks session_exists /
// window_exists and only creates what is missing, so driving it against a partially
// populated server fills the gaps instead of duplicating anything.
func shouldRecover(saved []string, live map[string]bool) bool {
	for _, s := range saved {
		if !live[s] {
			return true
		}
	}
	return false
}

// recoverMissingSavedSessions handles the post-reboot trap: a server is already
// up (so ensureServer's boot+restore is skipped) but the saved layout never came
// back. Drive tmux-resurrect when an eligible saved session is missing.
func recoverMissingSavedSessions() {
	save := resurrectLastSave()
	if save == "" || !saveHasLayout(save) {
		restoreLogf("restore.recover", "recover: skip (save=%q hasLayout=%v)", save, save != "" && saveHasLayout(save))
		return
	}
	saved := savedSessionNames(save)
	layout := loadSavedLayout(save)
	closed := restoreClosedForLayout(layout, tmux.Run)
	saved = slices.DeleteFunc(saved, func(name string) bool { return slices.Contains(closed.Names, name) })
	live := liveSessionNames()
	if !shouldRecover(saved, live) {
		restoreLogf("restore.recover", "recover: skip — every saved session is already live (saved=%v live=%v)", saved, sessionNamesList())
		return
	}
	restoreLogf("restore.recover", "recover: driving restore into running server (saved=%v, some missing)", saved)
	script := resurrectRestoreScript()
	if script == "" {
		i18n.Sae("⚠ This tmux server is missing your saved sessions, but tmux-resurrect isn't installed to restore them. Save: "+save,
			"⚠ 当前 tmux server 缺少你的存档 session，但未装 tmux-resurrect 无法恢复。存档："+save)
		return
	}
	fmt.Print(renderRestoreSection(i18n.Tr("Workspace restore", "恢复工作区"), termWidth()))
	i18n.Say("A tmux server is running but your saved sessions are missing. Restoring them from the last save...",
		"检测到 tmux server 在跑但缺少你的存档 session，正在用最近一次存档恢复...")
	// Same as the reboot path: say which moment is coming back (see saveAgeNote).
	if n := saveAgeNote(save, time.Now()); n != "" {
		i18n.Say(n, n)
		restoreLogf("restore.recover", "recover: %s", n)
	}
	restoreSource, toolPath := save, ""
	restoring := saved
	if len(closed.Names) != 0 {
		dir, err := stageClosedRestore(script, layout, closed)
		if err != nil {
			restoreLogf("restore.recover", "could not prepare the selected saved sessions: %v", err)
			i18n.Sae("Could not prepare the selected saved sessions. The archive is unchanged.",
				"无法准备选定的存档会话，原存档仍保留。")
			return
		}
		defer os.RemoveAll(dir)
		latest := loadSavedLayout(resurrectLastSave())
		latestClosed := restoreClosedForLayout(latest, tmux.Run)
		if latest.SavePath != save || !slices.Equal(layout.Digest, latest.Digest) ||
			!layout.Ref.Equal(latest.Ref) || latestClosed.Server != closed.Server || !slices.Equal(closed.Names, latestClosed.Names) {
			i18n.Sae("The saved sessions changed during preparation. Preview restore again.",
				"准备期间存档会话发生变化，请重新查看恢复预览。")
			return
		}
		restoreSource, toolPath = filepath.Join(dir, "last"), dir
		// Pre-existing sessions cannot count as evidence that this restore worked.
		restoring = slices.DeleteFunc(slices.Clone(saved), func(name string) bool { return live[name] })
	}
	deferAutosaveForRestore(time.Now())
	driveResurrectRestore(script, toolPath)
	if waitForSavedSessions(restoring, 120*time.Second) {
		if toolPath != "" {
			server, err := tmux.Run("display-message", "-p", restoreServerFormat)
			if err != nil || server != closed.Server {
				i18n.Sae("The tmux server changed during restore. Preview restore again.",
					"恢复期间 tmux 服务发生变化，请重新查看恢复预览。")
				return
			}
		}
		restoreActiveSpots(restoreSource) // switch-client is a no-op without a client
		afterRestore(restoreSource)
		fmt.Print(renderRestoreSection(i18n.Tr("Agent conversations", "接回 Agent 对话"), termWidth()))
		resumeAgents()
	} else {
		i18n.Sae("⚠ Restore did not complete in time. Your save is intact at "+save,
			"⚠ 恢复未在限定时间内完成，你的存档完好："+save)
	}
}

// waitForSavedSessions polls until at least one of the saved sessions appears
// live and the live-session count settles, or timeout.
func waitForSavedSessions(saved []string, timeout time.Duration) bool {
	want := map[string]bool{}
	for _, s := range saved {
		want[s] = true
	}
	deadline := time.Now().Add(timeout)
	prev, stable := -1, 0
	for time.Now().Before(deadline) {
		live := liveSessionNames()
		n := 0
		for s := range live {
			if want[s] {
				n++
			}
		}
		if n > 0 && n == prev {
			if stable++; stable >= 2 {
				return true
			}
		} else {
			stable = 0
		}
		prev = n
		time.Sleep(700 * time.Millisecond)
	}
	return prev > 0
}

// waitForRestoredSessions polls until at least one non-boot session exists AND
// the count has settled (resurrect creates sessions incrementally over many
// seconds), or timeout. Returns whether any real session came back.
func waitForRestoredSessions(boot string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	prev, stable := -1, 0
	for time.Now().Before(deadline) {
		n := 0
		for _, s := range tmux.Lines("list-sessions", "-F", "#{session_name}") {
			if s != boot {
				n++
			}
		}
		if n > 0 && n == prev {
			if stable++; stable >= 2 { // unchanged across 2 polls → restore finished
				return true
			}
		} else {
			stable = 0
		}
		prev = n
		time.Sleep(700 * time.Millisecond)
	}
	return prev > 0
}

// unattached returns session names with no client attached.
// Attached flag comes FIRST so the (possibly space-containing) name is the rest.
func unattached() []string {
	var out []string
	for _, line := range tmux.Lines("list-sessions", "-F", "#{session_attached} #{session_name}") {
		if att, name, ok := splitAttached(line); ok && att == "0" {
			out = append(out, name)
		}
	}
	return out
}

// splitAttached parses an "<attached> <session name>" line, where the name may
// contain spaces. Returns attached flag, name, ok.
// keepUnattached returns the sessions from `list` that are still in `unattached`
// (preserving order) — the last-moment guard against opening a duplicate tab for a
// session that gained a client since the list was built. Pure; unit-tested.
func keepUnattached(list []string, unattached map[string]bool) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		if unattached[s] {
			out = append(out, s)
		}
	}
	return out
}

func splitAttached(line string) (att, name string, ok bool) {
	i := strings.IndexByte(line, ' ')
	if i < 0 {
		return "", "", false
	}
	return line[:i], line[i+1:], true
}

// restoreSessions opens one host-terminal tab or workspace per session and
// attaches them all.
func restoreSessions(list []string, dryRun bool) int {
	if !hostplatform.Current().DesktopFocus {
		return headlessRestore(list, dryRun)
	}
	if len(list) == 0 {
		return 0
	}
	// Open a NEW tab for EVERY unattached session. We deliberately do NOT reuse
	// the current tab for the first session: that old optimization made the
	// (alphabetically) first session depend on a fragile `tmux attach` exec in
	// the current process — if that wasn't a real reusable terminal the first
	// session was silently orphaned (the recurring "session N didn't come back"
	// bug, always hitting the alphabetically-first session). A spare launcher
	// tab is a fine price for never dropping a session.
	term := terminal.Active()
	tn := term.Name()
	if !dryRun {
		// Re-check attachment RIGHT BEFORE spawning. Between building `list` (early in
		// cmdRestore, before the slow ensureServer restore) and now, a session may have
		// gained a client — classically a terminal tab macOS reopened after a reboot
		// that re-ran its `tmux attach` and beat us to it. Opening a second tab then
		// double-attaches one session (the "two identical terminals" bug). Drop any
		// that are attached now.
		live := map[string]bool{}
		for _, s := range unattached() {
			live[s] = true
		}
		list = keepUnattached(list, live)
		if len(list) == 0 {
			i18n.Say("Every session already has a tab attached, so there is nothing to open.",
				"每个 session 都已有 tab 连接，无需新开。")
			return 0
		}
	}
	script, err := term.SpawnTabs(list, dryRun)
	if dryRun {
		i18n.Say(fmt.Sprintf("[dry-run] would open %d %s tab(s) for: %s", len(list), tn, strings.Join(list, " ")),
			fmt.Sprintf("[dry-run] 将为以下 session 各开一个 %s tab：%s", tn, strings.Join(list, " ")))
		i18n.Say("[dry-run] Terminal plan:", "[dry-run] 终端执行计划：")
		fmt.Println(script)
		return 0
	}
	diag.For("restore").Act("act.restore", diag.Caller(), strings.Join(list, ","), diag.Outcome(err),
		"opened a terminal tab for each detached session", "tabs", len(list), "terminal", tn, "error", err)
	if err != nil {
		i18n.Sae("AppleScript failed. Needs "+tn+" and Automation permission",
			"AppleScript 执行失败：需要 "+tn+" 及自动化权限")
		i18n.Sae("(System Settings → Privacy & Security → Automation → allow controlling "+tn+").",
			"（系统设置 → 隐私与安全性 → 自动化 → 允许控制 "+tn+"）。")
		i18n.Sae("Fallback: run 'gtmux restore --one' in each tab",
			"退路：在每个 tab 里手动运行 gtmux restore --one")
		return 1
	}
	fmt.Println()
	fmt.Print(renderRestoreSection(i18n.Tr("Done", "完成"), termWidth()))
	i18n.Say(fmt.Sprintf("  ✓ Terminal: opened tabs for %d session(s).", len(list)),
		fmt.Sprintf("  ✓ 终端：已为 %d 个会话打开标签页。", len(list)))
	return 0
}

// cmdRestore implements `gtmux restore [--one|--pick|<name>|--dry-run]`.
// restoreFromApp records that this invocation came from an application (the menu-bar
// app), which is what decides whether the boot server needs an identity of its own.
var restoreFromApp bool

func cmdRestore(args []string) int {
	if len(args) > 0 && args[0] == "--record-closed" {
		recordClosedRestoreSession(args[1:])
		return 0
	}
	if len(args) == 1 && strings.HasPrefix(args[0], "--run-job=") {
		return runRemoteRestoreJob(strings.TrimPrefix(args[0], "--run-job="))
	}
	for _, a := range args {
		if a == "-h" || a == "--help" {
			commandHelp("restore")
			return 0
		}
	}
	mode, target, dryRun := "all", "", false
	planOnly, asJSON, pendingOnly := false, false, false
	restoreFromApp = false // reset per invocation
	restoreResumeFlag = "" // reset per invocation (the flag below overrides config)
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--one":
			mode = "one"
		case a == "--pick" || a == "-p":
			mode = "pick"
		case a == "--all":
			mode = "all"
		case a == "--dry-run":
			dryRun = true
		case a == "--pending":
			pendingOnly = true
		case a == "--plan":
			planOnly = true
		case a == "--json":
			asJSON = true
		case a == fromAppFlag:
			// The caller is an APPLICATION, so the tmux server must not inherit its
			// name — see startBootServer. Only the caller can know this.
			restoreFromApp = true
		case a == "--resume-agents":
			if i+1 >= len(args) {
				i18n.Sae("gtmux restore: --resume-agents requires auto, type, or off", "gtmux restore: --resume-agents 需要指定 auto、type 或 off")
				return 2
			}
			i++
			norm, ok := normalizeResumeFlag(args[i])
			if !ok {
				i18n.Sae("gtmux restore: invalid --resume-agents '"+args[i]+"' (use auto|type|off)", "gtmux restore: 无效的 --resume-agents '"+args[i]+"'（可选：auto | type | off）")
				return 2
			}
			restoreResumeFlag = norm
		case strings.HasPrefix(a, "--resume-agents="):
			val := strings.TrimPrefix(a, "--resume-agents=")
			norm, ok := normalizeResumeFlag(val)
			if !ok {
				i18n.Sae("gtmux restore: invalid --resume-agents '"+val+"' (use auto|type|off)", "gtmux restore: 无效的 --resume-agents '"+val+"'（可选：auto | type | off）")
				return 2
			}
			restoreResumeFlag = norm
		case a == "-h" || a == "--help":
			commandHelp("restore")
			return 0
		case strings.HasPrefix(a, "-"):
			i18n.Sae("gtmux restore: unknown option '"+a+"'", "gtmux restore: 未知选项 '"+a+"'")
			return 2
		default:
			if target != "" {
				i18n.Sae("gtmux restore: unexpected extra argument '"+a+"'", "gtmux restore: 多余的参数 '"+a+"'")
				return 2
			}
			target = a
		}
	}
	if pendingOnly && !planOnly && !asJSON {
		i18n.Sae("gtmux restore: --pending requires --plan or --json", "gtmux restore：--pending 需与 --plan 或 --json 一起使用")
		return 1
	}
	if !planOnly && !asJSON && tmux.Bin == "" {
		i18n.Sae("tmux not installed (brew install tmux)", "未安装 tmux（brew install tmux）")
		return 1
	}
	if pendingOnly {
		plan, err := buildPendingRestorePlan()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if asJSON {
			b, _ := json.Marshal(plan)
			fmt.Println(string(b))
		} else {
			printRestorePlan(plan, true)
		}
		return 0
	}
	if planOnly || asJSON {
		if asJSON {
			printRestorePlanJSON()
		} else {
			printRestorePlan(buildRestorePlan(), true)
		}
		return 0
	}
	if dryRun {
		restoreResumeFlag = "off" // never touch panes on a dry run
	}

	if tmux.InTmux() && !restoreFromApp {
		i18n.Sae("Already inside tmux. Run this in a fresh tab.", "已在 tmux 内，请在新 tab 里运行。")
		return 1
	}

	// ONE restore at a time, whoever asks. A restore opens the whole working set, so two
	// in parallel open it twice — and the way a person triggers a second one is precisely
	// the way slow actions invite: clicking again because nothing visibly happened. The
	// kernel lease lives here rather than in the menu bar because the second trigger can come
	// from a terminal, the phone, or a click that raced the first.
	//
	// A plan/dry run is exempt: it opens nothing, and refusing to SHOW the plan while a
	// restore runs would be the guard getting in the way of the answer.
	var execution *state.Lease
	if !dryRun {
		var err error
		execution, err = restoreExecutionLease()
		if err != nil {
			i18n.Sae("Restore is busy or its lock is unavailable; no new restore was started.", "已有恢复正在进行，或无法取得恢复锁；未启动新的恢复。")
			return 1
		}
		defer execution.Close()
	}

	if target != "" {
		ensureServer()
		return execTmuxAttach(target)
	}

	if mode == "one" {
		ensureServer()
		if u := unattached(); len(u) > 0 {
			return execTmuxAttach(u[0])
		}
		i18n.Say("Every session already has a client attached:", "所有 session 都已有人连接：")
		fmt.Print(mustRun("list-sessions"))
		i18n.Say("To mirror one anyway:  tmux attach -t <name>", "如需镜像查看：  tmux attach -t <名字>")
		return 0
	}

	if mode == "pick" {
		ensureServer()
		return restorePick(dryRun)
	}

	// Preview what's about to come back BEFORE touching tmux (read-only) — the user
	// sees a compact inventory of the sessions and agents restore can bring back; it
	// doubles as the review checklist afterward. Skipped when nothing is saved.
	if plan := buildRestorePlanFromLayout(loadResumeLayout(resurrectLastSave())); len(plan.Sessions) > 0 {
		printRestorePlan(plan, false)
	}

	// default: one terminal tab per unattached session, in the recorded tab
	// order (so your arrangement is preserved across restore, not tmux's
	// alphabetical list-sessions order).
	ensureServer()
	sessions := orderByTabOrder(unattached(), state.LoadTabOrder())
	if len(sessions) == 0 {
		i18n.Say("Every session already has a client attached, so there is nothing to do:",
			"所有 session 都已有人连接，无需操作：")
		fmt.Print(mustRun("list-sessions"))
		i18n.Say("Tip: pick one to mirror with:  gtmux restore --pick",
			"提示：如需镜像查看可用：  gtmux restore --pick")
		return 0
	}
	return restoreSessions(sessions, dryRun)
}

// restorePick lists sessions and lets the user choose which to restore.
func restorePick(dryRun bool) int {
	type sess struct {
		name     string
		attached bool
	}
	var all []sess
	for _, line := range tmux.Lines("list-sessions", "-F", "#{session_attached} #{session_name}") {
		if att, name, ok := splitAttached(line); ok {
			all = append(all, sess{name, att != "0"})
		}
	}
	if len(all) == 0 {
		i18n.Sae("No tmux sessions found", "没有任何 tmux session")
		return 1
	}
	i18n.Say("Restorable tmux sessions:", "可接回的 tmux session：")
	for i, s := range all {
		st := i18n.Tr("detached", "待接回")
		if s.attached {
			st = i18n.Tr("attached", "已连接")
		}
		wins, _ := tmux.Run("list-windows", "-t", s.name, "-F", "#W")
		wins = strings.ReplaceAll(wins, "\n", ",")
		fmt.Printf("  %2d) %-24s [%s]  windows: %s\n", i+1, s.name, st, wins)
	}
	fmt.Print(i18n.Tr("Pick (numbers, space-separated; Enter = all detached; q = cancel) > ",
		"选择（编号，空格分隔；回车=全部待接回；q=取消）> "))

	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	sel := strings.TrimSpace(line)

	var chosen []string
	switch sel {
	case "q", "Q":
		i18n.Say("Cancelled", "已取消")
		return 0
	case "", "a", "all":
		for _, s := range all {
			if !s.attached {
				chosen = append(chosen, s.name)
			}
		}
	default:
		for _, tok := range strings.Fields(strings.ReplaceAll(sel, ",", " ")) {
			n, err := strconv.Atoi(tok)
			if err != nil {
				i18n.Sae("Invalid choice: "+tok, "无效选择："+tok)
				return 1
			}
			if n < 1 || n > len(all) {
				i18n.Sae("Out of range: "+tok, "超出范围："+tok)
				return 1
			}
			chosen = append(chosen, all[n-1].name)
		}
	}
	if len(chosen) == 0 {
		i18n.Say("Nothing to restore, every session is attached", "没有待接回的 session（都已连接）")
		return 0
	}
	return restoreSessions(chosen, dryRun)
}

// mustRun returns tmux output (for display lists); empty on error.
func mustRun(args ...string) string {
	out, _ := tmux.Run(args...)
	if out != "" {
		out += "\n"
	}
	return out
}
