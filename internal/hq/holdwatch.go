package hq

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resource"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// HoldTriggerEnv holds the cached runtime snapshots used to evaluate conditional
// external GoalHold triggers without extra subprocess or network calls.
type HoldTriggerEnv struct {
	Now       int64 // optional unix seconds; when >0, PRCache entries older than DefaultPRCacheTTLSec are ignored
	Agents    []radar.Pane
	LivePanes map[string]bool // optional verified live tmux pane IDs/locations; nil means tmux state unknown (fail safe)
	PRCache   PRCache
	Presence  PresenceSnapshot
	Resource  resource.Report
}

// EvaluateHoldTriggerPredicate checks whether a single external GoalHold condition
// trigger is satisfied against env. Pure and deterministic for unit & PBT testing.
func EvaluateHoldTriggerPredicate(h hqworkspace.GoalHold, env HoldTriggerEnv) (bool, string) {
	if h.Kind != "external" || h.TriggeredAt > 0 {
		return false, ""
	}
	target := strings.TrimSpace(h.TriggerTarget)
	switch h.TriggerKind {
	case hqworkspace.HoldTriggerPaneDone:
		if target == "" {
			return false, ""
		}
		for _, p := range env.Agents {
			if p.PaneID == target || p.Loc == target {
				if p.Errored || p.Status == "idle" || p.Status == "done" || p.Status == "errored" {
					status := p.Status
					if p.Errored && status != "errored" {
						if status == "" {
							status = "errored"
						} else {
							status = "errored (" + status + ")"
						}
					}
					return true, fmt.Sprintf("pane %s reached status %s", target, status)
				}
				return false, ""
			}
		}
		if env.LivePanes != nil && !env.LivePanes[target] {
			if strings.HasPrefix(target, "%") || len(env.LivePanes) == 0 || hasLocationKey(env.LivePanes) {
				return true, fmt.Sprintf("pane %s exited", target)
			}
		}
		return false, ""

	case hqworkspace.HoldTriggerPRCI:
		if target == "" {
			return false, ""
		}
		prCache := FilterFreshPRCache(env.PRCache, env.Now, DefaultPRCacheTTLSec)
		repoTarget, numTarget := parsePRTriggerTarget(target)
		for _, pr := range prCache.PRs {
			if numTarget > 0 && pr.Number == numTarget && (repoTarget == "" || strings.EqualFold(pr.Repo, repoTarget)) {
				st := strings.ToUpper(strings.TrimSpace(pr.CheckState))
				if st == "SUCCESS" || st == "FAILURE" || st == "ERROR" {
					return true, fmt.Sprintf("%s#%d CI %s", pr.Repo, pr.Number, st)
				}
				continue
			}
			if numTarget == 0 && strings.EqualFold(pr.Branch, target) {
				st := strings.ToUpper(strings.TrimSpace(pr.CheckState))
				if st == "SUCCESS" || st == "FAILURE" || st == "ERROR" {
					return true, fmt.Sprintf("%s#%d (%s) CI %s", pr.Repo, pr.Number, pr.Branch, st)
				}
				continue
			}
		}
		return false, ""

	case hqworkspace.HoldTriggerUserReturn:
		if env.Presence.State == PresenceBreakpoint && env.Presence.BreakpointReason == "return-from-away" {
			return true, "commander returned from away"
		}
		return false, ""

	case hqworkspace.HoldTriggerResourceOK:
		switch strings.ToLower(target) {
		case "disk":
			if env.Resource.Machine.DiskNormal() {
				return true, "host disk back to normal"
			}
			return false, ""
		case "battery":
			if env.Resource.Machine.BatteryNormal() {
				return true, "host battery back to normal"
			}
			return false, ""
		case "memory", "mem":
			if env.Resource.Machine.MemoryNormal() {
				return true, "host memory back to normal"
			}
			return false, ""
		case "load", "cpu":
			if env.Resource.Machine.LoadNormal() {
				return true, "host load back to normal"
			}
			return false, ""
		default:
			if env.Resource.Machine.Complete() && env.Resource.Machine.Tier == "" {
				return true, "host resources back to normal"
			}
			return false, ""
		}
	}
	return false, ""
}

func hasLocationKey(live map[string]bool) bool {
	for k := range live {
		if !strings.HasPrefix(k, "%") {
			return true
		}
	}
	return false
}

func agentPanePresent(panes []radar.Pane, target string) bool {
	for _, p := range panes {
		if p.PaneID == target || p.Loc == target {
			return true
		}
	}
	return false
}

// holdLivePanes queries live tmux pane IDs and locations when an on_pane_done
// target disappears from cached radar agents. Overridden in unit tests.
var holdLivePanes = tmuxLivePanes

func tmuxLivePanes() (map[string]bool, bool) {
	if tmux.Bin == "" {
		return nil, false
	}
	out, err := tmux.Run("list-panes", "-a", "-F", "#{pane_id}\t#{session_name}:#{window_index}.#{pane_index}")
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && tmux.NoServer(string(ee.Stderr)) {
			return map[string]bool{}, true
		}
		return nil, false
	}
	ids := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		paneID, loc, _ := strings.Cut(line, "\t")
		if paneID != "" {
			ids[paneID] = true
		}
		if loc != "" {
			ids[loc] = true
		}
	}
	return ids, true
}

func parsePRTriggerTarget(target string) (repo string, num int) {
	if idx := strings.LastIndexByte(target, '#'); idx >= 0 {
		repo = strings.TrimSpace(target[:idx])
		if n, err := strconv.Atoi(strings.TrimSpace(target[idx+1:])); err == nil && n > 0 {
			return repo, n
		}
		return repo, 0
	}
	if n, err := strconv.Atoi(strings.TrimSpace(target)); err == nil && n > 0 {
		return "", n
	}
	return "", 0
}

// holdTriggerSweep evaluates conditional external GoalHold triggers inside
// SlowTickEval using already-cached radar/resource/PR/presence state. Performs
// zero disk writes when no trigger fires and queries tmux live panes lazily
// only when a watched pane disappears from cached agents.
func holdTriggerSweep(now int64, agents func() []radar.Pane, rep resource.Report, pres PresenceSnapshot) {
	store := hqworkspace.New(state.HQHome())
	env := HoldTriggerEnv{
		Now:      now,
		Agents:   agents(),
		PRCache:  FilterFreshPRCache(LoadPRCache(), now, DefaultPRCacheTTLSec),
		Presence: pres,
		Resource: rep,
	}
	probedLive := false
	_, _ = store.EvaluateHoldTriggers(now, func(_ hqworkspace.Matter, h hqworkspace.GoalHold) (bool, string) {
		if h.Kind == "external" && h.TriggeredAt == 0 && h.TriggerKind == hqworkspace.HoldTriggerPaneDone && !probedLive {
			target := strings.TrimSpace(h.TriggerTarget)
			if target != "" && !agentPanePresent(env.Agents, target) {
				probedLive = true
				if live, known := holdLivePanes(); known {
					env.LivePanes = live
				}
			}
		}
		return EvaluateHoldTriggerPredicate(h, env)
	})
}
