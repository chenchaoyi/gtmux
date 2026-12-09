package hq

import (
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/advice"
)

func TestPHP4002_DistillCalibrationHintAndZeroChangeGate(t *testing.T) {
	// Zero-change gate MUST still refuse to fire even if calibration categories exist.
	now := int64(1_760_000_000)
	if fire, _ := shouldDistill(now, now-10*86400, 0, 0, 0); fire {
		t.Fatalf("shouldDistill must remain silent when notable==0 && pending==0")
	}

	if got := distillCalibrationHint(nil); got != "" {
		t.Fatalf("expected empty calibration hint for empty stats, got %q", got)
	}

	stats := []advice.AboutStats{
		{About: "git-hygiene", Given: 6, Taken: 6, TakenRate: 1.0, HasRate: true, EligibleForL3: true},
		{About: "noisy-remind", Given: 5, Taken: 1, Declined: 4, TakenRate: 0.2, HasRate: true, ShouldThrottle: true},
		{About: "neutral", Given: 5, Taken: 3, Declined: 2, TakenRate: 0.6, HasRate: true},
	}
	hint := distillCalibrationHint(stats)
	if !strings.Contains(hint, "throttle:noisy-remind") {
		t.Fatalf("expected throttle hint, got %q", hint)
	}
	if !strings.Contains(hint, "l3-prompt:git-hygiene") {
		t.Fatalf("expected l3-prompt hint, got %q", hint)
	}
	if strings.Contains(hint, "neutral") {
		t.Fatalf("neutral category must not appear in calibration hint: %q", hint)
	}
}

func TestPHP4004_PlaybookV83CoversPhase4Guidance(t *testing.T) {
	if hqPlaybookVersion < 83 {
		t.Fatalf("expected hqPlaybookVersion >= 83, got %d", hqPlaybookVersion)
	}
	en := playbookText("en", "maintenance.md")
	zh := playbookText("zh", "maintenance.md")
	for _, needle := range []string{"pref-mined-", "advice --tally", "autonomy_upgrade", "preference-drift"} {
		if !strings.Contains(en, needle) {
			t.Errorf("en maintenance runbook missing Phase 4 guidance %q", needle)
		}
	}
	for _, needle := range []string{"pref-mined-", "advice --tally", "autonomy_upgrade", "偏好漂移"} {
		if !strings.Contains(zh, needle) {
			t.Errorf("zh maintenance runbook missing Phase 4 guidance %q", needle)
		}
	}
}
