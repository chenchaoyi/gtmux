package hq

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// PresenceState classifies the commander's real-time interruptibility from zero-token
// platform HID idle and tmux activity signals (docs/design/PROACTIVE-HQ.md Phase 2).
type PresenceState string

const (
	PresenceDeepFocus  PresenceState = "deep_focus"
	PresenceBreakpoint PresenceState = "breakpoint"
	PresenceAvailable  PresenceState = "available"
	PresenceAway       PresenceState = "away"
)

// PresenceConfig tunes the deterministic presence state machine. Zero fields fall
// back to DefaultPresenceConfig.
type PresenceConfig struct {
	AwaySec             int64 // idle seconds before entering Away (default 300 = 5m)
	ReturnBreakpointSec int64 // minimum Away duration before return triggers Breakpoint (default 1200 = 20m)
	BreakpointWindowSec int64 // duration of a Breakpoint window (default 120 = 2m)
	DeepFocusIdleSec    int64 // max idle seconds considered active typing (default 90s)
	DeepFocusHoldSec    int64 // sustained active same-window duration to enter DeepFocus (default 180 = 3m)
}

// DefaultPresenceConfig returns the production presence thresholds.
func DefaultPresenceConfig() PresenceConfig {
	return PresenceConfig{
		AwaySec:             300,
		ReturnBreakpointSec: 1200,
		BreakpointWindowSec: 120,
		DeepFocusIdleSec:    90,
		DeepFocusHoldSec:    180,
	}
}

func (c PresenceConfig) normalized() PresenceConfig {
	d := DefaultPresenceConfig()
	if c.AwaySec <= 0 {
		c.AwaySec = d.AwaySec
	}
	if c.ReturnBreakpointSec <= 0 {
		c.ReturnBreakpointSec = d.ReturnBreakpointSec
	}
	if c.BreakpointWindowSec <= 0 {
		c.BreakpointWindowSec = d.BreakpointWindowSec
	}
	if c.DeepFocusIdleSec <= 0 {
		c.DeepFocusIdleSec = d.DeepFocusIdleSec
	}
	if c.DeepFocusHoldSec <= 0 {
		c.DeepFocusHoldSec = d.DeepFocusHoldSec
	}
	return c
}

// PresenceSample is one raw observation sampled during a serve slow tick.
type PresenceSample struct {
	Now                int64
	HIDIdleSec         int64
	HasHID             bool
	TmuxMinIdleSec     int64
	HasTmux            bool
	ActiveWindowKey    string // canonical "session:window:pane" of most-recent active client
	RecentPaneFinished bool   // true when a foreground non-HQ pane completed since last tick
}

// PresenceSnapshot is the persisted commander presence state.
type PresenceSnapshot struct {
	State            PresenceState `json:"state"`
	UpdatedAt        int64         `json:"updated_at"`
	StateSince       int64         `json:"state_since"`
	FocusWindowKey   string        `json:"focus_window_key,omitempty"`
	FocusSince       int64         `json:"focus_since,omitempty"`
	BreakpointUntil  int64         `json:"breakpoint_until,omitempty"`
	BreakpointReason string        `json:"breakpoint_reason,omitempty"`
	AwaySince        int64         `json:"away_since,omitempty"`
	HIDIdleSec       int64         `json:"hid_idle_sec,omitempty"`
	HasHID           bool          `json:"has_hid,omitempty"`
	TmuxMinIdleSec   int64         `json:"tmux_min_idle_sec,omitempty"`
	HasTmux          bool          `json:"has_tmux,omitempty"`
}

// IsValidPresenceState reports whether s is one of the four defined presence states.
func IsValidPresenceState(s PresenceState) bool {
	switch s {
	case PresenceDeepFocus, PresenceBreakpoint, PresenceAvailable, PresenceAway:
		return true
	default:
		return false
	}
}

// EstimatePresence computes the next PresenceSnapshot purely and deterministically
// from the previous snapshot and the current sample.
func EstimatePresence(prev PresenceSnapshot, sample PresenceSample, cfg PresenceConfig) PresenceSnapshot {
	cfg = cfg.normalized()
	now := sample.Now
	if now <= 0 {
		now = time.Now().Unix()
	}
	hidIdle := sample.HIDIdleSec
	if hidIdle < 0 {
		hidIdle = 0
	}
	tmuxIdle := sample.TmuxMinIdleSec
	if tmuxIdle < 0 {
		tmuxIdle = 0
	}

	out := prev
	out.UpdatedAt = now
	out.HIDIdleSec = hidIdle
	out.HasHID = sample.HasHID
	out.TmuxMinIdleSec = tmuxIdle
	out.HasTmux = sample.HasTmux

	// 1. Determine effective idle seconds: if both HID and tmux exist, use the minimum
	// (either local keyboard/mouse or remote SSH tmux input proves presence).
	hasSignal := sample.HasHID || sample.HasTmux
	effectiveIdle := int64(0)
	switch {
	case sample.HasHID && sample.HasTmux:
		effectiveIdle = hidIdle
		if tmuxIdle < effectiveIdle {
			effectiveIdle = tmuxIdle
		}
	case sample.HasHID:
		effectiveIdle = hidIdle
	case sample.HasTmux:
		effectiveIdle = tmuxIdle
	}

	// 2. Away check: sustained inactivity across all available signals, or missing
	// signal while already Away (e.g., transient ioreg timeout with no tmux clients).
	// Absence of telemetry must never fabricate a return-from-away breakpoint.
	isAway := (hasSignal && effectiveIdle >= cfg.AwaySec) || (!hasSignal && prev.State == PresenceAway)
	if isAway {
		if prev.State != PresenceAway {
			out.State = PresenceAway
			out.StateSince = now
			out.AwaySince = now - effectiveIdle
			if out.AwaySince < 0 {
				out.AwaySince = 0
			}
		} else {
			out.State = PresenceAway
			out.StateSince = prev.StateSince
			if prev.AwaySince > 0 {
				out.AwaySince = prev.AwaySince
			} else {
				out.AwaySince = prev.StateSince
			}
		}
		out.FocusWindowKey = ""
		out.FocusSince = 0
		out.BreakpointUntil = 0
		out.BreakpointReason = ""
		return out
	}

	// 3. Returning from extended Away triggers a Breakpoint delivery window.
	if prev.State == PresenceAway {
		awayDur := int64(0)
		if prev.AwaySince > 0 && now > prev.AwaySince {
			awayDur = now - prev.AwaySince
		} else if prev.StateSince > 0 && now > prev.StateSince {
			awayDur = now - prev.StateSince
		}
		out.AwaySince = 0
		if awayDur >= cfg.ReturnBreakpointSec {
			out.State = PresenceBreakpoint
			out.StateSince = now
			out.BreakpointUntil = now + cfg.BreakpointWindowSec
			out.BreakpointReason = "return-from-away"
			out.FocusWindowKey = sample.ActiveWindowKey
			out.FocusSince = now
			return out
		}
	}
	out.AwaySince = 0

	// 4. Cognitive breakpoints: foreground pane finished or active tmux window changed.
	winChanged := sample.ActiveWindowKey != "" && prev.FocusWindowKey != "" && sample.ActiveWindowKey != prev.FocusWindowKey
	if sample.RecentPaneFinished {
		out.State = PresenceBreakpoint
		out.StateSince = now
		out.BreakpointUntil = now + cfg.BreakpointWindowSec
		out.BreakpointReason = "pane-finished"
		out.FocusWindowKey = sample.ActiveWindowKey
		out.FocusSince = now
		return out
	}
	if winChanged && (!hasSignal || effectiveIdle < cfg.AwaySec) {
		out.State = PresenceBreakpoint
		out.StateSince = now
		out.BreakpointUntil = now + cfg.BreakpointWindowSec
		out.BreakpointReason = "window-switch"
		out.FocusWindowKey = sample.ActiveWindowKey
		out.FocusSince = now
		return out
	}

	// 5. Preserve an open Breakpoint window until it expires (unless sustained typing moved past it).
	if prev.State == PresenceBreakpoint && prev.BreakpointUntil > now {
		out.State = PresenceBreakpoint
		if out.FocusWindowKey == "" {
			out.FocusWindowKey = sample.ActiveWindowKey
			out.FocusSince = now
		}
		return out
	}
	out.BreakpointUntil = 0
	out.BreakpointReason = ""

	// 6. DeepFocus: active tmux client staying on the same window for >= DeepFocusHoldSec.
	if sample.HasTmux && sample.ActiveWindowKey != "" && tmuxIdle < cfg.DeepFocusIdleSec {
		if prev.FocusWindowKey == sample.ActiveWindowKey && prev.FocusSince > 0 {
			out.FocusWindowKey = sample.ActiveWindowKey
			out.FocusSince = prev.FocusSince
		} else {
			out.FocusWindowKey = sample.ActiveWindowKey
			out.FocusSince = now
		}
		if now-out.FocusSince >= cfg.DeepFocusHoldSec {
			if prev.State != PresenceDeepFocus {
				out.StateSince = now
			}
			out.State = PresenceDeepFocus
			return out
		}
	} else {
		out.FocusWindowKey = sample.ActiveWindowKey
		if sample.ActiveWindowKey != "" && prev.FocusWindowKey != sample.ActiveWindowKey {
			out.FocusSince = now
		}
	}

	// 7. Default present state: Available.
	if prev.State != PresenceAvailable {
		out.StateSince = now
	}
	out.State = PresenceAvailable
	return out
}

// parseIOHIDIdleNS extracts HIDIdleTime (nanoseconds) from macOS `ioreg -c IOHIDSystem` output.
func parseIOHIDIdleNS(raw string) (int64, bool) {
	for _, line := range strings.Split(raw, "\n") {
		if !strings.Contains(line, `"HIDIdleTime"`) {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx < 0 {
			continue
		}
		val := strings.TrimSpace(line[idx+1:])
		if val == "" {
			continue
		}
		// Reject nested dictionary lines (only accept the integer property value).
		ns, err := strconv.ParseInt(val, 10, 64)
		if err != nil || ns < 0 {
			continue
		}
		return ns, true
	}
	return 0, false
}

// parseTmuxClientPresence parses `tmux list-clients -F '#{client_activity}\t#{session_name}\t#{window_id}\t#{pane_id}'`
// and returns minimum idle seconds across attached clients plus the most-recently-active window key.
func parseTmuxClientPresence(out string, now int64) (minIdle int64, activeKey string, ok bool) {
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 4 {
			continue
		}
		act, err := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
		if err != nil || act <= 0 {
			continue
		}
		idle := now - act
		if idle < 0 {
			idle = 0
		}
		key := strings.TrimSpace(parts[1]) + ":" + strings.TrimSpace(parts[2]) + ":" + strings.TrimSpace(parts[3])
		if !ok || idle < minIdle {
			minIdle = idle
			activeKey = key
			ok = true
		}
	}
	return minIdle, activeKey, ok
}

func presenceFilePath() string {
	return state.StorePath("presence.json")
}

// LoadPresence reads the last persisted PresenceSnapshot (returns Available zero value when missing).
func LoadPresence() PresenceSnapshot {
	b, err := os.ReadFile(presenceFilePath())
	if err != nil {
		return PresenceSnapshot{State: PresenceAvailable}
	}
	var snap PresenceSnapshot
	if err := json.Unmarshal(b, &snap); err != nil || !IsValidPresenceState(snap.State) {
		return PresenceSnapshot{State: PresenceAvailable}
	}
	return snap
}

func savePresence(snap PresenceSnapshot) {
	b, err := json.Marshal(snap)
	if err != nil {
		return
	}
	_ = state.WritePrivateFile(presenceFilePath(), b)
}

var (
	presenceReadHIDFn  = readPlatformHIDIdleSec
	presenceReadTmuxFn = func() string {
		out, _ := tmux.Run("list-clients", "-F", "#{client_activity}\t#{session_name}\t#{window_id}\t#{pane_id}")
		return out
	}
)

// shouldSavePresence reports whether presence.json should be rewritten.
// Steady Away ticks suppress periodic heartbeat rewrites so an idle machine
// incurs zero disk writes while waiting for the commander to return.
func shouldSavePresence(prev, next PresenceSnapshot) bool {
	if next.State == PresenceAway && prev.State == PresenceAway && next.FocusWindowKey == prev.FocusWindowKey {
		return false
	}
	return next.State != prev.State || next.FocusWindowKey != prev.FocusWindowKey || next.UpdatedAt-prev.UpdatedAt >= 60
}

// presenceSweep runs inside serve's SlowTickEval. It samples platform HID idle and
// tmux client activity without CGO and writes presence.json only on state changes
// or >=60s heartbeats (and never rewrites during steady Away) to prevent disk churn.
func presenceSweep(now int64, recentPaneFinished bool) PresenceSnapshot {
	prev := LoadPresence()
	hidSec, hasHID := presenceReadHIDFn()
	tmuxOut := presenceReadTmuxFn()
	tmuxIdle, activeKey, hasTmux := parseTmuxClientPresence(tmuxOut, now)

	next := EstimatePresence(prev, PresenceSample{
		Now:                now,
		HIDIdleSec:         hidSec,
		HasHID:             hasHID,
		TmuxMinIdleSec:     tmuxIdle,
		HasTmux:            hasTmux,
		ActiveWindowKey:    activeKey,
		RecentPaneFinished: recentPaneFinished,
	}, DefaultPresenceConfig())

	if shouldSavePresence(prev, next) {
		savePresence(next)
	}
	return next
}
