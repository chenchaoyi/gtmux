package hq

import (
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/advice"
	"github.com/chenchaoyi/gtmux/internal/events"
)

func TestPHRW001_EnforceCommanderYieldAuditsAndRespectsActionLease(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := int64(1_800_000_000)
	repo := t.TempDir()

	// 1. Hazard (newer user instruction) yields, appends gtmux:audit:yielded, and releases lease.
	verdict, rel := EnforceCommanderYield(YieldRequest{
		TargetPane:    "%12",
		TargetSession: "dev",
		ObservedSeq:   100,
		PlannedAt:     now - 5,
		Now:           now,
	}, repo, "feat/x", "reap", func(paneID, sessionName string, observedSeq int64) YieldSnapshot {
		return YieldSnapshot{
			LatestUserInstructionSeq: 101,
			ComposerClear:            true,
		}
	})
	rel()
	if !verdict.Yield || verdict.Reason != "user-instruction-after-plan" {
		t.Fatalf("expected user-instruction-after-plan yield, got %+v", verdict)
	}
	if IsActionLeaseHeld(repo, "feat/x", "reap") {
		t.Fatal("lease was not released after yield abort")
	}

	recs := events.Read(3600, now+10)
	foundAudit := false
	for _, r := range recs {
		if r.Event == AuditEventYielded && r.Pane == "%12" && strings.Contains(r.Summary, "yielded-to-user") && strings.Contains(r.Summary, "user-instruction-after-plan") {
			if !events.IsAudit(r) {
				t.Fatalf("expected AuditEventYielded to satisfy events.IsAudit: %+v", r)
			}
			foundAudit = true
			break
		}
	}
	if !foundAudit {
		t.Fatalf("expected gtmux:audit:yielded record in journal, got %+v", recs)
	}

	// 2. Contending action lease causes yield with action-lease-held.
	held, err := AcquireActionLease(repo, "feat/x", "reap", DefaultActionLeaseTTLSec)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Release() }()
	verdictLease, relLease := EnforceCommanderYield(YieldRequest{
		TargetPane:    "%12",
		TargetSession: "dev",
		ObservedSeq:   100,
		PlannedAt:     now - 2,
		Now:           now,
	}, repo, "feat/x", "reap", func(paneID, sessionName string, observedSeq int64) YieldSnapshot {
		return YieldSnapshot{ComposerClear: true}
	})
	relLease()
	if !verdictLease.Yield || verdictLease.Reason != "action-lease-held" {
		t.Fatalf("expected action-lease-held yield, got %+v", verdictLease)
	}

	// 3. Clear snapshot + free lease passes and holds lease until released.
	_ = held.Release()
	verdictOK, relOK := EnforceCommanderYield(YieldRequest{
		TargetPane:    "%12",
		TargetSession: "dev",
		ObservedSeq:   100,
		PlannedAt:     now - 2,
		Now:           now,
	}, repo, "feat/x", "reap", func(paneID, sessionName string, observedSeq int64) YieldSnapshot {
		return YieldSnapshot{ComposerClear: true}
	})
	if verdictOK.Yield {
		t.Fatalf("expected clean pass, got yield %+v", verdictOK)
	}
	if !IsActionLeaseHeld(repo, "feat/x", "reap") {
		t.Fatal("expected action lease to remain held until caller releases")
	}
	relOK()
	if IsActionLeaseHeld(repo, "feat/x", "reap") {
		t.Fatal("expected action lease to be released after relOK()")
	}
}

func TestPHRW003_ExtractSuppressedAlertsAndPassiveOmissionSelfCheckHint(t *testing.T) {
	now := int64(1_800_000_000)
	recs := []events.Record{
		{Ts: now - 900, Event: "gtmux:audit:hq-notify", Pane: "%7", Summary: "suppressed:harm-budget-reserved · harm=high · Deploy red"},
		{Ts: now - 800, Event: "gtmux:audit:hq-notify", Pane: "%8", Summary: "sent=1 · harm=medium · PR green"}, // sent: ignore
		{Ts: now - 700, Event: AuditEventYielded, Pane: "%9", Summary: "yielded-to-user (send · active-user-focus)"},
		{Ts: now - 500, Event: "UserPromptSubmit", Pane: "%7", Summary: "inspect deployment logs now"}, // high harm -> any human takeover
		{Ts: now - 400, Origin: "instruction", Pane: "%9", Summary: "fix the stuck migration script"},  // medium harm + rescue cue
	}

	suppressed := ExtractSuppressedAlerts(recs)
	if len(suppressed) != 2 {
		t.Fatalf("ExtractSuppressedAlerts len=%d, want 2: %+v", len(suppressed), suppressed)
	}
	if suppressed[0].Pane != "%7" || suppressed[0].HarmTier != advice.HarmHigh || suppressed[0].Reason != "harm-budget-reserved" {
		t.Fatalf("unexpected first suppressed alert: %+v", suppressed[0])
	}
	if suppressed[1].Pane != "%9" || suppressed[1].Category != "l2-yield" {
		t.Fatalf("unexpected second suppressed alert: %+v", suppressed[1])
	}

	omissions := DetectPassiveOmissions(recs, suppressed, "%1", DefaultPassiveOmissionWindowSec)
	if len(omissions) != 2 {
		t.Fatalf("DetectPassiveOmissions len=%d, want 2: %+v", len(omissions), omissions)
	}
	hint := passiveOmissionSelfCheckHint(omissions)
	for _, token := range []string{"passive-omission", "%7/hq-notify(high)", "%9/l2-yield(medium)", "--omission"} {
		if !strings.Contains(hint, token) {
			t.Errorf("passiveOmissionSelfCheckHint missing %q in %q", token, hint)
		}
	}
}

func TestPHRW004_HelpCatalogAndPlaybookV85Alignment(t *testing.T) {
	if hqPlaybookVersion < 85 {
		t.Fatalf("hqPlaybookVersion = %d, want >= 85", hqPlaybookVersion)
	}
	var hasProposals, hasNotify bool
	for _, f := range HelpFlags() {
		if f.Name == "proposals --help" {
			hasProposals = true
		}
		if f.Name == "notify --help" {
			hasNotify = true
		}
	}
	if !hasProposals || !hasNotify {
		t.Fatalf("HelpFlags missing proposals/notify entries: proposals=%v notify=%v", hasProposals, hasNotify)
	}
	for _, lang := range []string{"en", "zh"} {
		ws := playbookText(lang, "workspace.md")
		for _, token := range []string{"trigger_kind", "on_pane_done", "on_pr_ci", "on_user_return", "on_resource_ok", "trigger_target"} {
			if !strings.Contains(ws, token) {
				t.Errorf("playbook %s/workspace.md missing %q", lang, token)
			}
		}
		disp := playbookText(lang, "dispatch.md")
		for _, token := range []string{"--l2 --observed-seq", "gtmux:audit:yielded"} {
			if !strings.Contains(disp, token) {
				t.Errorf("playbook %s/dispatch.md missing %q", lang, token)
			}
		}
		maint := playbookText(lang, "maintenance.md")
		if !strings.Contains(maint, "passive-omission:") {
			t.Errorf("playbook %s/maintenance.md missing passive-omission:", lang)
		}
		start := playbookText(lang, "startup.md")
		if !strings.Contains(start, "hqSchedule") {
			t.Errorf("playbook %s/startup.md missing hqSchedule", lang)
		}
	}
}
