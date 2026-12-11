package hq

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resource"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// HoldTriggerEnv holds the cached runtime snapshots used to evaluate conditional
// external GoalHold triggers without extra subprocess or network calls.
type HoldTriggerEnv struct {
	Now      int64 // optional unix seconds; when >0, PRCache entries older than DefaultPRCacheTTLSec are ignored
	Agents   []radar.Pane
	PRCache  PRCache
	Presence PresenceSnapshot
	Resource resource.Report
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
		if env.Resource.Machine.Complete() && env.Resource.Machine.Tier == "" {
			return true, "host resources back to normal"
		}
		return false, ""
	}
	return false, ""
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
// zero disk writes when no trigger fires.
func holdTriggerSweep(now int64, agents func() []radar.Pane, rep resource.Report, pres PresenceSnapshot) {
	store := hqworkspace.New(state.HQHome())
	env := HoldTriggerEnv{
		Now:      now,
		Agents:   agents(),
		PRCache:  FilterFreshPRCache(LoadPRCache(), now, DefaultPRCacheTTLSec),
		Presence: pres,
		Resource: rep,
	}
	_, _ = store.EvaluateHoldTriggers(now, func(_ hqworkspace.Matter, h hqworkspace.GoalHold) (bool, string) {
		return EvaluateHoldTriggerPredicate(h, env)
	})
}
