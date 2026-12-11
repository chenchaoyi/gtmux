// Package hqpane resolves the live HQ (supervisor) pane — the ONE rule every wake
// call site shares.
//
// The bug it fixes (hq-wake-reliability): both call sites compared tmux's
// `#{pane_current_path}` to `state.HQHome()` with a plain string ==. tmux reports the
// PHYSICAL path while HQHome() is built from $HOME, so a single symlink anywhere on
// the way — `~/.config` symlinked into a dotfiles repo is a common setup, and macOS
// aliases /tmp → /private/tmp — made every wake resolve "no HQ" and return silently.
// A `cd` inside the HQ pane did the same. Three criteria now answer the question, and
// a resolve is stamped so a caller can tell "there is no HQ" apart from "an HQ was here
// a minute ago and something is wrong" — the difference between dropping a wake and
// holding it.
package hqpane

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// HomeOption is the pane-level tmux user option `gtmux hq` stamps on the supervisor
// pane at spawn. Its VALUE is the HQ home the pane serves — not a bare "hq" flag —
// which keeps the criterion cwd-proof AND scoped: a tmux server shared by two gtmux
// installs (a different $HOME, a test) resolves each to its own supervisor, and never
// to the other's.
const HomeOption = "@gtmux_hq_home"

// paneFmt lists each pane with everything the criteria need: the stamped home, the
// live cwd, and the directory it started in.
const paneFmt = "#{pane_id}\t#{" + HomeOption + "}\t#{pane_current_path}\t#{pane_start_path}"

// seenStampPath records the last time an HQ pane actually resolved.
func seenStampPath() string { return state.WorkflowPath("hqwake", "last-seen-hq") }

// lister is the injectable pane source (real tmux in production, a fixture in tests).
var lister = func() []string { return tmux.Lines("list-panes", "-a", "-F", paneFmt) }

// stamper is the injectable write side, so a test can observe what resolution decided
// to make authoritative — the part that is dangerous to get wrong.
var stamper = Stamp

const seenStampInterval = 30 * time.Second

var (
	seenStampMu        sync.Mutex
	seenStampNow       = time.Now
	lastSeenPath       string
	lastSeenPane       string
	lastSeenAt         time.Time
	lastSeenModNs      int64
	perfSeenStampWrite atomic.Int64

	resolveScopeMu     sync.Mutex
	resolveScopeDepth  int
	resolveScopeCached bool
	resolveScopeHome   string
	resolveScopePane   string
)

// CacheScope opens a short-lived resolution scope (used by SlowTickEval) so
// multiple sensors in one tick share one tmux list-panes lookup instead of
// spawning tmux repeatedly. Direct callers and unit tests outside a scope
// always invoke lister fresh.
func CacheScope() func() {
	resolveScopeMu.Lock()
	resolveScopeDepth++
	resolveScopeMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			resolveScopeMu.Lock()
			resolveScopeDepth--
			if resolveScopeDepth <= 0 {
				resolveScopeDepth = 0
				resolveScopeCached = false
				resolveScopeHome = ""
				resolveScopePane = ""
			}
			resolveScopeMu.Unlock()
		})
	}
}

func invalidateResolveScope() {
	resolveScopeMu.Lock()
	resolveScopeCached = false
	resolveScopeHome = ""
	resolveScopePane = ""
	resolveScopeMu.Unlock()
}

// SetListerForTest overrides the pane lister during tests and returns a cleanup
// function that restores the previous lister and clears any cached resolution.
func SetListerForTest(fn func() []string) func() {
	if !testing.Testing() {
		return func() {}
	}
	prev := lister
	lister = fn
	invalidateResolveScope()
	return func() {
		lister = prev
		invalidateResolveScope()
	}
}

// Find returns the pane id of a live supervisor pane ("" when none).
func Find() string { return resolve() }

// FindOther returns a live supervisor pane that is NOT `about`, and reports whether
// `about` IS the supervisor. The two "" cases must not be confused: `self` means stay
// silent (gtmux never wakes HQ about HQ itself), while a plain "" means "no HQ
// resolved right now" — which a caller may answer by HOLDING the wake (SeenRecently).
func FindOther(about string) (pane string, self bool) {
	pane = resolve()
	if pane != "" && pane == about {
		return "", true
	}
	return pane, false
}

// resolve finds the supervisor pane. The STAMP outranks the path fallback
// (hq-home-quarantine): a worker session mistakenly parked in the HQ home matches the
// path criteria too, and first-line-wins used to let it STEAL the supervisor identity —
// wakes delivered to a worker, the real HQ silent. When any stamped pane exists, only
// the stamp answers.
//
// A path hit RE-STAMPS, but only when it is the sole one. The stamp used to be written
// in exactly one place — `gtmux hq` at spawn — and a pane option dies with its pane, so
// every HQ brought back by `restore` after a reboot ran unstamped, on the path fallback
// alone. Measured on this machine: four days, the identity lock silently disarmed the
// whole time. Re-stamping on a UNIQUE hit re-arms it before any ambiguity can arise;
// re-stamping an ambiguous one would do the opposite — freeze a first-line-wins guess
// into the authoritative answer, which is the accident the stamp exists to prevent.
func resolve() string {
	home := normalize(state.HQHome())
	resolveScopeMu.Lock()
	if resolveScopeDepth > 0 && resolveScopeCached && resolveScopeHome == home {
		pane := resolveScopePane
		resolveScopeMu.Unlock()
		return pane
	}
	resolveScopeMu.Unlock()

	pane := resolveUncached(home)

	resolveScopeMu.Lock()
	if resolveScopeDepth > 0 {
		resolveScopeCached = true
		resolveScopeHome = home
		resolveScopePane = pane
	}
	resolveScopeMu.Unlock()
	return pane
}

func resolveUncached(home string) string {
	lines := lister()
	for _, line := range lines {
		f := strings.SplitN(line, "\t", 4)
		if len(f) == 4 && normalize(f[1]) == home {
			stampSeen(f[0])
			return f[0]
		}
	}
	var byPath []string
	for _, line := range lines {
		f := strings.SplitN(line, "\t", 4)
		if len(f) != 4 || !isHQ(f, home) {
			continue
		}
		byPath = append(byPath, f[0])
	}
	if len(byPath) == 0 {
		return ""
	}
	if len(byPath) == 1 {
		stamper(byPath[0]) // unambiguous — record it so the next resolve needs no paths
	}
	stampSeen(byPath[0])
	return byPath[0]
}

// isHQ reports whether a pane record names the HQ home in ANY of its three fields:
// the stamp `gtmux hq` left (survives a `cd` — the strongest), its current path, or
// the path it started in (an HQ that has since `cd`'d away, on a pane predating the
// stamp). Each is compared symlink-normalized, which is the whole point: tmux reports
// physical paths and HQHome() is built from $HOME.
func isHQ(f []string, home string) bool {
	return normalize(f[1]) == home || normalize(f[2]) == home || normalize(f[3]) == home
}

// SameDir reports whether two paths name the same directory once symlinks are
// resolved — the comparison every HQ-home check must use (tmux reports physical
// paths; HQHome() is built from $HOME). Exported for the spawn quarantine and the
// radar's role assignment, so "is this the HQ home?" has exactly one spelling.
func SameDir(a, b string) bool {
	return a != "" && b != "" && normalize(a) == normalize(b)
}

// normalize resolves a path's symlinks so a logical and a physical spelling of the
// same directory compare equal. A path that cannot be resolved (it was deleted, or
// the process cannot stat it) falls back to its cleaned self — the rule may only ADD
// matches, never remove one.
func normalize(p string) string {
	if p == "" {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return filepath.Clean(r)
	}
	return filepath.Clean(p)
}

// stampSeen records that an HQ pane resolved just now, throttled to at most
// once per seenStampInterval when the target path, pane, and file mtime match.
func stampSeen(pane string) {
	path := seenStampPath()
	now := seenStampNow()

	seenStampMu.Lock()
	defer seenStampMu.Unlock()
	if lastSeenPath == path && lastSeenPane == pane && now.Sub(lastSeenAt) < seenStampInterval {
		if fi, err := os.Stat(path); err == nil && fi.ModTime().UnixNano() == lastSeenModNs {
			return
		}
	}
	if err := state.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	if err := state.WriteFile(path, nil, 0o644); err != nil {
		return
	}
	_ = os.Chtimes(path, now, now)
	perfSeenStampWrite.Add(1)
	lastSeenPath = path
	lastSeenPane = pane
	lastSeenAt = now
	if fi, err := os.Stat(path); err == nil {
		lastSeenModNs = fi.ModTime().UnixNano()
	} else {
		lastSeenModNs = 0
	}
}

// SeenWindow is how long after the last successful resolve a wake is still HELD
// (queued) rather than dropped when no HQ resolves. Long enough to cover an HQ pane
// restarting, a tmux server hiccup, or a resolution bug we have not found yet; short
// enough that a machine which simply stopped running an HQ queues nothing.
const SeenWindow = 2 * time.Hour

// SeenRecently reports whether an HQ pane resolved within SeenWindow. Callers use it
// to decide between HOLDING a wake for a later drain and dropping it: there is no
// point queueing wakes on a machine that runs no supervisor at all.
func SeenRecently() bool {
	fi, err := os.Stat(seenStampPath())
	return err == nil && time.Since(fi.ModTime()) < SeenWindow
}

// Stamp marks a pane as the supervisor for THIS home (`gtmux hq` at spawn), so
// resolution never has to reason about its paths again. Best-effort — the path
// criteria remain the fallback, and they are what a pane spawned before this shipped
// still resolves by.
func Stamp(pane string) {
	if pane == "" {
		return
	}
	_, _ = tmux.Run("set-option", "-p", "-t", pane, HomeOption, state.HQHome())
	invalidateResolveScope()
}

// unstamper is the injectable erase side of ClearStamps, for the same reason stamper
// is: a test must observe which panes lose the identity, never touch the live server.
var unstamper = Unstamp

// Unstamp removes this pane's supervisor stamp. Best-effort, like Stamp.
func Unstamp(pane string) {
	if pane == "" {
		return
	}
	_, _ = tmux.Run("set-option", "-p", "-t", pane, "-u", HomeOption)
	invalidateResolveScope()
}

// ClearStamps removes THIS home's stamp from every pane that carries it and returns
// them. It is what lets the user move the supervisor: `gtmux hq --pane` / `--here` /
// `--new-pane` name a new window, and the old one — typically a bare shell left where
// HQ used to run, still stamped, still winning every resolve — must stop answering.
// Only this home's stamps go; a second install sharing the tmux server keeps its own.
func ClearStamps() []string {
	home := normalize(state.HQHome())
	var cleared []string
	for _, line := range lister() {
		f := strings.SplitN(line, "\t", 4)
		if len(f) == 4 && f[1] != "" && normalize(f[1]) == home {
			unstamper(f[0])
			cleared = append(cleared, f[0])
		}
	}
	if len(cleared) > 0 {
		invalidateResolveScope()
	}
	return cleared
}

// SeenStampPath is where the last successful resolve is recorded. Exported so the
// hold-versus-drop decision is inspectable (and testable) from the wake call sites.
func SeenStampPath() string { return seenStampPath() }
