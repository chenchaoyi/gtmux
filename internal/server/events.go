package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// eventsInterval is how often the hub re-snapshots agents to diff for changes.
// Kept in step with the watch TUI's cadence (internal/app/watch.go watchInterval)
// so the live dashboard and the remote stream observe at the same rate.
const eventsInterval = 1500 * time.Millisecond

// pingInterval is the SSE heartbeat period; it keeps idle connections (and any
// intermediary proxy) from timing the stream out.
const pingInterval = 20 * time.Second

// renudgeInterval is how long a pane may sit `waiting` on the user before the hub
// re-emits its alert (and re-pushes) — so an agent stalled for a decision while
// you're away doesn't go unnoticed. Re-nudges repeat every interval until you act.
const renudgeInterval = 5 * time.Minute

// slowTickInterval paces the resource/limits evaluator (df/ps/memory sampling +
// the resource·warn/limits·warn nudge) — much slower than the SSE tick.
const slowTickInterval = 20 * time.Second

// liveActivityBeat is how often a healthy-but-idle serve re-pushes the last tally to
// refresh the Live Activity stale-date. Under liveActivityStale (40m) so the card never
// goes stale while the server lives; a dead server stops beating and the card dims.
//
// It is ALSO the recovery floor. A push is sent only when the tally CHANGES and its
// failure was, until 2026-09-10, discarded — so one push lost to a phone that was
// briefly unreachable left the card stale until the next change or this beat. At 30
// minutes that was half an hour of a wrong lock screen; measured on this fleet the whole
// channel carries about one push a minute, so beating six times as often costs nothing
// worth counting. The next beat that is delivered corrects the card; five minutes is how
// often a beat is tried, not a bound on how long a card can stay wrong.
const liveActivityBeat = 5 * time.Minute

// fastTickInterval paces the HQ nudge drain. A wake queued behind a half-typed HQ
// draft is flushed on the next empty box, and this ticker is its unconditional
// backstop — so the wait is ~3s rather than the slow tick's 20s, which is paced by
// resource sampling the drain has nothing to do with. A quiet queue costs one
// readdir (the callback is cheap-gated), so the fast cadence is nearly free.
const fastTickInterval = 3 * time.Second

// AgentStatus is the lean per-pane snapshot the events loop diffs — a subset of
// the full `agents --json` contract. The REST GET /api/agents remains the one
// authoritative payload; SSE only signals "something changed, refetch".
type AgentStatus struct {
	PaneID string
	Agent  string
	Loc    string
	Task   string
	Status string // working | waiting | idle | running
	Since  int64  // epoch seconds the current state started (relative-time line); 0 if unknown
	Role   string // "supervisor" for the HQ pane, else "" — a meta-layer excluded from the worker tally/headline
	// SessionID is a native session's agent session id (an agent outside tmux; PaneID is
	// then ""), "" for a tmux row.
	HomeID         string
	SessionID      string
	Client         string
	FollowRevision int64
	StatusOnly     bool
	Notify         bool
	EndReason      string // interrupted | error suppress the successful-completion alert
	Errored        bool   // true when the pane settled on an error (transcript or StopFailure)
	ErrorText      string // short error summary for push and UI surfacing
	Bg             bool   // true when an idle pane still owns running background commands/subagents
	BgCount        int    // number of active background tasks
	BgText         string // short background task label
	BgSig          string // comparable digest of structured bg_items so live item updates trigger SSE rev
	// Confirmed is true only when the idle state has lifecycle evidence
	// (a hook-written finish marker or a native transcript boundary). Screen/CPU
	// inference is useful for the radar display, but is not enough to push "done".
	Confirmed    bool
	CompletionID string
	CompletedAt  int64  // Unix nanoseconds of the verified completion
	Instance     string // exact pane/session incarnation, not its display title
	NeedsReview  bool
	ReviewSource string
	ReviewAt     int64
}

func (a AgentStatus) explicitNotifyConsent() bool {
	return a.Client == "chatgpt_desktop" || a.Client == "unconfirmed"
}

// key is the row's identity from one tick to the next: its pane, or for a native session
// (which has none) its session id. Keyed by PaneID alone, every native row was "", so the
// last one overwrote the others and a second session's status was read as the first's:
// two unchanged native sessions, idle and working, raised a false "done" on the next tick
// (%12, 2026-10-06). PaneID itself keeps its meaning: a native row has no pane to type to.
func (a AgentStatus) key() string {
	if a.PaneID == "" && a.SessionID != "" {
		if a.HomeID != "" {
			return "native:" + a.HomeID + ":" + a.SessionID
		}
		return "native:" + a.SessionID
	}
	return a.PaneID
}

// Alert is a status transition worth surfacing: a pane that just started
// waiting on the user ("waiting") or finished its turn ("done"). It is both an
// SSE `alert` event (for an in-app banner) and the trigger for a push (later).
type Alert struct {
	Pane         string `json:"pane"`
	Kind         string `json:"kind"` // "waiting" | "done" | "error"
	Agent        string `json:"agent"`
	Loc          string `json:"loc"`
	Task         string `json:"task"`
	ErrorText    string `json:"error_text,omitempty"`
	HomeID       string `json:"home_id,omitempty"`
	SessionID    string `json:"session_id,omitempty"`
	Client       string `json:"client,omitempty"`
	Since        int64  `json:"since,omitempty"`
	PromptID     string `json:"prompt_id,omitempty"`
	Repeat       bool   `json:"repeat,omitempty"` // a re-nudge: still waiting, not a fresh transition
	CompletionID string `json:"-"`                // internal delivery guard; no wire-contract change
	Instance     string `json:"-"`
}

// Tally is the lock-screen Live Activity's content: the per-status counts plus the
// name of the agent that needs you (the headline). Pushed to the activity (via the
// relay) whenever it changes so the lock screen stays current with the app closed.
type Tally struct {
	Waiting        int
	Working        int
	Idle           int
	Errored        int
	Bg             int
	Running        int
	WaitingTitle   string // the waiting agent's prompt/task (detail line)
	WaitingSession string // the waiting agent's session name (bold headline)
	WaitingPane    string // the waiting agent's pane id (deep-link target)
	WaitingAgent   string // the waiting agent's display/key name
	// Items is the top few in-flight sessions to LIST concretely on the lock screen
	// (waiting first, then errored, working, bg, running — most-recent first), so the
	// activity shows real session names + a relative time, not just a count.
	Items []TallyItem
	More  int
}

// TallyItem is one listed session in the Live Activity (a session name + its
// status + when its state started). Since is the epoch the item entered its
// current state; the Live Activity widget renders the relative time LOCALLY from
// it (auto-updating on the lock screen), so a mere clock tick no longer counts as
// a tally change — pushes fire only on substantive changes.
type TallyItem struct {
	Title  string `json:"title"`
	Status string `json:"status"` // waiting | error | working | bg | running
	Since  int64  `json:"since"`  // epoch seconds the state started; 0 if unknown
	PaneID string `json:"paneId,omitempty"`
	Agent  string `json:"agent,omitempty"`
}

// tallyMaxItems is how many sessions the Live Activity lists before "+N more".
const tallyMaxItems = 3

// maxRenudges caps repeated waiting notifications per waiting episode (stepped 1x, 1x, 3x).
const maxRenudges = 3

// topTallyItems is the two-bucket convenience wrapper kept for callers and tests
// that only pass waiting and working rows.
func topTallyItems(waiters, workers []AgentStatus) ([]TallyItem, int) {
	return topTallyItemsFull(waiters, nil, workers, nil, nil)
}

// topTallyItemsFull builds the listed sessions: waiting, errored, working, bg, running — each
// most-recent-first, capped at tallyMaxItems. Waiters are sorted in-place so callers can
// read waiters[0] as the exact same headline item as Items[0].
func topTallyItemsFull(waiters, errored, workers, bgRows, running []AgentStatus) ([]TallyItem, int) {
	byRecent := func(s []AgentStatus) {
		sort.SliceStable(s, func(i, j int) bool { return s[i].Since > s[j].Since }) // newest first
	}
	byRecent(waiters)
	byRecent(errored)
	byRecent(workers)
	byRecent(bgRows)
	byRecent(running)

	type tagged struct {
		a      AgentStatus
		status string
	}
	ordered := make([]tagged, 0, len(waiters)+len(errored)+len(workers)+len(bgRows)+len(running))
	for _, a := range waiters {
		ordered = append(ordered, tagged{a, "waiting"})
	}
	for _, a := range errored {
		ordered = append(ordered, tagged{a, "error"})
	}
	for _, a := range workers {
		ordered = append(ordered, tagged{a, "working"})
	}
	for _, a := range bgRows {
		ordered = append(ordered, tagged{a, "bg"})
	}
	for _, a := range running {
		ordered = append(ordered, tagged{a, "running"})
	}

	items := make([]TallyItem, 0, tallyMaxItems)
	for _, entry := range ordered {
		if len(items) >= tallyMaxItems {
			break
		}
		a := entry.a
		title := a.Task
		if title == "" && entry.status == "error" && a.ErrorText != "" {
			title = a.ErrorText
		}
		if title == "" && entry.status == "bg" && a.BgText != "" {
			title = a.BgText
		}
		if title == "" {
			title = waitSession(a)
		}
		if title == "" {
			title = a.Agent
		}
		items = append(items, TallyItem{Title: title, Status: entry.status, Since: a.Since, PaneID: a.PaneID, Agent: a.Agent})
	}
	more := len(ordered) - len(items)
	if more < 0 {
		more = 0
	}
	return items, more
}

// tallyEqual compares two tallies (Tally has a slice, so it isn't `==`-comparable).
func tallyEqual(a, b Tally) bool {
	if a.Waiting != b.Waiting || a.Working != b.Working || a.Idle != b.Idle ||
		a.Errored != b.Errored || a.Bg != b.Bg || a.Running != b.Running ||
		a.WaitingTitle != b.WaitingTitle || a.WaitingSession != b.WaitingSession ||
		(a.WaitingPane != "" && b.WaitingPane != "" && a.WaitingPane != b.WaitingPane) ||
		(a.WaitingAgent != "" && b.WaitingAgent != "" && a.WaitingAgent != b.WaitingAgent) ||
		a.More != b.More || len(a.Items) != len(b.Items) {
		return false
	}
	for i := range a.Items {
		ai, bi := a.Items[i], b.Items[i]
		if ai.Title != bi.Title || ai.Status != bi.Status || ai.Since != bi.Since ||
			(ai.PaneID != "" && bi.PaneID != "" && ai.PaneID != bi.PaneID) ||
			(ai.Agent != "" && bi.Agent != "" && ai.Agent != bi.Agent) {
			return false
		}
	}
	return true
}

// sseEvent is one named Server-Sent Event ready to frame onto the wire.
type sseEvent struct {
	name string
	data []byte
}

// ClientInfo identifies one live remote viewer (an /api/events SSE connection):
// a paired phone (Name from the enroll roster, Kind "phone") or an anonymous
// browser mirror (Kind "browser", Platform inferred from the User-Agent). It is
// surfaced so the Mac can show WHO is connected, not just how many. IP/Platform
// stay best-effort (blank behind a tunnel that hides them).
type ClientInfo struct {
	Name        string `json:"name,omitempty"`     // enrolled phone name; "" for a browser
	Kind        string `json:"kind"`               // "phone" | "browser"
	Platform    string `json:"platform,omitempty"` // e.g. "Safari · macOS" (browsers)
	IP          string `json:"ip,omitempty"`       // best-effort remote address (no port)
	ConnectedAt int64  `json:"connectedAt"`        // unix seconds the SSE stream opened
	// DeviceID is the enrolled device's stable id (phones only), used server-side to
	// collapse a device's multiple/overlapping SSE connections into ONE roster row.
	// Not serialized — the roster file only reports the deduped identity.
	DeviceID string `json:"-"`
}

// dedupKey groups a device's connections so the roster shows one row per device:
// a phone by its stable enrolled id (a reconnect behind a tunnel can leave the
// prior connection lingering), a browser by ip+platform.
func (c ClientInfo) dedupKey() string {
	if c.Kind == "phone" && c.DeviceID != "" {
		return "p|" + c.DeviceID
	}
	return c.Kind + "|" + c.Name + "|" + c.Platform + "|" + c.IP
}

// hub fans agent-status changes out to all connected SSE clients. A single
// background loop snapshots agents every eventsInterval, diffs against the
// previous snapshot, and broadcasts: an `agents` event (with a monotonically
// increasing rev) when the set/status changes, and an `alert` event on each
// clientsHeartbeatInterval paces unchanged remote-clients.json heartbeat writes.
// Kept strictly below legacy GtmuxBar's 8s staleness window (newer GtmuxBar uses
// 20s) so mixed CLI/menu-bar versions never falsely read serve as dead.
const clientsHeartbeatInterval = 5 * time.Second

// waiting/done transition. onAlert (optional) lets a push manager hook the same
// transitions without re-deriving them.
type hub struct {
	statuses          func() []AgentStatus
	onAlert           func(Alert)
	onWaitingResolved func(pane, sessionID, homeID string)
	onTally           func(Tally)        // fired when the status tally changes (Live Activity push)
	onTallyBeat       func(Tally)        // periodic re-push of the last tally, to refresh the Live Activity stale-date
	onClientBack      func()             // a phone reconnected: hand it the current tally (its card may be behind)
	onClients         func([]ClientInfo) // fired with the live remote-viewer roster (who's connected)
	interval          time.Duration
	onSlowTick        func()           // resource/limits evaluator, single-goroutine (no nudge race)
	onFastTick        func()           // HQ nudge drain, same goroutine — cheap-gated, ~3s
	fastEvery         time.Duration    // onFastTick's cadence (fastTickInterval; tests shorten it)
	renudge           time.Duration    // re-alert a still-waiting pane after this long
	now               func() time.Time // injectable clock (tests)

	// serverModeSig reports the server-mode signature the slow tick last read; a change
	// becomes an `awake` event. modeMu serializes checkServerMode across the single-flight
	// slow-tick goroutine and direct test calls.
	serverModeSig     func() string
	modeMu            sync.Mutex
	lastServerModeSig string
	slowRunning       atomic.Bool

	mu   sync.Mutex
	subs map[chan sseEvent]ClientInfo
	rev  int
	prev map[string]AgentStatus
	// waitAlertAt[pane] is when we last alerted that pane is waiting; waitAlertCount[pane]
	// counts re-nudges sent for the current waiting episode (capped at maxRenudges).
	// Touched only inside tick() (serial), so they need no extra lock.
	waitAlertAt    map[string]time.Time
	waitAlertCount map[string]int
	pendingDone    map[string]AgentStatus // observed work awaiting its completion evidence
	lastDone       map[string]string      // completion generations already observed, including startup
	// lastTally / tallyKnown drive Live Activity push-on-change. Touched only in
	// tick() (serial).
	lastTally       Tally
	tallyKnown      bool
	lastClientsBeat time.Time
	started         bool
}

// waitSession is the session name for a waiting agent — the part of loc before
// ':' (e.g. "dev-workspace" from "dev-workspace:1.0"), else the whole loc, else
// the agent name. Shown as the Live Activity's bold headline (WHERE to look).
func waitSession(a AgentStatus) string {
	if i := indexByte(a.Loc, ':'); i > 0 {
		return a.Loc[:i]
	}
	if a.Loc != "" {
		return a.Loc
	}
	return a.Agent
}

func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

func newHub(statuses func() []AgentStatus, interval time.Duration, onAlert func(Alert)) *hub {
	return &hub{
		statuses:       statuses,
		onAlert:        onAlert,
		interval:       interval,
		fastEvery:      fastTickInterval,
		renudge:        renudgeInterval,
		now:            time.Now,
		subs:           map[chan sseEvent]ClientInfo{},
		waitAlertAt:    map[string]time.Time{},
		waitAlertCount: map[string]int{},
	}
}

func (h *hub) renudgeDelay(sent int) time.Duration {
	if sent >= 2 {
		return 3 * h.renudge
	}
	return h.renudge
}

// subscribe registers a new client channel (buffered so a momentarily slow
// reader doesn't block the broadcast). info carries the viewer's identity so the
// roster reflects WHO connected, not just a count.
func (h *hub) subscribe(info ClientInfo) chan sseEvent {
	ch := make(chan sseEvent, 16)
	h.mu.Lock()
	h.subs[ch] = info
	h.lastClientsBeat = time.Time{}
	snap := h.snapshotLocked()
	h.mu.Unlock()
	h.emitClients(snap)
	// A phone that has just (re)connected may be holding a lock-screen card from
	// before it went away — nothing re-sends on its own, and the next push waits for
	// the fleet to change. Its arrival is the one moment we know its card might be
	// behind, so answer it with the current tally.
	// (Through the push manager's own copy: `h.lastTally` belongs to the run goroutine
	// and this is an HTTP handler's.)
	if info.Kind == "phone" && h.onClientBack != nil {
		h.onClientBack()
	}
	return ch
}

// unsubscribe removes and closes a client channel. Safe against a concurrent
// broadcast: both hold h.mu, so no send races the close.
func (h *hub) unsubscribe(ch chan sseEvent) {
	h.mu.Lock()
	if _, ok := h.subs[ch]; ok {
		delete(h.subs, ch)
		close(ch)
	}
	h.lastClientsBeat = time.Time{}
	snap := h.snapshotLocked()
	h.mu.Unlock()
	h.emitClients(snap)
}

// snapshotLocked returns a stable-sorted copy of the connected clients (oldest
// connection first, then by name) so the roster file doesn't churn on map order.
// Caller must hold h.mu.
func (h *hub) snapshotLocked() []ClientInfo {
	// Collapse a device's multiple/overlapping connections into one entry — a phone
	// behind a tunnel reconnects (network blips / app resumes) and its prior SSE
	// connection can linger, so without this the same phone shows up several times.
	// Keep the most-recent connection's timestamp.
	best := map[string]ClientInfo{}
	for _, info := range h.subs {
		k := info.dedupKey()
		if cur, ok := best[k]; !ok || info.ConnectedAt > cur.ConnectedAt {
			best[k] = info
		}
	}
	out := make([]ClientInfo, 0, len(best))
	for _, info := range best {
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ConnectedAt != out[j].ConnectedAt {
			return out[i].ConnectedAt < out[j].ConnectedAt
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// emitClients reports the live remote-viewer roster to the app so it can surface
// WHO is connected. Called outside h.mu.
func (h *hub) emitClients(list []ClientInfo) {
	if h.onClients != nil {
		h.onClients(list)
	}
}

// clientsSnapshot returns the current remote-viewer roster (locking wrapper).
func (h *hub) clientsSnapshot() []ClientInfo {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.snapshotLocked()
}

// currentRev returns the latest agents revision (for a client's initial sync).
func (h *hub) currentRev() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.rev
}

// broadcast delivers ev to every subscriber, dropping it for any whose buffer is
// full (a wedged client must never stall the loop or other clients).
func (h *hub) broadcast(ev sseEvent) {
	h.mu.Lock()
	for ch := range h.subs {
		select {
		case ch <- ev:
		default:
		}
	}
	h.mu.Unlock()
}

// bumpAgents increments the agents SSE revision and broadcasts a refresh hint
// without emitting any alert or push notification.
func (h *hub) bumpAgents() {
	h.mu.Lock()
	h.rev++
	rev := h.rev
	h.mu.Unlock()
	h.broadcast(agentsEvent(rev))
}

// tick takes one snapshot, diffs it against the previous, and broadcasts the
// resulting events. Exposed (unexported) for deterministic unit tests; the
// background run loop just calls it on a timer.
func (h *hub) tick() {
	if h.statuses == nil {
		return
	}
	cur := h.statuses()
	curMap := make(map[string]AgentStatus, len(cur))
	now := h.now()

	h.mu.Lock()
	prev := h.prev
	h.mu.Unlock()

	changed := prev == nil // first observation always publishes an initial rev
	tally := Tally{}
	var waiters, errored, workers, bgRows, running []AgentStatus // collected to LIST the top in-flight sessions
	for _, a := range cur {
		curMap[a.key()] = a
		// The supervisor (HQ) is a META layer — it never counts toward the WORKER
		// fleet tally the lockscreen shows, and never sets the "who's waiting"
		// headline (that headline is about the workers).
		if a.Role != "supervisor" && !a.StatusOnly {
			switch a.Status {
			case "waiting":
				tally.Waiting++
				waiters = append(waiters, a)
			case "working":
				tally.Working++
				workers = append(workers, a)
			case "running":
				tally.Running++
				running = append(running, a)
			case "idle":
				if a.Errored {
					tally.Errored++
					errored = append(errored, a)
				} else if a.Bg {
					tally.Bg++
					bgRows = append(bgRows, a)
				} else {
					tally.Idle++
				}
			}
		}
		p, existed := prev[a.key()]
		if !existed || p != a {
			changed = true
		}
		if h.completionReady(a, p, existed) {
			h.emitAlert(Alert{Pane: a.PaneID, Kind: "done", Agent: a.Agent, Loc: a.Loc, Task: a.Task, SessionID: a.SessionID, HomeID: a.HomeID, Client: a.Client, Since: a.Since, CompletionID: a.CompletionID, Instance: a.Instance})
		}
		if prev != nil && a.Role != "supervisor" && !a.StatusOnly && (!a.explicitNotifyConsent() || a.Notify) &&
			a.Status == "idle" && a.Errored &&
			(!existed || !p.Errored) {
			h.emitAlert(Alert{Pane: a.PaneID, Kind: "error", Agent: a.Agent, Loc: a.Loc, Task: a.Task, ErrorText: a.ErrorText, SessionID: a.SessionID, HomeID: a.HomeID, Client: a.Client, Since: a.Since})
		}
		// ALERTS are worker events too. hq-meta-layer took the supervisor out of the
		// tally and the headline but left this loop alerting for it, so HQ still pushed
		// notifications worded and routed exactly like a worker's — for a session the
		// radar deliberately no longer lists as one. Getting a push for something you
		// cannot find in the list is the contradiction that made the meta-layer read as
		// broken rather than as a layer.
		//
		// The change-detection above is untouched: `changed` still flips for the
		// supervisor, so the app's HQ card stays live. Only the ALERT — the push — is
		// withheld. A supervisor-specific notification is a separate design (a distinct
		// category in the supervisor's own voice), not this one wearing worker clothes.
		if a.Role == "supervisor" || a.StatusOnly || (a.explicitNotifyConsent() && !a.Notify) {
			delete(h.waitAlertAt, a.key())
			delete(h.waitAlertCount, a.key())
		} else if a.Status == "waiting" {
			al := Alert{Pane: a.PaneID, Kind: "waiting", Agent: a.Agent, Loc: a.Loc, Task: a.Task, SessionID: a.SessionID, HomeID: a.HomeID, Client: a.Client, Since: a.Since}
			last, tracked := h.waitAlertAt[a.key()]
			sent := h.waitAlertCount[a.key()]
			switch {
			case prev != nil && ((!a.explicitNotifyConsent() && (!existed || p.Status != "waiting")) || (a.explicitNotifyConsent() && existed && !p.StatusOnly && p.Notify && p.Status != "waiting")):
				// fresh transition into waiting (skip the very first snapshot so a
				// reconnect doesn't replay every agent as a new alert)
				h.emitAlert(al)
				h.waitAlertAt[a.key()] = now
				h.waitAlertCount[a.key()] = 0
			case !tracked:
				// already waiting at first observation — start the clock, don't alert
				h.waitAlertAt[a.key()] = now
				h.waitAlertCount[a.key()] = 0
			case sent < maxRenudges && now.Sub(last) >= h.renudgeDelay(sent):
				// still waiting after the re-nudge interval → alert again (capped at maxRenudges)
				al.Repeat = true
				h.emitAlert(al)
				h.waitAlertAt[a.key()] = now
				h.waitAlertCount[a.key()] = sent + 1
			}
		} else {
			if _, wasWaiting := h.waitAlertAt[a.key()]; wasWaiting {
				delete(h.waitAlertAt, a.key())
				delete(h.waitAlertCount, a.key())
				if h.onWaitingResolved != nil {
					h.onWaitingResolved(a.PaneID, a.SessionID, a.HomeID)
				}
			}
		}
	}
	for id, old := range prev { // a pane that disappeared is also a change
		if _, ok := curMap[id]; !ok {
			changed = true
			if _, wasWaiting := h.waitAlertAt[id]; wasWaiting {
				delete(h.waitAlertAt, id)
				delete(h.waitAlertCount, id)
				if h.onWaitingResolved != nil {
					h.onWaitingResolved(old.PaneID, old.SessionID, old.HomeID)
				}
			}
			delete(h.pendingDone, id)
			delete(h.lastDone, id)
		}
	}

	// List the top in-flight sessions (waiting first, then errored, working, bg, running;
	// most-recent first). Sort waiters BEFORE picking the headline so WaitingSession /
	// WaitingTitle / WaitingPane match Items[0] exactly.
	tally.Items, tally.More = topTallyItemsFull(waiters, errored, workers, bgRows, running)
	if len(waiters) > 0 {
		top := waiters[0]
		tally.WaitingTitle = top.Task
		tally.WaitingSession = waitSession(top)
		tally.WaitingPane = top.PaneID
		tally.WaitingAgent = top.Agent
	}

	// Push the Live Activity tally when it changes (counts, headline, or the listed
	// items). Fired outside the lock; the push manager forwards it async to the relay.
	if h.onTally != nil && (!h.tallyKnown || !tallyEqual(tally, h.lastTally)) {
		h.lastTally = tally
		h.tallyKnown = true
		h.onTally(tally)
	}

	// Heartbeat the remote-viewer indicator while clients are connected, paced to
	// clientsHeartbeatInterval so steady-state ticks avoid rewriting
	// remote-clients.json every 1.5s while keeping the file fresh for the menu bar.
	if snap := h.clientsSnapshot(); len(snap) > 0 {
		h.mu.Lock()
		due := h.lastClientsBeat.IsZero() || now.Sub(h.lastClientsBeat) >= clientsHeartbeatInterval
		if due {
			h.lastClientsBeat = now
		}
		h.mu.Unlock()
		if due {
			h.emitClients(snap)
		}
	}

	h.mu.Lock()
	h.prev = curMap
	if changed {
		h.rev++
		rev := h.rev
		h.mu.Unlock()
		h.broadcast(agentsEvent(rev))
		return
	}
	h.mu.Unlock()
}

// emitAlert broadcasts an SSE alert and invokes the push hook (if any).
func (h *hub) emitAlert(a Alert) {
	if data, err := json.Marshal(a); err == nil {
		h.broadcast(sseEvent{name: "alert", data: data})
	}
	if h.onAlert != nil {
		h.onAlert(a)
	}
}

// awakeEvent tells an OWNER client that the server-mode state changed, or that a request
// to change it was accepted: re-read GET /api/awake. It carries no state of its own, so
// the document stays the one authority, and a client must not take the event — or a 200
// to its own off request — as "off". It is a hint, not a delivery guarantee: a full
// client queue drops it, and a Mac that actually sleeps drops the stream with it, so the
// client also re-reads when the stream reconnects.
func awakeEvent() sseEvent {
	return sseEvent{name: "awake", data: []byte("{}")}
}

// checkServerMode turns a changed server-mode signature into an `awake` event. The first
// reading only sets the baseline: a client that connects reads the state anyway, and an
// empty signature (nothing read yet) is not a state.
func (h *hub) checkServerMode() {
	if h.serverModeSig == nil {
		return
	}
	sig := h.serverModeSig()
	if sig == "" {
		return
	}
	h.modeMu.Lock()
	prev := h.lastServerModeSig
	h.lastServerModeSig = sig
	h.modeMu.Unlock()
	if prev != "" && sig != prev {
		h.broadcast(awakeEvent())
	}
}

func (h *hub) runSlowTickAsync() {
	if h.onSlowTick == nil && h.serverModeSig == nil {
		return
	}
	if !h.slowRunning.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer h.slowRunning.Store(false)
		if h.onSlowTick != nil {
			h.onSlowTick()
		}
		h.checkServerMode()
	}()
}

// agentsEvent frames an `agents` change signal carrying the new revision.
func agentsEvent(rev int) sseEvent {
	return sseEvent{name: "agents", data: []byte(fmt.Sprintf(`{"rev":%d}`, rev))}
}

// run drives tick on h.interval and a heartbeat on pingInterval until ctx is
// done. Started once by the server; a no-op if already running.
func (h *hub) run(ctx context.Context) {
	h.mu.Lock()
	if h.started {
		h.mu.Unlock()
		return
	}
	h.started = true
	h.mu.Unlock()

	h.tick() // publish an initial snapshot immediately
	t := time.NewTicker(h.interval)
	ping := time.NewTicker(pingInterval)
	slow := time.NewTicker(slowTickInterval)
	fast := time.NewTicker(h.fastEvery)
	beat := time.NewTicker(liveActivityBeat)
	defer t.Stop()
	defer ping.Stop()
	defer slow.Stop()
	defer fast.Stop()
	defer beat.Stop()
	h.runSlowTickAsync()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			h.tick()
		case <-ping.C:
			h.broadcast(sseEvent{name: "ping", data: []byte("{}")})
		case <-slow.C:
			h.runSlowTickAsync()
		case <-fast.C:
			if h.onFastTick != nil {
				h.onFastTick()
			}
		case <-beat.C:
			// Keepalive: re-push the last tally so a healthy-but-idle server keeps the
			// Live Activity stale-date fresh. h.lastTally is touched only in this run
			// goroutine (tick + here), so no lock is needed.
			if h.onTallyBeat != nil && h.tallyKnown {
				h.onTallyBeat(h.lastTally)
			}
		}
	}
}

// handleEvents streams Server-Sent Events: an initial `agents` sync, then live
// `agents`/`alert`/`awake`/`ping` events until the client disconnects (`alert` and
// `awake` never to a guest).
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, errBody("streaming unsupported"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := s.hub.subscribe(s.clientInfo(r))
	defer s.hub.unsubscribe(ch)

	// A guest is a SCOPED viewer, not the owner's notification surface: `alert`
	// events carry a pane's session/agent/task, which would leak sessions outside
	// the guest's view allowlist. Guests still get `agents` (a rev bump → they
	// re-fetch the FILTERED /api/agents) and `ping`.
	guest := callerScope(r.Context()) == scopeGuest

	// Immediately sync the just-connected client to the current revision so it
	// fetches /api/agents without waiting for the next change.
	if writeSSE(w, agentsEvent(s.hub.currentRev())) != nil {
		return
	}
	flusher.Flush()
	opened := time.Now()
	s.recordAccess(r, "live_open", http.StatusOK, 0)
	defer func() { s.recordAccess(r, "live_close", http.StatusOK, time.Since(opened)) }()

	ctx := r.Context()
	tok := bearerToken(r)
	recheckToken := tok != "" && s.deps.Enroll != nil &&
		subtle.ConstantTimeCompare([]byte(tok), []byte(s.cfg.Token)) != 1
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			if recheckToken {
				if _, valid := s.deps.Enroll.TokenScope(tok); !valid {
					return
				}
			}
			if guest && (ev.name == "alert" || ev.name == "awake") {
				// Don't leak non-viewable sessions to a guest, nor the machine-level
				// server-mode state, which a guest may not read at all.
				continue
			}
			// A failed write means the client is gone even if the context wasn't
			// cancelled (proxy/tunnel keeps the upstream open) — return so the
			// deferred unsubscribe reaps this connection instead of it lingering as
			// a duplicate in the roster. The 20s ping is what forces this check.
			if writeSSE(w, ev) != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// clientInfo derives a viewer's identity from the (already-authenticated)
// request: an enrolled phone (its roster Name) when it presents a device token,
// else an anonymous browser (platform sniffed from the User-Agent). Best-effort —
// a blank name/platform just renders as a generic viewer.
func (s *Server) clientInfo(r *http.Request) ClientInfo {
	info := ClientInfo{Kind: "browser", ConnectedAt: time.Now().Unix(), IP: clientIP(r)}
	if s.deps.Enroll != nil {
		if d, ok := s.deps.Enroll.DeviceByToken(bearerToken(r)); ok {
			info.Kind = "phone"
			info.Name = d.Name
			info.DeviceID = d.ID
			// The phone sends its OS tag (e.g. "iOS 17.5") live per-connection, so
			// it stays correct after an OS update (unlike the enroll-frozen name).
			info.Platform = sanitizeClientTag(r.Header.Get("X-Gtmux-Client"))
			return info
		}
	}
	info.Platform = browserPlatform(r.Header.Get("User-Agent"))
	return info
}

// clientPlatform is the lean platform string for the paired-device roster: the phone's
// self-reported tag ("iOS 17.5") if present, else the browser sniffed from the
// User-Agent ("Safari · macOS"). "" when neither is known.
func (s *Server) clientPlatform(r *http.Request) string {
	if tag := sanitizeClientTag(r.Header.Get("X-Gtmux-Client")); tag != "" {
		return tag
	}
	return browserPlatform(r.Header.Get("User-Agent"))
}

// sanitizeClientTag cleans the phone's self-reported "X-Gtmux-Client" tag before
// it's shown in the Mac's UI: keep only a short, printable "iOS 17.5"-shaped
// string (letters/digits/dot/space), so a hostile client can't inject control
// characters or a wall of text into the roster row.
func sanitizeClientTag(s string) string {
	var b strings.Builder
	for _, r := range s {
		if b.Len() >= 24 {
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == ' ':
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// bearerToken extracts the token from an "Authorization: Bearer <t>" header.
func bearerToken(r *http.Request) string {
	const prefix = "Bearer "
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, prefix) {
		return strings.TrimPrefix(h, prefix)
	}
	return ""
}

// clientIP returns the viewer's address (no port), best-effort. Behind the
// always-on tunnel RemoteAddr is localhost, so the real client rides in
// X-Forwarded-For — in the entry our own proxy wrote, which is the last one.
func clientIP(r *http.Request) string {
	peer := r.RemoteAddr
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		peer = host
	}
	// X-Forwarded-For is only as trustworthy as the hop that set it, and the only hop
	// gtmux controls is its own tunnel client — which reaches serve over LOOPBACK. From
	// anyone else the header is just a string the caller chose.
	//
	// It used to be trusted unconditionally. Measured on a live serve: a request from
	// this machine carrying `X-Forwarded-For: 8.8.8.8` made the paired-device roster
	// report 8.8.8.8 as where that device connected from. The roster exists so an
	// address that should not be there can be spotted — a field anyone on the network
	// can write is worse than no field.
	//
	// And of that header only the LAST entry is ours. Cloudflare appends the address it saw
	// to whatever the caller sent, and the self-hosted tunnel's Caddy replaces the header
	// with a single entry, so on both paths the rightmost entry is the one our proxy wrote
	// and everything to its left is the caller's choice. This took the leftmost as "the
	// original client", which lets one caller be a new stranger on every request: the
	// redeem limiter keys on this, and one client rotating that entry used up the whole
	// machine's allowance of wrong codes alone (found 2026-09-22).
	if isLoopback(peer) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			last := xff
			if i := strings.LastIndexByte(xff, ','); i >= 0 {
				last = xff[i+1:]
			}
			if last = strings.TrimSpace(last); last != "" {
				return last
			}
		}
	}
	return peer
}

// isLoopback reports whether an address is this machine talking to itself — the only
// place a forwarded-for header can have come from something gtmux runs.
func isLoopback(host string) bool {
	if host == "" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return host == "localhost"
}

// browserPlatform sniffs a coarse, human-readable "<Browser> · <OS>" label from a
// User-Agent — enough to tell two browser mirrors apart, not to fingerprint. Order
// matters: Edge/Chrome UAs also contain "Safari"/"Chrome".
func browserPlatform(ua string) string {
	if ua == "" {
		return ""
	}
	browser := ""
	// The token whose number is the browser's own version. Order matters: every
	// Chromium browser also says "Chrome", and Safari says it too.
	token := ""
	switch {
	case strings.Contains(ua, "EdgiOS/"):
		browser, token = "Edge", "EdgiOS/"
	case strings.Contains(ua, "EdgA/"):
		browser, token = "Edge", "EdgA/"
	case strings.Contains(ua, "Edg/"):
		browser, token = "Edge", "Edg/"
	case strings.Contains(ua, "OPR/"), strings.Contains(ua, "Opera"):
		browser, token = "Opera", "OPR/"
	case strings.Contains(ua, "FxiOS/"):
		browser, token = "Firefox", "FxiOS/"
	case strings.Contains(ua, "Firefox"):
		browser, token = "Firefox", "Firefox/"
	case strings.Contains(ua, "CriOS/"):
		browser, token = "Chrome", "CriOS/"
	case strings.Contains(ua, "Chrome"):
		browser, token = "Chrome", "Chrome/"
	case strings.Contains(ua, "Safari"):
		// Safari's own version is in `Version/17.0`; its `Safari/605` is the WebKit
		// build, which is not what a person means by "which Safari".
		browser, token = "Safari", "Version/"
	}
	if v := majorVersion(ua, token); v != "" {
		browser += " " + v
	}
	os := ""
	switch {
	case strings.Contains(ua, "iPhone"):
		os = "iPhone"
	case strings.Contains(ua, "iPad"):
		os = "iPad"
	case strings.Contains(ua, "Android"):
		os = "Android"
	case strings.Contains(ua, "Mac OS X"), strings.Contains(ua, "Macintosh"):
		os = "macOS"
	case strings.Contains(ua, "Windows"):
		os = "Windows"
	case strings.Contains(ua, "Linux"):
		os = "Linux"
	}
	switch {
	case browser != "" && os != "":
		return browser + " · " + os
	case browser != "":
		return browser
	default:
		return os
	}
}

// writeSSE frames one event in the text/event-stream format. Returns the write
// error so the handler can drop a dead connection (the client vanished but its
// context wasn't cancelled — common behind a proxy/tunnel) instead of leaking it.
func writeSSE(w http.ResponseWriter, ev sseEvent) error {
	_, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.name, ev.data)
	return err
}

// majorVersion pulls the leading number that follows `token` in a User-Agent — the major
// only, because the rest is noise to a reader ("Chrome 141", not "Chrome 141.0.7390.65")
// and a device row has no room for it.
//
// Bounded on purpose: a User-Agent is attacker-controlled text that ends up in the Mac's
// UI, so this reads at most 4 digits and stops at the first non-digit.
func majorVersion(ua, token string) string {
	if token == "" {
		return ""
	}
	i := strings.Index(ua, token)
	if i < 0 {
		return ""
	}
	rest := ua[i+len(token):]
	end := 0
	for end < len(rest) && end < 4 && rest[end] >= '0' && rest[end] <= '9' {
		end++
	}
	return rest[:end]
}
