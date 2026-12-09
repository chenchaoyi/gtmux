package hq

import (
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/hqsurface"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
)

func TestPHQ004_SpinWatchDecisionAndEpisodeRearm(t *testing.T) {
	// Not long enough yet.
	if shouldEscalateSpin("working", 1000, 1000+spinWatchThreshold-1, spinWatchThreshold, false) {
		t.Fatal("escalated before threshold")
	}
	// Past threshold, not fired yet -> escalate.
	if !shouldEscalateSpin("working", 1000, 1000+spinWatchThreshold, spinWatchThreshold, false) {
		t.Fatal("failed to escalate at threshold")
	}
	// Already fired in this episode -> dedup.
	if shouldEscalateSpin("working", 1000, 1000+spinWatchThreshold+600, spinWatchThreshold, true) {
		t.Fatal("re-escalated inside the same working episode")
	}
	// Pane left working -> never escalate.
	if shouldEscalateSpin("idle", 1000, 1000+spinWatchThreshold+600, spinWatchThreshold, false) {
		t.Fatal("escalated for non-working pane")
	}
}

func TestPHQ004_MatterNeglectSelectionCooldownAndCoalescing(t *testing.T) {
	now := int64(200_000)
	ov := hqworkspace.Overview{
		Following: []hqworkspace.OverviewItem{
			{MatterID: "m-fresh", MatterProjection: hqworkspace.MatterProjection{Briefing: &hqworkspace.MatterBriefing{Health: "active"}}},
			{MatterID: "m-stale", MatterProjection: hqworkspace.MatterProjection{Briefing: &hqworkspace.MatterBriefing{Health: "stale", Stale: true}}},
			{MatterID: "m-term", MatterProjection: hqworkspace.MatterProjection{Briefing: &hqworkspace.MatterBriefing{Health: "terminal", Stale: true}}},
		},
		OnHold: []hqworkspace.OverviewItem{
			{MatterID: "m-audit", MatterProjection: hqworkspace.MatterProjection{Briefing: &hqworkspace.MatterBriefing{Health: "held", ClosureAudit: true}}},
			{MatterID: "m-recent", MatterProjection: hqworkspace.MatterProjection{Briefing: &hqworkspace.MatterBriefing{Health: "stale", Stale: true}}},
		},
	}
	last := map[string]int64{
		"m-recent": now - 3600, // notified 1h ago -> inside 24h cooldown
		"m-stale":  now - matterNeglectCooldown - 10,
	}
	got := selectNeglectedMatters(ov, last, now, matterNeglectCooldown)
	if len(got) != 2 || got[0].MatterID != "m-stale" || got[1].MatterID != "m-audit" {
		t.Fatalf("selectNeglectedMatters = %+v, want [m-stale, m-audit]", got)
	}
	line := formatMatterNeglectLine(got)
	for _, want := range []string{"gtmux·matter·neglect", "2 matter(s)", "m-stale(stale)", "m-audit(closure-audit)", "gtmux hq workspace overview --json"} {
		if !strings.Contains(line, want) {
			t.Fatalf("neglect wake line missing %q: %s", want, line)
		}
	}
}

func TestPHQ004_HorizonBriefSlotQuietSuppressionAndZeroChangeGate(t *testing.T) {
	sched := hqsurface.ScheduleConfig{
		QuietStart:   "23:00",
		QuietEnd:     "08:30",
		MorningBrief: "09:30",
		EodBrief:     "18:30",
		WeekendQuiet: true,
	}
	// Inside morning window on Wednesday -> due once.
	wedMorning := time.Date(2026, 12, 9, 9, 35, 0, 0, time.Local)
	key, label, ok := horizonSlotDue(sched, wedMorning, "")
	if !ok || key != "2026-12-09:morning" || label != "morning" {
		t.Fatalf("wed morning due = (%q, %q, %v)", key, label, ok)
	}
	// Already fired today -> suppressed.
	if _, _, ok := horizonSlotDue(sched, wedMorning, key); ok {
		t.Fatal("same-day morning slot fired twice")
	}
	// Outside 30m window -> not due.
	if _, _, ok := horizonSlotDue(sched, time.Date(2026, 12, 9, 10, 5, 0, 0, time.Local), ""); ok {
		t.Fatal("fired after 30m window")
	}
	// Saturday morning with weekendQuiet=true -> suppressed.
	satMorning := time.Date(2026, 12, 12, 9, 35, 0, 0, time.Local)
	if _, _, ok := horizonSlotDue(sched, satMorning, ""); ok {
		t.Fatal("horizon brief fired during weekend quiet")
	}
	// Zero-change gate: empty counts produce no signal.
	if (horizonCounts{}).hasSignal() {
		t.Fatal("empty horizonCounts must not signal")
	}
	c := horizonCounts{StaleMatters: 2, WaitingPanes: 1, OverdueAdvice: 1}
	if !c.hasSignal() {
		t.Fatal("non-empty horizonCounts must signal")
	}
	line := formatHorizonBriefLine("morning", c)
	for _, want := range []string{"gtmux·horizon·brief", "morning", "stale-matters:2", "waiting:1", "overdue-advice:1"} {
		if !strings.Contains(line, want) {
			t.Fatalf("horizon brief line missing %q: %s", want, line)
		}
	}
}
