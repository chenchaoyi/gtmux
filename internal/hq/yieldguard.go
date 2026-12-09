package hq

import (
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/dispatchbridge"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// DefaultYieldMaxAgeSec is the default freshness TTL for an L2 autonomous action plan.
// If more than 30 seconds passed between HQ sensing state and executing the action,
// the plan is treated as stale and must yield for fresh reconciliation.
const DefaultYieldMaxAgeSec int64 = 30

// DefaultActiveFocusWindowSec is how recently a focused human client on the target
// pane/repo causes an L2 autonomous action to yield immediately.
const DefaultActiveFocusWindowSec int64 = 120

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
	if paneID != "" {
		if !dispatch.BoxEmpty(dispatchbridge.DispatchIO(paneID)) {
			snap.DraftPresent = true
			snap.ComposerClear = false
		}
	}
	if paneID != "" || sessionName != "" {
		if raw, err := tmux.Run("list-clients", "-F", "#{pane_id}\t#{session_name}\t#{client_activity}"); err == nil {
			focused, minIdle := parseFocusedClientIdle(raw, paneID, sessionName, time.Now().Unix())
			if focused {
				snap.UserFocused = true
				snap.FocusIdleSec = minIdle
			}
		}
	}
	return snap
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
