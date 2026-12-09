package app

import (
	"context"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resume"
)

const restoreSerialBudget = 1500 * time.Millisecond
const restoreSerialPoll = 50 * time.Millisecond
const restoreSerialMaxObservations = 32
const restoreSettlePoll = 200 * time.Millisecond
const restoreSettleMaxObservations = 50

// restoreSettleBudget bounds the post-launch confirmation window. It is a var so
// offline unit tests with static shell stubs can shorten wall-clock waits.
var restoreSettleBudget = 8 * time.Second

func restoreSerialLess(loc, pane, otherLoc, otherPane string) bool {
	if loc != otherLoc {
		return loc < otherLoc
	}
	return pane < otherPane
}

// canonicalRestoreAgentKey normalizes either a manifest label ("Antigravity",
// "Claude Code") or a command/key ("agy", "claude", "codex") to its canonical key.
func canonicalRestoreAgentKey(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if k := agents.KeyForLabel(s); k != "" {
		return k
	}
	low := strings.ToLower(s)
	if k := agents.CommandKeys()[low]; k != "" {
		return k
	}
	return low
}

// agentConfirmsByHook reports whether this agent emits a fresh startup hook or
// managed/native binding record on resume without waiting for the first user turn.
// Hook-reporting agents wait up to the settle budget for exact conversation
// confirmation; other agents (such as Antigravity `agy`) can exit settle early as
// soon as their expected process is verified alive in the exact target pane.
func agentConfirmsByHook(agent string) bool {
	switch canonicalRestoreAgentKey(agent) {
	case "claude", "codex":
		return true
	default:
		return false
	}
}

// resumeAttemptProcessRunning checks whether the exact target pane at the exact
// locator is no longer sitting at a shell and is running the expected agent binary.
// This never claims exact conversation identity; it distinguishes a live launched
// agent process from a shell-stuck startup timeout.
func resumeAttemptProcessRunning(a resumeAttempt, snap map[string]radar.LivePaneAgent) bool {
	if a.Pane == "" || a.Loc == "" || a.Record.Agent == "" || len(snap) == 0 {
		return false
	}
	live, ok := snap[a.Pane]
	if !ok || live.Loc != a.Loc || live.DriverKey == "" || isShellCommand(live.Command) {
		return false
	}
	want := canonicalRestoreAgentKey(a.Record.Agent)
	got := canonicalRestoreAgentKey(live.DriverKey)
	return want != "" && got == want
}

// No lease or mutex spans observation, publication, or a cancellable timer.
// Every eligible pane shares the former fleet-wide 1.5s grace budget.
type restoreSerialGate struct {
	ctx            context.Context
	mode           resumeMode
	slots          int
	remaining      time.Duration
	settleBudget   time.Duration
	settlePoll     time.Duration
	stopped        bool
	now            func() time.Time
	pause          func(context.Context, time.Duration) bool
	observe        func(resumeAttempt) bool
	observeProcess func(resumeAttempt) bool
	refreshProcs   func()
	publish        func(resumeAttempt)
	stop           func() bool
}

func newRestoreSerialGate(ctx context.Context, mode resumeMode, slots int) *restoreSerialGate {
	var liveSnap map[string]radar.LivePaneAgent
	return &restoreSerialGate{ctx: ctx, mode: mode, slots: slots, remaining: restoreSerialBudget,
		settleBudget: restoreSettleBudget, settlePoll: restoreSettlePoll,
		now: time.Now, pause: pauseRestoreSerial,
		observe: func(a resumeAttempt) bool {
			current, live := resume.LoadLive(a.Loc)
			return resumeAttemptConfirmed(a, current, live)
		},
		refreshProcs: func() {
			liveSnap = radar.LivePaneAgents()
		},
		observeProcess: func(a resumeAttempt) bool {
			return resumeAttemptProcessRunning(a, liveSnap)
		},
		publish: func(resumeAttempt) {}, stop: func() bool { return false },
	}
}

func pauseRestoreSerial(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (g *restoreSerialGate) cancelled() bool {
	if g.stopped || g.ctx.Err() != nil || g.stop() {
		g.stopped = true
	}
	return g.stopped
}

// run is also the production ordering seam: start cannot run for B until A's
// publication and ready/launching/timeout/cancel decision have returned.
func (g *restoreSerialGate) run(start func() (resumeAttempt, bool)) (resumeAttempt, bool) {
	if g.cancelled() {
		return resumeAttempt{}, false
	}
	slots := g.slots
	if slots < 1 {
		slots = 1
	}
	if g.slots > 0 {
		g.slots--
	}
	a, sent := start()
	if a.Pane == "" {
		return a, sent
	}
	g.publish(a)
	if g.mode != resumeAuto || (a.State != "pending" && a.State != "unknown" && a.State != "send-failed") {
		return a, sent
	}
	began := g.now()
	allowance := g.remaining / time.Duration(slots)
	deadline := began.Add(allowance)
	defer func() {
		spent := g.now().Sub(began)
		if spent < 0 {
			spent = 0
		}
		g.remaining -= spent
		if g.remaining < 0 {
			g.remaining = 0
		}
	}()
	confirmable := a.State == "pending"
	a.IssueState = a.State
	a.State = "startup-timeout"
	for observations := 0; observations < restoreSerialMaxObservations; observations++ {
		if g.cancelled() {
			a.State = "cancelled"
			break
		}
		// The attempt must retain pending for the native confirmation CAS.
		pending := a
		pending.State = "pending"
		if confirmable && g.observe(pending) {
			a.State = "confirmed"
			break
		}
		// Observe once after the last pause, including at the deadline.
		left := deadline.Sub(g.now())
		if left <= 0 {
			break
		}
		if left > restoreSerialPoll {
			left = restoreSerialPoll
		}
		if !g.pause(g.ctx, left) {
			g.stopped = true
			a.State = "cancelled"
			break
		}
	}
	if confirmable && a.State == "startup-timeout" {
		pending := a
		pending.State = "pending"
		if !agentConfirmsByHook(a.Record.Agent) && g.observeProcess != nil {
			if g.refreshProcs != nil {
				g.refreshProcs()
			}
			if g.observeProcess(pending) {
				a.State = "process-running"
			}
		}
		// When a post-launch settle pass will run, keep cleanly accepted sends in
		// calm "launching" state rather than emitting a premature timeout warning.
		if a.State == "startup-timeout" && g.settleBudget > 0 {
			a.State = "launching"
		}
	}
	g.publish(a)
	return a, sent
}

// settle runs a bounded post-launch confirmation pass over accepted submissions whose
// short serial window expired while the agent was still booting in parallel with later
// panes. Hook/bridge-reporting agents wait up to settleBudget for exact confirmation
// (falling back to process-running at budget expiry if their process is live); non-hook
// agents (such as agy) transition to process-running and exit waiting early once their
// expected process is verified alive. Uncertain deliveries (unknown or send-failed) are
// never polled or promoted.
func (g *restoreSerialGate) settle(attempts []resumeAttempt, onUpdate func(resumeAttempt)) []resumeAttempt {
	if g.mode != resumeAuto || g.settleBudget <= 0 {
		return nil
	}
	var waiting []int
	for i, a := range attempts {
		if a.IssueState == "pending" && (a.State == "launching" || a.State == "startup-timeout") {
			waiting = append(waiting, i)
		}
	}
	if len(waiting) == 0 {
		return nil
	}
	finalize := func(allowProcessCheck bool) []resumeAttempt {
		var resolved []resumeAttempt
		if allowProcessCheck && len(waiting) > 0 && g.observeProcess != nil {
			if g.refreshProcs != nil {
				g.refreshProcs()
			}
		}
		for _, idx := range waiting {
			if allowProcessCheck && g.observeProcess != nil {
				pending := attempts[idx]
				pending.State = "pending"
				if g.observeProcess(pending) {
					attempts[idx].State = "process-running"
					resolved = append(resolved, attempts[idx])
					if onUpdate != nil {
						onUpdate(attempts[idx])
					}
					continue
				}
			}
			if attempts[idx].State != "startup-timeout" {
				attempts[idx].State = "startup-timeout"
				if onUpdate != nil {
					onUpdate(attempts[idx])
				}
			}
		}
		return resolved
	}
	if g.cancelled() {
		return finalize(false)
	}
	poll := g.settlePoll
	if poll <= 0 {
		poll = restoreSettlePoll
	}
	deadline := g.now().Add(g.settleBudget)
	var settled []resumeAttempt
	for observations := 0; observations < restoreSettleMaxObservations && len(waiting) > 0; observations++ {
		if g.cancelled() {
			break
		}
		needProcSnap := false
		if g.observeProcess != nil {
			for _, idx := range waiting {
				if !agentConfirmsByHook(attempts[idx].Record.Agent) {
					needProcSnap = true
					break
				}
			}
		}
		if needProcSnap && g.refreshProcs != nil {
			g.refreshProcs()
		}
		still := waiting[:0]
		for _, idx := range waiting {
			pending := attempts[idx]
			pending.State = "pending"
			if g.observe(pending) {
				attempts[idx].State = "confirmed"
				settled = append(settled, attempts[idx])
				if onUpdate != nil {
					onUpdate(attempts[idx])
				}
				continue
			}
			if !agentConfirmsByHook(attempts[idx].Record.Agent) && g.observeProcess != nil && g.observeProcess(pending) {
				attempts[idx].State = "process-running"
				settled = append(settled, attempts[idx])
				if onUpdate != nil {
					onUpdate(attempts[idx])
				}
				continue
			}
			still = append(still, idx)
		}
		waiting = still
		if len(waiting) == 0 {
			break
		}
		left := deadline.Sub(g.now())
		if left <= 0 {
			break
		}
		if left > poll {
			left = poll
		}
		if !g.pause(g.ctx, left) {
			g.stopped = true
			break
		}
	}
	if len(waiting) > 0 {
		settled = append(settled, finalize(!g.stopped && !g.cancelled())...)
	}
	return settled
}
