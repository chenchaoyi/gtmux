package hqworkspace

import (
	"strings"
	"testing"
)

// HCS-001: GoalHold preserves since, increments extensions across external hold
// rollovers, flags closure_audit at >=2 extensions or >=7d age, and BuildOverview
// separates held open matters into on_hold instead of following.
func TestHCS001_ExternalHoldTrackingClosureAuditAndOverviewOnHoldSplit(t *testing.T) {
	s := phaseStore(t)
	if _, err := s.Create("goal-active", "Active task", 100); err != nil {
		t.Fatal(err)
	}

	const t0 int64 = 1_700_000_000
	baseHold := func(nextCheck int64) Responsibility {
		return Responsibility{
			StepID:       "hold-ext-1",
			Action:       "Wait for external device check",
			AuthorityRef: "user:instruction-one",
			Hold: &GoalHold{
				Kind:      "external",
				SourceRef: "events:461067",
				Condition: "Waiting for optional device verification",
				NextCheck: nextCheck,
			},
		}
	}

	// Initial external hold sets since=t0, extensions=0, closure_audit=false.
	goalPlan(t, s, baseHold(t0+3600), t0, "")
	d := phaseRead(t, s)
	h0 := d.Matters["goal-one"].Responsibility.Hold
	if h0 == nil || h0.Since != t0 || h0.Extensions != 0 {
		t.Fatalf("initial hold = %+v, want since=%d extensions=0", h0, t0)
	}
	if gs := GoalResponsibility(d, d.Matters["goal-one"], t0+100); gs.State != "held" || gs.ClosureAudit {
		t.Fatalf("initial held status = %+v, want held without closure_audit", gs)
	}

	// Overview places unheld open matter in Following and held open matter in OnHold.
	ov := BuildOverview(d, t0+100)
	if len(ov.Following) != 1 || ov.Following[0].MatterID != "goal-active" {
		t.Fatalf("overview.Following = %+v, want only goal-active", ov.Following)
	}
	if len(ov.OnHold) != 1 || ov.OnHold[0].MatterID != "goal-one" {
		t.Fatalf("overview.OnHold = %+v, want only goal-one", ov.OnHold)
	}

	// First extension increments extensions to 1 and keeps original since.
	goalPlan(t, s, baseHold(t0+7200), t0+3601, "")
	d = phaseRead(t, s)
	h1 := d.Matters["goal-one"].Responsibility.Hold
	if h1.Since != t0 || h1.Extensions != 1 {
		t.Fatalf("after 1st extension = %+v, want since=%d extensions=1", h1, t0)
	}

	// Second extension increments extensions to 2 and triggers closure_audit on expiry and briefing.
	goalPlan(t, s, baseHold(t0+10800), t0+7201, "")
	d = phaseRead(t, s)
	h2 := d.Matters["goal-one"].Responsibility.Hold
	if h2.Since != t0 || h2.Extensions != 2 {
		t.Fatalf("after 2nd extension = %+v, want since=%d extensions=2", h2, t0)
	}
	gsExpired := GoalResponsibility(d, d.Matters["goal-one"], t0+10801)
	if gsExpired.State != "owes-hq" || !gsExpired.ClosureAudit || !strings.Contains(gsExpired.Reason, "audit") {
		t.Fatalf("expired 2x-extended hold = %+v, want owes-hq + closure_audit=true", gsExpired)
	}
	proj := ProjectMatter(d, d.Matters["goal-one"], t0+8000)
	if proj.Briefing == nil || !proj.Briefing.ClosureAudit || proj.Briefing.HoldKind != "external" || proj.Briefing.HoldExtensions != 2 {
		t.Fatalf("briefing on 2x-extended hold = %+v, want closure_audit=true hold_kind=external extensions=2", proj.Briefing)
	}
}

func TestCHO002ExternalHoldWithActiveExecutionClassifiesAsFollowing(t *testing.T) {
	s := phaseStore(t)
	if _, err := s.Create("goal-paused", "User paused task", 100); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create("goal-idle-ext", "Idle external wait", 100); err != nil {
		t.Fatal(err)
	}
	const t0 int64 = 1_700_000_000
	liveWorker := Conversation{Agent: "agy", HomeID: "home-1", SessionID: "sess-live"}
	goalPlan(t, s, Responsibility{
		StepID:       "hold-ext-active",
		Action:       "Worker executing release",
		AuthorityRef: "user:instruction-one",
		Hold: &GoalHold{
			Kind:      "external",
			SourceRef: "events:481871",
			Condition: "Worker running; check at 21:30",
			NextCheck: t0 + 3600,
		},
	}, t0, "")
	d := phaseRead(t, s)
	activeExt := d.Matters["goal-one"]
	activeExt.Participants = []Association{{ID: "assoc-1", Conversation: liveWorker, Role: "execution", From: t0}}
	d.Matters["goal-one"] = activeExt

	paused := d.Matters["goal-paused"]
	paused.Responsibility = &Responsibility{
		StepID: "hold-paused",
		Hold:   &GoalHold{Kind: "paused", SourceRef: "user:pause", Condition: "Paused by user"},
	}
	paused.Participants = []Association{{ID: "assoc-2", Conversation: liveWorker, Role: "execution", From: t0}}
	d.Matters["goal-paused"] = paused

	idleExt := d.Matters["goal-idle-ext"]
	idleExt.Responsibility = &Responsibility{
		StepID: "hold-idle",
		Hold:   &GoalHold{Kind: "external", SourceRef: "events:1", Condition: "Waiting for vendor", NextCheck: t0 + 3600},
	}
	d.Matters["goal-idle-ext"] = idleExt

	live := []LiveSession{{Conversation: liveWorker, Status: "working"}}
	ov := BuildOverviewWithLive(d, t0+100, live)
	if len(ov.Following) != 1 || ov.Following[0].MatterID != "goal-one" {
		t.Fatalf("overview.Following = %+v, want goal-one", ov.Following)
	}
	if ov.Following[0].Briefing == nil || ov.Following[0].Briefing.Health != "active" {
		t.Fatalf("active external-held briefing = %+v, want health=active", ov.Following[0].Briefing)
	}
	if len(ov.OnHold) != 2 {
		t.Fatalf("overview.OnHold = %+v, want paused + idle external (2)", ov.OnHold)
	}
}
