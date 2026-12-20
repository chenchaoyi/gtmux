// Package tmux is a thin wrapper around the tmux CLI: it resolves the binary
// once and exposes the small set of invocations gtmux needs (capture output,
// check exit status, split lines, display-message, run interactively).
package tmux

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// CommandTimeout bounds non-interactive tmux CLI invocations so a wedged tmux
// server cannot block HTTP handlers or radar ticks indefinitely.
var CommandTimeout = 5 * time.Second

// Bin is the resolved path to the tmux binary (may be "" if not found).
// tmux can be absent from PATH when invoked from a bare popup environment, so
// fall back to the common Homebrew locations.
var Bin = resolve()

func resolve() string {
	if p, err := exec.LookPath("tmux"); err == nil {
		return p
	}
	for _, p := range []string{"/opt/homebrew/bin/tmux", "/usr/local/bin/tmux"} {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
	}
	return ""
}

// command builds a tmux invocation that always speaks UTF-8. Without this, tmux
// run from an environment with no UTF-8 locale (notably a LaunchAgent — the
// serve/tunnel daemons inherit NO LANG/LC_*) substitutes every non-ASCII byte
// in pane titles / captures with "_". That mangles the ✳/braille agent glyphs
// `classifyAgent` keys off, so the radar silently reports ZERO agents (the
// "phone connected but empty" bug). `-u` forces UTF-8 OUTPUT (titles/captures);
// a UTF-8 LC_CTYPE fixes INPUT so `send-keys -l` of CJK text isn't garbled.
func command(args ...string) *exec.Cmd {
	c := exec.Command(Bin, append([]string{"-u"}, args...)...)
	c.Env = utf8Env()
	return c
}

func commandWithTimeout(args ...string) (*exec.Cmd, context.CancelFunc) {
	if CommandTimeout <= 0 {
		return command(args...), func() {}
	}
	ctx, cancel := context.WithTimeout(context.Background(), CommandTimeout)
	c := exec.CommandContext(ctx, Bin, append([]string{"-u"}, args...)...)
	c.Env = utf8Env()
	c.WaitDelay = 500 * time.Millisecond
	return c, cancel
}

// DefaultUTF8Locale is the platform's baseline UTF-8 locale for tmux input and
// new panes. Linux uses C.UTF-8 without requiring a generated en_US locale.
func DefaultUTF8Locale() string { return defaultUTF8Locale }

// utf8Env returns the parent environment, guaranteeing a UTF-8 LC_CTYPE when
// none of LC_ALL/LC_CTYPE/LANG already selects one.
func utf8Env() []string {
	env := os.Environ()
	for _, key := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		v := os.Getenv(key)
		if v == "" {
			continue
		}
		upper := strings.ToUpper(v)
		if strings.Contains(upper, "UTF-8") || strings.Contains(upper, "UTF8") {
			return env
		}
		// A non-UTF LC_ALL overrides both LC_CTYPE and LANG. Fix the effective
		// locale, not a lower-priority variable that libc will ignore.
		if key == "LC_ALL" {
			return append(env, "LC_ALL="+defaultUTF8Locale)
		}
		break
	}
	return append(env, "LC_CTYPE="+defaultUTF8Locale)
}

// Run runs tmux with args and returns trimmed stdout (stderr discarded).
func Run(args ...string) (string, error) {
	if Bin == "" {
		return "", exec.ErrNotFound
	}
	c, cancel := commandWithTimeout(args...)
	defer cancel()
	out, err := c.Output()
	return strings.TrimRight(string(out), "\n"), err
}

// runRaw is Run WITHOUT trimming trailing newlines — for capture-pane, where the
// pane's trailing blank rows must be preserved so a bottom-anchored cursor offset
// (pane_height-1-cursor_y) maps to the right line. Trimming them shifted the
// rendered cursor up by however many blank rows sat below the content.
func runRaw(args ...string) (string, error) {
	if Bin == "" {
		return "", exec.ErrNotFound
	}
	c, cancel := commandWithTimeout(args...)
	defer cancel()
	out, err := c.Output()
	return string(out), err
}

// OK runs tmux and reports whether it exited 0 (output ignored).
func OK(args ...string) bool {
	if Bin == "" {
		return false
	}
	c, cancel := commandWithTimeout(args...)
	defer cancel()
	return c.Run() == nil
}

// ServerUp reports whether a tmux server is running.
func ServerUp() bool { return Bin != "" && OK("has-session") }

// Lines runs tmux and returns stdout split into non-empty lines.
func Lines(args ...string) []string {
	out, err := Run(args...)
	if err != nil || out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// capture is the current-state `capture-pane` core used by machine readers. `color`
// adds `-e` (keep ANSI SGR); `scrollback` > 0 adds `-S -<n>` of scrollback margin;
// `keepBlanks` chooses runRaw (retain the pane's trailing blank rows — needed when a
// bottom-anchored cursor position is derived from the row count) over Run (trimmed, so
// frame-diffing stays stable). Read-only.
func capture(pane string, color bool, scrollback int, keepBlanks bool) string {
	args := []string{"capture-pane", "-p"}
	if color {
		args = append(args, "-e")
	}
	if scrollback > 0 {
		args = append(args, "-S", "-"+strconv.Itoa(scrollback))
	}
	args = append(args, "-t", pane)
	if scrollback > 0 {
		// Alternate applications have a current screen but no chronological
		// scrollback of their own. tmux -S can prepend frozen normal-screen
		// history to that frame. Select the range in the server's command queue,
		// not with a separate mode query that can race a screen transition.
		visible := []string{"capture-pane", "-p"}
		if color {
			visible = append(visible, "-e")
		}
		visible = append(visible, "-t", pane)
		args = []string{"if-shell", "-F", "-t", pane, "#{alternate_on}",
			captureCommand(visible), captureCommand(args)}
	}
	if keepBlanks {
		out, _ := runRaw(args...)
		return out
	}
	out, _ := Run(args...)
	return out
}

// captureCommand quotes tmux parser arguments, including arbitrary target names.
// It is a command string for if-shell -F, never a shell program.
func captureCommand(args []string) string {
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
	}
	return strings.Join(quoted, " ")
}

// CapturePane returns the visible (current-screen) content of a pane, read-only.
// Used to tell a working agent (its screen animates) from an idle one (static)
// when the agent sets no title spinner. "" on error. PLAIN text (no escapes) so
// frame-diffing stays stable (trimmed — no trailing blanks).
func CapturePane(pane string) string { return capture(pane, false, 0, false) }

// CapturePaneChecked is CapturePane for a caller that must not take an unreadable pane
// for a blank one: the error comes back instead of "".
func CapturePaneChecked(pane string) (string, error) {
	return Run("capture-pane", "-p", "-t", pane)
}

// CapturePaneColor returns the pane's screen + scrollback WITH ANSI SGR escapes
// (`-e`), so the mobile app can render history in color (MOBILE §4). `-S -2000`
// includes up to 2000 lines of the pane's real normal-screen scrollback, also while
// an alternate screen is active. This is a human history viewer, NOT current-state
// evidence: CaptureFull/FullColor keep their alternate-screen isolation. Payload/render cost
// is bounded, and the real depth is also capped by tmux history-limit. Trailing blank rows are kept so the
// bottom-anchored text cursor lands on the right line in the renderer. Read-only.
func CapturePaneColor(pane string) string {
	out, _ := runRaw("capture-pane", "-p", "-e", "-S", "-2000", "-t", pane)
	return out
}

// CaptureFull returns a pane's visible screen PLUS a bounded scrollback margin as
// PLAIN text (no ANSI escapes) — the delivery verifier reads it to locate the input
// box and find a landed message that may have scrolled just above the fold. `-S -200`
// bounds the scrollback (render/parse cost); no `-e`, so box-drawing/text parsing stays
// clean. Read-only.
func CaptureFull(pane string) string { return capture(pane, false, 200, true) }

// CaptureFullColor is the COLOR twin of CaptureFull (`-e`, so ANSI SGR escapes are
// kept), same `-S -200` bound. The draft detector reads it to tell a real user draft
// (normal brightness) from an agent's suggested-next-command GHOST text, which Claude
// Code renders faint (SGR 2) — invisible in the plain CaptureFull and thus misread as a
// stuck draft. Read-only.
func CaptureFullColor(pane string) string { return capture(pane, true, 200, true) }

// SendText types literal text into a pane (`send-keys -l`, so the text is never
// interpreted as tmux key names), optionally followed by Enter. This is a WRITE.
func SendText(pane, text string, enter bool) error {
	if text != "" {
		escaped := text
		if strings.HasSuffix(escaped, ";") {
			escaped = escaped[:len(escaped)-1] + `\;`
		}
		if _, err := Run("send-keys", "-t", pane, "-l", "--", escaped); err != nil {
			return err
		}
	}
	if enter {
		_, err := Run("send-keys", "-t", pane, "Enter")
		return err
	}
	return nil
}

// SendKey sends a single NAMED key (e.g. Enter, C-c, Escape, Tab, Up, Down) to a
// pane. Callers MUST validate `key` against an allowlist — it is a tmux key name.
func SendKey(pane, key string) error {
	_, err := Run("send-keys", "-t", pane, key)
	return err
}

// pasteSeq disambiguates concurrent paste buffers within one process.
var pasteSeq uint64

// Paste delivers text into a pane WITHOUT interpreting it as keys and WITHOUT an
// auto-Enter: it stages the bytes on a private tmux paste buffer (`load-buffer -`,
// byte-exact from stdin) then `paste-buffer -p -d` (bracketed, and deletes the
// buffer afterward). This is the delivery path for dispatched task text —
// `send-keys -l` of a long string mid-TUI errored "not in a mode" and was the
// vector for both the fragment and the swallowed-Enter failures. Submission
// (Enter) is a SEPARATE step (SendKey/SendText) so verification can sit between
// paste and submit and re-send Enter on its own. This is a WRITE.
//
// `-p` is what makes a MULTI-LINE payload land as one draft. Without it the bytes
// go raw, so every "\n" reaches the agent TUI as a bare Return and SUBMITS the line
// then and there: one instruction arrives as several messages (the tail ones
// "queued"), which is the shape the swallowed-Enter reports actually had. `-p` wraps
// the payload in bracketed-paste markers when — and only when — the application
// asked for them, so a TUI inserts the whole block into its input box and a bare
// shell is unaffected. Verified against a real Claude Code pane.
func Paste(pane, text string) error {
	if Bin == "" {
		return exec.ErrNotFound
	}
	buf := "gtmux-dispatch-" + strconv.Itoa(os.Getpid()) + "-" +
		strconv.FormatUint(atomic.AddUint64(&pasteSeq, 1), 10)
	load, cancel := commandWithTimeout("load-buffer", "-b", buf, "-")
	defer cancel()
	load.Stdin = strings.NewReader(text)
	if err := load.Run(); err != nil {
		return err
	}
	_, err := Run("paste-buffer", "-p", "-d", "-b", buf, "-t", pane)
	return err
}

// InMode reports whether a pane is in a tmux mode (copy-mode / view-mode — i.e. the
// user is scrolling the scrollback). While a pane is in a mode, keys are interpreted
// as mode navigation commands and NEVER reach the running program: `send-keys -l`,
// `paste-buffer`, and Enter are all silently swallowed. Callers that must guarantee
// input lands (dispatch delivery, `gtmux send`, POST /api/send) should ExitCopyMode
// first. Read-only.
func InMode(pane string) bool { return Display(pane, "#{pane_in_mode}") == "1" }

// ExitCopyMode drops a pane out of copy/view-mode (`send-keys -X cancel`) so that
// subsequent input actually reaches the program. It is a no-op (nil) when the pane
// is NOT in a mode — `-X cancel` errors "not in a mode" otherwise, so we gate on
// InMode. This is a WRITE.
func ExitCopyMode(pane string) error {
	if !InMode(pane) {
		return nil
	}
	_, err := Run("send-keys", "-t", pane, "-X", "cancel")
	return err
}

// Display returns `tmux display-message -p <fmt>` for the given (optional) target.
func Display(target, format string) string {
	args := []string{"display-message", "-p"}
	if target != "" {
		args = append(args, "-t", target)
	}
	args = append(args, format)
	out, _ := Run(args...)
	return out
}

// PaneGeneration identifies a tmux pane incarnation within its server and session.
func PaneGeneration(pane string) string {
	return strings.TrimSpace(Display(pane, "#{pid}:#{session_created}:#{pane_pid}"))
}

// InTmux reports whether we are running inside a tmux client.
func InTmux() bool { return os.Getenv("TMUX") != "" }

// RunInteractive runs a tmux subcommand inheriting stdio and returns its exit code.
func RunInteractive(args ...string) int {
	c := command(args...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		return 1
	}
	return 0
}

// Attended reports whether pane is the FOCUSED pane of an attached tmux client —
// the human is (very likely) looking at it right now. Focused = the pane is active
// in its window AND that window is active in its session AND the session has at
// least one attached client. Used by the HQ wake channel (hq-perception-v2): a
// completion under the user's eyes defers to the summary tick instead of knocking.
func Attended(pane string) bool {
	return attendedFrom(Lines("list-panes", "-a", "-F",
		"#{pane_id}\t#{pane_active}\t#{window_active}\t#{session_attached}"), pane)
}

// attendedFrom is the pure core of Attended (testable without tmux).
func attendedFrom(lines []string, pane string) bool {
	for _, ln := range lines {
		f := strings.Split(ln, "\t")
		if len(f) != 4 || f[0] != pane {
			continue
		}
		return f[1] == "1" && f[2] == "1" && f[3] != "0" && f[3] != ""
	}
	return false
}

// ── options (tabalert) ────────────────────────────────────────────────────────
//
// gtmux writes tmux OPTIONS in exactly one place: the terminal-tab attention marker.
// Everything else it does is read-only or goes through send-keys, so these helpers are
// deliberately narrow — a global getter/setter for the one title-format option, and
// per-session get/set/unset for the one user option the format interpolates.

// ShowGlobalOption returns a global option's value, "" when unset or on error. The value
// comes back quoted by tmux (`set-titles-string "#S — #W"`), so the quotes are stripped.
func ShowGlobalOption(name string) string {
	out, err := Run("show-options", "-gv", name)
	if err != nil {
		return ""
	}
	return strings.Trim(strings.TrimSpace(out), `"`)
}

// SetGlobalOption sets a global option. This is a WRITE to the user's tmux.
func SetGlobalOption(name, value string) error {
	_, err := Run("set-option", "-g", name, value)
	return err
}

// ShowSessionOption returns a session-scoped option's value ("" when unset).
func ShowSessionOption(session, name string) string {
	out, err := Run("show-options", "-t", session, "-qv", name)
	if err != nil {
		return ""
	}
	return strings.Trim(strings.TrimSpace(out), `"`)
}

// SetSessionOption sets a session-scoped option. This is a WRITE.
func SetSessionOption(session, name, value string) error {
	_, err := Run("set-option", "-t", session, name, value)
	return err
}

// UnsetSessionOption removes a session-scoped option. This is a WRITE.
func UnsetSessionOption(session, name string) error {
	_, err := Run("set-option", "-t", session, "-u", name)
	return err
}

// SessionNames lists every tmux session name (empty when no server is running).
func SessionNames() []string {
	out, err := Run("list-sessions", "-F", "#{session_name}")
	if err != nil {
		return nil
	}
	var names []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			names = append(names, l)
		}
	}
	return names
}

// PaneIDs is the set of pane ids tmux has, and whether that answer is KNOWN. A server
// that answered gives its panes; a tmux that says no server is running has none, and that
// is known too. Anything else (no tmux binary, a query that failed for another reason) is
// not known, and a caller must not read the empty set as "these panes are gone".
func PaneIDs() (ids map[string]bool, known bool) {
	if Bin == "" {
		return nil, false
	}
	out, err := Run("list-panes", "-a", "-F", "#{pane_id}")
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && NoServer(string(ee.Stderr)) {
			return map[string]bool{}, true
		}
		return nil, false
	}
	ids = map[string]bool{}
	for _, l := range strings.Split(out, "\n") {
		if id := strings.TrimSpace(l); id != "" {
			ids[id] = true
		}
	}
	return ids, true
}

// NoServer reports whether tmux's stderr says there is no server to ask: none running on
// the socket, or no socket at all.
func NoServer(stderr string) bool {
	return strings.Contains(stderr, "no server running") ||
		(strings.Contains(stderr, "error connecting to") && strings.Contains(stderr, "No such file or directory"))
}

// LivePaneIDs is the set of pane ids the running server currently has, across every
// session and window. Empty when tmux is down or the query fails — a caller reconciling
// state against it MUST read empty as "unknown", never as "no panes exist", or a
// transient failure reaps the whole fleet's records.
func LivePaneIDs() map[string]bool {
	live := map[string]bool{}
	if !ServerUp() {
		return live
	}
	for _, l := range Lines("list-panes", "-a", "-F", "#{pane_id}") {
		if id := strings.TrimSpace(l); id != "" {
			live[id] = true
		}
	}
	return live
}
