package hq

import (
	"fmt"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// matterNeglectCooldown is the per-matter dedup window (24 hours) so a neglected
// matter wakes HQ at most once per day instead of every slow tick.
const matterNeglectCooldown int64 = 24 * 3600

func matterNeglectMarker(matterID string) string {
	return state.StorePath("matter-neglect", sanitizeMarkerID(matterID))
}

func sanitizeMarkerID(id string) string {
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, id)
}

// selectNeglectedMatters filters overview items down to non-terminal matters whose
// deterministic briefing flags Stale or ClosureAudit and whose per-matter cooldown
// has elapsed. Pure; unit-tested.
func selectNeglectedMatters(overview hqworkspace.Overview, lastNotified map[string]int64, now, cooldown int64) []hqworkspace.OverviewItem {
	seen := map[string]bool{}
	var out []hqworkspace.OverviewItem
	scan := func(items []hqworkspace.OverviewItem) {
		for _, item := range items {
			if item.MatterID == "" || seen[item.MatterID] || item.Briefing == nil {
				continue
			}
			b := item.Briefing
			if b.Health == "terminal" {
				continue
			}
			if !b.Stale && !b.ClosureAudit {
				continue
			}
			if prev := lastNotified[item.MatterID]; prev > 0 && now-prev < cooldown {
				continue
			}
			seen[item.MatterID] = true
			out = append(out, item)
		}
	}
	scan(overview.AwaitingHQ)
	scan(overview.NeedsInput)
	scan(overview.Following)
	scan(overview.OnHold)
	return out
}

// selectNeglectedMattersFromDB scans ALL non-terminal matters in db directly via
// hqworkspace.Matters + ProjectMatter so oldest stale/closure-audit matters are never
// hidden behind BuildOverview's Top-3 per-bucket cap. Pure; unit-tested.
func selectNeglectedMattersFromDB(db hqworkspace.Database, lastNotified map[string]int64, now, cooldown int64) []hqworkspace.OverviewItem {
	seen := map[string]bool{}
	var out []hqworkspace.OverviewItem
	for _, m := range hqworkspace.Matters(db) {
		if m.ID == "" || seen[m.ID] || m.MergedInto != "" || m.State == "completed" || m.State == "closed" {
			continue
		}
		proj := hqworkspace.ProjectMatter(db, m, now)
		if proj.Briefing == nil || proj.Briefing.Health == "terminal" {
			continue
		}
		if !proj.Briefing.Stale && !proj.Briefing.ClosureAudit {
			continue
		}
		if prev := lastNotified[m.ID]; prev > 0 && now-prev < cooldown {
			continue
		}
		seen[m.ID] = true
		out = append(out, hqworkspace.OverviewItem{
			MatterID:         m.ID,
			MatterProjection: proj,
		})
	}
	return out
}

// formatMatterNeglectLine renders one coalesced wake line listing up to 3 affected
// matter IDs with their neglect reason (stale vs closure-audit).
func formatMatterNeglectLine(items []hqworkspace.OverviewItem) string {
	if len(items) == 0 {
		return ""
	}
	var tags []string
	limit := len(items)
	if limit > 3 {
		limit = 3
	}
	for _, it := range items[:limit] {
		reason := "stale"
		if it.Briefing != nil && it.Briefing.ClosureAudit {
			reason = "closure-audit"
		}
		tags = append(tags, fmt.Sprintf("%s(%s)", it.MatterID, reason))
	}
	if len(items) > limit {
		tags = append(tags, fmt.Sprintf("+%d more", len(items)-limit))
	}
	return hqwake.Line(hqwake.ClassMatterNeglect,
		fmt.Sprintf("%d matter(s)", len(items)),
		strings.Join(tags, ", "),
		"pull: gtmux hq workspace list --overview --json")
}

// matterNeglectSweep checks durable workspace matters for staleness or overdue hold
// audits and sends one coalesced `matter·neglect` wake when new neglect appears.
// Zero LLM tokens; silent when no workspace exists or nothing is neglected.
func matterNeglectSweep(now int64) {
	if inStartupCooldown(now) {
		return
	}
	hq := hqpane.Find()
	if hq == "" {
		return
	}
	db, err := hqworkspace.New(state.HQHome()).Read()
	if err != nil || len(db.Matters) == 0 {
		return
	}
	lastNotified := map[string]int64{}
	for id := range db.Matters {
		if ts := state.ReadInt64Marker(matterNeglectMarker(id)); ts > 0 {
			lastNotified[id] = ts
		}
	}
	due := selectNeglectedMattersFromDB(db, lastNotified, now, matterNeglectCooldown)
	if len(due) == 0 {
		return
	}
	line := formatMatterNeglectLine(due)
	if line == "" {
		return
	}
	for _, item := range due {
		_ = state.WriteInt64Marker(matterNeglectMarker(item.MatterID), now)
	}
	hqnudge.Deliver(hq, line)
}
