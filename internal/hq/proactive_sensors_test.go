package hq

import (
	"fmt"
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
	for _, want := range []string{"gtmux·matter·neglect", "2 matter(s)", "m-stale(stale)", "m-audit(closure-audit)", "gtmux hq workspace list --overview --json"} {
		if !strings.Contains(line, want) {
			t.Fatalf("neglect wake line missing %q: %s", want, line)
		}
	}
	if strings.Contains(line, "workspace overview") {
		t.Fatalf("neglect wake line must not emit phantom command: %s", line)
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

// C2HQ-002: selectNeglectedMattersFromDB scans ALL non-terminal matters directly via
// hqworkspace.Matters + ProjectMatter so 4th+ oldest stale or closure-audit matters
// are never hidden behind BuildOverview's Top-3 per-bucket cap.
func TestC2HQ002_FullMatterNeglectAndHorizonScanBeyondTop3OverviewCap(t *testing.T) {
	now := int64(1_800_000_000)
	db := hqworkspace.Empty()

	// 3 newer fresh open unheld matters (fill Overview.Following Top-3).
	for i := 1; i <= 3; i++ {
		id := fmt.Sprintf("m-fresh-%d", i)
		ts := now - int64(i*60)
		db.Matters[id] = hqworkspace.Matter{
			ID: id, Title: id, State: "open", CreatedAt: ts, UpdatedAt: ts, AssessmentAt: ts,
		}
	}
	// 2 older stale open unheld matters (4th and 5th -> dropped from Overview.Following).
	for i := 1; i <= 2; i++ {
		id := fmt.Sprintf("m-stale-old-%d", i)
		ts := now - int64(72+i)*3600
		db.Matters[id] = hqworkspace.Matter{
			ID: id, Title: id, State: "open", CreatedAt: ts, UpdatedAt: ts, AssessmentAt: ts,
		}
	}

	// 3 newer fresh held matters (fill Overview.OnHold Top-3).
	for i := 1; i <= 3; i++ {
		id := fmt.Sprintf("m-held-fresh-%d", i)
		ts := now - int64(i*120)
		db.Matters[id] = hqworkspace.Matter{
			ID: id, Title: id, State: "open", CreatedAt: ts, UpdatedAt: ts, AssessmentAt: ts,
			Responsibility: &hqworkspace.Responsibility{
				StepID: "s1", Action: "wait", AuthorityRef: "events:1",
				Hold: &hqworkspace.GoalHold{Kind: "external", SourceRef: "ci", Condition: "wait", NextCheck: now + 3600, Since: ts},
			},
		}
	}
	// 2 older closure-audit held matters (4th and 5th -> dropped from Overview.OnHold).
	for i := 1; i <= 2; i++ {
		id := fmt.Sprintf("m-audit-old-%d", i)
		ts := now - int64(10+i)*86400
		db.Matters[id] = hqworkspace.Matter{
			ID: id, Title: id, State: "open", CreatedAt: ts, UpdatedAt: ts, AssessmentAt: ts,
			Responsibility: &hqworkspace.Responsibility{
				StepID: "s1", Action: "wait", AuthorityRef: "events:1",
				Hold: &hqworkspace.GoalHold{Kind: "external", SourceRef: "ci", Condition: "wait", NextCheck: now + 3600, Since: ts, Extensions: 3},
			},
		}
	}

	// Terminal old matter -> must remain excluded.
	oldTerm := now - 20*86400
	db.Matters["m-completed-old"] = hqworkspace.Matter{
		ID: "m-completed-old", Title: "Done", State: "completed", CreatedAt: oldTerm, UpdatedAt: oldTerm, AssessmentAt: oldTerm,
	}

	// Confirm BuildOverview itself actually hides the 4th+ matters (the blind spot).
	ov := hqworkspace.BuildOverview(db, now)
	if got := len(selectNeglectedMatters(ov, nil, now, 0)); got != 0 {
		t.Fatalf("expected Top-3 BuildOverview to miss all 4 older neglected matters, got %d", got)
	}

	// Direct full-matter scan MUST catch all 4 older neglected matters (and skip terminal).
	allDue := selectNeglectedMattersFromDB(db, nil, now, 0)
	gotIDs := map[string]bool{}
	for _, it := range allDue {
		gotIDs[it.MatterID] = true
	}
	for _, want := range []string{"m-stale-old-1", "m-stale-old-2", "m-audit-old-1", "m-audit-old-2"} {
		if !gotIDs[want] {
			t.Errorf("selectNeglectedMattersFromDB missed %q; got %+v", want, gotIDs)
		}
	}
	if len(allDue) != 4 {
		t.Fatalf("selectNeglectedMattersFromDB len = %d, want 4 (%+v)", len(allDue), gotIDs)
	}

	// Cooldown suppresses a recently notified matter while keeping others due.
	withCooldown := selectNeglectedMattersFromDB(db, map[string]int64{
		"m-stale-old-1": now - 3600,
	}, now, matterNeglectCooldown)
	if len(withCooldown) != 3 {
		t.Fatalf("withCooldown len = %d, want 3", len(withCooldown))
	}
}
