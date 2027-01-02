package hq

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/dispatchbridge"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// AuditEventYielded is the audit event emitted whenever an L2 autonomous action aborts
// and yields to live commander activity (Proactive HQ Yield-to-Commander protocol).
// Uses the `gtmux:audit:` prefix so it is journaled for observability without creating
// unread attention debt.
const AuditEventYielded = "gtmux:audit:yielded"

// DefaultYieldMaxAgeSec is the default freshness TTL for an L2 autonomous action plan.
// If more than 30 seconds passed between HQ sensing state and executing the action,
// the plan is treated as stale and must yield for fresh reconciliation.
const DefaultYieldMaxAgeSec int64 = 30

// DefaultActiveFocusWindowSec is how recently a focused human client on the target
// pane/repo causes an L2 autonomous action to yield immediately.
const DefaultActiveFocusWindowSec int64 = 120

// DefaultActionLeaseTTLSec is the default metadata TTL for single-flight L2 action leases.
const DefaultActionLeaseTTLSec int64 = 120

// YieldRequest describes a planned L2 autonomous action that must clear the
// real-time Yield-to-Commander anti-collision guard before executing.
type YieldRequest struct {
	TargetPane           string
	TargetSession        string
	ObservedSeq          int64 // event-journal sequence when HQ decided the action
	PlannedAt            int64 // unix seconds when HQ planned the action
	Now                  int64 // current unix seconds
	MaxAgeSec            int64 // 0 defaults to DefaultYieldMaxAgeSec
	ActiveFocusWindowSec int64 // 0 defaults to DefaultActiveFocusWindowSec
}

// YieldSnapshot holds the fresh deterministic observations gathered right before
// executing an L2 autonomous action.
type YieldSnapshot struct {
	LatestUserInstructionSeq int64  // highest seq of user instruction on target pane/session
	PaneStatus               string // live radar status: working | waiting | idle | ""
	DraftPresent             bool   // true when target composer holds an unsubmitted draft
	ComposerClear            bool   // true when composer state was verified empty/safe
	UserFocused              bool   // true when an attached client is focused on target pane/session
	FocusIdleSec             int64  // seconds since last client activity (0 = active now)
	ActionLeaseHeld          bool   // true when another live worker holds the repo/branch action lease
}

// YieldVerdict is the deterministic outcome of CheckCommanderYield.
type YieldVerdict struct {
	Yield  bool   `json:"yield"`
	Reason string `json:"reason,omitempty"`
}

// CheckCommanderYield enforces the Yield-to-Commander real-time anti-collision
// protocol (docs/design/PROACTIVE-HQ.md): an L2 autonomous action MUST abort and
// yield immediately if the plan is stale, a newer user instruction landed in the
// target pane/session, the pane is busy, a draft/unclear composer is present, or a
// human client is actively focused on the target.
func CheckCommanderYield(req YieldRequest, snap YieldSnapshot) YieldVerdict {
	maxAge := req.MaxAgeSec
	if maxAge <= 0 {
		maxAge = DefaultYieldMaxAgeSec
	}
	focusWin := req.ActiveFocusWindowSec
	if focusWin <= 0 {
		focusWin = DefaultActiveFocusWindowSec
	}
	if req.PlannedAt > 0 && req.Now > 0 && req.Now-req.PlannedAt > maxAge {
		return YieldVerdict{Yield: true, Reason: "plan-stale"}
	}
	if snap.LatestUserInstructionSeq > req.ObservedSeq {
		return YieldVerdict{Yield: true, Reason: "user-instruction-after-plan"}
	}
	if snap.PaneStatus == "working" || snap.PaneStatus == "waiting" {
		return YieldVerdict{Yield: true, Reason: "pane-busy"}
	}
	if snap.DraftPresent || !snap.ComposerClear {
		return YieldVerdict{Yield: true, Reason: "draft-or-unclear-composer"}
	}
	if snap.UserFocused && snap.FocusIdleSec < focusWin {
		return YieldVerdict{Yield: true, Reason: "active-user-focus"}
	}
	if snap.ActionLeaseHeld {
		return YieldVerdict{Yield: true, Reason: "action-lease-held"}
	}
	return YieldVerdict{Yield: false}
}

var (
	acquireActionLeaseFn = AcquireActionLease
	yieldReachFn         = func(paneID string) (dispatch.ReachReason, bool) {
		return dispatch.Reach(dispatchbridge.DispatchIO(paneID))
	}
	yieldAgentDriverKeyFn = radar.AgentDriverKey
	yieldListClientsFn    = func() (string, error) {
		return tmux.Run("list-clients", "-F", "#{pane_id}\t#{session_name}\t#{client_activity}")
	}
)

// EnforceCommanderYield executes the complete pre-flight Yield-to-Commander protocol
// for an L2 autonomous action: acquires a single-flight repo/branch action lease
// before gathering fresh snapshot evidence (failing closed on any lease error),
// evaluates CheckCommanderYield, and on yield releases the lease and journals
// `gtmux:audit:yielded` (`yielded-to-user`) with zero side effects. Callers MUST
// invoke the returned release function (typically via defer) when Verdict.Yield is false.
func EnforceCommanderYield(
	req YieldRequest,
	repoRoot, branch, actionKind string,
	snapFn func(paneID, sessionName string, observedSeq int64) YieldSnapshot,
) (YieldVerdict, func()) {
	if req.Now <= 0 {
		req.Now = time.Now().Unix()
	}
	if req.ObservedSeq <= 0 {
		req.ObservedSeq = max(events.LatestSeq(), events.CurrentSeq())
	}
	if snapFn == nil {
		snapFn = GatherYieldSnapshot
	}

	var lease *ActionLease
	var verdict YieldVerdict
	if strings.TrimSpace(repoRoot) != "" && strings.TrimSpace(actionKind) != "" {
		l, err := acquireActionLeaseFn(repoRoot, branch, actionKind, DefaultActionLeaseTTLSec)
		if err != nil {
			reason := "action-lease-error"
			if errors.Is(err, ErrActionLeaseHeld) {
				reason = "action-lease-held"
			}
			verdict = YieldVerdict{Yield: true, Reason: reason}
		} else {
			lease = l
		}
	}
	release := func() {
		if lease != nil {
			_ = lease.Release()
			lease = nil
		}
	}

	if !verdict.Yield {
		snap := snapFn(req.TargetPane, req.TargetSession, req.ObservedSeq)
		verdict = CheckCommanderYield(req, snap)
	}
	if verdict.Yield {
		release()
		kind := strings.TrimSpace(actionKind)
		if kind == "" {
			kind = "l2-action"
		}
		events.Append(events.Record{
			Ts:      req.Now,
			Event:   AuditEventYielded,
			Pane:    req.TargetPane,
			Session: req.TargetSession,
			Summary: fmt.Sprintf("yielded-to-user (%s · %s)", kind, verdict.Reason),
		})
		return verdict, func() {}
	}
	return verdict, release
}

// PaneFocusIdle checks live tmux clients to report whether any attached human client is
// currently focused on paneID and returns the minimum idle seconds across matching clients.
func PaneFocusIdle(paneID string, now int64) (bool, int64) {
	paneID = strings.TrimSpace(paneID)
	if paneID == "" {
		return false, 0
	}
	if now <= 0 {
		now = time.Now().Unix()
	}
	raw, err := tmux.Run("list-clients", "-F", "#{pane_id}\t#{session_name}\t#{client_activity}")
	if err != nil {
		return false, 0
	}
	return parseFocusedClientIdle(raw, paneID, "", now)
}

// LatestUserInstructionSeqForTarget scans events after observedSeq for any user
// instruction targeting paneID or sessionName.
func LatestUserInstructionSeqForTarget(recs []events.Record, paneID, sessionName string) int64 {
	var latest int64
	for _, r := range recs {
		if r.Origin != "instruction" && r.Event != "UserPromptSubmit" {
			continue
		}
		matchPane := paneID != "" && r.Pane == paneID
		matchSession := sessionName != "" && (r.Session == sessionName || strings.HasPrefix(r.Loc, sessionName+":"))
		if !matchPane && !matchSession {
			continue
		}
		if r.Seq > latest {
			latest = r.Seq
		}
	}
	return latest
}

// GatherYieldSnapshot collects fresh event-journal, radar, composer, and tmux client
// focus evidence right before an L2 autonomous action runs.
func GatherYieldSnapshot(paneID, sessionName string, observedSeq int64) YieldSnapshot {
	return gatherYieldSnapshot(paneID, sessionName, observedSeq, func(snap *YieldSnapshot) {
		if paneID != "" {
			reason, ok := yieldReachFn(paneID)
			hasAgentComposer := yieldAgentDriverKeyFn(paneID) != ""
			applyPaneReachToSnapshot(snap, reason, ok, hasAgentComposer)
		}
	})
}

// Only the quota sheet uses a specialized composer check. Keep event,
// activity and focus checks in the same order on both paths.
func gatherYieldSnapshot(paneID, sessionName string, observedSeq int64, composer func(*YieldSnapshot)) YieldSnapshot {
	snap := YieldSnapshot{ComposerClear: true}
	recs, gap := events.ReadSince(observedSeq)
	if gap {
		// Fail closed on sequence gap: cannot prove no user instruction landed.
		snap.LatestUserInstructionSeq = observedSeq + 1
	} else {
		snap.LatestUserInstructionSeq = LatestUserInstructionSeqForTarget(recs, paneID, sessionName)
	}
	for _, p := range radar.CachedAgents() {
		if paneID != "" && p.PaneID == paneID {
			snap.PaneStatus = p.Status
			break
		}
	}
	composer(&snap)
	if paneID != "" || sessionName != "" {
		if raw, err := yieldListClientsFn(); err != nil {
			// Fail closed: when tmux client focus cannot be inspected, treat the
			// target as actively focused so L2 actions yield safely.
			snap.UserFocused = true
			snap.FocusIdleSec = 0
		} else {
			focused, minIdle := parseFocusedClientIdle(raw, paneID, sessionName, time.Now().Unix())
			if focused {
				snap.UserFocused = true
				snap.FocusIdleSec = minIdle
			}
		}
	}
	return snap
}

// applyPaneReachToSnapshot translates a dispatch.Reach probe into YieldSnapshot
// composer flags. Bare shells or exited panes have no agent composer, so
// ReachUnreadable does not falsely yield when no known agent driver is running;
// an actual draft, waiting menu, feedback survey, or copy-mode still blocks.
func applyPaneReachToSnapshot(snap *YieldSnapshot, reason dispatch.ReachReason, ok bool, hasAgentComposer bool) {
	if ok {
		return
	}
	switch reason {
	case dispatch.ReachDraft:
		snap.DraftPresent = true
		snap.ComposerClear = false
	case dispatch.ReachWaiting, dispatch.ReachCopyMode, dispatch.ReachFeedbackSurvey:
		snap.ComposerClear = false
	case dispatch.ReachUnreadable:
		if hasAgentComposer {
			snap.ComposerClear = false
		}
	default:
		snap.ComposerClear = false
	}
}

// parseFocusedClientIdle scans ALL attached tmux clients matching paneID or
// sessionName and returns the MINIMUM idle duration (fail-closed: the most
// recently active human client always wins).
func parseFocusedClientIdle(raw, paneID, sessionName string, now int64) (bool, int64) {
	focused := false
	var minIdle int64
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 3 {
			continue
		}
		if (paneID != "" && f[0] == paneID) || (sessionName != "" && f[1] == sessionName) {
			var idle int64
			var act int64
			if n, err := parseInt64(f[2], &act); err == nil && n == 1 && act > 0 && now >= act {
				idle = now - act
			}
			if !focused || idle < minIdle {
				focused = true
				minIdle = idle
			}
		}
	}
	return focused, minIdle
}

func parseInt64(s string, out *int64) (int, error) {
	var v int64
	if strings.TrimSpace(s) == "" {
		return 0, nil
	}
	for _, r := range strings.TrimSpace(s) {
		if r < '0' || r > '9' {
			return 0, nil
		}
		v = v*10 + int64(r-'0')
	}
	*out = v
	return 1, nil
}
