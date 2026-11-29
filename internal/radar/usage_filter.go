package radar

import (
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/limits"
	uwatch "github.com/chenchaoyi/gtmux/internal/usage"
)

// NormalizeUsageAgentKeys resolves comma-separated or repeated agent selectors
// (canonical keys, aliases such as "antigravity" or "deepseek-harness", or display
// labels such as "Claude Code") into canonical agent keys.
func NormalizeUsageAgentKeys(raw []string) ([]string, []string) {
	seen := map[string]bool{}
	var valid []string
	var unknown []string
	for _, item := range raw {
		for _, part := range strings.Split(item, ",") {
			tok := strings.TrimSpace(part)
			if tok == "" {
				continue
			}
			key := resolveUsageAgentKey(tok)
			if key == "" {
				unknown = append(unknown, tok)
				continue
			}
			if !seen[key] {
				seen[key] = true
				valid = append(valid, key)
			}
		}
	}
	return valid, unknown
}

func resolveUsageAgentKey(token string) string {
	lower := strings.ToLower(strings.TrimSpace(token))
	if m, ok := agents.For(lower); ok {
		return m.Key
	}
	if k := agents.KeyForLabel(token); k != "" {
		return k
	}
	for _, m := range agents.All() {
		if strings.EqualFold(m.Label, token) {
			return m.Key
		}
	}
	return ""
}

// FilterUsageReport returns a copy of rep scoped to the selected canonical agent keys.
// Machine resource observations stay intact because host pressure applies to every session.
func FilterUsageReport(rep UsageReport, keys []string, now time.Time) UsageReport {
	if len(keys) == 0 {
		return rep
	}
	allow := make(map[string]bool, len(keys))
	for _, k := range keys {
		allow[k] = true
	}

	out := UsageReport{
		Resource: rep.Resource,
		Limits: limits.Report{
			At:    rep.Limits.At,
			TryAt: rep.Limits.TryAt,
			Fails: rep.Limits.Fails,
		},
	}
	if allow["dsh"] {
		out.Limits.DSHAccountStatus = rep.Limits.DSHAccountStatus
	}

	for _, s := range rep.Sessions {
		if allow[s.AgentKey] {
			out.Sessions = append(out.Sessions, s)
		}
	}
	for _, t := range rep.Types {
		if allow[t.AgentKey] {
			out.Types = append(out.Types, t)
		}
	}
	for _, src := range rep.Sources {
		if allow[src.Agent] {
			out.Sources = append(out.Sources, src)
		}
	}
	for _, w := range rep.Limits.Windows {
		if allow[w.Agent] {
			out.Limits.Windows = append(out.Limits.Windows, w)
			if out.Limits.Warn == "" && !w.Stale && (w.Tier == limits.TierWarn || w.Tier == limits.TierFull) {
				out.Limits.Warn = w.Label
			}
		}
	}
	for _, u := range rep.Limits.Unknown {
		if allow[u.Agent] {
			out.Limits.Unknown = append(out.Limits.Unknown, u)
		}
	}
	for _, b := range rep.Limits.Balances {
		if allow[b.Agent] {
			out.Limits.Balances = append(out.Limits.Balances, b)
		}
	}

	out.History = filterUsageHistory(rep.History, allow, now)
	return out
}

func filterUsageHistory(h uwatch.History, allow map[string]bool, now time.Time) uwatch.History {
	res := uwatch.History{ScannedAt: h.ScannedAt}
	for _, d := range h.Days {
		fd := uwatch.DayTotal{Date: d.Date}
		if len(d.ByAgent) > 0 {
			for k, c := range d.ByAgent {
				if !allow[k] {
					continue
				}
				if fd.ByAgent == nil {
					fd.ByAgent = map[string]uwatch.Count{}
				}
				fd.ByAgent[k] = c
				fd.Out += c.Out
				fd.In += c.In
			}
		}
		res.Days = append(res.Days, fd)
		res.WeekOut += fd.Out
		res.WeekIn += fd.In
	}
	if len(res.Days) > 0 {
		last := res.Days[len(res.Days)-1]
		res.TodayOut = last.Out
		res.TodayIn = last.In
	}
	for _, a := range h.ByAgent {
		if allow[a.AgentKey] {
			res.ByAgent = append(res.ByAgent, a)
		}
	}
	sort.Slice(res.ByAgent, func(i, j int) bool {
		if res.ByAgent[i].WeekOut != res.ByAgent[j].WeekOut {
			return res.ByAgent[i].WeekOut > res.ByAgent[j].WeekOut
		}
		return res.ByAgent[i].AgentKey < res.ByAgent[j].AgentKey
	})
	res.Activity = filterUsageActivity(h.Activity, allow, now)
	return res
}

func filterUsageActivity(a *uwatch.Activity, allow map[string]bool, now time.Time) *uwatch.Activity {
	if a == nil || a.Since == "" {
		return nil
	}
	byDate := make(map[string]uwatch.DayOut, len(a.Series))
	for _, d := range a.Series {
		var out int64
		var split map[string]int64
		for k, v := range d.ByAgent {
			if !allow[k] || v <= 0 {
				continue
			}
			out += v
			if split == nil {
				split = map[string]int64{}
			}
			split[k] = v
		}
		if out > 0 {
			byDate[d.Date] = uwatch.DayOut{Date: d.Date, Out: out, ByAgent: split}
		}
	}
	if len(byDate) == 0 {
		return nil
	}
	dates := make([]string, 0, len(byDate))
	for k := range byDate {
		dates = append(dates, k)
	}
	sort.Strings(dates)
	first, err := time.ParseInLocation("2006-01-02", dates[0], time.Local)
	if err != nil {
		return nil
	}
	todayKey := now.Local().Format("2006-01-02")
	if last := dates[len(dates)-1]; last > todayKey {
		todayKey = last
	}
	scoped := &uwatch.Activity{Since: dates[0]}
	run, best := 0, 0
	for d := first; ; d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		if key > todayKey {
			break
		}
		scoped.DaysKnown++
		if entry, ok := byDate[key]; ok && entry.Out > 0 {
			scoped.Series = append(scoped.Series, entry)
			scoped.AllOut += entry.Out
			scoped.ActiveDays++
			if entry.Out > scoped.PeakOut {
				scoped.PeakOut, scoped.PeakDate = entry.Out, key
			}
			run++
			if run > best {
				best = run
			}
		} else if key != todayKey {
			run = 0
		}
	}
	scoped.Streak, scoped.BestStreak = run, best
	return scoped
}

// UsageReportJSONBytes marshals an already-assembled UsageReport identically to UsageJSONBytes.
func UsageReportJSONBytes(rep UsageReport) ([]byte, error) {
	return json.MarshalIndent(rep, "", "  ")
}
