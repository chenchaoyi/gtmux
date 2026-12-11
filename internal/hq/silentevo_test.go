package hq

import (
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/advice"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/radar"
)

func TestPHP5003_VoISpotCheckPassiveOmissionAndMaintenanceHints(t *testing.T) {
	// 1. EvaluateVoI: actively focused (<60s) or already mitigating certifies zero preventable harm.
	vFocused := EvaluateVoI(VoIInput{
		HarmTier:            advice.HarmHigh,
		Presence:            PresenceAvailable,
		UserFocusedOnTarget: true,
		FocusedIdleSec:      15,
	})
	if vFocused.PreventableHarm != 0 || vFocused.Band != VoIBandCertifySkip || vFocused.Reason != "user-actively-focused" {
		t.Fatalf("focused target expected certify_skip with 0 harm, got %+v", vFocused)
	}
	vMit := EvaluateVoI(VoIInput{
		HarmTier:          advice.HarmHigh,
		Presence:          PresenceAway,
		AlreadyMitigating: true,
	})
	if vMit.PreventableHarm != 0 || vMit.Band != VoIBandCertifySkip || vMit.Reason != "already-mitigating" {
		t.Fatalf("mitigating target expected certify_skip with 0 harm, got %+v", vMit)
	}
	// Away + high harm -> certify_act; deep_focus + low harm -> certify_skip.
	vAwayHigh := EvaluateVoI(VoIInput{
		HarmTier:     advice.HarmHigh,
		Presence:     PresenceAway,
		StaleMinutes: 60,
	})
	if vAwayHigh.Band != VoIBandCertifyAct || vAwayHigh.PreventableHarm <= 10 {
		t.Fatalf("away high-harm expected certify_act with escalated harm, got %+v", vAwayHigh)
	}
	vFocusLow := EvaluateVoI(VoIInput{
		HarmTier: advice.HarmLow,
		Presence: PresenceDeepFocus,
	})
	if vFocusLow.Band != VoIBandCertifySkip {
		t.Fatalf("deep_focus low-harm expected certify_skip, got %+v", vFocusLow)
	}

	// 2. SelectSilentSpotChecks: deterministic per UTC day, prioritizes throttled categories then >=24h idle panes, excludes HQ pane.
	now := int64(1_800_000_000)
	stats := []advice.AboutStats{
		{About: "pr-watch", Taken: 1, Declined: 5, ShouldThrottle: true},
		{About: "healthy", Taken: 5, Declined: 0, EligibleForL3: true},
	}
	panes := []radar.Pane{
		{PaneID: "%1", Loc: "hq:0.0", Status: "idle", Since: now - 48*3600},                 // HQ pane: excluded
		{PaneID: "%2", Loc: "dev:1.0", Status: "idle", Since: now - 30*3600},                // >=24h idle: eligible
		{PaneID: "%3", Loc: "dev:2.0", Status: "idle", Since: now - 2*3600},                 // <24h idle: excluded
		{PaneID: "%4", Loc: "dev:3.0", Status: "working", Since: now - 30*3600},             // working: excluded
		{PaneID: "%5", Loc: "dev:4.0", Status: "idle", Since: now - 40*3600, Errored: true}, // errored already surfaces: excluded
	}
	picks1 := SelectSilentSpotChecks(stats, panes, "%1", now, 2)
	picks2 := SelectSilentSpotChecks(stats, panes, "%1", now+120, 2)
	if len(picks1) != 2 || len(picks2) != 2 {
		t.Fatalf("expected 2 spot-check targets, got %+v / %+v", picks1, picks2)
	}
	if picks1[0].Kind != "throttled-category" || picks1[0].Target != "pr-watch" || !picks1[0].Silent {
		t.Fatalf("expected throttled-category first with Silent=true, got %+v", picks1[0])
	}
	if picks1[1].Kind != "silent-idle-pane" || picks1[1].Target != "%2" || !picks1[1].Silent {
		t.Fatalf("expected silent-idle-pane %%2 second with Silent=true, got %+v", picks1[1])
	}
	if picks1[0] != picks2[0] || picks1[1] != picks2[1] {
		t.Fatalf("spot-check selection not deterministic within UTC day: %+v vs %+v", picks1, picks2)
	}
	hint := spotCheckSelfCheckHint(picks1)
	if !strings.Contains(hint, "throttled-category:pr-watch") || !strings.Contains(hint, "silent-idle-pane:%2") || !strings.Contains(hint, "--omission") {
		t.Fatalf("unexpected spot-check hint: %q", hint)
	}

	// 3. DetectPassiveOmissions: flags human rescue after suppressed alert, deduplicates per (pane, category).
	suppressed := []SuppressedAlert{
		{Pane: "%7", Category: "git-hygiene", HarmTier: advice.HarmMedium, Reason: "throttled", SuppressedAt: now - 1000},
		{Pane: "%8", Category: "release", HarmTier: advice.HarmHigh, Reason: "deep-focus", SuppressedAt: now - 900},
		{Pane: "%9", Category: "hygiene", HarmTier: advice.HarmLow, Reason: "rate-limited", SuppressedAt: now - 800},
	}
	recs := []events.Record{
		{Ts: now - 700, Pane: "%7", Origin: "instruction", Summary: "fix the broken worktree branch"},
		{Ts: now - 600, Pane: "%7", Origin: "instruction", Summary: "retry build again"},
		{Ts: now - 500, Pane: "%8", Event: "UserPromptSubmit", Summary: "check deployment status"}, // high-harm: any manual takeover counts
		{Ts: now - 400, Pane: "%9", Origin: "instruction", Summary: "continue refactoring docs"},   // low-harm non-rescue: ignored
	}
	omissions := DetectPassiveOmissions(recs, suppressed, "%1", DefaultPassiveOmissionWindowSec)
	if len(omissions) != 2 {
		t.Fatalf("expected 2 passive omissions, got %+v", omissions)
	}
	if omissions[0].Pane != "%7" || omissions[0].Category != "git-hygiene" || omissions[1].Pane != "%8" || omissions[1].HarmTier != advice.HarmHigh {
		t.Fatalf("unexpected passive omissions: %+v", omissions)
	}

	// 4. distillCalibrationHint includes recovered and hold hints alongside throttle and l3-prompt.
	calHint := distillCalibrationHint([]advice.AboutStats{
		{About: "noisy", ShouldThrottle: true},
		{About: "reopened", ThrottleRecovered: true},
		{About: "shaky", HoldState: advice.HoldStateHold, HoldReason: "short-long-disagree"},
		{About: "clean", EligibleForL3: true},
	})
	for _, token := range []string{"throttle:noisy", "recovered:reopened", "hold:shaky", "l3-prompt:clean"} {
		if !strings.Contains(calHint, token) {
			t.Errorf("distillCalibrationHint missing %q in %q", token, calHint)
		}
	}
}

func TestPHP5005_PlaybookV84TeachesSilentEvoPhase5(t *testing.T) {
	if hqPlaybookVersion < 84 {
		t.Fatalf("hqPlaybookVersion = %d, want >= 84", hqPlaybookVersion)
	}
	for _, lang := range []string{"en", "zh"} {
		dispatchDoc := playbookText(lang, "dispatch.md")
		for _, token := range []string{"VoI", "--harm low|medium|high", "<60s"} {
			if !strings.Contains(dispatchDoc, token) {
				t.Errorf("playbook %s/dispatch.md missing %q", lang, token)
			}
		}
		maintDoc := playbookText(lang, "maintenance.md")
		for _, token := range []string{"--omission", "spot-check:", "recovered:", "hold:"} {
			if !strings.Contains(maintDoc, token) {
				t.Errorf("playbook %s/maintenance.md missing %q", lang, token)
			}
		}
	}
}

func TestSCV001SelectSilentSpotChecksSkipsUserMutedCategory(t *testing.T) {
	now := int64(1_800_000_000)
	stats := []advice.AboutStats{
		{About: "hygiene", ShouldThrottle: true, UserOverride: advice.OverrideQuiet, EffectiveMode: advice.EffectiveModeQuiet},
		{About: "momentum", ShouldThrottle: true, Taken: 1, Declined: 5, EffectiveMode: advice.EffectiveModeThrottled},
	}
	targets := SelectSilentSpotChecks(stats, nil, "%1", now, 2)
	if len(targets) != 1 || targets[0].Target != "momentum" {
		t.Fatalf("expected only auto-throttled momentum spot-checked (skipping user-muted hygiene), got %+v", targets)
	}
}

func TestR3H005_PassiveOmissionExcludesActiveHumanReasonsAndMachineSends(t *testing.T) {
	now := int64(1_800_000_000)

	// 1. ExtractSuppressedAlerts excludes VoI active-focus / already-mitigating and active-human yield reasons,
	// while retaining real budget/quiet suppressions and non-human yield reasons (plan-stale, action-lease-held).
	extractRecs := []events.Record{
		{Ts: now - 900, Event: "gtmux:audit:hq-notify", Pane: "%10", Summary: "suppressed:voi-user-actively-focused · harm=high · Focused alert"},
		{Ts: now - 890, Event: "gtmux:audit:hq-notify", Pane: "%11", Summary: "suppressed:voi-already-mitigating · harm=high · Already mitigating"},
		{Ts: now - 880, Event: "gtmux:audit:hq-notify", Pane: "%12", Summary: "suppressed:quiet-hours · harm=medium · Real suppressed alert"},
		{Ts: now - 870, Event: AuditEventYielded, Pane: "%13", Summary: "yielded-to-user (send · active-user-focus)"},
		{Ts: now - 860, Event: AuditEventYielded, Pane: "%14", Summary: "yielded-to-user (send · draft-or-unclear-composer)"},
		{Ts: now - 850, Event: AuditEventYielded, Pane: "%15", Summary: "yielded-to-user (send · user-instruction-after-plan)"},
		{Ts: now - 840, Event: AuditEventYielded, Pane: "%16", Summary: "yielded-to-user (reap · pane-busy)"},
		{Ts: now - 830, Event: AuditEventYielded, Pane: "%17", Summary: "yielded-to-user (reap · plan-stale)"},
	}
	suppressed := ExtractSuppressedAlerts(extractRecs)
	if len(suppressed) != 2 {
		t.Fatalf("ExtractSuppressedAlerts len=%d, want 2 (%%12 and %%17): %+v", len(suppressed), suppressed)
	}
	if suppressed[0].Pane != "%12" || suppressed[1].Pane != "%17" {
		t.Fatalf("unexpected extracted alerts: %+v", suppressed)
	}

	// 2. DetectPassiveOmissions ignores UserPromptSubmit attributable to HQ or peer-agent gtmux:audit:send,
	// while still catching genuine human rescue prompts (typed directly or sent via user/phone actor).
	alerts := []SuppressedAlert{
		{Pane: "%20", Category: "hq-notify", HarmTier: advice.HarmMedium, Reason: "quiet-hours", SuppressedAt: now - 1000},
		{Pane: "%21", Category: "hq-notify", HarmTier: advice.HarmHigh, Reason: "deep-focus", SuppressedAt: now - 1000},
		{Pane: "%22", Category: "hq-notify", HarmTier: advice.HarmMedium, Reason: "quiet-hours", SuppressedAt: now - 1000},
	}
	recs := []events.Record{
		// HQ automated send into %20 with a rescue-like phrase -> MUST NOT trigger passive omission.
		{Seq: 1, Ts: now - 700, Event: "UserPromptSubmit", Origin: "instruction", Pane: "%20", Summary: "retry the failed unit tests on branch"},
		{Seq: 2, Ts: now - 698, Event: events.AuditEventSend, Pane: "%20", Actor: "hq", Summary: "landed: retry the failed unit tests on branch"},
		// Peer agent send into %21 (even under high-harm alert, without Seq) -> MUST NOT trigger passive omission.
		{Ts: now - 650, Event: "UserPromptSubmit", Origin: "instruction", Pane: "%21", Summary: "check build logs and report"},
		{Ts: now - 648, Event: events.AuditEventSend, Pane: "%21", Actor: "agent:%9", Summary: "sent: check build logs and report"},
		// Human send from phone into %22 -> MUST still trigger passive omission.
		{Seq: 3, Ts: now - 600, Event: "UserPromptSubmit", Origin: "instruction", Pane: "%22", Summary: "fix the broken deployment immediately"},
		{Seq: 4, Ts: now - 598, Event: events.AuditEventSend, Pane: "%22", Actor: "phone:ios-1", Summary: "sent: fix the broken deployment immediately"},
	}
	omissions := DetectPassiveOmissions(recs, alerts, "%1", DefaultPassiveOmissionWindowSec)
	if len(omissions) != 1 {
		t.Fatalf("DetectPassiveOmissions len=%d, want 1 (only %%22 human phone rescue): %+v", len(omissions), omissions)
	}
	if omissions[0].Pane != "%22" {
		t.Fatalf("unexpected passive omission pane: %+v", omissions[0])
	}
}
