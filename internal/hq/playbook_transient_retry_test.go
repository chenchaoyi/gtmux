package hq

import (
	"strings"
	"testing"
)

// TER-004: HQ playbook v72 en and zh runbooks teach single bounded auto-retry
// on clear transient network/API crashes with empty-composer guard and no retry loops.
func TestTER004_HQPlaybookTeachesBoundedTransientCrashRetry(t *testing.T) {
	if hqPlaybookVersion < 72 {
		t.Fatalf("hqPlaybookVersion = %d, want >= 72", hqPlaybookVersion)
	}

	en := playbookText("en", "dispatch.md")
	for _, want := range []string{
		"Crash recovery on transient network errors",
		"404",
		"500/502/503/504",
		"once",
		"empty composer",
		"Never retry in a loop",
		"gtmux send --message-file",
	} {
		if !strings.Contains(en, want) {
			t.Errorf("en dispatch runbook missing %q", want)
		}
	}

	zh := playbookText("zh", "dispatch.md")
	for _, want := range []string{
		"瞬时网络异常崩溃的自动重试",
		"404",
		"500/502/503/504",
		"自动发送一次",
		"空输入框",
		"严禁循环重试",
		"gtmux send --message-file",
	} {
		if !strings.Contains(zh, want) {
			t.Errorf("zh dispatch runbook missing %q", want)
		}
	}
}
