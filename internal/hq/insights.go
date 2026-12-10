package hq

import (
	"time"

	"github.com/chenchaoyi/gtmux/internal/insights"
	"github.com/chenchaoyi/gtmux/internal/state"
)

const (
	insightsIntervalSec = 5 * 60
	insightsTickBudget  = 250 * time.Millisecond
)

func insightsLastAttemptPath() string { return state.StorePath("insights", "last-attempt") }

// insightsSensor incrementally advances the single-ledger session insights index on
// serve's slow-tick within a strict wall-clock budget so UI requests read pre-aggregated
// summaries in milliseconds without blocking the hub.
func insightsSensor(now int64) {
	if inStartupCooldown(now) {
		return
	}
	if last := insights.LastSyncAt(insights.Dir()); last != 0 && now-last < insightsIntervalSec {
		return
	}
	if attempt := state.ReadInt64Marker(insightsLastAttemptPath()); attempt != 0 && now >= attempt && now-attempt < insightsIntervalSec {
		return
	}
	_ = state.WriteInt64Marker(insightsLastAttemptPath(), now)
	_, _ = insights.Sync(insights.Dir(), insights.SyncOptions{
		Now:          time.Unix(now, 0),
		MachineHeads: machineHeads(),
		Budget:       insightsTickBudget,
	})
}
