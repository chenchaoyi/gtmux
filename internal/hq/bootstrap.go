package hq

import (
	"time"

	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/state"
)

const (
	// hqStartupCooldown defers low-priority standing/maintenance sensors right
	// after HQ launches or revives so the startup briefing finishes cleanly
	// without immediate background noise. Urgent real-time wakes are unaffected.
	hqStartupCooldown = 5 * time.Minute

	// staleOfflineWakeAge is the age threshold past which ordinary transient
	// wakes queued while HQ was offline are collapsed into one summary wake.
	staleOfflineWakeAge = 2 * time.Hour
)

func hqStartedPath() string { return state.WorkflowPath("hqwake", "last-started") }

func recordHQStarted(now int64) {
	if now <= 0 {
		return
	}
	_ = state.WriteInt64Marker(hqStartedPath(), now)
}

func inStartupCooldown(now int64) bool {
	started := state.ReadInt64Marker(hqStartedPath())
	if started <= 0 || now < started {
		return false
	}
	return now-started < int64(hqStartupCooldown/time.Second)
}

// bootstrapHQBaselines anchors unset consumption, distill, self-check, and tick
// cursors when a brand-new HQ home is initialized for the first time, so history
// accrued while the user ran gtmux without HQ does not flood the first session.
// Existing cursors are never overwritten.
func bootstrapHQBaselines(now, latestSeq int64) {
	if hqwake.Consumed() == hqwake.WatermarkUnset {
		hqwake.Consume(latestSeq)
	}
	if lastAt, lastSeq := readDistillMark(); lastAt == 0 && lastSeq == 0 {
		writeDistillMark(now, latestSeq)
	}
	if readSelfCheckAt() == 0 {
		writeSelfCheckAt(now)
	}
	hqwake.AnchorTick(now, latestSeq)
}

// prepareHQStart stamps the startup cooldown window and collapses expired
// ordinary transient offline wakes before HQ's first turn runs.
func prepareHQStart(now int64) {
	recordHQStarted(now)
	hqnudge.CollapseStaleOnStart(now*int64(time.Second), staleOfflineWakeAge)
}
