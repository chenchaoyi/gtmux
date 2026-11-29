package radar

import (
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/limits"
	uwatch "github.com/chenchaoyi/gtmux/internal/usage"
)

// USG-CMP-001: FilterUsageReport scopes windows, balances, sessions, 7d totals, and
// 366-day Activity metrics to selected agents, and usageSources marks kimi tokens:true.
func TestUSGCMP001_FilterUsageReportAndKimiSource(t *testing.T) {
	sources := usageSources(UsageReport{}, nil, func(name string) string {
		if name == "kimi" {
			return "/fixture/bin/kimi"
		}
		return ""
	})
	if len(sources) != 1 || sources[0].Agent != "kimi" || !sources[0].Tokens || sources[0].Account != "unsupported" {
		t.Fatalf("kimi usage source = %+v, want installed tokens=true account=unsupported", sources)
	}

	keys, bad := NormalizeUsageAgentKeys([]string{"codex, antigravity", "Claude Code"})
	if len(bad) != 0 || len(keys) != 3 || keys[0] != "codex" || keys[1] != "agy" || keys[2] != "claude" {
		t.Fatalf("NormalizeUsageAgentKeys = (%v, %v), want ([codex agy claude], [])", keys, bad)
	}

	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.Local)
	rep := UsageReport{
		Sessions: []UsageRow{
			{PaneID: "%1", Agent: "Codex", AgentKey: "codex", Tok: 5000, Rate: 100},
			{PaneID: "%2", Agent: "Antigravity", AgentKey: "agy", Tok: 8000, Rate: 300},
			{PaneID: "%3", Agent: "Claude Code", AgentKey: "claude", Tok: 2000, Rate: 0},
		},
		Types: []UsageRollup{
			{AgentKey: "agy", Sessions: 1, Tok: 8000, Rate: 300},
			{AgentKey: "claude", Sessions: 1, Tok: 2000, Rate: 0},
			{AgentKey: "codex", Sessions: 1, Tok: 5000, Rate: 100},
		},
		Sources: []UsageSource{
			{Agent: "claude", Name: "Claude Code", Installed: true, Tokens: true, Account: "quota"},
			{Agent: "codex", Name: "Codex", Installed: true, Tokens: true, Account: "quota"},
			{Agent: "agy", Name: "Antigravity", Installed: true, Tokens: true, Account: "unsupported"},
		},
		Limits: limits.Report{
			Warn: "claude week (all models)",
			Windows: []limits.Window{
				{Agent: "claude", AgentName: "Claude Code", Label: "claude week (all models)", PctUsed: 90, Tier: limits.TierWarn},
				{Agent: "codex", AgentName: "Codex", Label: "codex week", PctUsed: 8},
			},
		},
		History: uwatch.History{
			Days: []uwatch.DayTotal{
				{
					Date: "2026-11-28",
					Out:  3000,
					In:   9000,
					ByAgent: map[string]uwatch.Count{
						"claude": {Out: 2000, In: 6000},
						"agy":    {Out: 1000, In: 3000},
					},
				},
				{
					Date: "2026-11-29",
					Out:  4500,
					In:   12000,
					ByAgent: map[string]uwatch.Count{
						"codex": {Out: 1500, In: 4000},
						"agy":   {Out: 3000, In: 8000},
					},
				},
			},
			TodayOut: 4500,
			WeekOut:  7500,
			ByAgent: []uwatch.AgentHistory{
				{AgentKey: "agy", AgentName: "Antigravity", TodayOut: 3000, WeekOut: 4000},
				{AgentKey: "claude", AgentName: "Claude Code", TodayOut: 0, WeekOut: 2000},
				{AgentKey: "codex", AgentName: "Codex", TodayOut: 1500, WeekOut: 1500},
			},
			Activity: &uwatch.Activity{
				Since:   "2026-11-28",
				AllOut:  7500,
				PeakOut: 4500,
				Series: []uwatch.DayOut{
					{Date: "2026-11-28", Out: 3000, ByAgent: map[string]int64{"claude": 2000, "agy": 1000}},
					{Date: "2026-11-29", Out: 4500, ByAgent: map[string]int64{"codex": 1500, "agy": 3000}},
				},
			},
		},
	}

	scoped := FilterUsageReport(rep, []string{"agy"}, now)
	if len(scoped.Sessions) != 1 || scoped.Sessions[0].AgentKey != "agy" {
		t.Fatalf("scoped.Sessions = %+v, want only agy", scoped.Sessions)
	}
	if len(scoped.Limits.Windows) != 0 || scoped.Limits.Warn != "" {
		t.Fatalf("scoped.Limits = %+v, want empty windows and cleared warn", scoped.Limits)
	}
	if scoped.History.TodayOut != 3000 || scoped.History.WeekOut != 4000 {
		t.Fatalf("scoped.History today/week = %d/%d, want 3000/4000", scoped.History.TodayOut, scoped.History.WeekOut)
	}
	if scoped.History.Activity == nil || scoped.History.Activity.AllOut != 4000 || scoped.History.Activity.PeakOut != 3000 || scoped.History.Activity.Streak != 2 {
		t.Fatalf("scoped.History.Activity = %+v, want AllOut=4000 PeakOut=3000 Streak=2", scoped.History.Activity)
	}
}
