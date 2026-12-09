package hq

import (
	"strings"
	"testing"
)

// HCS-002: HQ playbook v73 en and zh workspace runbooks teach delivery-completes-goal
// boundary, superseding-release closure, and 2-recheck/7-day cap on silent external-hold extensions.
func TestHCS002_HQPlaybookTeachesClosureDisciplineAndExternalHoldCap(t *testing.T) {
	if hqPlaybookVersion < 73 {
		t.Fatalf("hqPlaybookVersion = %d, want >= 73", hqPlaybookVersion)
	}

	en := playbookText("en", "workspace.md")
	for _, want := range []string{
		"merged PR + green CI",
		"optional USB device check",
		"superseding release",
		"2 rechecks or 7 days",
		"closure_audit",
		"batch archiving",
	} {
		if !strings.Contains(en, want) {
			t.Errorf("en workspace runbook missing %q", want)
		}
	}

	zh := playbookText("zh", "workspace.md")
	for _, want := range []string{
		"PR 合入 + CI 全绿",
		"未连 USB 设备",
		"覆盖版本",
		"2 次复核或 7 天",
		"closure_audit",
		"批量归档",
	} {
		if !strings.Contains(zh, want) {
			t.Errorf("zh workspace runbook missing %q", want)
		}
	}
}

func TestCHO002PlaybookTeachesActiveWorkerUnheldOpenInsteadOfExternalHold(t *testing.T) {
	if hqPlaybookVersion < 76 {
		t.Fatalf("hqPlaybookVersion = %d, want >= 76", hqPlaybookVersion)
	}
	en := playbookText("en", "workspace.md")
	for _, want := range []string{"keep the matter unheld", "do not set `hold=external` merely to schedule a next-check timer"} {
		if !strings.Contains(en, want) {
			t.Errorf("en workspace runbook missing %q", want)
		}
	}
	zh := playbookText("zh", "workspace.md")
	for _, want := range []string{"归入 `ongoing`", "禁止仅为了设复核闹钟而挂 `hold=external`"} {
		if !strings.Contains(zh, want) {
			t.Errorf("zh workspace runbook missing %q", want)
		}
	}
}
