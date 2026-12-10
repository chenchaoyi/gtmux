package hq

import (
	"fmt"
	"sync"

	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// spinWatchThreshold is how long a non-HQ worker pane must remain continuously in
// `working` status before HQ is alerted once for that episode to check for spinning
// or thrashing before context burns out (docs/design/PROACTIVE-HQ.md). Seconds.
const spinWatchThreshold int64 = 25 * 60

var (
	spinWatchMu      sync.Mutex
	spinWorkSince    = map[string]int64{} // paneID -> unix timestamp when continuous working started
	spinWatchFindHQ  = hqpane.Find
	spinWatchDeliver = hqnudge.Deliver
)

func spinWatchMarker(pane string) string { return state.StorePath("spinwatch", pane) }

// spinWatchSweep runs on the single-goroutine serve slow tick and alerts a live HQ
// once per working episode when a non-HQ pane stays continuously `working` past
// spinWatchThreshold. Leaving `working` resets both the episode timer and the dedup
// marker so a subsequent long run can escalate again.
func spinWatchSweep(now int64, gather func() []radar.Pane) {
	hq := spinWatchFindHQ()
	panes := gather()
	live := make(map[string]bool, len(panes))

	var deliveries []string
	spinWatchMu.Lock()
	for _, p := range panes {
		if p.PaneID == "" {
			continue
		}
		live[p.PaneID] = true
		if p.Status != "working" || p.PaneID == hq {
			delete(spinWorkSince, p.PaneID)
			state.Remove(spinWatchMarker(p.PaneID))
			continue
		}
		since, ok := spinWorkSince[p.PaneID]
		if !ok || since <= 0 || since > now {
			spinWorkSince[p.PaneID] = now
			continue
		}
		if hq == "" {
			continue // nowhere to escalate yet; keep accumulating working duration
		}
		fired := state.Exists(spinWatchMarker(p.PaneID))
		if !shouldEscalateSpin(p.Status, since, now, spinWatchThreshold, fired) {
			continue
		}
		_ = state.Touch(spinWatchMarker(p.PaneID))
		mins := (now - since) / 60
		msg := hqwake.Line(hqwake.ClassStuckWorking, fmt.Sprintf("%s (%s)", p.Loc, p.PaneID),
			fmt.Sprintf("working continuously for %dm — check for spinning/thrashing", mins))
		deliveries = append(deliveries, msg)
	}
	for pane := range spinWorkSince {
		if !live[pane] {
			delete(spinWorkSince, pane)
			state.Remove(spinWatchMarker(pane))
		}
	}
	spinWatchMu.Unlock()

	for _, msg := range deliveries {
		spinWatchDeliver(hq, msg)
	}
}

// shouldEscalateSpin is the pure episode decision for stuck·working.
func shouldEscalateSpin(status string, sinceWorking, now, threshold int64, alreadyFired bool) bool {
	return status == "working" && sinceWorking > 0 && now-sinceWorking >= threshold && !alreadyFired
}
