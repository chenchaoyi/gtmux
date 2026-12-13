// The usage-watch fleet producer: per-session token snapshots + a per-agent-type
// rollup (summed rate judged against the type layer). Feeds `gtmux usage` and
// GET /api/usage. See openspec usage-watch.
package radar

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/dsh"
	"github.com/chenchaoyi/gtmux/internal/limits"
	"github.com/chenchaoyi/gtmux/internal/resource"
	uwatch "github.com/chenchaoyi/gtmux/internal/usage"
)

// UsageRow is one session's usage + identity (the CLI/API shape).
type UsageRow struct {
	Source    string  `json:"source,omitempty"`
	SessionID string  `json:"session_id,omitempty"`
	HomeID    string  `json:"home_id,omitempty"`
	Title     string  `json:"title,omitempty"`
	PaneID    string  `json:"pane_id,omitempty"`
	Loc       string  `json:"loc,omitempty"`
	Agent     string  `json:"agent"`     // display name
	AgentKey  string  `json:"agent_key"` // hook key (threshold identity)
	Status    string  `json:"status"`
	Tok       int64   `json:"tok"`  // cumulative output tokens
	In        int64   `json:"in"`   // cumulative non-cached input tokens
	Ctx       float64 `json:"ctx"`  // live context fraction
	Rate      int64   `json:"rate"` // output tokens/min (recent window)
	UsageWarn string  `json:"usage_warn,omitempty"`
}

// UsageRollup is a per-agent-type aggregate.
type UsageRollup struct {
	AgentKey  string `json:"agent_key"`
	Sessions  int    `json:"sessions"`
	Tok       int64  `json:"tok"`
	Rate      int64  `json:"rate"` // summed across the type's sessions
	UsageWarn string `json:"usage_warn,omitempty"`
}

type UsageReport struct {
	Sessions []UsageRow      `json:"sessions"`
	Types    []UsageRollup   `json:"types"`
	Sources  []UsageSource   `json:"sources,omitempty"`
	Limits   limits.Report   `json:"limits"`   // real subscription windows (limits-watch)
	Resource resource.Report `json:"resource"` // local machine resources (resource-watch)
	// History (usage-daily-totals): tokens per local day across every agent, the last
	// seven days, with today's and the week's sums — what the "output so far" block
	// could never say.
	History uwatch.History `json:"history"`
}

// GatherUsage assembles rows over the current radar (radar ordering) + rollups.
func GatherUsage() UsageReport { return NewCollection().Usage() }

func (c *Collection) Usage() UsageReport {
	now := time.Now()
	panes := c.Agents()
	rep := UsageReport{}
	agg := map[string]*UsageRollup{}
	for _, p := range panes {
		agentKey, sessionID := sessionRef(p)
		if sessionID == "" || agentKey == "dsh" && p.homeID != "" && p.homeID != dsh.HomeID() {
			continue
		}
		u, ok := uwatch.ForSessionScoped(agentKey, sessionID, now, c.codexPaths())
		if !ok {
			continue
		}
		row := UsageRow{
			Source: p.source, SessionID: sessionID, HomeID: p.homeID, Title: p.Task,
			PaneID: p.PaneID, Loc: p.Loc, Agent: p.Agent, AgentKey: agentKey,
			Status: p.Status, Tok: u.OutTok, In: u.InTok, Ctx: u.CtxFrac,
			Rate: u.RatePerMin, UsageWarn: uwatch.EvaluateSession(u),
		}
		rep.Sessions = append(rep.Sessions, row)
		a := agg[agentKey]
		if a == nil {
			a = &UsageRollup{AgentKey: agentKey}
			agg[agentKey] = a
		}
		a.Sessions++
		a.Tok += u.OutTok
		a.Rate += u.RatePerMin
	}
	for _, a := range agg {
		a.UsageWarn = uwatch.TypeRateWarn(a.AgentKey, a.Rate)
		rep.Types = append(rep.Types, *a)
	}
	sort.Slice(rep.Types, func(i, j int) bool { return rep.Types[i].AgentKey < rep.Types[j].AgentKey })
	// Real subscription-window remaining and cached balances (cache-only; background
	// refresh runs in serve slowtick so usage polling never blocks on external probes).
	rep.Limits, _ = limits.ReadCached(limits.LoadConfig(), now)
	// Local machine resources (cheap sampling; the warn NUDGE is emitted only from
	// the serve tick, not here — see slowTickEval — so no read-check-write race).
	rep.Resource = CurrentResource()
	// Tokens by day (usage-daily-totals): read what the logs appended, then report the
	// last seven days. Incremental by byte watermark, so a call costs a stat per log.
	uwatch.UpdateDaily(now)
	rep.History = uwatch.DailyHistory(now, agents.DisplayNames())
	rep.Sources = relevantUsageSources(rep, panes)
	return rep
}

// UsageJSONBytes serves the CLI --json and GET /api/usage identically.
func UsageJSONBytes() ([]byte, error) {
	return json.MarshalIndent(GatherUsage(), "", "  ")
}
