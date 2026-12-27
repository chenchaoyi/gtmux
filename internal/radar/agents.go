// Package radar is the pane-data kernel: it polls tmux (and the native-session
// store) and assembles the live coding-agent radar — the `gtmux agents --json`
// rows, the per-agent digest, and the usage report. It depends ONLY on leaf
// packages (tmux, dispatch, prompt, resume, state, native, transcript, i18n,
// limits, resource, usage); it never imports the command layer (internal/app)
// or the supervisor (internal/hq), so those may depend on it without a cycle.
package radar

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/chenchaoyi/gtmux/assets"
	"github.com/chenchaoyi/gtmux/internal/agentclient"
	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/ansi"
	"github.com/chenchaoyi/gtmux/internal/conversation"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/dsh"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/launchhost"
	"github.com/chenchaoyi/gtmux/internal/native"
	"github.com/chenchaoyi/gtmux/internal/prompt"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/sessionpolicy"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

// paneCapture is the visible tmux frame. Tests replace it to replay Codex's
// idle warning repaint without depending on a live tmux server.
var paneCapture = tmux.CapturePane

var loadLiveResume = resume.LoadLive

type resumeLookup struct {
	rec resume.Record
	ok  bool
}

type frontendLookup struct {
	fe resume.CodexFrontend
	ok bool
}

type boundResumeKey struct {
	loc   string
	agent string
}

// gatherResumeCache memoizes per-pane live-resume and Codex frontend lookups
// for a single gatherAgentsScoped pass so one radar poll never re-verifies the
// same pane across status, idle-since, completion, and HQ title resolution.
type gatherResumeCache struct {
	live     map[string]resumeLookup
	bound    map[boundResumeKey]resumeLookup
	frontend map[string]frontendLookup
}

func newGatherResumeCache() *gatherResumeCache {
	return &gatherResumeCache{
		live:     map[string]resumeLookup{},
		bound:    map[boundResumeKey]resumeLookup{},
		frontend: map[string]frontendLookup{},
	}
}

func (c *gatherResumeCache) loadLive(loc string) (resume.Record, bool) {
	if c == nil {
		return loadLiveResume(loc)
	}
	if v, ok := c.live[loc]; ok {
		return v.rec, v.ok
	}
	rec, ok := loadLiveResume(loc)
	c.live[loc] = resumeLookup{rec: rec, ok: ok}
	return rec, ok
}

func (c *gatherResumeCache) boundResumePane(paneID, loc, agent string) (resume.Record, bool) {
	if c == nil {
		return boundResumeForPane(paneID, loc, agent)
	}
	k := boundResumeKey{loc: loc, agent: agent}
	if v, ok := c.bound[k]; ok {
		return v.rec, v.ok
	}
	rec, ok := boundResumeForPaneWith(paneID, loc, agent, c.loadLive)
	c.bound[k] = resumeLookup{rec: rec, ok: ok}
	return rec, ok
}

func (c *gatherResumeCache) codexFrontend(pane string) (resume.CodexFrontend, bool) {
	if c == nil {
		return foreignCodexFrontend(pane)
	}
	if v, ok := c.frontend[pane]; ok {
		return v.fe, v.ok
	}
	fe, ok := foreignCodexFrontend(pane)
	c.frontend[pane] = frontendLookup{fe: fe, ok: ok}
	return fe, ok
}

func (c *gatherResumeCache) codexCwdMatches(pane string, r resume.Record, cwd string) bool {
	if c == nil || r.Frontend == "" {
		return resume.CodexCwdMatches(pane, r, cwd)
	}
	f, ok := c.codexFrontend(pane)
	return ok && f.Instance == r.Frontend && f.SessionID == r.SessionID &&
		resume.CodexCwdMatches(pane, resume.Record{Cwd: f.Cwd}, cwd)
}

func (c *gatherResumeCache) invalidateLive() {
	if c == nil {
		return
	}
	clear(c.live)
	clear(c.bound)
}

// boundResume ignores a location's record after the foreground agent changes.
// Such a record remains useful for restore history, but its transcript cannot
// describe the new agent's state, digest, completion time, or native identity.
func boundResume(loc, agent string) (resume.Record, bool) {
	return boundResumeForPaneWith("", loc, agent, loadLiveResume)
}

func boundResumeForPane(paneID, loc, agent string) (resume.Record, bool) {
	return boundResumeForPaneWith(paneID, loc, agent, loadLiveResume)
}

var (
	boundResumeForPaneLookup = agentclient.ForPane
	boundResumePaneIDLookup  = func(loc string) string { return tmux.Display(loc, "#{pane_id}") }
)

func boundResumeForPaneWith(paneID, loc, agent string, loadLive func(string) (resume.Record, bool)) (resume.Record, bool) {
	if key := agents.KeyForLabel(agent); key != "" {
		if manifest, ok := agents.For(key); ok && len(manifest.TerminalClients) > 0 {
			if paneID == "" {
				paneID = boundResumePaneIDLookup(loc)
			}
			if a, ok := boundResumeForPaneLookup(paneID); ok && a.Agent == key {
				return resume.Record{Agent: a.Agent, SessionID: a.SessionID, HomeID: a.HomeID, Cwd: a.Cwd, TerminalClient: a.Client}, true
			}
			return resume.Record{}, false
		}
	}
	rec, ok := loadLive(loc)
	if !ok || rec.SessionID == "" || rec.Agent == "codex" && rec.HomeID != "" && rec.HomeID != transcript.CodexHomeID() {
		return resume.Record{}, false
	}
	if key := agents.KeyForLabel(agent); key != "" && rec.Agent != key {
		return resume.Record{}, false
	}
	return rec, true
}

// StuckDispatchKind reports why a TRACKED dispatch pane is stuck BEFORE running a turn —
// "startup" (an agent startup/permission gate, per-agent) or "draft" (its goal pasted
// but left unsubmitted in the composer) — or "" when it isn't. Pure read of a single
// capture; the caller decides what to do with it.
//
// TWO conditions, not one. Tracked is the obvious half (a human mid-compose in a normal
// pane is never flagged). The other half is the ledger: BEFORE RUNNING is a claim about
// the dispatch, and a dispatch whose goal has LANDED is past it by definition — the
// agent accepted the paste, so it is neither at a launch gate nor holding that goal
// unsent. Without this the guard kept re-deciding the question for panes that had been
// working for hours, and a worker that rendered a gate phrase into its own scrollback
// (its own diff of this repo's gate table, 2026-08-09) knocked HQ 36 times overnight.
func StuckDispatchKind(paneID, agent string) string {
	t, ok := dispatch.TaskForPane(paneID)
	return stuckDispatchKindForTask(paneID, agent, t, ok)
}

func stuckDispatchKindForTask(paneID, agent string, t dispatch.Task, ok bool) string {
	if !ok || !t.Undelivered() {
		return "" // not tracked, or its goal already landed — skip the captures entirely
	}
	if t.StaleUndelivered(time.Now().Unix()) {
		// A fortnight-old undelivered dispatch has outlived the pane numbering it is
		// keyed to. It is still a true ledger fact; it is no longer evidence about
		// whoever holds that number today. See dispatch.StaleUndelivered.
		return ""
	}
	return classifyStuck(tmux.CaptureFullColor(paneID), agent, true)
}

func usesScreenApprovalWait(agent string) bool {
	switch agents.KeyForLabel(agent) {
	case "codex", "agy", "kiro":
		return true
	default:
		return false
	}
}

// ScreenWaitKind detects a live numbered approval menu on screen for agents whose
// permission/choice prompts emit no dedicated waiting hook (Antigravity, Kiro, or an
// ownerless Codex PermissionRequest). WaitingOptions rejects prose lists and answered
// menus above a ready composer; no other screen text is promoted to a user wait.
func ScreenWaitKind(paneID, agent string) string {
	if !usesScreenApprovalWait(agent) {
		return ""
	}
	return screenWaitKind(agent, paneCapture(paneID))
}

func screenWaitKind(agent, frame string) string {
	if usesScreenApprovalWait(agent) && prompt.ActionableWaitingOptions(frame) != nil {
		return "permission"
	}
	return ""
}

// PaneHasScreenAsk reports whether a live pane belongs to a screen-approval agent
// currently displaying an active approval menu, bridging the window before the slow
// tick persists waiting/<pane>.
func PaneHasScreenAsk(paneID string) bool {
	for _, p := range GatherPaneAgents(paneID) {
		if p.PaneID == paneID && p.Status == "waiting" && ScreenWaitKind(paneID, p.Agent) != "" {
			return true
		}
	}
	return false
}

// screenDerivedWaitCleared reports whether a screen-derived waiting marker
// ("startup", "draft", or "permission" on screen-approval-only agents like agy/kiro)
// is contradicted by the pane's current screen capture.
//
// `stuckDispatchSweep` persists waiting/<pane> = "startup" or "draft" for a tracked
// dispatch blocked before its first turn, and "permission" for agents without a
// PermissionRequest hook. Once the user accepts the startup trust gate or clears the
// draft, an idle pre-turn pane emits no hook to clear that marker — without screen
// reconciliation it stays stuck as red `waiting` ("Needs your reply") for the full
// waitStaleGrace window (15 minutes).
func screenDerivedWaitCleared(agent, markerKind, colorCap, plainCap string) bool {
	if plainCap == "" && colorCap != "" {
		plainCap = ansi.Strip(colorCap)
	}
	// Never clear while a live actionable approval/choice menu is still visible.
	if prompt.ActionableWaitingOptions(plainCap) != nil {
		return false
	}
	switch markerKind {
	case "startup":
		// Fail safe when the capture is unreadable/empty.
		if strings.TrimSpace(plainCap) == "" {
			return false
		}
		return !prompt.IsStartupGate(colorCap, agent)
	case "draft":
		if strings.TrimSpace(colorCap) == "" {
			return false
		}
		if prompt.IsStartupGate(colorCap, agent) {
			return false
		}
		draft, structured := dispatch.DraftOfColored(colorCap)
		return structured && strings.TrimSpace(draft) == ""
	case "permission":
		key := agents.KeyForLabel(agent)
		return key == "agy" || key == "kiro"
	default:
		return false
	}
}

// classifyStuck is the pure decision behind StuckDispatchKind: given a pane's COLOR
// capture, the agent name, and whether this is a tracked dispatch that has NOT yet had
// its goal land, return "startup" / "draft" / "". Separated from the tmux reads so the
// gate/draft classification is unit-testable.
//
// It reads the COLOR capture for BOTH checks. A plain capture can't tell a real
// unsubmitted draft from CC's faint suggested-next-command ghost text, so DraftOfColored
// drops the faint (SGR 2) ghost before reading the box (else a false-positive `draft`) —
// and IsStartupGate drops it for the same reason, on the same frame.
func classifyStuck(colorCap, agent string, preTurn bool) string {
	if !preTurn {
		return ""
	}
	if prompt.IsStartupGate(colorCap, agent) {
		return "startup"
	}
	// A REOPENED-SESSION menu (Claude's "Resume from summary / Resume full session" and
	// its kin) is chrome the agent painted, not text a person typed — and it must not
	// fall through to the draft branch, which would read the painted menu as an
	// unsubmitted draft and report the pane stuck holding a goal it never received.
	//
	// It answers "" rather than "startup" on purpose. A picker is deliberately NOT a
	// block (see prompt.startupPickers): the original false-positive this whole area
	// exists to prevent was a reopened session sitting at its resume menu for hours
	// reading as needs-you. Calling it "startup" here would knock HQ for exactly that
	// again, in a new costume.
	if prompt.IsStartupPicker(colorCap, agent) {
		return ""
	}
	if draft, structured := dispatch.DraftOfColored(colorCap); structured && strings.TrimSpace(draft) != "" {
		return "draft"
	}
	return ""
}

// Claude Code's foreground process reports its command as its version (e.g.
// "2.1.177"), which is how we identify a Claude pane that is actively working
// (its title is "<spinner> <task>" then, with no "Claude Code" text).
var claudeVersionRe = regexp.MustCompile(`^\d+\.\d+\.\d+`)

// agentProfile identifies a coding agent and (optionally) its idle marker.
// Working state is detected generically from a braille-spinner title glyph
// (most agent TUIs animate one), so profiles mainly map command/name → label.
type agentProfile struct {
	Name      string   `json:"name"`                // display label, e.g. "Claude Code"
	Commands  []string `json:"commands"`            // pane_current_command matches
	IdleGlyph string   `json:"idleGlyph,omitempty"` // leading rune meaning idle (e.g. "✳")
	// Icon is an optional identity image the menu-bar app renders in the avatar
	// (DESIGN §6). It's a hint the app resolves: a ".app" path → that app's real
	// icon, or an image file path. A profile without one still gets an icon from
	// IconFor when the binary carries a built-in PNG for that agent
	// (assets/agent-icons, used only to identify the agent; sources in its
	// SOURCES.md). Empty everywhere → the app's neutral monogram.
	Icon string `json:"icon,omitempty"`
}

// Built-in profiles. Extend or override via ~/.config/gtmux/agents.json
// (a JSON array of {name, commands, idleGlyph, icon}); user entries take
// precedence. Where a vendor ships a desktop app, the default icon points at it, so
// the avatar shows that installed app's own icon; the others fall back to the PNG
// the binary carries in assets/agent-icons, which IconFor materializes on disk
// (identification only; sources in assets/agent-icons/SOURCES.md).
// builtinProfiles is derived from the agent registry (the single source of
// truth); it maps each registry Profile to the radar's agentProfile shape.
var builtinProfiles = func() []agentProfile {
	ps := agents.Profiles()
	out := make([]agentProfile, len(ps))
	for i, p := range ps {
		out[i] = agentProfile{Name: p.Label, Commands: p.Commands, IdleGlyph: p.IdleGlyph, Icon: p.Icon}
	}
	return out
}()

type profileCacheEntry struct {
	path     string
	exists   bool
	size     int64
	modNs    int64
	profiles []agentProfile
}

type builtinIconCacheEntry struct {
	path  string
	size  int64
	modNs int64
}

type gitInfoCacheEntry struct {
	project   string
	branch    string
	hasRepo   bool
	headPath  string
	headSize  int64
	headModNs int64
	checkedAt time.Time
}

const (
	radarMetaCacheCap   = 256
	gitNegCacheDuration = 5 * time.Second
)

var (
	profileCacheMu     sync.RWMutex
	profileCacheVal    profileCacheEntry
	profileCacheLoaded bool

	builtinIconMu    sync.RWMutex
	builtinIconCache = map[string]builtinIconCacheEntry{}

	gitInfoMu    sync.RWMutex
	gitInfoCache = map[string]gitInfoCacheEntry{}

	perfProfileReads atomic.Int64
	perfIconReads    atomic.Int64
	perfGitReads     atomic.Int64
)

func LoadProfiles() []agentProfile {
	path := state.Home() + "/.config/gtmux/agents.json"
	fi, statErr := os.Stat(path)
	exists := statErr == nil
	var size, modNs int64
	if exists {
		size, modNs = fi.Size(), fi.ModTime().UnixNano()
	}
	profileCacheMu.RLock()
	if profileCacheLoaded && profileCacheVal.path == path &&
		profileCacheVal.exists == exists &&
		profileCacheVal.size == size &&
		profileCacheVal.modNs == modNs {
		out := profileCacheVal.profiles
		profileCacheMu.RUnlock()
		return out
	}
	profileCacheMu.RUnlock()

	profiles := builtinProfiles
	if exists {
		perfProfileReads.Add(1)
		if b, err := os.ReadFile(path); err == nil {
			var user []agentProfile
			if json.Unmarshal(b, &user) == nil && len(user) > 0 {
				profiles = append(user, profiles...) // user entries win
			}
		}
	}
	profileCacheMu.Lock()
	profileCacheVal = profileCacheEntry{
		path:     path,
		exists:   exists,
		size:     size,
		modNs:    modNs,
		profiles: profiles,
	}
	profileCacheLoaded = true
	profileCacheMu.Unlock()
	return profiles
}

// FileMtime returns a file's modtime in unix seconds, 0 if it doesn't exist.
func FileMtime(path string) int64 {
	if fi, err := os.Stat(path); err == nil {
		return fi.ModTime().Unix()
	}
	return 0
}

// IconFor returns the icon hint for the agent named name (first matching profile,
// so user overrides win). When a profile has no icon path but the binary ships a
// committed built-in icon for that agent, the committed PNG is materialized on disk and
// its PATH returned. "" only when there is no icon of any kind.
//
// The hint is always a PATH a reader can open, and that is the point. It used to be an
// opaque `builtin:<key>` token, which every surface had to be taught: the phone and the web
// only need a NON-EMPTY hint (they fetch the bytes from `/api/icon`), so they worked — but
// the menu-bar app resolves the hint by opening it as a file, so `builtin:codex` fell
// through to the neutral monogram and Codex had no icon on that surface at all. Handing out
// a real path costs one small write and teaches nobody anything.
func IconFor(name string, profiles []agentProfile) string {
	for i := range profiles {
		if profiles[i].Name == name {
			if profiles[i].Icon != "" {
				return profiles[i].Icon
			}
			break
		}
	}
	return BuiltinIconPath(agents.KeyForLabel(name))
}

// iconHint is IconFor without the write: the same path, with a built-in icon's cached copy
// left as it is. The pane browser's read uses it, since that read writes nothing. A copy
// not yet on disk, or an older build's, is put right by the radar's next read (serve's
// event loop, and the menu-bar app's own `agents --json` poll); meanwhile the phone and
// the web are unaffected, as they fetch the bytes from /api/icon by agent, and the menu
// bar falls back to its monogram for that one poll.
func iconHint(name string, profiles []agentProfile) string {
	for i := range profiles {
		if profiles[i].Name == name {
			if profiles[i].Icon != "" {
				return profiles[i].Icon
			}
			break
		}
	}
	key := agents.KeyForLabel(name)
	if assets.AgentIcon(key) == nil {
		return ""
	}
	return builtinIconCachePath(key)
}

// builtinIconCachePath is where BuiltinIconPath keeps the committed icon for key.
func builtinIconCachePath(key string) string {
	return filepath.Join(state.CacheDir(), "agent-icons", key+".png")
}

// BuiltinIconPath materializes the committed icon for an agent key under the state dir and
// returns its path, or "" when the binary ships no icon for that key.
//
// Written once and refreshed only when the bytes differ, so the common call (every radar
// row, every poll) is one stat: a plain re-write on every poll would churn the disk and
// break the file out from under a reader mid-read. The refresh matters because `gtmux
// update` can ship a new icon, and a stale cached PNG would outlive it.
func BuiltinIconPath(key string) string {
	b := assets.AgentIcon(key)
	if b == nil {
		return ""
	}
	p := builtinIconCachePath(key)
	if info, err := os.Lstat(p); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0077 == 0 {
		builtinIconMu.RLock()
		cached, ok := builtinIconCache[key]
		builtinIconMu.RUnlock()
		if ok && cached.path == p && cached.size == info.Size() && cached.modNs == info.ModTime().UnixNano() {
			return p
		}
		perfIconReads.Add(1)
		if cur, err := os.ReadFile(p); err == nil && bytes.Equal(cur, b) {
			builtinIconMu.Lock()
			if len(builtinIconCache) >= radarMetaCacheCap {
				builtinIconCache = map[string]builtinIconCacheEntry{}
			}
			builtinIconCache[key] = builtinIconCacheEntry{path: p, size: info.Size(), modNs: info.ModTime().UnixNano()}
			builtinIconMu.Unlock()
			return p
		}
	}
	dir := filepath.Dir(p)
	if state.MkdirAll(dir, state.PrivateDir) != nil {
		return ""
	}
	if state.WritePrivateFile(p, b) != nil {
		return ""
	}
	if info, err := os.Lstat(p); err == nil && info.Mode().IsRegular() {
		builtinIconMu.Lock()
		if len(builtinIconCache) >= radarMetaCacheCap {
			builtinIconCache = map[string]builtinIconCacheEntry{}
		}
		builtinIconCache[key] = builtinIconCacheEntry{path: p, size: info.Size(), modNs: info.ModTime().UnixNano()}
		builtinIconMu.Unlock()
	}
	return p
}

type Pane struct {
	PaneID   string
	session  string
	window   string // window index
	pane     string // pane index
	Loc      string // session:window.pane
	Agent    string // display name, "" if unknown type
	Task     string // tmux: pane title without status glyph; native: saved agent session title when available
	Status   string // "working" | "waiting" | "idle" | "running"; "" for a watched plain pane
	Activity bool
	Latest   bool // the most-recently-finished pane (claude-notify last-finished)
	// terminal generalization (DESIGN §7)
	source               string // "tmux" | "native"
	cwd                  string // the pane's working dir (drives project/branch + supervisor detection)
	role                 string // "supervisor" when this is the hq (中控) session, else ""
	project              string
	branch               string // git branch of the pane's cwd (radar++), "" if not a repo
	terminal             string
	client               string // compatibility creation metadata; never current owner
	homeID               string
	launchHost           *launchhost.Display
	currentClient        string
	canReadConversation  bool
	observedConversation *resume.ConversationObservation
	Follow               *sessionpolicy.Settings
	tab                  string
	activityAt           int64  // epoch seconds of last activity (relative time)
	Since                int64  // epoch seconds the current state began (for a duration)
	SinceUncertain       bool   // explicit unknown clock; do not borrow window activity
	icon                 string // identity icon hint (.app path or image path); "" = monogram
	// input-lock modifier: the pane is in tmux copy/view-mode (the user is scrolling
	// the scrollback), so typed input — manual OR gtmux send/spawn — is swallowed as
	// mode-nav until it exits. Surfaces flag which pane is input-locked. tmux rows only.
	inMode bool
	// detached: no terminal client is attached to this pane's SESSION, so no window
	// on screen shows it. See the agentJSON field of the same name.
	detached bool
	pid      int // tmux: the pane's root process, for per-agent resource figures
	// native (source=="native") only: the agent session id (adopt key) + whether
	// the agent can be resumed into tmux (so surfaces can hide Adopt otherwise).
	sessionID string
	adoptable bool
	// errored-idle modifier: this idle session ended on an API/tool error.
	Errored   bool
	ErrorText string
	// background-running modifier: this idle session's turn ended with background
	// work (a run_in_background shell, …) still in flight — "paused waiting for
	// background work", not truly done. count + a short label.
	Bg        bool
	BgCount   int
	EndReason string // interrupted | error; retained for the independent alert poller
	// Confirmed gates completion alerts. An idle state inferred only from
	// screen/CPU quiet is displayable, but must not be presented as a finished turn.
	Confirmed     bool
	CompletionID  string // lifecycle generation, never inferred from display activity
	CompletedAt   int64  // Unix nanoseconds of that lifecycle boundary
	Instance      string // notification identity, independent of the pane's display title
	BgText        string
	BgItems       []state.BackgroundItem
	QueuedPrompts []string
	// usage-watch modifier: this session breached (or projects into) a usage
	// layer — content of the usagewarn marker, e.g. "ctx 86%". Amber, like bg.
	usageWarn string
	// watched (tiered-pane-control): this row is a PLAIN pane the user opted onto the
	// radar via `gtmux watch`. It is NOT an agent — it carries no agent status
	// (waiting/working/idle), just "a pane you asked to keep an eye on". Never
	// auto-added; dropped when its pane closes.
	Watched bool
	// Human-side cross-surface review/unread state (session-review-flag).
	NeedsReview  bool
	ReviewSource string
	ReviewAt     int64
}

// Role exposes the pane's role ("supervisor" for HQ, else "") to callers outside
// the package (e.g. serve threading it into the fleet snapshot for role-gating).
func (p Pane) Role() string { return p.role }

// NativeSessionID is a native row's agent session id ("" for a tmux row): the identity of
// a row that has no pane.
func (p Pane) NativeSessionID() string {
	if p.source == "native" {
		return p.sessionID
	}
	return ""
}

// agentJSON is the stable shape emitted by `gtmux agents --json` and served by
// `GET /api/agents`: the one structured source for scripts, the menu-bar app, the phone
// and the web (no screen-scraping).
type agentJSON struct {
	PaneID   string `json:"pane_id"` // %N — jump target: gtmux focus <pane_id>
	Session  string `json:"session"`
	Window   string `json:"window"`
	Pane     string `json:"pane"`
	Loc      string `json:"loc"`
	Agent    string `json:"agent"`
	Status   string `json:"status"` // working | waiting | idle | running; "" for a watched plain pane
	Task     string `json:"task"`
	Latest   bool   `json:"latest"`
	Activity bool   `json:"activity"`
	// terminal generalization (DESIGN §7): tmux agents carry session/window/pane;
	// native agents (run directly in a terminal) carry project/terminal/tab.
	Source string `json:"source"` // "tmux" | "native"
	// Role marks special sessions; the only value today is "supervisor" — the hq
	// (中控) session. A pane carrying the `gtmux hq` stamp for this home is the sole
	// holder; a cwd in the hq home counts only when no pane is stamped (legacy homes;
	// see applyRolePrecedence). Additive + omitempty: absent for normal agents.
	Role                 string                          `json:"role,omitempty"`
	Project              string                          `json:"project,omitempty"`  // repo root basename (tmux: cwd; native: cwd)
	Branch               string                          `json:"branch,omitempty"`   // git branch of the pane's cwd (radar++)
	Terminal             string                          `json:"terminal,omitempty"` // native: terminal app
	Follow               *sessionpolicy.Settings         `json:"follow,omitempty"`
	HomeID               string                          `json:"home_id,omitempty"`
	CreationClient       string                          `json:"creation_client,omitempty"`
	LaunchHost           *launchhost.Display             `json:"launch_host,omitempty"`
	CurrentClient        string                          `json:"current_client,omitempty"`
	CanReadConversation  bool                            `json:"can_read_conversation,omitempty"`
	ObservedConversation *resume.ConversationObservation `json:"observed_conversation,omitempty"`
	Client               string                          `json:"client,omitempty"` // native Codex: chatgpt_desktop | terminal
	Tab                  string                          `json:"tab,omitempty"`    // native: terminal tab title (jump key)
	ActivityAt           int64                           `json:"activity_at,omitempty"`
	Since                int64                           `json:"since,omitempty"` // epoch the current state began (duration)
	SinceUncertain       bool                            `json:"since_uncertain,omitempty"`
	Icon                 string                          `json:"icon,omitempty"` // identity icon hint (.app/image path)
	// native rows only: the agent session id (the `gtmux adopt <id>` key) + whether
	// it can be adopted into tmux (resumable). Absent/false for tmux rows.
	SessionID string `json:"session_id,omitempty"`
	Adoptable bool   `json:"adoptable,omitempty"`
	// errored-idle modifier: an idle session whose LAST transcript message was an
	// API/tool error (it ended on a failure, not a clean finish). Surfaces mark it
	// with an amber ⚠ (NOT red — red is `waiting`). Absent/false = finished normally.
	Error     bool   `json:"error,omitempty"`
	ErrorText string `json:"error_text,omitempty"` // short summary for the row
	// background-running modifier: an idle session whose turn ended with background
	// work still in flight (Claude's Stop-payload background_tasks). Surfaces mark it
	// with an amber ⧗ (NOT red). Absent/false = truly finished. bg_count = how many.
	Bg      bool                   `json:"bg,omitempty"`
	BgCount int                    `json:"bg_count,omitempty"`
	BgText  string                 `json:"bg_text,omitempty"` // short label (e.g. the shell command)
	BgItems []state.BackgroundItem `json:"bg_items,omitempty"`
	// queued_prompts: user messages queued inside the agent's TUI while the current turn
	// runs (e.g. Antigravity's `▸ ... (alt+m to send immediately)` banner), not yet in transcript.
	QueuedPrompts []string `json:"queued_prompts,omitempty"`
	// usage-watch modifier (usage-watch change): a breached/projected usage layer,
	// e.g. "ctx 86%" / "burn→5M in ~12m". Amber modifier, never a status.
	UsageWarn string `json:"usage_warn,omitempty"`
	// detached modifier: NO terminal client is attached to this pane's session, so
	// there is no window on screen showing it. Surfaces mark such a row, because
	// clicking it cannot "bring a tab forward" — there is no tab. (`gtmux focus` opens
	// one instead of doing nothing, but the user deserves to know before they click.)
	// Absent/false = a client is attached, the ordinary case.
	//
	// This is measured from the CLIENT COUNT, not from how the session was started: a
	// `--headless` spawn opens no tab, but nothing stops someone attaching it later, and
	// one on this fleet was (`restart-feed`, `⌁` in its name, attached=1, jumps fine).
	Detached bool `json:"detached,omitempty"`
	// input-lock modifier: the pane is in tmux copy/view-mode, so typed input is
	// swallowed until it exits. `gtmux send`/`spawn` auto-exit before delivering;
	// this flag lets surfaces show WHICH pane is input-locked. Absent = not in a mode.
	InMode bool `json:"in_mode,omitempty"`
	// watched (tiered-pane-control): this row is a user-promoted PLAIN pane, not a
	// coding agent — it carries no agent status. Surfaces render it as a distinct
	// watched row. Additive + omitempty: absent for agent rows.
	Watched bool `json:"watched,omitempty"`
	// Human-side cross-surface review/unread state (session-review-flag).
	NeedsReview  bool   `json:"needs_review,omitempty"`
	ReviewSource string `json:"review_source,omitempty"`
	ReviewAt     int64  `json:"review_at,omitempty"`
}

// isSpinnerGlyph reports whether r is a frame of an animated "working" spinner an agent
// TUI puts at the front of its title.
//
// The ALPHABET IS NOT STABLE — Claude Code animated braille through 2.1.227 and switched
// to half-circles in 2.1.228, which is how "◐ api-service feature dev" started
// appearing as a task name in the radar. Adding a range here is the narrow half of the
// fix; leadingDecoration is the half that survives the NEXT alphabet.
func isSpinnerGlyph(r rune) bool {
	switch {
	case r >= 0x2800 && r <= 0x28FF: // ⠁⠂⠄… braille — most TUIs, Claude Code ≤2.1.227
		return true
	case r >= 0x25D0 && r <= 0x25D3: // ◐◑◒◓ half-circles — Claude Code ≥2.1.228
		return true
	}
	return false
}

// leadingDecoration reports whether a title begins with a standalone symbol followed by a
// space — a spinner frame or a status mark, never part of what the agent is doing.
//
// This is the general rule, and the point of it is that it needs no list: an alphabet
// gtmux has never seen still cannot leak into the task text. isSpinnerGlyph carries the
// SEMANTICS (this pane is working) and has to enumerate; this carries the DISPLAY and
// does not.
func leadingDecoration(rs []rune) bool {
	return len(rs) > 1 && rs[1] == ' ' && unicode.IsSymbol(rs[0])
}

// cmdIsLiveAgent reports whether the foreground command is a live agent process
// and its display name. Claude Code's foreground command is its version string.
func cmdIsLiveAgent(cmd string, profiles []agentProfile) (name string, live bool) {
	for _, p := range profiles {
		for _, c := range p.Commands {
			if cmd == c {
				return p.Name, true
			}
		}
	}
	if claudeVersionRe.MatchString(cmd) {
		return "Claude Code", true
	}
	return "", false
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// IsShellCommand reports whether a command name is a known shell (login shells show
// up as "-bash" etc.).
func IsShellCommand(name string) bool {
	switch strings.TrimPrefix(name, "-") {
	case "bash", "zsh", "fish", "sh", "dash", "tcsh", "ksh":
		return true
	}
	return false
}

// classifyAgent decides whether a pane runs a LIVE coding agent, which one, and
// its status. A pane counts ONLY if the agent process is actually running (its
// foreground command is the agent) OR its title is animating a braille spinner
// (active work, e.g. a tool subprocess). A leftover agent title on a pane that
// has returned to a plain shell — e.g. resurrect-restored with the agent not
// relaunched, or the agent simply exited — does NOT count. That stale-title case
// was the false positive (a "✳ Claude Code" title over a bash prompt). A spinner
// over a shell is classified here as working and settled by GatherAgents, which
// keeps it only if the pane's process tree shows an agent beneath the shell.
func classifyAgent(title, cmd string, profiles []agentProfile) (isAgent bool, agent, status, task string) {
	t := strings.TrimSpace(title)
	rs := []rune(t)

	name, live := cmdIsLiveAgent(cmd, profiles)
	spinner := len(rs) > 0 && isSpinnerGlyph(rs[0])
	idle := false
	staleOtherAgentIdle := false
	if len(rs) > 0 && !spinner {
		if rs[0] == 0x2733 { // ✳ → idle/ready (Claude Code's marker)
			if !live || agents.KeyForLabel(name) == "claude" {
				idle = true
			} else {
				staleOtherAgentIdle = true
			}
		} else {
			for _, p := range profiles {
				if p.IdleGlyph != "" && strings.HasPrefix(t, p.IdleGlyph) {
					if !live || p.Name == name {
						idle = true
					} else {
						staleOtherAgentIdle = true
					}
					break
				}
			}
		}
	}

	titleName := ""
	for i := range profiles {
		if strings.Contains(t, profiles[i].Name) {
			titleName = profiles[i].Name
			break
		}
	}

	switch {
	case spinner: // actively working — count regardless of foreground command
		status = "working"
		agent = firstNonEmpty(name, titleName, i18n.Tr("agent", "agent"))
	case live: // agent process is alive (idle at its prompt, or just running)
		if idle {
			status = "idle"
		} else {
			status = "running"
		}
		agent = firstNonEmpty(name, titleName, i18n.Tr("agent", "agent"))
	default: // plain shell with a leftover agent title → not actually running
		return false, "", "", ""
	}

	if staleOtherAgentIdle || (live && titleName != "" && titleName != name) {
		task = ""
	} else {
		task = t
		if (spinner || idle || leadingDecoration(rs)) && len(rs) > 1 {
			task = strings.TrimSpace(string(rs[1:]))
		}
		if isAgentPlaceholderTitle(task, agent) { // title is just the placeholder name/command, not a real task
			task = ""
		}
	}
	return true, agent, status, task
}

func isAgentPlaceholderTitle(task, agent string) bool {
	if task == "" {
		return false
	}
	if task == agent {
		return true
	}
	if agents.KeyForLabel(agent) == "agy" {
		switch strings.ToLower(strings.TrimSpace(task)) {
		case "agy", "antigravity", "antigravity-cli":
			return true
		}
	}
	return false
}

// procInfo is one process row: its parent pid, cumulative CPU seconds, and full
// command line (argv).
type procInfo struct {
	ppid    int
	cpu     float64 // cumulative CPU seconds (for the hook-free working signal)
	rssKB   int     // resident memory, for the digest's per-agent figure
	pcpu    float64 // ps's %CPU, likewise
	command string
}

// parseProcLine reads one `ps -o pid=,ppid=,cputime=,rss=,%cpu=,command=` line. cputime,
// rss and %cpu have no internal spaces, so the command is the remainder. A number that
// will not parse reads as 0 (no signal), never as a dropped process.
func parseProcLine(line string) (pid int, info procInfo, ok bool) {
	fs := strings.Fields(line)
	if len(fs) < 6 {
		return 0, procInfo{}, false
	}
	pid, e1 := strconv.Atoi(fs[0])
	ppid, e2 := strconv.Atoi(fs[1])
	if e1 != nil || e2 != nil {
		return 0, procInfo{}, false
	}
	rss, _ := strconv.Atoi(fs[3])
	pcpu, _ := strconv.ParseFloat(fs[4], 64)
	return pid, procInfo{ppid: ppid, cpu: parseCPUTime(fs[2]), rssKB: rss, pcpu: pcpu, command: strings.Join(fs[5:], " ")}, true
}

// psSnapshotTimeout bounds the full-table `ps`. A normal run is <100ms; 4s is far
// above any healthy machine yet short enough that a hung poll degrades fast.
const psSnapshotTimeout = 4 * time.Second

// boundedPS runs `ps <args>` with a hard timeout and ABANDONS it if it overruns.
// `ps -axo …command=` reads every process's argv (KERN_PROCARGS2); if ANY process is
// stuck in an uninterruptible kernel wait — a corporate VPN/EDR agent wedged during a
// network switch has done exactly this — that read blocks indefinitely, and the wedged
// reader can't even be killed (SIGKILL/SIGALRM stay pending on a U-state process). The
// context timeout cancels + kills, and WaitDelay makes Output() RETURN after the delay by
// closing the I/O pipes rather than waiting forever on an unreapable child. Without this
// one wedged process froze the whole menu bar (which polls this every refresh) and piled
// up 100+ stuck `ps`. The abandoned `ps` is reparented to launchd and reaped when it
// finally unblocks; the caller degrades (empty snapshot) instead of hanging.
// A var, like procSnapshot beside it: the process-table cache is only testable if the
// scan under it can be counted.
var boundedPS = func(args ...string) ([]byte, error) {
	return boundedOutput(psSnapshotTimeout, "ps", args...)
}

// boundedOutput runs name+args and returns its stdout, but truly ABANDONS it if it
// overruns timeout. It must survive a child stuck in uninterruptible kernel sleep (a
// wedged VPN/EDR agent makes `ps` do this) — and such a child can't be killed
// (SIGKILL stays pending) nor reaped (wait4 never returns). CommandContext+WaitDelay is
// NOT enough: WaitDelay closes the I/O pipes but Cmd.Wait still blocks in wait4 on the
// unreapable child. So we read + Wait in a goroutine and select against a timer: on
// timeout we best-effort Kill and RETURN, leaving the goroutine parked in the (buffered)
// send until the child eventually dies and is reaped — no leak of anything but one parked
// goroutine, and the CALLER never blocks.
func boundedOutput(timeout time.Duration, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	type result struct {
		b   []byte
		err error
	}
	done := make(chan result, 1) // buffered so the goroutine never blocks sending
	go func() {
		b, _ := io.ReadAll(stdout)
		done <- result{b, cmd.Wait()}
	}()
	select {
	case r := <-done:
		return r.b, r.err
	case <-time.After(timeout):
		_ = cmd.Process.Kill() // best-effort; a U-state process ignores it until it unblocks
		return nil, fmt.Errorf("%s timed out after %s", name, timeout)
	}
}

// snapshotProcs returns pid → {ppid, cpu, argv} for every process (one `ps`
// call), so we can look inside a pane's process tree and sum its CPU. Empty on
// any failure OR a timeout — a degraded snapshot loses only the CPU "working"
// signal and bare-`node` agent detection; title-identified agents still appear.
// procCacheTTL is how long one process-table read is reused.
//
// The scan is a FULL table (`ps -axo … command=`, reading every process's argv), and it
// had no cache at all: `AgentDriverKey` takes one per PANE, so a machine with 28 panes
// paid 28 full scans for one question about the fleet. Attributed 2026-09-03 on a machine
// with 17 sessions / 28 panes / 1002 processes: about 96 short-lived children forked per
// minute, of which ~52 were this scan, giving `gtmux serve` a 6–7% baseline that grew
// linearly with the fleet.
//
// Four seconds. Stays below cpuStaleSec (6s) and matches frameActiveSec (4s),
// cutting full-table `ps` spawns in half on the 1.5s radar cadence while keeping
// process-tree detection fresh across every pane in a pass.
const procCacheTTL = 4 * time.Second

var (
	procCacheMu    sync.Mutex
	procCacheScope string
	procCacheAt    time.Time
	procCacheVal   map[int]procInfo
)

func snapshotProcs() map[int]procInfo {
	scope := os.Getenv("TMUX_TMPDIR") + "\x00" + os.Getenv("TMUX")
	procCacheMu.Lock()
	if procCacheVal != nil && procCacheScope == scope && time.Since(procCacheAt) < procCacheTTL {
		v := procCacheVal
		procCacheMu.Unlock()
		return v
	}
	procCacheMu.Unlock()

	out := map[int]procInfo{}
	b, err := boundedPS("-axo", "pid=,ppid=,cputime=,rss=,%cpu=,command=")
	if err != nil {
		// A degraded snapshot is NOT cached. The failure this guards is a wedged `ps`
		// (the one that froze the menu bar once); caching its empty result would hold
		// the whole radar in that degraded state for the TTL instead of retrying.
		return out
	}
	defer func() {
		procCacheMu.Lock()
		procCacheScope, procCacheVal, procCacheAt = scope, out, time.Now()
		procCacheMu.Unlock()
	}()
	for _, line := range strings.Split(string(b), "\n") {
		if pid, info, ok := parseProcLine(line); ok {
			out[pid] = info
		}
	}
	return out
}

// parseCPUTime parses `ps cputime` ("[[HH:]MM:]SS.cc") into seconds. 0 on error.
func parseCPUTime(s string) float64 {
	parts := strings.Split(s, ":")
	var total float64
	for _, p := range parts {
		v, err := strconv.ParseFloat(p, 64)
		if err != nil {
			return 0
		}
		total = total*60 + v
	}
	return total
}

// subtreeCPU sums cumulative CPU seconds over panePid's process subtree — the
// "how much is this pane computing" input to the hook-free working signal.
func subtreeCPU(panePid int, procs map[int]procInfo, children map[int][]int) float64 {
	var total float64
	seen := map[int]bool{}
	queue := []int{panePid}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if seen[pid] {
			continue
		}
		seen[pid] = true
		if info, ok := procs[pid]; ok {
			total += info.cpu
		}
		queue = append(queue, children[pid]...)
	}
	return total
}

// agentFromCommand matches a full command line against profiles by the basename
// of each argv token, so `node /usr/.../bin/codex` resolves to "Codex" even
// though the pane's foreground command is just "node". Returns the profile name.
func agentFromCommand(command string, profiles []agentProfile) string {
	if shellCommandString(command) {
		return ""
	}
	for idx, tok := range strings.Fields(command) {
		// Only the executable (first token) or a path token (has '/') — so a bare
		// filename argument like `cat codex` doesn't false-match.
		if idx != 0 && !strings.Contains(tok, "/") {
			continue
		}
		base := tok
		if i := strings.LastIndexByte(base, '/'); i >= 0 {
			base = base[i+1:]
		}
		for i := range profiles {
			for _, c := range profiles[i].Commands {
				if base == c {
					return profiles[i].Name
				}
			}
		}
	}
	return ""
}

// shellCommandString reports whether a process line is a shell given a command string
// (`sh -c '<command>'`, `zsh -lc …`). The words after -c are text the shell was asked to
// run, not processes: whatever of it is still running appears as its own process, which
// the subtree walk visits. Reading them as evidence reported an agent that had already
// exited (`sh -c /usr/local/bin/claude && sleep 30`, with only `sleep` left; %12,
// 2026-10-06). A shell running a script file (`/bin/sh /path/to/wrapper`) is not this:
// the script is what runs, and a wrapper named after its agent still identifies it. The
// -c is looked for among the flags before the first path, so `bash -o pipefail -c …`
// counts and a script's own `-c` argument does not.
func shellCommandString(command string) bool {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return false
	}
	argv0 := fields[0]
	if i := strings.LastIndexByte(argv0, '/'); i >= 0 {
		argv0 = argv0[i+1:]
	}
	if !IsShellCommand(argv0) {
		return false
	}
	for _, tok := range fields[1:] {
		if strings.Contains(tok, "/") {
			return false
		}
		if len(tok) > 1 && tok[0] == '-' && tok[1] != '-' && strings.ContainsRune(tok[1:], 'c') {
			return true
		}
	}
	return false
}

// agentInSubtree walks panePid's process subtree (using a prebuilt child index)
// and returns the agent name if any process invokes a known agent, else "".
// This is what catches an idle agent whose pane shows comm=node + a plain title.
func agentInSubtree(panePid int, procs map[int]procInfo, children map[int][]int, profiles []agentProfile) string {
	seen := map[int]bool{}
	queue := []int{panePid}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if seen[pid] {
			continue
		}
		seen[pid] = true
		if info, ok := procs[pid]; ok {
			if name := agentFromCommand(info.command, profiles); name != "" {
				return name
			}
		}
		queue = append(queue, children[pid]...)
	}
	return ""
}

// gitInfo resolves the git project (repo-root basename) and branch for a pane's
// working directory by reading the repo metadata directly — NO git subprocess,
// so the CLI stays cgo-free and cheap to call per pane every poll. It walks up
// from cwd to the first ancestor that has a .git entry; project is that dir's
// basename, branch is parsed from its HEAD. Returns ("", "") for a non-repo cwd.
func gitInfo(cwd string) (project, branch string) {
	if cwd == "" {
		return "", ""
	}
	gitInfoMu.RLock()
	cached, ok := gitInfoCache[cwd]
	gitInfoMu.RUnlock()
	if ok {
		if cached.hasRepo {
			if fi, err := os.Stat(cached.headPath); err == nil && fi.Size() == cached.headSize && fi.ModTime().UnixNano() == cached.headModNs {
				return cached.project, cached.branch
			}
		} else if time.Since(cached.checkedAt) < gitNegCacheDuration {
			return "", ""
		}
	}

	dir := cwd
	for i := 0; i < 64; i++ {
		gitPath := filepath.Join(dir, ".git")
		if fi, err := os.Stat(gitPath); err == nil {
			proj := filepath.Base(dir)
			br, headPath, headSize, headModNs := headBranchWithMeta(gitPath, fi.IsDir())
			gitInfoMu.Lock()
			if len(gitInfoCache) >= radarMetaCacheCap {
				gitInfoCache = map[string]gitInfoCacheEntry{}
			}
			if headPath != "" {
				gitInfoCache[cwd] = gitInfoCacheEntry{
					project:   proj,
					branch:    br,
					hasRepo:   true,
					headPath:  headPath,
					headSize:  headSize,
					headModNs: headModNs,
				}
			} else {
				delete(gitInfoCache, cwd)
			}
			gitInfoMu.Unlock()
			return proj, br
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	gitInfoMu.Lock()
	if len(gitInfoCache) >= radarMetaCacheCap {
		gitInfoCache = map[string]gitInfoCacheEntry{}
	}
	gitInfoCache[cwd] = gitInfoCacheEntry{hasRepo: false, checkedAt: time.Now()}
	gitInfoMu.Unlock()
	return "", ""
}

// headBranchWithMeta parses the branch name from a .git location. gitPath is either a
// directory (normal repo) or a file (worktree/submodule: "gitdir: <path>"). It
// reads HEAD: "ref: refs/heads/<branch>" → branch; a detached HEAD (raw SHA) →
// short SHA. Returns "" if anything is unreadable.
func headBranchWithMeta(gitPath string, isDir bool) (branch, headPath string, headSize, headModNs int64) {
	gitDir := gitPath
	if !isDir {
		b, err := os.ReadFile(gitPath)
		if err != nil {
			return "", "", 0, 0
		}
		line := strings.TrimSpace(string(b))
		const p = "gitdir:"
		if !strings.HasPrefix(line, p) {
			return "", "", 0, 0
		}
		gitDir = strings.TrimSpace(strings.TrimPrefix(line, p))
		if !filepath.IsAbs(gitDir) {
			gitDir = filepath.Join(filepath.Dir(gitPath), gitDir)
		}
	}
	headPath = filepath.Join(gitDir, "HEAD")
	fi, err := os.Stat(headPath)
	if err != nil {
		return "", "", 0, 0
	}
	perfGitReads.Add(1)
	b, err := os.ReadFile(headPath)
	if err != nil {
		return "", "", 0, 0
	}
	head := strings.TrimSpace(string(b))
	const ref = "ref: refs/heads/"
	if strings.HasPrefix(head, ref) {
		return strings.TrimPrefix(head, ref), headPath, fi.Size(), fi.ModTime().UnixNano()
	}
	if len(head) >= 7 { // detached HEAD → short SHA
		return head[:7], headPath, fi.Size(), fi.ModTime().UnixNano()
	}
	return "", headPath, fi.Size(), fi.ModTime().UnixNano()
}

// GatherAgents polls every pane and returns the LIVE coding agents, sorted
// waiting → working → idle, then by location. Shared by static + watch.
// A pane is "waiting" (blocked on your input) when claude-notify recorded a
// Notification for it (~/.local/share/gtmux/waiting/<pane>) and it isn't working.
// paneSource lists the raw tmux pane field-lines GatherAgents assembles into radar
// rows — one tab-separated line per pane, in the field order the parser below reads
// (pane_id, session, window, pane, title, command, activity_flag, activity, pane_pid,
// current_path, in_mode). A package var (not a direct tmux call) so fixture tests can
// inject canned panes and drive the whole assemble/join/sort path with no live server.
var paneSource = func() []string {
	const fields = "#{pane_id}\t#{session_name}\t#{window_index}\t#{pane_index}\t" +
		"#{pane_title}\t#{pane_current_command}\t#{window_activity_flag}\t#{window_activity}\t#{pane_pid}\t#{pane_current_path}\t#{pane_in_mode}\t#{@gtmux_hq_home}\t" +
		// APPENDED, like win_id before it: an index-based parser must not shift. 0 = no
		// terminal client is showing this session, so there is no tab to jump to.
		"#{session_attached}"
	return tmux.Lines("list-panes", "-a", "-F", fields)
}

// procSnapshot is the per-gather process table (pid → {ppid, cpu, argv}). A package
// var so fixture tests can supply a fixed map instead of the live `ps`, keeping the
// glyph-less-agent subtree path deterministic.
var procSnapshot = snapshotProcs

// stripDefaultTitle blanks a pane title that is just tmux's DEFAULT — the machine's
// hostname — so an agent that never sets a terminal title (codex) doesn't surface
// the HOSTNAME as its "session name" on every UI. With the title blanked, Task stays
// empty and the phone/menu-bar row falls back to the tmux session name, which is
// what the user actually named. (Seen live 2026-08-07: a codex row's primary line
// read "MBP-….local".) Matching ignores case and a trailing ".local" on either side
// — macOS reports "Foo.local" while tmux may render either form.
func stripDefaultTitle(title, host string) string {
	t := strings.ToLower(strings.TrimSpace(title))
	h := strings.ToLower(strings.TrimSpace(host))
	if t == "" || h == "" {
		return title
	}
	if strings.TrimSuffix(t, ".local") == strings.TrimSuffix(h, ".local") {
		return ""
	}
	return title
}

// paneIdentity is what a pane IS: whether a coding agent runs there and which, read from
// its title, its foreground command and its process tree. Reading it writes nothing.
var terminalAttachments = func() map[string]agentclient.Attachment {
	out := map[string]agentclient.Attachment{}
	for _, a := range agentclient.All() {
		out[a.Pane] = a
	}
	return out
}

type paneIdentity struct {
	isAgent             bool
	agent, status, task string // status is what the title alone says; GatherAgents refines it
	// sample: the agent was found in the process tree alone, so the title gives no status
	// and GatherAgents samples the screen and CPU for one (which writes their baselines).
	sample  bool
	panePid int
}

// identifyPane classifies one radar scan line (paneSource's fields). GatherAgents and the
// pane browser's agentPaneSet both use it, so "agent" means the same thing in both.
func identifyPane(f []string, procs map[int]procInfo, children map[int][]int, profiles []agentProfile, attachments ...map[string]agentclient.Attachment) paneIdentity {
	if len(attachments) > 0 {
		if a, ok := attachments[0][f[0]]; ok {
			manifest, _ := agents.For(a.Agent)
			pid := 0
			if len(f) > 8 {
				pid, _ = strconv.Atoi(f[8])
			}
			return paneIdentity{isAgent: true, agent: manifest.Label, status: "running", panePid: pid}
		}
	}
	isAgent, agent, status, task := classifyAgent(f[4], f[5], profiles)
	// A spinner title over a shell. tmux names the pane's foreground process-group
	// leader, so a shell there means no agent holds the terminal, unless one runs
	// beneath it: an agent launched by a non-interactive `sh -c` with a compound
	// command leaves the shell as the group leader. A spinner is only the last frame
	// a title was given; an agent that exited leaves it behind, and a restore can
	// bring it back. It does not make the pane an agent; only the process tree below
	// can, and an unreadable process table shows nothing (%12, 2026-10-06: an empty
	// process table, bash in front and "⠋ Claude Code" read as a working agent).
	spinnerOverShell := isAgent && status == "working" && IsShellCommand(f[5])
	if spinnerOverShell {
		isAgent, agent = false, ""
	}
	id := paneIdentity{}
	// The title/command can leave a pane unidentified (idle Codex as `node`,
	// no glyph) OR identified-but-unnamed (a WORKING Codex: a spinner title set
	// the status, but cmd=node + no name in the title → generic "agent"). The
	// pane's process tree resolves the real agent in both cases.
	_, cmdLive := cmdIsLiveAgent(f[5], profiles)
	if len(f) >= 9 {
		unnamed := agent == "" || agent == i18n.Tr("agent", "agent")
		if !isAgent || unnamed || !cmdLive {
			if panePid, err := strconv.Atoi(f[8]); err == nil {
				if name := agentInSubtree(panePid, procs, children, profiles); name != "" {
					if !cmdLive && agent != "" && agent != name {
						// Process subtree contradicts a leftover pane_title from another agent.
						if strings.Contains(f[4], agent) || strings.HasPrefix(strings.TrimSpace(f[4]), "✳") {
							task = ""
						}
					}
					agent = name
					if spinnerOverShell {
						isAgent = true // a live agent beneath: the title's status and task stand
					} else if !isAgent {
						id.sample, id.panePid = true, panePid
						isAgent, task = true, strings.TrimSpace(f[4])
						if isAgentPlaceholderTitle(task, agent) {
							task = ""
						}
					}
				}
			}
		}
	}
	id.isAgent, id.agent, id.status, id.task = isAgent, agent, status, task
	return id
}

// processChildren indexes a process table by parent pid.
func processChildren(procs map[int]procInfo) map[int][]int {
	children := map[int][]int{}
	for pid, info := range procs {
		children[info.ppid] = append(children[info.ppid], pid)
	}
	return children
}

// identifiedAgentPanes is the radar's agent panes by identity alone: the same scan, the same
// de-duplication of linked windows, the same identifyPane and the same supervisor
// precedence as GatherAgents, and none of its status work, native sessions, bindings or
// marker sweep, so it writes nothing. The pane browser reads it: a browser read SHALL have
// no side effects, and going through GatherAgents a /api/panes read deleted marker files
// in its orphan sweep (%12, 2026-10-06). Rows carry PaneID, Agent, icon and role only.
func identifiedAgentPanes() []Pane {
	profiles := LoadProfiles()
	terminal := terminalAttachments()
	procs := procSnapshot()
	children := processChildren(procs)

	hostname, _ := os.Hostname()
	var panes []Pane
	hqStamps := map[string]string{}
	seen := map[string]bool{}
	for _, line := range paneSource() {
		f := strings.SplitN(line, "\t", 13)
		if len(f) < 7 || seen[f[0]] {
			continue
		}
		seen[f[0]] = true
		f[4] = stripDefaultTitle(f[4], hostname)
		idn := identifyPane(f, procs, children, profiles, terminal)
		if !idn.isAgent {
			continue
		}
		var cwd string
		if len(f) >= 10 {
			cwd = f[9]
		}
		if len(f) >= 12 && f[11] != "" {
			hqStamps[f[0]] = f[11]
		}
		panes = append(panes, Pane{PaneID: f[0], Agent: idn.agent, source: "tmux", cwd: cwd,
			role: roleForCwd(cwd), icon: iconHint(idn.agent, profiles)})
	}
	applyRolePrecedence(panes, hqStamps)
	return panes
}

func GatherAgents() []Pane {
	panes, _ := gatherAgents()
	return panes
}

// gatherAgents is GatherAgents, also handing back the process table it read, so a caller
// that needs the same processes (the digest's resource figures) uses this read rather
// than taking another: a failed read is not cached, so asking procSnapshot again after
// one would run a second ps (%12's review of 59bb0a21).
func gatherAgents() ([]Pane, map[int]procInfo) {
	return gatherAgentsWithCodexScope(transcript.NewCodexPathScope())
}

// GatherPaneAgents uses the same fresh status pipeline for one live pane. It
// avoids scanning unrelated histories and never runs full-roster orphan cleanup.
func GatherPaneAgents(paneID string) []Pane {
	if paneID == "" {
		return nil
	}
	panes, _ := gatherAgentsScoped(transcript.NewCodexPathScope(), paneID)
	return panes
}

func gatherAgentsWithCodexScope(codexScope *transcript.CodexPathScope) ([]Pane, map[int]procInfo) {
	return gatherAgentsScoped(codexScope, "")
}

func gatherAgentsScoped(codexScope *transcript.CodexPathScope, targetPane string) ([]Pane, map[int]procInfo) {
	if codexScope == nil {
		codexScope = transcript.NewCodexPathScope()
	}
	profiles := LoadProfiles()
	terminal := terminalAttachments()
	lastFinished := state.ReadLastFinished()
	waiting := state.WaitingSet()
	now := time.Now().Unix()

	// One process snapshot per gather, so we can look inside a pane's tree to
	// catch agents that run as `node …/codex` (comm=node, no title glyph).
	procs := procSnapshot()
	hostname, _ := os.Hostname() // for stripDefaultTitle (tmux's default pane_title)
	children := processChildren(procs)
	// Ordinary status probes share one frame and one resume/frontend cache per
	// pane in this gather. Never retain them across polls. Final checks before
	// withdrawing a wait stay fresh.
	frames := map[string]string{}
	rc := newGatherResumeCache()
	capture := func(id string) string {
		if frame, ok := frames[id]; ok {
			return frame
		}
		frame := paneCapture(id)
		frames[id] = frame
		return frame
	}

	var panes []Pane
	hqStamps := map[string]string{}         // pane id → its @gtmux_hq_home stamp (role precedence)
	livePanes := map[string]bool{}          // every live tmux pane id (agents or not) — for orphan-marker GC
	paneFieldsByID := map[string][]string{} // pane id → its raw field slice (for watched-pane rows)
	seenPane := map[string]bool{}           // pane ids already turned into a row — dedup linked/shared windows
	var tasksByPane map[string]dispatch.Task
	tasksLoaded := false
	for _, line := range paneSource() {
		f := strings.SplitN(line, "\t", 13)
		if len(f) < 7 {
			continue
		}
		livePanes[f[0]] = true
		if len(f) >= 12 && f[11] != "" {
			hqStamps[f[0]] = f[11]
		}
		if targetPane != "" && f[0] != targetPane {
			continue
		}
		// A window linked into more than one session (or a shared/attached window) is
		// listed by `list-panes -a` ONCE PER SESSION, so the same pane_id arrives on
		// multiple lines with different session/window fields. Emit ONE radar row per
		// pane — the first wins — else the phone showed the same session twice (e.g. a
		// worker appearing under both its own session and a linked "HQ" one). role
		// precedence still resolves correctly afterward (it's keyed by pane_id stamp).
		if seenPane[f[0]] {
			continue
		}
		seenPane[f[0]] = true
		// Blank a hostname-default title IN PLACE so every downstream consumer
		// (classify → Task, watched-pane rows) sees "no title", not the hostname.
		f[4] = stripDefaultTitle(f[4], hostname)
		paneFieldsByID[f[0]] = f
		idn := identifyPane(f, procs, children, profiles, terminal)
		isAgent, agent, status, task := idn.isAgent, idn.agent, idn.status, idn.task
		// hookFreeStatus tells WORKING from IDLE for an agent whose title can't (Codex
		// sets no idle glyph like Claude's ✳): working if the screen is changing (frame)
		// OR its process subtree is burning CPU (a local tool running quietly), else
		// idle. Both are sampled every poll to keep their baselines fresh.
		hfsCalled := false // whether the frame/CPU signal was sampled for this pane
		cpuObservedWorking := false
		hookFreeStatus := func(paneID string, panePid int) string {
			hfsCalled = true
			frameW := state.PaneFrameWorking(paneID, capture(paneID), now)
			cpuW := state.PaneCPUWorking(paneID, subtreeCPU(panePid, procs, children), now)
			cpuObservedWorking = cpuW
			if frameW || cpuW {
				return "working"
			}
			return "idle"
		}
		nativeLifecycle := agentclient.ProvidesLifecycle(terminal[f[0]].Client) && terminal[f[0]].NativeSession
		if idn.sample && !nativeLifecycle {
			status = hookFreeStatus(f[0], idn.panePid)
		}
		if !isAgent {
			continue
		}
		// A live but glyph-less agent (Codex) that we DID identify comes back as bare
		// "running" — classifyAgent can't tell idle from working without an idle glyph.
		// Refine it the same hook-free way, so a FINISHED Codex shows idle (✓) rather
		// than a grey "running" dot. (Claude's ✳ already resolves this upstream.)
		if status == "running" && len(f) >= 9 && !nativeLifecycle {
			if panePid, err := strconv.Atoi(f[8]); err == nil {
				status = hookFreeStatus(f[0], panePid)
			}
		}
		observedStatus := status // frame/CPU evidence, before a hook marker overrides it
		id := f[0]
		panePid := 0
		if len(f) >= 9 {
			panePid, _ = strconv.Atoi(f[8])
		}
		var activityAt int64
		if len(f) >= 8 {
			activityAt, _ = strconv.ParseInt(f[7], 10, 64)
		}
		codexError := ""
		codexFrame := ""
		foreignEnd := ""
		var foreignEndAt time.Time
		staleDisplayAt := int64(0)
		if agents.KeyForLabel(agent) == "codex" {
			codexFrame = capture(id)
			codexError = codexTerminalFailureForPane(id, codexFrame, now)
		}
		if !nativeLifecycle {
			// liveWorking reports whether the pane is DEMONSTRABLY working right now (screen
			// changing / subtree burning CPU) — the reliable signal, unlike the pane TITLE's
			// braille spinner, which stays frozen on its last frame while the agent is BLOCKED
			// on a prompt. Reuse the frame/CPU sample if it was already taken this pane
			// (glyph-less agents); otherwise sample it here — lazily, so the capture cost is
			// paid only when a fresh mark actually needs disambiguating.
			liveWorking := func() bool {
				if hfsCalled {
					return observedStatus == "working"
				}
				return hookFreeStatus(id, panePid) == "working"
			}
			// WORKING is hook-driven too, on the same principle as waiting: the hook knows
			// a turn started and has not ended, which is the fact — the pane TITLE only ever
			// carried a hint about it.
			//
			// It used to be the only source: Claude animated the title with a braille spinner
			// while it worked and showed ✳ when ready, so the glyph told you the state. Claude
			// 2.1.237 stopped animating it — a pane working flat out now shows the same ✳ as an
			// idle one — and every Claude pane in the fleet read "idle" forever. Measured on a
			// pane running commands the whole time: eight title samples over six seconds, ✳
			// every one. A signal owned by someone else can stop meaning what it meant, and
			// the hook marker had been sitting right there, used only to say how long.
			//
			// Applied BEFORE resolveWaiting so a waiting mark still wins: blocked on you is a
			// more specific truth than in a turn, and both come from the same hook.
			if status == "idle" || status == "running" {
				if turnInProgress(id, activityAt, now) {
					status = "working"
				}
			}
			var clearMark bool
			// askOnScreen: is the agent's numbered question still up? Lazy — only the narrow
			// "fresh mark over a live-working pane" branch pays for the capture.
			askOnScreen := func() bool {
				frame := paneCapture(id)
				if usesScreenApprovalWait(agent) {
					return prompt.ActionableWaitingOptions(frame) != nil
				}
				return len(prompt.ParseOptions(frame)) > 0
			}
			staleWait := waitMarkStale(id, activityAt)
			status, clearMark = resolveWaiting(status, waiting[id], staleWait, liveWorking, askOnScreen)
			if clearMark {
				state.Remove(state.WaitingPath(id))
				delete(waiting, id)
			}
			// Reconcile screen-derived waiting markers ("startup", "draft", and
			// screen-only "permission" on agy/kiro) against the live pane frame.
			// Accepting a trust gate or clearing an unsubmitted draft on a pre-turn
			// idle pane emits no hook, so without this check the marker keeps the pane
			// stuck as red `waiting` ("Needs your reply") for the entire 15m grace.
			if status == "waiting" {
				if markerKind := state.ReadMarker(state.WaitingPath(id)); markerKind == "startup" || markerKind == "draft" || markerKind == "permission" {
					var colorCap, plainCap string
					if markerKind == "startup" || markerKind == "draft" {
						colorCap = tmux.CaptureFullColor(id)
						plainCap = ansi.Strip(colorCap)
					} else if key := agents.KeyForLabel(agent); key == "agy" || key == "kiro" {
						plainCap = capture(id)
					}
					if screenDerivedWaitCleared(agent, markerKind, colorCap, plainCap) {
						if turnInProgress(id, activityAt, now) {
							status = "working"
							if markerKind == "startup" || markerKind == "draft" {
								state.Remove(state.WaitingPath(id))
								delete(waiting, id)
							}
						} else {
							state.Remove(state.WaitingPath(id))
							delete(waiting, id)
							status = "idle"
						}
					}
				}
			}
			// A shared Codex app-server can deliver an ownerless PermissionRequest
			// with another pane's inherited TMUX_PANE. Older hooks wrote that wait
			// marker to the innocent pane. A quiet Codex pane displaying its ready
			// composer contradicts the marker; clear the false wait (and its orphan
			// active marker) rather than keep telling the user to answer it.
			if prompt.IsComposerReady(codexFrame, "codex") && codexReadyContradictsWait(agent, status, observedStatus, tmux.CapturePane, id) {
				state.Remove(state.WaitingPath(id))
				state.Remove(state.ActivePath(id))
				delete(waiting, id)
				status = "idle"
			}
			// A Codex Stop can arrive from a shared app-server with another pane's
			// inherited TMUX_PANE and no session/cwd. Its own rollout still records the
			// exact task completion. Reconcile only the pane whose active marker and
			// resume binding name that same session, after both marker timestamps.
			if codexError == "" && (status == "waiting" || status == "working") && len(f) > 9 && agents.KeyForLabel(agent) == "codex" {
				loc := fmt.Sprintf("%s:%s.%s", f[1], f[2], f[3])
				if at, kind, ok := codexTurnEndedWith(id, loc, f[9], codexScope.CodexLastTurnBoundary, rc); ok {
					state.Remove(state.WaitingPath(id))
					state.Remove(state.ActivePath(id))
					delete(waiting, id)
					if kind == "turn_aborted" {
						_ = state.WriteMarker(state.TurnOutcomePath(id), "interrupted")
					} else {
						state.Remove(state.TurnOutcomePath(id))
						rec, _ := rc.loadLive(loc)
						_ = state.RecordCompletion(id, "codex", rec.SessionID, "", at)
					}
					status = "idle"
				}
			}
			// Screen-only approval menus (an ownerless Codex PermissionRequest, or agents
			// like Antigravity/Kiro that emit no permission-wait hook) supply waiting
			// directly from the pane frame; the slow tick persists the marker and wake.
			if status != "waiting" && usesScreenApprovalWait(agent) && screenWaitKind(agent, capture(id)) != "" {
				status = "waiting"
			}
			// STUCK-DISPATCH GUARD: a dispatched worker blocked BEFORE running a turn (a
			// startup/permission gate, or its goal left unsubmitted in the composer) fires no
			// hook, so resolveWaiting left it idle/running — and idle → done in `gtmux tasks`,
			// wrongly reporting a task that never ran as finished. If this is a TRACKED
			// dispatch whose screen shows a gate or holds its own undelivered draft, read it
			// as waiting (needs-you). Narrow, hook-free, DISPLAY-only — the serve slow-tick
			// (the single writer) owns the marker + the `waiting` wake.
			if status == "idle" || status == "running" {
				if !tasksLoaded {
					tasksByPane = dispatch.TasksByPane()
					tasksLoaded = true
				}
				t, ok := tasksByPane[id]
				if stuckDispatchKindForTask(id, agent, t, ok) != "" {
					status = "waiting"
				}
			}
			// Codex can repaint an idle pane for a quota warning (or other TUI
			// chrome) without starting a turn. A frame/CPU hint alone must not
			// override that pane's own completed rollout: otherwise the false
			// working→idle edge becomes a "done" push. A new task_started boundary
			// or a current hook marker restores normal working detection.
			if status == "working" && observedStatus == "working" && agents.KeyForLabel(agent) == "codex" && len(f) > 9 {
				loc := fmt.Sprintf("%s:%s.%s", f[1], f[2], f[3])
				if codexCompletedTurnContradictsFrameWith(id, loc, f[9], codexScope.CodexLastTurnBoundary, rc) ||
					codexIdleComposerContradictsFrame(id, capture(id)) {
					status = "idle"
					if rec, ok := rc.loadLive(loc); ok && rec.Agent == "codex" && rc.codexCwdMatches(id, rec, f[9]) {
						if kind, _ := codexScope.CodexLastTurnBoundary(rec.SessionID); kind == "turn_aborted" {
							_ = state.WriteMarker(state.TurnOutcomePath(id), "interrupted")
						}
					}
				}
			}
			// Antigravity background tasks burn subtree CPU and repaint the task
			// footer/banner while the foreground turn is already finished (`Stop`
			// stamped FinishedPath and cleared ActivePath). Keep status idle when
			// the live TUI shows its idle composer (`? for shortcuts` without
			// `esc to cancel`), so `⧗ in the background` stays visible and does not
			// misfire as a foreground turn.
			if status == "working" && observedStatus == "working" && agents.KeyForLabel(agent) == "agy" &&
				!turnInProgress(id, activityAt, now) && FileMtime(state.FinishedPath(id)) > 0 &&
				agyScreenIsIdleComposer(capture(id)) {
				status = "idle"
			}
			// Window activity must not revive a foreign marker or the current
			// explicitly ended turn. Exact live ownership and readiness win;
			// this display correction creates no new lifecycle completion.
			if status == "working" && codexError == "" && len(f) > 9 && agents.KeyForLabel(agent) == "codex" {
				if kind, at := codexActiveEndedTurnWith(id, fmt.Sprintf("%s:%s.%s", f[1], f[2], f[3]), f[9], codexFrame, codexScope.CodexLastTurnEvent, rc); kind != "" {
					status, foreignEnd, foreignEndAt = "idle", kind, at
				}
			}
			if (status == "working" || status == "idle" || status == "running") && codexError == "" && agents.KeyForLabel(agent) == "codex" {
				if !hfsCalled {
					hookFreeStatus(id, panePid)
				}
				if at, ok := codexStaleActiveDisplay(id, codexFrame, now, cpuObservedWorking); ok {
					status, staleDisplayAt = "idle", at
				}
			}
		}

		// since = when the agent entered its CURRENT state, for a "working 7m" /
		// "waiting 11m" / "idle 3m" duration. Hook markers give the turn/wait/finish
		// start; otherwise fall back to last activity.
		since := activityAt
		sinceUncertain := false
		var errored bool
		var errorText string
		// Codex can end an API-failed turn without a hook or durable error record.
		// The current terminal cell is display evidence only; never fabricate a Stop
		// or mutate turn markers from this fallback.
		if codexError != "" {
			status, errored, errorText = "idle", true, codexError
		}
		// A turn whose log ENDS on an error is over, whatever the markers say.
		//
		// The pane's own transcript is the agent's account of what happened, and it is
		// the only source that survives the hook going quiet. That matters because a
		// turn dying is exactly when the hook is least likely to speak: measured on %41
		// at 00:54, the turn died on "API Error: Connection lost mid-response", no Stop
		// and no StopFailure ever arrived, and the pane reported "working" from a turn
		// marker set half an hour earlier — on the phone, in the menu bar, everywhere.
		//
		// Checked for a pane reported as WORKING, not only for an idle one (where this
		// has always run, to show ⚠ instead of ✓ on a finished-but-failed turn). The
		// cost is a 64KB tail read for a working pane, and the reading is self-
		// correcting: an agent that hit an error and carried on has something else as
		// its last message.
		//
		// DISPLAY-only, like the stuck-dispatch guard below: the radar reports what it
		// sees and does not reach into the hook's markers. Stamping state from here is
		// what made a dead log look alive on 2026-08-20.
		if !nativeLifecycle && status == "working" {
			loc := fmt.Sprintf("%s:%s.%s", f[1], f[2], f[3])
			if rec, ok := rc.boundResumePane(id, loc, agent); ok {
				if e, txt := scopedLastMessageError(rec.Agent, rec.SessionID); e {
					status, errored, errorText = "idle", true, txt
				}
			}
		}
		var bg bool
		var bgCount int
		var bgText string
		var bgItems []state.BackgroundItem
		var queuedPrompts []string
		if !nativeLifecycle {
			switch status {
			case "working":
				if mt := FileMtime(state.ActivePath(id)); mt > 0 {
					since = mt
					// A finished observation supersedes this old clock, but does not
					// end current visible work or establish a new lifecycle start.
					if finished := FileMtime(state.FinishedPath(id)); agents.KeyForLabel(agent) == "codex" && finished > mt && finished <= now {
						var known bool
						since, known = codexWorkingSince(codexFrame, now)
						sinceUncertain = !known
					}
				}
			case "waiting":
				if mt := FileMtime(state.WaitingPath(id)); mt > 0 {
					since = mt
				}
			case "idle":
				var paneCwd string
				if len(f) > 9 {
					paneCwd = f[9]
				}
				if staleDisplayAt != 0 {
					since = staleDisplayAt
				} else if foreignEnd != "" {
					// The ended time is display evidence; do not refresh this pane's
					// idle cache from another session's active-marker transition.
					since = foreignEndAt.Unix()
				} else if codexError == "" {
					since = idleSinceWith(id, fmt.Sprintf("%s:%s.%s", f[1], f[2], f[3]), paneCwd, agent, activityAt, codexScope, rc)
				}
				// errored-idle: did this session END on an API/tool error (last transcript
				// message is isApiErrorMessage)? Mark it so surfaces show ⚠ not ✓.
				if !errored {
					loc := fmt.Sprintf("%s:%s.%s", f[1], f[2], f[3])
					if rec, ok := rc.boundResumePane(id, loc, agent); ok {
						if e, txt := scopedLastMessageError(rec.Agent, rec.SessionID); e {
							errored, errorText = true, txt
						}
					}
				}
			}
			// background-running: surface in-flight background work across active
			// states (idle, working, waiting) without altering the primary status.
			// On idle panes, Stop hooks stamp bg/<pane>; Antigravity (`agy`) also
			// exposes live task count/banner in its TUI footer (`N task(s) · /tasks`)
			// during both idle and active turns, clearing stale markers only once
			// the idle TUI positively settles with zero tasks.
			if status == "idle" || status == "working" || status == "waiting" {
				if n, label, items := state.ReadBackgroundDetail(id); n > 0 {
					bg, bgCount, bgText, bgItems = true, n, label, items
				}
				if agents.KeyForLabel(agent) == "agy" {
					frame := capture(id)
					bg, bgCount, bgText, bgItems = reconcileAgyBackground(id, frame, bg, bgCount, bgText, bgItems)
					queuedPrompts = parseAgyQueuedMessages(frame)
				}
			}
		}
		outcome := state.ReadMarker(state.TurnOutcomePath(id))
		if foreignEnd != "" {
			outcome = ""
			if foreignEnd == "turn_aborted" {
				outcome = "interrupted"
			}
		}
		endReason := failedTurnOutcome(outcome, errored)
		if !nativeLifecycle && status == "idle" && endReason == "error" && staleDisplayAt == 0 && foreignEnd == "" {
			errored = true
			if errorText == "" {
				errorText = state.ReadMarker(state.TurnErrorPath(id))
			}
		}
		latest := staleDisplayAt == 0 && foreignEnd == "" && !errored && id == lastFinished && status != "working" && status != "waiting"
		if nativeLifecycle {
			native := terminalStatus(terminal[id], time.Unix(now, 0))
			status, since, endReason = native.status, native.since, native.reason
			errored = endReason == "error"
			latest = id == lastFinished && status == "idle" && endReason == ""
			// A tracked undelivered goal is a separate delivery fact, not UI
			// activity starting a turn. Preserve its existing blocked-draft guard.
			if (status == "idle" || status == "running") && terminalStuckDispatch(id, agent) != "" {
				status, since, endReason, errored, latest = "waiting", activityAt, "", false, false
			}
		}
		// radar++ : the pane's cwd → git repo root basename (project) + branch,
		// read straight from .git (no git subprocess; cgo-free). "" if not a repo.
		var cwd, project, branch string
		if len(f) >= 10 {
			cwd = f[9]
			project, branch = gitInfo(cwd)
		}
		if attachment, ok := terminal[id]; ok {
			task = terminalTask(attachment, f[4], task)
		}
		if agents.KeyForLabel(agent) == "agy" {
			loc := fmt.Sprintf("%s:%s.%s", f[1], f[2], f[3])
			if rec, ok := rc.boundResumePane(id, loc, agent); ok && (rec.Cwd == "" || cwd == "" || hqpane.SameDir(rec.Cwd, cwd)) {
				if title := transcript.AgySessionTitle(rec.SessionID); title != "" {
					task = title
				}
			}
		}
		usageWarn := state.ReadMarker(state.UsageWarnPath(id))
		inMode := len(f) >= 11 && f[10] == "1"
		if len(f) >= 12 && f[11] != "" {
			hqStamps[id] = f[11]
		}
		// "0" = no terminal client on this session. A shorter line (an older tmux, a
		// fixture written before this field) leaves it false — absent means "ordinary",
		// never "detached", so a missing field can't invent a warning.
		detached := len(f) >= 13 && f[12] == "0"
		completionID, completedAt, instance := paneCompletionWith(id, fmt.Sprintf("%s:%s.%s", f[1], f[2], f[3]), cwd, agent, panePid, status, terminal[id], codexScope, rc)
		if staleDisplayAt != 0 {
			completionID, completedAt = "", 0
		}
		panes = append(panes, Pane{
			PaneID:         id,
			session:        f[1],
			window:         f[2],
			pane:           f[3],
			Loc:            fmt.Sprintf("%s:%s.%s", f[1], f[2], f[3]),
			Agent:          agent,
			Task:           task,
			Status:         status,
			Activity:       f[6] == "1",
			Latest:         latest,
			source:         "tmux",
			cwd:            cwd,
			role:           roleForCwd(cwd),
			project:        project,
			branch:         branch,
			icon:           IconFor(agent, profiles),
			activityAt:     activityAt,
			Since:          since,
			SinceUncertain: sinceUncertain,
			Errored:        errored,
			EndReason:      endReason,
			ErrorText:      errorText,
			Confirmed:      completionID != "", CompletionID: completionID, CompletedAt: completedAt, Instance: instance,
			Bg:            bg,
			BgCount:       bgCount,
			BgText:        bgText,
			BgItems:       bgItems,
			QueuedPrompts: queuedPrompts,
			usageWarn:     usageWarn,
			inMode:        inMode,
			detached:      detached,
			pid:           panePid,
		})
	}
	// Sensed non-tmux (native) sessions: hook-tracked, no pane to view/jump/send.
	if targetPane == "" {
		panes = append(panes, nativePanesWithCache(panes, profiles, now, codexScope, rc)...)
	}
	// Opt-in watched plain panes (tiered-pane-control): user-promoted non-agent panes,
	// appended as distinct watched rows (no agent status). Built from the raw pane
	// scan so we know their loc/cwd/command; only panes NOT already an agent row and
	// still live are added.
	panes = append(panes, watchedPanes(panes, paneFieldsByID)...)
	applyRolePrecedence(panes, hqStamps)
	applyHQThreadTitles(panes, hqStamps, rc.codexFrontend)
	// Self-heal: drop turn-state markers left behind by panes tmux no longer has
	// (an exited agent whose pane was closed). livePanes is the raw pane set gathered
	// above (agents or not) — reusing it avoids a second list-panes on the hot path.
	// Guard on non-empty: a transient empty scan must never reap every marker.
	if targetPane == "" && len(livePanes) > 0 {
		state.ReapOrphanTurnMarkers(livePanes)
		ApplyReviewFlags(panes, livePanes)
	} else {
		ApplyReviewFlags(panes, nil)
	}
	sortPanes(panes)
	return panes, procs
}

func codexReadyContradictsWait(agent, status, observedStatus string, capture func(string) string, pane string) bool {
	return agents.KeyForLabel(agent) == "codex" && status == "waiting" && observedStatus == "idle" &&
		prompt.IsComposerReady(capture(pane), "codex")
}

// applyRolePrecedence enforces that the supervisor role belongs to ONE pane
// (hq-home-quarantine): when any pane carries the `gtmux hq` stamp for THIS home,
// the stamp is the sole authority — a worker session parked in the HQ home (a cwd
// match) stays a NORMAL, visible radar row instead of masquerading as HQ. The cwd
// fallback stands only when no stamped pane exists (legacy homes predating the
// stamp).
func applyRolePrecedence(panes []Pane, stamps map[string]string) {
	home := state.HQHome()
	stamped := false
	for _, v := range stamps {
		if hqpane.SameDir(v, home) {
			stamped = true
			break
		}
	}
	if !stamped {
		return
	}
	for i := range panes {
		if hqpane.SameDir(stamps[panes[i].PaneID], home) {
			panes[i].role = "supervisor"
		} else {
			panes[i].role = ""
		}
	}
}

// watchedPanes turns user-watched PLAIN panes into distinct watched radar rows
// (tiered-pane-control). A watched pane that is ALSO an agent (`existing` already has
// it) is skipped — the agent row wins; you don't double-list it. A watched pane whose
// pane is no longer live (absent from paneFieldsByID) is skipped here and its marker
// is reaped by the orphan sweep. A watched row carries NO agent status: it's "a pane
// you asked to keep an eye on", labeled by its command/title, not waiting/working/idle.
func watchedPanes(existing []Pane, paneFieldsByID map[string][]string) []Pane {
	watched := state.WatchedPanes()
	if len(watched) == 0 {
		return nil
	}
	isAgentRow := map[string]bool{}
	for _, p := range existing {
		isAgentRow[p.PaneID] = true
	}
	var out []Pane
	for _, id := range watched {
		if isAgentRow[id] {
			continue // it became/was an agent — the agent row already represents it
		}
		f, ok := paneFieldsByID[id]
		if !ok || len(f) < 10 {
			continue // pane gone (marker will be reaped) or malformed
		}
		cwd := f[9]
		project, branch := gitInfo(cwd)
		label := strings.TrimSpace(f[4]) // pane title
		if label == "" {
			label = f[5] // fall back to the current command (bash / vim / …)
		}
		inMode := len(f) >= 11 && f[10] == "1"
		out = append(out, Pane{
			PaneID:  id,
			session: f[1],
			window:  f[2],
			pane:    f[3],
			Loc:     fmt.Sprintf("%s:%s.%s", f[1], f[2], f[3]),
			Task:    label,
			Status:  "", // NOT an agent state — a watched plain pane
			source:  "tmux",
			cwd:     cwd,
			project: project,
			branch:  branch,
			inMode:  inMode,
			Watched: true,
		})
	}
	return out
}

// nativePanes turns the native-session store into `source:"native"` radar rows —
// sensed agents running outside tmux (no pane, so no focus/jump/send). A native
// session that's ALSO live in tmux (its session id matches a tmux pane's resume
// record — e.g. it was adopted) is suppressed; the tmux row wins.
func scopedLastMessageTime(scope *transcript.CodexPathScope, agent, sessionID string) int64 {
	if isCodexAgent(agent) {
		if scope == nil {
			return transcript.LastMessageTime(agent, sessionID)
		}
		return scope.LastMessageTime(sessionID)
	}
	return transcript.LastMessageTime(agent, sessionID)
}

func scopedLastMessageError(agent, sessionID string) (bool, string) {
	// Codex has no supported API-error fact; avoid path discovery entirely.
	if isCodexAgent(agent) {
		return false, ""
	}
	return transcript.LastMessageError(agent, sessionID)
}

func isCodexAgent(agent string) bool {
	return agent == "codex" || agents.KeyForLabel(agent) == "codex"
}

func nativePanes(tmuxPanes []Pane, profiles []agentProfile, now int64) []Pane {
	return nativePanesScoped(tmuxPanes, profiles, now, nil)
}

var observedConversations = resume.ObservedCodexConversations

func nativePanesScoped(tmuxPanes []Pane, profiles []agentProfile, now int64, codexScope *transcript.CodexPathScope) []Pane {
	return nativePanesWithCache(tmuxPanes, profiles, now, codexScope, nil)
}

func nativePanesWithCache(tmuxPanes []Pane, profiles []agentProfile, now int64, codexScope *transcript.CodexPathScope, rc *gatherResumeCache) []Pane {
	recs := native.Live(now)
	seenDSH := map[string]int{}
	for i, r := range recs {
		if r.Agent == "dsh" && r.HomeID == dsh.HomeID() {
			seenDSH[r.SessionID] = i
		}
	}
	if sessions, err := dsh.Sessions.List(); err == nil {
		for _, v := range sessions {
			if i, seen := seenDSH[v.ID]; seen {
				if v.ActivityAt > recs[i].UpdatedAt {
					recs[i].State = v.State
					recs[i].EndReason = v.EndReason
					recs[i].UpdatedAt = v.ActivityAt
				}
			} else if sessionpolicy.GetFor("dsh", v.ID).HQ {
				// Saved files are history, not evidence of an open Web client. Only
				// explicit follow keeps history visible after its hook process exits.
				// An unfinished saved turn cannot prove a current work/question phase.
				status := v.State
				if status == "working" || status == "waiting" {
					status = "running"
				}
				recs = append(recs, native.Record{Agent: "dsh", SessionID: v.ID, HomeID: v.HomeID, Cwd: v.Cwd, State: status, EndReason: v.EndReason, UpdatedAt: v.ActivityAt})
			}
		}
	}
	// Legacy records predate home identity. Only the default home can interpret
	// them, and a newer scoped observation for that same thread takes precedence.
	if transcript.DefaultCodexHome() {
		scoped := map[string]bool{}
		for _, r := range recs {
			if r.Agent == "codex" && r.HomeID == transcript.CodexHomeID() {
				scoped[r.SessionID] = true
			}
		}
		filtered := recs[:0]
		for _, r := range recs {
			if r.Agent == "codex" && r.HomeID == "" && scoped[r.SessionID] {
				continue
			}
			filtered = append(filtered, r)
		}
		recs = filtered
	}
	if len(recs) == 0 {
		return nil
	}
	// A missing-ID or early submit hook cannot bootstrap a shared-directory
	// worker. Its real submitted rollout can still prove the exact delivery.
	for _, rec := range recs {
		if rec.Agent != "codex" || !nativeReadableScope(rec) {
			continue
		}
		intent, ok := resume.CodexBindingForSessionScoped(codexScope, rec.SessionID, now)
		if !ok {
			continue
		}
		for _, p := range tmuxPanes {
			if p.PaneID != intent.Pane || agents.KeyForLabel(p.Agent) != "codex" {
				continue
			}
			live, ok := resume.LiveCodexBindingTarget(p.PaneID)
			if !ok {
				break
			}
			if err := resume.CompleteCodexBindingScoped(codexScope, intent, live, rec.SessionID, now); err != nil {
				diag.For("radar").Info("codex.binding.deferred", "rollout binding awaits verified ownership", "pane", p.PaneID, "agent_session", rec.SessionID, "error", err)
			} else {
				diag.For("radar").Info("codex.binding.confirmed", "submitted rollout bound to its live Codex pane", "pane", p.PaneID, "agent_session", rec.SessionID)
			}
			break
		}
	}
	locations := map[string]string{}
	for _, p := range tmuxPanes {
		if agents.KeyForLabel(p.Agent) == "codex" {
			locations[p.PaneID] = p.Loc
		}
	}
	hasCodexNative := false
	for _, rec := range recs {
		if rec.Agent == "codex" {
			hasCodexNative = true
			break
		}
	}
	resume.ReconcileCodexProcesses(codexScope, recs, locations, now)
	if hasCodexNative {
		rc.invalidateLive()
	}
	observed := observedConversations(codexScope, locations, now)
	inTmux := map[string]bool{}
	for _, a := range terminalAttachments() {
		inTmux[a.HomeID+"\x00"+a.SessionID] = true
	}
	for i := range tmuxPanes {
		p := &tmuxPanes[i]
		if rec, ok := rc.boundResumePane(p.PaneID, p.Loc, p.Agent); ok {
			inTmux[rec.HomeID+"\x00"+rec.SessionID] = true
		} else if view, ok := observed[p.PaneID]; ok {
			p.observedConversation = &view
			inTmux[view.HomeID+"\x00"+view.SessionID] = true
		}
	}
	var out []Pane
	titles := make(map[string]map[string]string)
	type processKey struct {
		pid         int
		comm, start string
	}
	backends := map[processKey]bool{}
	isSharedBackend := func(r native.Record) bool {
		key := processKey{r.PID, r.Comm, r.ProcessStart}
		backend, known := backends[key]
		if !known {
			backend = sharedCodexBackend(r)
			backends[key] = backend
		}
		return backend
	}
	for _, r := range recs {
		if inTmux[r.HomeID+"\x00"+r.SessionID] {
			continue
		}
		// A shared Codex backend PID also serves transient helper calls. A
		// matching persisted rollout is required before showing an external
		// conversation in this home; early hooks can surface on the next poll.
		// Do not merge IDs by title, cwd, backend PID or session-tree ancestry.
		if r.Agent == "codex" && nativeReadableScope(r) && len(codexScope.Paths(r.SessionID)) == 0 {
			continue
		}
		name, icon := displayForKey(r.Agent, profiles)
		project, branch := gitInfo(r.Cwd)
		// The session's own last logged message (tmux-free); 0 when nothing is
		// persisted yet. Drives the idle "finished N ago" AND gates Adopt: a session
		// with no on-disk conversation can't be resumed ("No conversation found"), so
		// don't offer Adopt for it.
		lastMsg := int64(0)
		if nativeReadableScope(r) {
			lastMsg = scopedLastMessageTime(codexScope, r.Agent, r.SessionID)
		}
		// Positive-evidence gate: a native row must point at something REAL — a
		// recorded live process (PID) or an on-disk conversation (lastMsg). A record
		// with neither is an agent-internal helper call's residue (Codex's
		// ambient-suggestions generator / safety classifier fire full pane-less hook
		// lifecycles; the ones whose payload never carries the helper prompt slip
		// past hook.go's fingerprint filter) — a row nobody can focus, kill, or
		// adopt. Rather than show a convincing fake, show nothing: a REAL session
		// out-waits this gate (Claude's hook records its PID; Codex's rollout exists
		// from the session's first message, so at most its pre-first-message seconds
		// are unlisted).
		if r.PID == 0 && lastMsg == 0 {
			continue
		}
		var rowTitle string
		if r.Agent == "agy" {
			if nativeReadableScope(r) {
				rowTitle = transcript.AgySessionTitle(r.SessionID)
			}
		} else {
			if _, loaded := titles[r.Agent]; !loaded {
				titles[r.Agent] = transcript.SessionTitles(r.Agent)
			}
			rowTitle = nativeTitle(r, titles[r.Agent])
		}
		status, since := nativeStatus(codexScope, r)
		if status == "idle" && lastMsg > 0 {
			since = lastMsg
		}
		client := ""
		codexVerified := false
		if r.Agent == "codex" {
			if nativeReadableScope(r) {
				identity, ok := codexScope.CodexIdentityFor(r.SessionID)
				codexVerified = ok
				client = identity.CreationClient
			} else {
				client = r.CreationClient
			}
		}
		if r.Agent == "dsh" && nativeReadableScope(r) {
			ref, err := conversation.Resolve(r.SessionID, r.HomeID)
			codexVerified = err == nil && ref.Agent == "dsh"
		}
		currentClient := ""
		if conversation.Supports(r.Agent) {
			currentClient = "unconfirmed"
		}
		var follow *sessionpolicy.Settings
		role := roleForCwd(r.Cwd)
		if conversation.Supports(r.Agent) {
			role = "" // A desktop conversation sharing HQ cwd is not the HQ process.
			v := sessionpolicy.Settings{}
			if nativeReadableScope(r) && codexVerified {
				v = sessionpolicy.GetFor(r.Agent, r.SessionID)
				follow = &v
			}
		}
		// A live shared daemon is not a live frontend. Completed unfollowed
		// observations remain history, including late callbacks after worker reap.
		// Preserve the record/consent and fresh work, waits, legacy CLI processes.
		if status == "working" {
			if at, closed := closedFrontendTurn(codexScope, r, now); closed && isSharedBackend(r) {
				status, since = "idle", at
			}
		}
		if (r.Agent == "codex" || r.Agent == "dsh") && status == "idle" && (follow == nil || !follow.HQ) {
			noFrontend := r.PID <= 0
			if r.Agent == "codex" && !noFrontend {
				noFrontend = isSharedBackend(r)
			}
			if noFrontend {
				continue
			}
		}
		// errored-idle, as for a tmux row: when the transcript reader finds the session's
		// last message is an error (today a readable Claude log ending on an API error;
		// a missing or unreadable log, or another agent's, reads as no error), the row
		// shows ⚠, not ✓. A StopFailure leaves the record idle either way.
		var errored bool
		var errorText string
		if status == "idle" && nativeReadableScope(r) {
			errored, errorText = scopedLastMessageError(r.Agent, r.SessionID)
		}
		completionID, completedAt := nativeCompletion(r, status, codexScope)
		out = append(out, Pane{
			Agent: name, Status: status, Confirmed: completionID != "", CompletionID: completionID, CompletedAt: completedAt, source: "native",
			Errored: errored, ErrorText: errorText,
			EndReason: failedTurnOutcome(nativeTurnOutcomeScoped(codexScope, r), errored),
			Task:      rowTitle,
			cwd:       r.Cwd, role: role,
			terminal:   r.Terminal,
			launchHost: r.LaunchHost.Display(), client: client, Follow: follow, homeID: r.HomeID, currentClient: currentClient, canReadConversation: conversation.Supports(r.Agent) && nativeReadableScope(r) && codexVerified,
			project: project, branch: branch, icon: icon,
			activityAt: r.UpdatedAt, Since: since,
			sessionID: r.SessionID, adoptable: adoptRefusal(r.Agent, status, lastMsg, client) == "",
		})
	}
	return out
}

// StatusOnlyDesktop excludes unselected desktop sessions from managed attention.
func (p Pane) StatusOnlyDesktop() bool {
	return p.source == "native" && (p.currentClient == "unconfirmed" || p.client == "chatgpt_desktop") && (p.Follow == nil || !p.Follow.HQ)
}

// DesktopNotifications is independent of HQ observation.
func (p Pane) DesktopNotifications() bool { return p.Follow != nil && p.Follow.HQ && p.Follow.Notify }

// DesktopClient exposes only the verified client identity.
func (p Pane) DesktopClient() string {
	if p.currentClient != "" {
		return p.currentClient
	}
	return p.client
}

// NativeStatus is a native session's status as the radar shows it, and since when: the
// hook's last state, except that Codex may complete a native turn without a usable Stop
// hook. Its rollouts are session-keyed, so a newer completion or abort there is stronger
// evidence than the last working hook for this same session.
func NativeStatus(r native.Record) (status string, since int64) {
	return nativeStatus(nil, r)
}

// Ignore timestamps beyond the same clock tolerance used for pane completion.
// Preserve ambiguity so a conflicting boundary can veto stale completion proof.
func nativeCodexEvent(scope *transcript.CodexPathScope, r native.Record) transcript.CodexTurnEvent {
	if r.Agent != "codex" || !nativeReadableScope(r) {
		return transcript.CodexTurnEvent{}
	}
	e := scope.CodexLastTurnEvent(r.SessionID)
	if e.At.IsZero() || e.At.After(time.Now().Add(time.Second)) || e.At.Unix() < r.UpdatedAt {
		return transcript.CodexTurnEvent{}
	}
	return e
}

func nativeStatus(scope *transcript.CodexPathScope, r native.Record) (status string, since int64) {
	if r.State == "working" {
		e := nativeCodexEvent(scope, r)
		if !e.Ambiguous && (e.Kind == "task_complete" || e.Kind == "turn_aborted") && e.At.Unix() > r.UpdatedAt {
			return "idle", e.At.Unix()
		}
	}
	return r.State, r.UpdatedAt
}

func failedTurnOutcome(reason string, errored bool) string {
	if errored {
		return "error"
	}
	return reason
}

func nativeTurnOutcomeScoped(scope *transcript.CodexPathScope, r native.Record) string {
	e := nativeCodexEvent(scope, r)
	if !e.Ambiguous && e.At.Unix() > r.UpdatedAt {
		switch e.Kind {
		case "turn_aborted":
			return "interrupted"
		case "task_complete":
			return ""
		}
	}
	return r.EndReason
}

// AdoptRefusal says why a native session may not be moved into tmux NOW, or "" when it
// may. It is the one answer for the radar's Adopt control and for `gtmux adopt`, which
// asks again right before it creates anything: a row shown as adoptable can start a turn
// before the click lands, and the command can be typed with any id (%12, 2026-10-06; the
// command used to check only the desktop client and resumability).
//
// The reasons: "handoff-unavailable" (Codex exclusive control cannot be verified),
// "not-resumable" (the agent cannot resume by id), "busy" (mid-turn, working or
// waiting: resuming it would fight the live instance), "no-conversation" (nothing on
// disk yet, so a resume would find no conversation).
func AdoptRefusal(r native.Record) string {
	status, _ := NativeStatus(r)
	return adoptRefusal(r.Agent, status, transcript.LastMessageTime(r.Agent, r.SessionID), nativeClient(r))
}

func adoptRefusal(agent, status string, lastMsg int64, client string) string {
	switch {
	case !resume.Resumable(agent):
		return "not-resumable"
	case status != "idle":
		return "busy"
	case lastMsg <= 0:
		return "no-conversation"
	case agent == "codex":
		return "handoff-unavailable"
	}
	return ""
}

func nativeClient(r native.Record) string {
	return nativeClientScoped(nil, r)
}

func nativeClientScoped(scope *transcript.CodexPathScope, r native.Record) string {
	if r.Agent == "codex" {
		if !nativeReadableScope(r) {
			return r.CreationClient
		}
		if scope != nil {
			return scope.CodexClient(r.SessionID)
		}
		return transcript.CodexClient(r.SessionID)
	}
	return ""
}

// displayForKey maps a hook agent key (claude/codex/…) to its profile display
// name + icon (matching on the profile's command list), else the raw key.
//
// The icon goes through IconFor rather than reading `p.Icon` directly, and that is the
// whole point: a profile carries an icon PATH only for an agent that ships a desktop app
// (Claude, Cursor), while Codex — a CLI with no .app — relies on IconFor's fallback to the
// committed PNG. Reading p.Icon raw returned "" for exactly those agents,
// so every NATIVE Codex row arrived at the phone with no icon field and rendered as the
// neutral "Cx" monogram, while the same agent in a tmux pane (which has always gone
// through IconFor) showed its real mark two rows above.
func displayForKey(key string, profiles []agentProfile) (name, icon string) {
	for _, p := range profiles {
		for _, c := range p.Commands {
			if c == key {
				return p.Name, IconFor(p.Name, profiles)
			}
		}
	}
	// No profile claims this key. It is still the AGENT KEY, so the committed icon can be
	// looked up directly — a sensed agent gtmux has no profile for still gets its mark.
	if m, ok := agents.For(key); ok && m.NativeReader != "" {
		return m.Label, BuiltinIconPath(m.Key)
	}
	return key, BuiltinIconPath(key)
}

// sortPanes orders the radar: status groups first (waiting → working → idle/running),
// then within the FINISHED (idle) group most-recently-finished first (its `since` is
// frozen at last activity, so the order stays stable — no jumping), and every other
// group by location (a stable, familiar layout).
func sortPanes(panes []Pane) {
	sort.SliceStable(panes, func(i, j int) bool {
		// Watched (non-agent) rows always sort BELOW every agent row — they're a
		// secondary, opt-in presence, never competing with "who needs you".
		if panes[i].Watched != panes[j].Watched {
			return !panes[i].Watched
		}
		if ri, rj := statusRank(panes[i].Status), statusRank(panes[j].Status); ri != rj {
			return ri < rj
		}
		if panes[i].Status == "idle" && panes[j].Status == "idle" && panes[i].Since != panes[j].Since {
			return panes[i].Since > panes[j].Since
		}
		return panes[i].Loc < panes[j].Loc
	})
}

// activeQuietGrace is how long a pane may go quiet with a turn marker still on it
// before the marker stops being believed.
//
// The polarity is the opposite of the waiting mark's, because the states are: an agent
// blocked on you sits still, so activity NEWER than the mark means it moved on; an agent
// working repaints its status line every second or two, so activity that has STOPPED is
// what says the turn is over. Generous on purpose — a missing end-of-turn event is a
// hook fault, and the honest reading of "a turn began and nothing ended it" is that it
// is still running.
const activeQuietGrace int64 = 10 * 60 // seconds

// turnInProgress reports whether the hook says this pane is mid-turn: an active marker
// that the pane's own activity has not contradicted.
func turnInProgress(id string, activityAt, now int64) bool {
	if FileMtime(state.ActivePath(id)) == 0 {
		return false // no marker: nothing claimed here (a hook-less agent, always)
	}
	if activityAt <= 0 || now <= 0 {
		return true // nothing to contradict it with
	}
	return now-activityAt <= activeQuietGrace
}

// waitStaleGrace is how far a pane's activity may postdate its waiting mark before
// the mark is treated as obsolete. A real wait leaves the pane quiet (activity ≈ the
// mark); activity well after it means the agent resumed, or the pane id was reused
// across a tmux restart and inherited an orphan mark from a prior incarnation.
const waitStaleGrace int64 = 15 * 60 // seconds

// waitMarkStale reports whether a pane's waiting mark is obsolete — the pane's tmux
// window activity is newer than the mark by more than the grace. Guards against the
// "waiting 9d" orphan-mark case (window_activity is coarse, hence the grace).
func waitMarkStale(id string, activityAt int64) bool {
	if activityAt <= 0 {
		return false
	}
	mt := FileMtime(state.WaitingPath(id))
	return mt > 0 && activityAt > mt+waitStaleGrace
}

// resolveWaiting decides a pane's DISPLAYED status from its raw (title/frame) status
// and its hook waiting mark, returning the resolved status and whether the caller
// should delete the mark. "Waiting is HOOK-DRIVEN": a fresh mark is authoritative.
//
//   - Fresh mark (hasMark && !stale): the pane is blocked on you — show "waiting"
//     even if its title read "working" (a spinner TITLE freezes on its last frame
//     while the agent is blocked on a prompt, so it can't be trusted). The ONE
//     exception is a pane that is DEMONSTRABLY live-working (screen changing / CPU
//     burning): the user just answered and the approved tool is running, so show
//     "working" and let the agent's own PostToolUse→Resumed hook (or staleness)
//     clear the mark — never clear it here (the first poll after a prompt appears
//     also reads live-working, and clearing then drops the mark before the approval
//     card shows). liveWorking is a thunk so the frame/CPU sample is taken only when
//     it can matter (a working title over a fresh mark).
//   - Stale mark (hasMark && stale): a genuine orphan — a resumed turn whose Resumed
//     hook was missed, or a mark inherited when a tmux restart reused this pane id
//     (the "waiting 9d" bug). Keep the raw status and tell the caller to clear it.
//   - No mark: keep the raw status untouched here. The later, Codex-only live-menu
//     fallback is deliberately narrower than inferring a wait from any numbered
//     prose list; it exists for ownerless permission hooks.
func resolveWaiting(status string, hasMark, stale bool, liveWorking, askOnScreen func() bool) (out string, clearMark bool) {
	switch {
	case hasMark && !stale:
		// The live-working escape means ANSWERED: you picked an option, the approved tool
		// is running, and the mark has not been cleared yet. What proves it was answered
		// is that the question is GONE from the screen.
		//
		// Without that last check a pane that is still ASKING reads as working, because a
		// blocked agent keeps repainting (its footer counts tokens and elapsed time) and a
		// frame diff cannot tell that from computing. Measured 2026-09-02 23:50 on a real
		// pane: "Allow reads outside the working directories? 1/2/3" sat on screen, the
		// hook had recorded kind=permission at 23:49:30, and the app still said working
		// two minutes later. A screen heuristic must not overrule what the agent's own
		// hook reported.
		if status == "working" && liveWorking() && !askOnScreen() {
			return status, false
		}
		return "waiting", false
	case hasMark:
		return status, true
	default:
		return status, false
	}
}

// roleForCwd marks the supervisor (中控) session: a pane whose working dir is the
// hq home (see `gtmux hq`) carries role:"supervisor" so surfaces can pin or badge
// it. Cwd-keyed on purpose — robust to tmux session renames — and symlink-normalized
// (tmux reports physical paths). This is only the FIRST pass: applyRolePrecedence
// then withdraws the role from every cwd-matched pane whenever a `gtmux hq`-stamped
// pane exists, so a worker parked in the HQ home never impersonates the supervisor.
func roleForCwd(cwd string) string {
	if hqpane.SameDir(cwd, state.HQHome()) {
		return "supervisor"
	}
	return ""
}

func statusRank(s string) int {
	switch s {
	case "waiting":
		return 0 // needs you now — most urgent
	case "working":
		return 1
	case "idle":
		return 2 // finished a turn: yours to read
	default:
		return 3 // running: a pane with no agent turn to speak of
	}
}

// AgentsJSONBytes marshals the live agents into the stable `gtmux agents --json`
// array (no colors, no screen-scraping). Shared by the CLI command and the
// remote server (internal/server) so both speak one byte-identical contract.
func PaneAgentsJSONBytes(paneID string) ([]byte, error) {
	return agentsJSONBytes(GatherPaneAgents(paneID))
}

func AgentsJSONBytes() ([]byte, error) {
	return agentsJSONBytes(GatherAgents())
}

// AgentsJSONBytesFromPanes marshals a caller-supplied pane slice into the
// stable `gtmux agents --json` array contract.
func AgentsJSONBytesFromPanes(panes []Pane) ([]byte, error) {
	return agentsJSONBytes(panes)
}

func agentsJSONBytes(panes []Pane) ([]byte, error) {
	out := make([]agentJSON, 0, len(panes))
	for _, p := range panes {
		src := p.source
		if src == "" {
			src = "tmux"
		}
		out = append(out, agentJSON{
			PaneID: p.PaneID, Session: p.session, Window: p.window, Pane: p.pane,
			Loc: p.Loc, Agent: p.Agent, Status: p.Status, Task: p.Task,
			Latest: p.Latest, Activity: p.Activity,
			LaunchHost: p.launchHost, HomeID: p.homeID, CreationClient: p.client, CurrentClient: p.currentClient, CanReadConversation: p.canReadConversation,
			Source: src, Role: p.role, Project: p.project, Branch: p.branch, Terminal: p.terminal, Client: p.client, Tab: p.tab,
			ActivityAt: p.activityAt, Since: p.Since, SinceUncertain: p.SinceUncertain, Icon: p.icon,
			ObservedConversation: p.observedConversation, SessionID: p.sessionID, Adoptable: p.adoptable, Follow: p.Follow,
			Error: p.Errored, ErrorText: p.ErrorText,
			Bg: p.Bg, BgCount: p.BgCount, BgText: p.BgText, BgItems: p.BgItems,
			QueuedPrompts: p.QueuedPrompts,
			UsageWarn:     p.usageWarn,
			InMode:        p.inMode,
			Detached:      p.detached,
			Watched:       p.Watched,
			NeedsReview:   p.NeedsReview,
			ReviewSource:  p.ReviewSource,
			ReviewAt:      p.ReviewAt,
		})
	}
	return json.MarshalIndent(out, "", "  ")
}

// subtreeUse sums resident memory (MB) and %CPU over root's process tree: the figure
// `gtmux resource` attributes to an agent, read from the radar's own process table so a
// digest runs no second ps.
func subtreeUse(root int, procs map[int]procInfo, children map[int][]int) (rssMB int, cpu float64) {
	var rssKB int
	seen := map[int]bool{}
	queue := []int{root}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if seen[pid] {
			continue
		}
		seen[pid] = true
		if info, ok := procs[pid]; ok {
			rssKB += info.rssKB
			cpu += info.pcpu
		}
		queue = append(queue, children[pid]...)
	}
	return rssKB / 1024, float64(int(cpu*10+0.5)) / 10
}

func nativeReadableScope(r native.Record) bool {
	if r.Agent == "dsh" {
		return r.HomeID == dsh.HomeID()
	}
	return r.Agent != "codex" || r.HomeID == transcript.CodexHomeID() || r.HomeID == "" && transcript.DefaultCodexHome()
}
func nativeTitle(r native.Record, titles map[string]string) string {
	if !nativeReadableScope(r) {
		return ""
	}
	return titles[r.SessionID]
}

func (p Pane) NativeHomeID() string { return p.homeID }

// LaunchHostDisplay is historical display context, independent of control evidence.
func (p Pane) LaunchHostDisplay() *launchhost.Display { return p.launchHost }
