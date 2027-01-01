package insights

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/panecommands"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// MaxWindowDays caps insight query windows at 100 years to prevent
// time.Duration int64 overflow on large day counts.
const MaxWindowDays = 36500

// NormalizeDays clamps a query window into [0, MaxWindowDays], defaulting
// negative values to 30 days (0 means all time).
func NormalizeDays(days int) int {
	if days < 0 {
		return 30
	}
	if days > MaxWindowDays {
		return MaxWindowDays
	}
	return days
}

func windowCutoff(now time.Time, days int) int64 {
	if days <= 0 {
		return 0
	}
	cutoff := now.AddDate(0, 0, -days).Unix()
	if cutoff < 0 {
		return 0
	}
	return cutoff
}

// BuildReport aggregates the persisted single-ledger index under QueryOptions.
func BuildReport(idx Index, indexBytes int64, opts QueryOptions) Report {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	days := NormalizeDays(opts.Days)
	cutoff := windowCutoff(now, days)

	availAgents := map[string]bool{}
	availProjs := map[string]bool{}

	filtered := selectSessions(idx, opts, cutoff, availAgents, availProjs)

	rep := Report{
		GeneratedAt:     now.Unix(),
		Days:            days,
		FilterAgent:     opts.Agent,
		FilterProject:   opts.Project,
		AvailableAgents: sortedKeys(availAgents),
		AvailableProjs:  sortedKeys(availProjs),
		Index: IndexMeta{
			LastSyncAt:   idx.LastSyncAt,
			TrackedFiles: len(idx.Files),
			IndexBytes:   indexBytes,
		},
	}

	type agentAgg struct {
		sessions, prompts, corrections int
		tokens                         int64
	}
	type projAgg struct {
		sessions, prompts, corrections int
	}
	type skillAgg struct {
		invocations int
		sessions    map[string]bool
	}
	type toolAgg struct {
		calls, errors, loops, affected, streak int
		sampleAt                               int64
		topError                               string
	}

	byAgent := map[string]*agentAgg{}
	byProj := map[string]*projAgg{}
	byBucket := map[string]PromptBucketAccum{}
	bySkill := map[string]*skillAgg{}
	byTool := map[string]*toolAgg{}
	var hourTotals [24]int
	var totalHeatPrompts, lateNightPrompts, weekendPrompts int
	var frictionList []FrictionSession

	for si, s := range filtered {
		rep.Summary.Sessions++
		rep.Summary.Prompts += s.PromptCount
		rep.Summary.Turns += s.TurnCount
		rep.Summary.CorrectionCount += s.CorrectionCount
		rep.Summary.InputTokens += s.InputTokens
		rep.Summary.CachedTokens += s.CachedTokens
		rep.Summary.OutputTokens += s.OutputTokens

		ag := byAgent[s.Agent]
		if ag == nil {
			ag = &agentAgg{}
			byAgent[s.Agent] = ag
		}
		ag.sessions++
		ag.prompts += s.PromptCount
		ag.corrections += s.CorrectionCount
		ag.tokens += s.InputTokens + s.CachedTokens + s.OutputTokens

		if s.Project != "" {
			pg := byProj[s.Project]
			if pg == nil {
				pg = &projAgg{}
				byProj[s.Project] = pg
			}
			pg.sessions++
			pg.prompts += s.PromptCount
			pg.corrections += s.CorrectionCount
		}

		for bin, count := range s.HourBins {
			wd, hr, ok := parseHourBin(bin)
			if !ok || count <= 0 {
				continue
			}
			rep.Heatmap.Grid[wd][hr] += count
			if rep.Heatmap.Grid[wd][hr] > rep.Heatmap.MaxCell {
				rep.Heatmap.MaxCell = rep.Heatmap.Grid[wd][hr]
			}
			hourTotals[hr] += count
			totalHeatPrompts += count
			if hr >= 23 || hr <= 3 {
				lateNightPrompts += count
			}
			if wd >= 5 {
				weekendPrompts += count
			}
		}

		for bid, ba := range s.Buckets {
			cur := byBucket[bid]
			cur.Prompts += ba.Prompts
			cur.Corrections += ba.Corrections
			cur.Turns += ba.Turns
			byBucket[bid] = cur
		}

		for sk, cnt := range s.Skills {
			if cnt <= 0 || nonSkillSlash[strings.TrimPrefix(strings.ToLower(sk), "/")] {
				continue
			}
			sa := bySkill[sk]
			if sa == nil {
				sa = &skillAgg{sessions: map[string]bool{}}
				bySkill[sk] = sa
			}
			sa.invocations += cnt
			sa.sessions[s.Agent+"\x00"+s.SessionID] = true
		}

		var sessToolErrors, sessToolLoops int
		for tn, ta := range s.Tools {
			sessToolErrors += ta.Errors
			sessToolLoops += ta.Loops
			agg := byTool[tn]
			if agg == nil {
				agg = &toolAgg{}
				byTool[tn] = agg
			}
			agg.calls += ta.Calls
			agg.errors += ta.Errors
			agg.loops += ta.Loops
			if ta.Errors > 0 {
				agg.affected++
			}
			agg.streak = max(agg.streak, ta.MaxStreak)
			if ta.TopError != "" && (agg.topError == "" || s.LastAt > agg.sampleAt || s.LastAt == agg.sampleAt && ta.TopError < agg.topError) {
				agg.sampleAt = s.LastAt
				agg.topError = ta.TopError
			}
		}

		if s.FrictionScore >= 25 {
			rep.Summary.HighFrictionCount++
		}
		if s.FrictionScore > 0 || !opts.FrictionOnly {
			var corrRate float64
			if s.PromptCount > 0 {
				corrRate = clamp01(float64(s.CorrectionCount) / float64(s.PromptCount))
			}
			frictionList = append(frictionList, FrictionSession{
				summaryIndex:    si,
				SessionID:       s.SessionID,
				Agent:           s.Agent,
				Project:         s.Project,
				LastAt:          s.LastAt,
				Prompts:         s.PromptCount,
				Turns:           s.TurnCount,
				Corrections:     s.CorrectionCount,
				CorrectionRate:  corrRate,
				ToolErrors:      sessToolErrors,
				ToolLoops:       sessToolLoops,
				FrictionScore:   s.FrictionScore,
				FrictionReasons: append([]string(nil), s.FrictionReasons...),
				SourceDeleted:   s.SourceDeleted,
				SourcePath:      s.SourcePath,
			})
		}
	}

	// Summary rates
	rep.Summary.TotalTokens = rep.Summary.InputTokens + rep.Summary.CachedTokens + rep.Summary.OutputTokens
	if rep.Summary.Sessions > 0 {
		rep.Summary.AvgTurns = float64(rep.Summary.Turns) / float64(rep.Summary.Sessions)
		rep.Summary.HighFrictionRate = clamp01(float64(rep.Summary.HighFrictionCount) / float64(rep.Summary.Sessions))
	}
	if rep.Summary.Prompts > 0 {
		rep.Summary.CorrectionRate = clamp01(float64(rep.Summary.CorrectionCount) / float64(rep.Summary.Prompts))
	}
	if denom := rep.Summary.InputTokens + rep.Summary.CachedTokens; denom > 0 {
		rep.Summary.CacheHitRate = clamp01(float64(rep.Summary.CachedTokens) / float64(denom))
	}

	// Peak 3-hour window and late-night / weekend ratios
	if totalHeatPrompts > 0 {
		rep.Heatmap.LateNightPct = clamp01(float64(lateNightPrompts) / float64(totalHeatPrompts))
		rep.Heatmap.WeekendPct = clamp01(float64(weekendPrompts) / float64(totalHeatPrompts))
		bestStart, bestSum := 0, -1
		for h := 0; h < 24; h++ {
			sum := hourTotals[h] + hourTotals[(h+1)%24] + hourTotals[(h+2)%24]
			if sum > bestSum {
				bestSum = sum
				bestStart = h
			}
		}
		rep.Heatmap.PeakHourStart = bestStart
		rep.Heatmap.PeakHourEnd = (bestStart + 3) % 24
	}

	// Agents share
	for name, ag := range byAgent {
		var share, cr float64
		if rep.Summary.Prompts > 0 {
			share = clamp01(float64(ag.prompts) / float64(rep.Summary.Prompts))
		}
		if ag.prompts > 0 {
			cr = clamp01(float64(ag.corrections) / float64(ag.prompts))
		}
		rep.Agents = append(rep.Agents, AgentShare{
			Agent:          name,
			Sessions:       ag.sessions,
			Prompts:        ag.prompts,
			Share:          share,
			CorrectionRate: cr,
			TotalTokens:    ag.tokens,
		})
	}
	sort.Slice(rep.Agents, func(i, j int) bool {
		if rep.Agents[i].Prompts != rep.Agents[j].Prompts {
			return rep.Agents[i].Prompts > rep.Agents[j].Prompts
		}
		return rep.Agents[i].Agent < rep.Agents[j].Agent
	})

	// Projects share (top 12)
	for name, pg := range byProj {
		var share, cr float64
		if rep.Summary.Prompts > 0 {
			share = clamp01(float64(pg.prompts) / float64(rep.Summary.Prompts))
		}
		if pg.prompts > 0 {
			cr = clamp01(float64(pg.corrections) / float64(pg.prompts))
		}
		rep.Projects = append(rep.Projects, ProjectShare{
			Project:        name,
			Sessions:       pg.sessions,
			Prompts:        pg.prompts,
			Share:          share,
			CorrectionRate: cr,
		})
	}
	sort.Slice(rep.Projects, func(i, j int) bool {
		if rep.Projects[i].Prompts != rep.Projects[j].Prompts {
			return rep.Projects[i].Prompts > rep.Projects[j].Prompts
		}
		return rep.Projects[i].Project < rep.Projects[j].Project
	})
	if len(rep.Projects) > 12 {
		rep.Projects = rep.Projects[:12]
	}

	// Prompt style buckets in canonical order
	orderedBuckets := []string{BucketGrounded, BucketStructured, BucketMedium, BucketShortVague}
	for _, id := range orderedBuckets {
		ba := byBucket[id]
		var cr, avgT float64
		if ba.Prompts > 0 {
			cr = clamp01(float64(ba.Corrections) / float64(ba.Prompts))
			avgT = float64(ba.Turns) / float64(ba.Prompts)
		}
		rep.PromptBuckets = append(rep.PromptBuckets, PromptBucket{
			ID:             id,
			Prompts:        ba.Prompts,
			Corrections:    ba.Corrections,
			CorrectionRate: cr,
			AvgTurns:       avgT,
		})
	}
	rep.PromptFinding = buildPromptFinding(rep.PromptBuckets)

	// Skills ranking & dormant installed skills
	totalSkillInvocations := 0
	for _, sa := range bySkill {
		totalSkillInvocations += sa.invocations
	}
	usedSkills := map[string]bool{}
	for name, sa := range bySkill {
		usedSkills[strings.TrimPrefix(strings.ToLower(name), "/")] = true
		var share float64
		if totalSkillInvocations > 0 {
			share = clamp01(float64(sa.invocations) / float64(totalSkillInvocations))
		}
		rep.Skills = append(rep.Skills, SkillStat{
			Name:        name,
			Invocations: sa.invocations,
			Sessions:    len(sa.sessions),
			Share:       share,
		})
	}
	sort.Slice(rep.Skills, func(i, j int) bool {
		if rep.Skills[i].Invocations != rep.Skills[j].Invocations {
			return rep.Skills[i].Invocations > rep.Skills[j].Invocations
		}
		return rep.Skills[i].Name < rep.Skills[j].Name
	})
	if len(rep.Skills) > 15 {
		rep.Skills = rep.Skills[:15]
	}

	installed := opts.InstalledSkills
	if installed == nil {
		installed = discoverInstalledSkills(opts.HomeDir)
	}
	rep.InstalledCount = len(installed)
	for _, name := range installed {
		if !usedSkills[strings.TrimPrefix(strings.ToLower(name), "/")] {
			rep.DormantSkills = append(rep.DormantSkills, DormantSkill{Name: name})
		}
	}

	// Tool stats ordered by friction (loops desc, errors desc, calls desc)
	for name, ta := range byTool {
		var fr float64
		if ta.calls > 0 {
			fr = clamp01(float64(ta.errors) / float64(ta.calls))
		}
		rep.Tools = append(rep.Tools, ToolStat{
			Tool:             name,
			Calls:            ta.calls,
			Errors:           ta.errors,
			FailureRate:      fr,
			Loops:            ta.loops,
			TopError:         ta.topError,
			MaxStreak:        ta.streak,
			AffectedSessions: ta.affected,
		})
	}
	sort.Slice(rep.Tools, func(i, j int) bool {
		if rep.Tools[i].Loops != rep.Tools[j].Loops {
			return rep.Tools[i].Loops > rep.Tools[j].Loops
		}
		if rep.Tools[i].Errors != rep.Tools[j].Errors {
			return rep.Tools[i].Errors > rep.Tools[j].Errors
		}
		if rep.Tools[i].Calls != rep.Tools[j].Calls {
			return rep.Tools[i].Calls > rep.Tools[j].Calls
		}
		return rep.Tools[i].Tool < rep.Tools[j].Tool
	})
	if len(rep.Tools) > 15 {
		rep.Tools = rep.Tools[:15]
	}

	// High-friction sessions top 10 in Report
	var onlyFriction []FrictionSession
	for _, fs := range frictionList {
		if fs.FrictionScore >= 25 {
			onlyFriction = append(onlyFriction, fs)
		}
	}
	sortFriction(onlyFriction)
	if len(onlyFriction) > 10 {
		onlyFriction = onlyFriction[:10]
	}
	// Resolve evidence after ranking, without re-reading transcripts or joining by ambiguous IDs.
	for i := range onlyFriction {
		fs := &onlyFriction[i]
		var failures []ToolStat
		for name, t := range filtered[fs.summaryIndex].Tools {
			if t.Errors == 0 {
				continue
			}
			failures = append(failures, ToolStat{Tool: name, Calls: t.Calls, Errors: t.Errors, FailureRate: clamp01(float64(t.Errors) / float64(max(1, t.Calls))), Loops: t.Loops, MaxStreak: t.MaxStreak, TopError: t.TopError})
		}
		sort.Slice(failures, func(i, j int) bool {
			a, b := failures[i], failures[j]
			if a.Errors != b.Errors {
				return a.Errors > b.Errors
			}
			if a.Loops != b.Loops {
				return a.Loops > b.Loops
			}
			return a.Tool < b.Tool
		})
		fs.FailingTools = append([]ToolStat(nil), failures[:min(3, len(failures))]...)
		for j := range fs.FailingTools {
			tool := &fs.FailingTools[j]
			tool.TopError, _ = RedactText(tool.TopError)
		}
		fs.summaryIndex = 0
	}
	rep.Friction = onlyFriction
	return rep
}

// ListSessions returns drillable session summaries sorted by friction score then recency.
func ListSessions(idx Index, opts QueryOptions) SessionsResponse {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	days := NormalizeDays(opts.Days)
	cutoff := windowCutoff(now, days)
	limit := opts.Limit
	if limit <= 0 {
		limit = 50
	}

	var out []FrictionSession
	for _, s := range selectSessions(idx, opts, cutoff, nil, nil) {
		if opts.FrictionOnly && s.FrictionScore < 25 {
			continue
		}
		var errs, loops int
		for _, ta := range s.Tools {
			errs += ta.Errors
			loops += ta.Loops
		}
		var cr float64
		if s.PromptCount > 0 {
			cr = clamp01(float64(s.CorrectionCount) / float64(s.PromptCount))
		}
		out = append(out, FrictionSession{
			SessionID:       s.SessionID,
			Agent:           s.Agent,
			Project:         s.Project,
			LastAt:          s.LastAt,
			Prompts:         s.PromptCount,
			Turns:           s.TurnCount,
			Corrections:     s.CorrectionCount,
			CorrectionRate:  cr,
			ToolErrors:      errs,
			ToolLoops:       loops,
			FrictionScore:   s.FrictionScore,
			FrictionReasons: append([]string(nil), s.FrictionReasons...),
			SourceDeleted:   s.SourceDeleted,
			SourcePath:      s.SourcePath,
		})
	}
	sortFriction(out)
	total := len(out)
	if len(out) > limit {
		out = out[:limit]
	}
	return SessionsResponse{
		GeneratedAt: now.Unix(),
		Days:        days,
		Total:       total,
		Sessions:    out,
	}
}

func sortFriction(xs []FrictionSession) {
	sort.Slice(xs, func(i, j int) bool {
		if xs[i].FrictionScore != xs[j].FrictionScore {
			return xs[i].FrictionScore > xs[j].FrictionScore
		}
		if xs[i].LastAt != xs[j].LastAt {
			return xs[i].LastAt > xs[j].LastAt
		}
		if xs[i].Agent != xs[j].Agent {
			return xs[i].Agent < xs[j].Agent
		}
		return xs[i].SessionID < xs[j].SessionID
	})
}

func discoverInstalledSkills(home string) []string {
	if home == "" {
		home = state.Home()
	}
	seen := map[string]bool{}
	for _, agent := range []string{"claude", "codex", "agy", "cursor"} {
		cat := panecommands.DiscoverWithHome(agent, "", home)
		for _, sk := range cat.Skills {
			if sk.Name != "" {
				seen[sk.Name] = true
			}
		}
	}
	return sortedKeys(seen)
}

func buildPromptFinding(buckets []PromptBucket) string {
	var grounded, vague *PromptBucket
	for i := range buckets {
		switch buckets[i].ID {
		case BucketGrounded:
			grounded = &buckets[i]
		case BucketShortVague:
			vague = &buckets[i]
		}
	}
	if grounded == nil || vague == nil || min(grounded.Prompts, vague.Prompts) < 3 {
		return ""
	}
	// Report even a small difference when both groups have enough examples.
	if min(grounded.Prompts, vague.Prompts) >= 30 || vague.CorrectionRate > grounded.CorrectionRate+0.03 || grounded.CorrectionRate > vague.CorrectionRate+0.03 {
		return trf("Follow-up corrections after prompts with files, logs or images: %d/%d (%.1f%%). After short prompts: %d/%d (%.1f%%).",
			"带文件、日志或图片的提示中，%d/%d 条之后出现纠偏（%.1f%%）。短提示为 %d/%d 条（%.1f%%）。",
			grounded.Corrections, grounded.Prompts, grounded.CorrectionRate*100, vague.Corrections, vague.Prompts, vague.CorrectionRate*100)
	}
	return ""
}

func parseHourBin(bin string) (int, int, bool) {
	a, b, ok := strings.Cut(bin, ":")
	if !ok {
		return 0, 0, false
	}
	wd, err1 := strconv.Atoi(a)
	hr, err2 := strconv.Atoi(b)
	if err1 != nil || err2 != nil || wd < 0 || wd > 6 || hr < 0 || hr > 23 {
		return 0, 0, false
	}
	return wd, hr, true
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// selectSessions is shared by every report, list and review entry point.
func selectSessions(idx Index, opts QueryOptions, cutoff int64, agents, projects map[string]bool) []SessionSummary {
	var out []SessionSummary
	for _, path := range canonicalPaths(idx) {
		entry := idx.Files[path]
		s := entry.Summary
		ts := s.LastAt
		if ts == 0 {
			ts = s.FirstAt
		}
		if cutoff > 0 && ts > 0 && ts < cutoff {
			continue
		}
		if s.SourceDeleted {
			s.SourcePath = ""
		}
		if agents != nil && s.Agent != "" {
			agents[s.Agent] = true
		}
		if projects != nil && s.Project != "" {
			projects[s.Project] = true
		}
		if opts.Agent != "" && !strings.EqualFold(opts.Agent, s.Agent) || opts.Project != "" && !strings.EqualFold(opts.Project, s.Project) {
			continue
		}
		out = append(out, s)
	}
	return out
}
