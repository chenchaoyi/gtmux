package hq

import (
	"fmt"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/advice"
	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/hqsurface"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// horizonWindowMinutes is the trigger window after a scheduled brief time (e.g.
// 09:30 -> 09:30..09:59) so a serve restart or brief sleep doesn't miss the slot.
const horizonWindowMinutes = 30

// horizonAdviceOverdueSec flags open advice older than 24 hours in horizon briefs.
const horizonAdviceOverdueSec int64 = 24 * 3600

func horizonLastSlotPath() string { return state.StorePath("horizon", "last-slot") }

// horizonSlotDue checks whether now falls inside a configured morningBrief or eodBrief
// window that has not yet fired today, and is NOT suppressed by configured quiet hours.
// Returns (slotKey "YYYY-MM-DD:morning|eod", label, true) when due.
func horizonSlotDue(sched hqsurface.ScheduleConfig, now time.Time, lastFiredSlot string) (string, string, bool) {
	if hqsurface.InQuietHours(sched, now) {
		return "", "", false
	}
	curMin := now.Hour()*60 + now.Minute()
	slots := []struct {
		name string
		raw  string
	}{
		{"morning", sched.MorningBrief},
		{"eod", sched.EodBrief},
	}
	for _, sl := range slots {
		targetMin, ok := hqsurface.ParseClockMinute(sl.raw)
		if !ok {
			continue
		}
		delta := (curMin - targetMin + 1440) % 1440
		if delta < horizonWindowMinutes {
			slotTime := now
			if curMin < targetMin {
				// Window crossed midnight (e.g. 23:45 checked at 00:05): attribute to
				// the starting day so the same slot cannot fire twice across midnight.
				slotTime = now.AddDate(0, 0, -1)
			}
			key := slotTime.Format("2006-01-02") + ":" + sl.name
			if key == lastFiredSlot {
				continue
			}
			return key, sl.name, true
		}
	}
	return "", "", false
}

// horizonCounts summarizes the zero-change gate inputs for a scheduled horizon brief.
type horizonCounts struct {
	StaleMatters  int
	WaitingPanes  int
	SpinningPanes int
	OverdueAdvice int
	UnreadEvents  int
}

func (c horizonCounts) hasSignal() bool {
	return c.StaleMatters > 0 || c.WaitingPanes > 0 || c.SpinningPanes > 0 || c.OverdueAdvice > 0 || c.UnreadEvents > 0
}

func formatHorizonBriefLine(slotLabel string, c horizonCounts) string {
	var fields []string
	if c.StaleMatters > 0 {
		fields = append(fields, fmt.Sprintf("stale-matters:%d", c.StaleMatters))
	}
	if c.WaitingPanes > 0 {
		fields = append(fields, fmt.Sprintf("waiting:%d", c.WaitingPanes))
	}
	if c.SpinningPanes > 0 {
		fields = append(fields, fmt.Sprintf("spinning:%d", c.SpinningPanes))
	}
	if c.OverdueAdvice > 0 {
		fields = append(fields, fmt.Sprintf("overdue-advice:%d", c.OverdueAdvice))
	}
	if c.UnreadEvents > 0 {
		fields = append(fields, fmt.Sprintf("unread:%d", c.UnreadEvents))
	}
	return hqwake.Line(hqwake.ClassHorizonBrief, slotLabel, strings.Join(fields, " "),
		"consult preferences & summarize material items concisely")
}

// horizonBriefSweep runs on the slow tick and emits a scheduled `horizon·brief` wake
// at configured morning/EOD slots — strictly zero-change gated (0 tokens when quiet).
func horizonBriefSweep(now time.Time, gather func() []radar.Pane) {
	nowSec := now.Unix()
	if inStartupCooldown(nowSec) {
		return
	}
	sched := hqsurface.LoadSchedule()
	if sched.MorningBrief == "" && sched.EodBrief == "" {
		return
	}
	lastSlot := strings.TrimSpace(state.ReadMarker(horizonLastSlotPath()))
	slotKey, label, due := horizonSlotDue(sched, now, lastSlot)
	if !due {
		return
	}
	hq := hqpane.Find()
	if hq == "" {
		return
	}

	var c horizonCounts
	if db, err := hqworkspace.New(state.HQHome()).Read(); err == nil && len(db.Matters) > 0 {
		ov := hqworkspace.BuildOverview(db, nowSec)
		c.StaleMatters = len(selectNeglectedMatters(ov, nil, nowSec, 0))
	}
	for _, p := range gather() {
		if p.PaneID == hq {
			continue
		}
		if p.Status == "waiting" {
			c.WaitingPanes++
		}
		if p.Status == "working" && state.Exists(spinWatchMarker(p.PaneID)) {
			c.SpinningPanes++
		}
	}
	if liveAdvice, err := advice.List(); err == nil {
		c.OverdueAdvice = len(advice.OpenOlderThan(liveAdvice, nowSec-horizonAdviceOverdueSec))
	}
	if unread := countUnreadSinceWatermark(hq); unread > 0 {
		c.UnreadEvents = unread
	}

	// Always stamp the slot once evaluated so an empty slot stays silent for the window.
	_ = state.WriteMarker(horizonLastSlotPath(), slotKey)
	if !c.hasSignal() {
		return
	}
	hqnudge.Deliver(hq, formatHorizonBriefLine(label, c))
}

// countUnreadSinceWatermark returns the unconsumed non-HQ event count without advancing
// HQ's consumption watermark (read-only check for the zero-change gate).
func countUnreadSinceWatermark(hqPane string) int {
	wm := hqwake.Consumed()
	if wm == hqwake.WatermarkUnset {
		return 0
	}
	return unreadScan(wm, hqPane).N
}
