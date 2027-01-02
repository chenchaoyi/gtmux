// Package ghostty drives the Ghostty terminal on macOS via AppleScript:
// bringing the tab for a tmux session to the front, and spawning one tab per
// session. All control flows through `osascript`, so callers stay platform-free.
package ghostty

import (
	"os/exec"
	"strconv"
	"strings"
	"unicode"

	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// Driver adapts this package to internal/terminal.Terminal, so Ghostty is one of
// several selectable terminal backends. Methods delegate to the package funcs
// (kept so the native FocusTerminalTab path and internals stay put).
type Driver struct{}

func (Driver) Name() string                            { return "Ghostty" }
func (Driver) FocusTab(session string) (string, error) { return FocusTab(session) }
func (Driver) IsViewing(session string) bool           { return IsViewing(session) }
func (Driver) OpenWindow(command string) (string, error) {
	return OpenWindow(command)
}
func (Driver) SpawnTabs(sessions []string, dryRun bool) (string, error) {
	return SpawnTabs(sessions, dryRun)
}
func (Driver) TabOrder() []string { return TabOrder() }

// TabOrder returns the tmux session names of Ghostty's tabs in order (across
// windows), derived from each tab's title "#S — #W". nil if it can't be read.
func TabOrder() []string {
	order, _ := (Driver{}).ReadTabOrder()
	return order
}

// SessionsFromTitles maps newline-separated tab titles ("#S — #W") to their
// session names, in order, de-duplicated, dropping non-matching lines.
func SessionsFromTitles(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		i := strings.Index(t, " — ")
		if i < 0 {
			continue
		}
		name := StripDecoration(t[:i])
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// StripDecoration heuristically extracts a name from a title when no session
// identity is available. Both terminal bell alerts and gtmux tab-alert can add
// leading symbols. A real name can also start with symbols, so known-session
// matching must use TitleMatchesSession instead of this lossy extraction.
func StripDecoration(title string) string {
	return strings.TrimSpace(strings.TrimLeftFunc(title, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}))
}

// TitleMatchesSession preserves the complete known session name, including
// leading punctuation. Try it before skipping each possible decoration rune;
// stripping the whole prefix first would erase quotes belonging to the name.
// The session/window separator remains exactly space, em-dash, space.
func TitleMatchesSession(title, session string) bool {
	if session == "" {
		return false
	}
	for i, r := range title {
		candidate := title[i:]
		if literalSessionTitle(candidate, session) || strings.TrimSpace(candidate) == session {
			return true
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			break
		}
	}
	return false
}

func literalSessionTitle(title, session string) bool {
	return session != "" && (title == session || strings.HasPrefix(title, session+" — "))
}

// Prefer a literal name across all tabs before accepting decoration: "● work"
// may be a different real session rather than an alerted "work" tab. Return the
// raw record unchanged so AppleScript receives every original title byte.
func sessionTab(titles []tabTitle, session string) (tabTitle, bool) {
	for _, t := range titles {
		if literalSessionTitle(t.name, session) {
			return t, true
		}
	}
	for _, t := range titles {
		if TitleMatchesSession(t.name, session) {
			return t, true
		}
	}
	return tabTitle{}, false
}

// osascript strips only record terminators. A terminal's exact title may end in
// spaces: TrimSpace would corrupt the last enumerated title and make its later
// exact-title focus fail, while every preceding tab still works.
func osascript(script string) (string, error) {
	out, err := exec.Command("/usr/bin/osascript", "-e", script).Output()
	return scriptOutput(out), err
}

func scriptOutput(out []byte) string { return strings.TrimRight(string(out), "\r\n") }

// Quote escapes a string for use inside an AppleScript "..." literal.
func Quote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `"`, `\"`)
}

// ShellQuote single-quotes a string for the shell (handles spaces etc.).
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// FocusTab brings the Ghostty tab whose title is `session` (or starts with
// "session — ", per set-titles-string '#S — #W') to the front.
// Returns "ok", "notfound", or "" with a non-nil error on AppleScript failure.
func FocusTab(session string) (string, error) {
	return focusSession(session, func(script, arg string) (string, error) { return runFocusScript(script, arg) })
}

func runFocusScript(script string, args ...string) (string, error) {
	out, err := exec.Command("/usr/bin/osascript", append([]string{"-e", script, "--"}, args...)...).Output()
	return scriptOutput(out), err
}

func focusSession(session string, run func(string, string) (string, error)) (string, error) {
	if session == "" {
		return "notfound", nil
	}
	out, err := run(literalFocusScript, session)
	if err != nil {
		return "", err
	}
	if out == "ok" {
		return out, nil
	}
	// Preserve the Go decoration policy. A title can change between scripts,
	// so locate it again by its complete name, never by its former index.
	if t, ok := sessionTab(parseTabTitles(out), session); ok {
		return run(exactFocusScript, t.name)
	}
	return "notfound", nil
}

// AppleScript's default text equality can ignore case or marks. Compare
// code points and accept the same exact separator as literalSessionTitle.
// Ghostty requires a live reference for select tab, not a numeric index.
const literalFocusScript = `on run argv
  set targetText to item 1 of argv
  set wanted to (id of targetText) as list
  set prefixIDs to (id of (targetText & " — ")) as list
  tell application "Ghostty"
    set txt to ""
    set wi to 0
    repeat with w in windows
      set wi to wi + 1
      set ti to 0
      repeat with t in tabs of w
        set ti to ti + 1
        set tabName to name of t
        set codepoints to (id of tabName) as list
        if codepoints is wanted or codepoints starts with prefixIDs then
          select tab t
          activate window w
          activate
          return "ok"
        end if
        set txt to txt & wi & "\t" & ti & "\t" & tabName & linefeed
      end repeat
    end repeat
    return txt
  end tell
end run`

const exactFocusScript = `on run argv
  set wanted to (id of (item 1 of argv)) as list
  tell application "Ghostty"
    repeat with w in windows
      repeat with t in tabs of w
        set tabName to name of t
        if ((id of tabName) as list) is wanted then
          select tab t
          activate window w
          activate
          return "ok"
        end if
      end repeat
    end repeat
    return "notfound"
  end tell
end run`

type tabTitle struct {
	win, tab int
	name     string
}

func parseTabTitles(out string) []tabTitle {
	var rows []tabTitle
	for _, line := range strings.Split(out, "\n") {
		parts := strings.SplitN(strings.TrimRight(line, "\r"), "\t", 3)
		if len(parts) != 3 {
			continue
		}
		w, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
		t, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err1 != nil || err2 != nil {
			continue
		}
		rows = append(rows, tabTitle{win: w, tab: t, name: parts[2]})
	}
	return rows
}

// IsViewing reports whether you are already looking at this session's tab:
// the frontmost macOS app is Ghostty AND its front-window title (which tmux's
// set-titles-string keeps as '#S — #W') equals `session` or starts with
// "session — ". Used to suppress a notification you don't need. Best-effort:
// any AppleScript error returns false (don't suppress).
//
// System Events may report the process name lowercase ("ghostty"), so both are
// accepted. The separator must match set-titles-string exactly: space, em-dash,
// space.
func IsViewing(session string) bool {
	const script = `tell application "System Events"
  set frontProc to first application process whose frontmost is true
  set procName to name of frontProc
  set winTitle to ""
  try
    set winTitle to name of front window of frontProc
  end try
end tell
return procName & "
" & winTitle`
	out, err := osascript(script)
	if err != nil {
		return false
	}
	parts := strings.SplitN(out, "\n", 2)
	if len(parts) != 2 {
		return false
	}
	proc := strings.ToLower(strings.TrimSpace(parts[0]))
	title := strings.TrimSpace(parts[1])
	if proc != "ghostty" {
		return false
	}
	return TitleMatchesSession(title, session)
}

// FocusTerminalTab brings the tab titled `title` in the terminal app `app` to
// the front — the native-agent jump (DESIGN §7). Ghostty is fully supported
// (tab-title match); other terminals are best-effort (activate the app, since
// per-terminal tab scripting differs). Returns "ok"/"notfound" or "".
func FocusTerminalTab(app, title string) (string, error) {
	if app == "Ghostty" {
		return osascript(ghosttyTabScript(title))
	}
	return osascript(`tell application "` + Quote(app) + `" to activate`)
}

func ghosttyTabScript(title string) string {
	return `tell application "Ghostty"
  repeat with w in windows
    repeat with t in tabs of w
      if name of t is "` + Quote(title) + `" then
        select tab t
        activate window w
        activate
        return "ok"
      end if
    end repeat
  end repeat
  return "notfound"
end tell`
}

// windowScript builds the AppleScript to open a new Ghostty window running a
// shell command (the caller is responsible for shell-quoting within command).
func windowScript(command string) string {
	return `tell application "Ghostty"
  activate
  set cfg to new surface configuration
  set command of cfg to "` + Quote(command) + `"
  new window with configuration cfg
end tell`
}

// OpenWindow opens a new Ghostty window running command (e.g. the gtmux overview
// or the live agents watch). Returns osascript stdout and any error.
func OpenWindow(command string) (string, error) {
	return osascript(windowScript(command))
}

// SpawnTabs opens one Ghostty tab per session, each running
// `tmux attach -t <session>`. Returns the generated AppleScript and any error.
// dryRun returns the script without executing it.
func SpawnTabs(sessions []string, dryRun bool) (string, error) {
	var b strings.Builder
	b.WriteString("tell application \"Ghostty\"\n  activate\n")
	for _, s := range sessions {
		// `command` runs instead of a shell, so the tab closes on detach.
		// Absolute tmux path: Ghostty-spawned commands don't inherit shell PATH.
		// ShellQuote the name so session names with spaces attach correctly.
		cmd := tmux.Bin + " attach -t " + ShellQuote(s)
		b.WriteString("  set cfg to new surface configuration\n")
		b.WriteString("  set command of cfg to \"" + Quote(cmd) + "\"\n")
		b.WriteString("  if (count of windows) is 0 then\n")
		b.WriteString("    new window with configuration cfg\n")
		b.WriteString("  else\n")
		b.WriteString("    new tab in front window with configuration cfg\n")
		b.WriteString("  end if\n")
	}
	b.WriteString("end tell")
	script := b.String()
	if dryRun {
		return script, nil
	}
	_, err := osascript(script)
	return script, err
}
