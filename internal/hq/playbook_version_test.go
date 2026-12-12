package hq

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// A charter edit that does not bump hqPlaybookVersion reaches nobody.
//
// `gtmux hq` re-seeds an existing home only when the SHIPPED version is newer than the
// installed one. Change the text and leave the number alone and the new charter ships,
// installs, and never replaces the AGENTS.md of any home that already has one — the very
// people the change was written for. CLAUDE.md says so in bold, and the tests said
// nothing: they assert that particular phrases are PRESENT and that the version is at
// least N, so an edit that adds a rule, or rewrites one, or deletes one those tests do
// not name, passes with the number untouched. Verified by editing the English charter
// and running the package: green.
//
// So the text is fingerprinted, and the fingerprint is filed under the version that
// carries it. Edit the charter and this fails with the new value to paste in.
//
// The boundary, stated: nothing here can force the number UP. Someone can satisfy this
// by overwriting the fingerprint for the current version, which is the right move while
// that version is still unreleased and being iterated on. What it removes is doing it by
// accident — the omission is now a line in the diff somebody chose to write.
func TestChangingTheCharterBumpsTheVersion(t *testing.T) {
	sum := charterFingerprint()
	want, known := playbookFingerprints[hqPlaybookVersion]
	if !known {
		t.Fatalf("hqPlaybookVersion is %d and no fingerprint is filed for it.\n"+
			"  Add it to playbookFingerprints in hq.go:  %d: %q,",
			hqPlaybookVersion, hqPlaybookVersion, sum)
	}
	if sum != want {
		t.Fatalf("the seeded charter text changed but hqPlaybookVersion is still %d.\n"+
			"  An existing HQ home re-seeds only when the shipped version is NEWER than the\n"+
			"  installed one, so this edit reaches nobody who already has a home.\n"+
			"    → bump hqPlaybookVersion, then file the new fingerprint:  %d: %q,\n"+
			"  If %d has not shipped and you are still iterating on it, replace its\n"+
			"  fingerprint instead — deliberately.",
			hqPlaybookVersion, hqPlaybookVersion+1, sum, hqPlaybookVersion)
	}
}

// Any shipped entry or procedure edit needs a new version because runbooks are
// published under a versioned path, as a set.
func charterFingerprint() string {
	h := sha256.New()
	for _, lang := range []string{"en", "zh"} {
		h.Write([]byte(playbookIn(lang)))
		for _, name := range runbookNames {
			h.Write([]byte(name))
			h.Write([]byte(playbookText(lang, name)))
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func TestMER004_PlaybookTeachesRoutingAndGearShift(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		dispatchDoc := playbookText(lang, "dispatch.md")
		for _, token := range []string{"gtmux route resolve", "--preset", "--effort", "gtmux spawn --oneshot --preset deep"} {
			if !strings.Contains(dispatchDoc, token) {
				t.Errorf("playbook %s/dispatch.md missing %q", lang, token)
			}
		}
		startupDoc := playbookText(lang, "startup.md")
		for _, token := range []string{"cruise", "--temporary", "--reset-default"} {
			if !strings.Contains(startupDoc, token) {
				t.Errorf("playbook %s/startup.md missing %q", lang, token)
			}
		}
	}
}

func TestHSH003_PlaybookTeachesHQRecover(t *testing.T) {
	if hqPlaybookVersion < 78 {
		t.Fatalf("hqPlaybookVersion = %d, want >= 78", hqPlaybookVersion)
	}
	for _, lang := range []string{"en", "zh"} {
		startupDoc := playbookText(lang, "startup.md")
		if !strings.Contains(startupDoc, "`hq-recover`") {
			t.Errorf("playbook %s/startup.md missing `hq-recover` guidance", lang)
		}
	}
}

func TestKBHF004_PlaybookStructuredKBAuthoring(t *testing.T) {
	if hqPlaybookVersion < 79 {
		t.Fatalf("hqPlaybookVersion = %d, want >= 79", hqPlaybookVersion)
	}
	enDoc := playbookText("en", "maintenance.md")
	for _, token := range []string{"2–3 concise rule bullets", "## Evidence & history", "at most 3", "fixed-version pitfalls"} {
		if !strings.Contains(enDoc, token) {
			t.Errorf("playbook en/maintenance.md missing %q", token)
		}
	}
	zhDoc := playbookText("zh", "maintenance.md")
	for _, token := range []string{"2–3 条简明规则要点", "## 证据与历史", "不超过 3 条", "随版本修复"} {
		if !strings.Contains(zhDoc, token) {
			t.Errorf("playbook zh/maintenance.md missing %q", token)
		}
	}
}

func TestPHQ006_PlaybookTeachesProactiveWakesPreferencesAndYieldGuard(t *testing.T) {
	if hqPlaybookVersion < 80 {
		t.Fatalf("hqPlaybookVersion = %d, want >= 80", hqPlaybookVersion)
	}
	for _, lang := range []string{"en", "zh"} {
		startupDoc := playbookText(lang, "startup.md")
		for _, token := range []string{"`stuck·working`", "`matter·neglect`", "`horizon·brief`"} {
			if !strings.Contains(startupDoc, token) {
				t.Errorf("playbook %s/startup.md missing %s", lang, token)
			}
		}
		dispatchDoc := playbookText(lang, "dispatch.md")
		for _, token := range []string{"Yield-to-Commander", "L0–L4", "`stuck·working`"} {
			if !strings.Contains(dispatchDoc, token) {
				t.Errorf("playbook %s/dispatch.md missing %s", lang, token)
			}
		}
		maintDoc := playbookText(lang, "maintenance.md")
		for _, token := range []string{"`preference`", "`communicate`", "`propose`", "`prioritize`", "`escalate`"} {
			if !strings.Contains(maintDoc, token) {
				t.Errorf("playbook %s/maintenance.md missing %s", lang, token)
			}
		}
	}
}

// C2HQ-001 & C2HQ-003: Playbook v87 replaces phantom workspace overview command, fixes
// the `driver` -> `drive` typo, documents the observation.kind assess matrix in both
// EN and ZH, and closes EN/ZH parity gaps in startup.md and maintenance.md.
func TestC2HQ001_003_PlaybookV87CommandContractAndParity(t *testing.T) {
	if hqPlaybookVersion < 87 {
		t.Fatalf("hqPlaybookVersion = %d, want >= 87", hqPlaybookVersion)
	}
	for _, lang := range []string{"en", "zh"} {
		startupDoc := playbookText(lang, "startup.md")
		if !strings.Contains(startupDoc, "`gtmux hq workspace list --overview --json`") {
			t.Errorf("playbook %s/startup.md missing `gtmux hq workspace list --overview --json`", lang)
		}
		if strings.Contains(startupDoc, "workspace overview") {
			t.Errorf("playbook %s/startup.md still contains phantom `workspace overview` command", lang)
		}
		wsDoc := playbookText(lang, "workspace.md")
		if strings.Contains(wsDoc, "`driver`") {
			t.Errorf("playbook %s/workspace.md still contains `driver` typo instead of `drive`", lang)
		}
		for _, token := range []string{
			"`drive`",
			"`observation.kind`",
			"`triage-unassigned:*`",
			"`triage-ambiguous:*`",
			"`relay-inbox`",
			"`relay-fetched`",
			"`relay-report`",
			"`goal-followup`",
		} {
			if !strings.Contains(wsDoc, token) {
				t.Errorf("playbook %s/workspace.md missing %s", lang, token)
			}
		}
	}
	enStartup := playbookText("en", "startup.md")
	for _, token := range []string{"30-second", "pending decisions", "stale matters", "waiting/spinning panes", "overdue advice"} {
		if !strings.Contains(enStartup, token) {
			t.Errorf("playbook en/startup.md missing horizon brief parity token %q", token)
		}
	}
	enMaint := playbookText("en", "maintenance.md")
	for _, token := range []string{"same-scope overlap", ">90d unreinforced drift"} {
		if !strings.Contains(enMaint, token) {
			t.Errorf("playbook en/maintenance.md missing preference-drift parity token %q", token)
		}
	}
}

// HQWTTL-002: Playbook v88 adds concise EN/ZH-mirrored on-demand guidance in
// maintenance.md (and trigger pointers in entry.md) for gtmux insights and
// gtmux knowledge vault / --reveal while preserving size budgets and anchor parity.
func TestHQWTTL002_PlaybookV88InsightsAndVaultGuidance(t *testing.T) {
	if hqPlaybookVersion < 88 {
		t.Fatalf("hqPlaybookVersion = %d, want >= 88", hqPlaybookVersion)
	}
	for _, lang := range []string{"en", "zh"} {
		maintDoc := playbookText(lang, "maintenance.md")
		if len(maintDoc) > 8*1024 {
			t.Errorf("playbook %s/maintenance.md exceeds 8 KiB budget: %d bytes", lang, len(maintDoc))
		}
		for _, token := range []string{
			"`gtmux insights --json`",
			"`gtmux insights review`",
			"`--sensitive`",
			"`gtmux knowledge vault status`",
			"`gtmux knowledge show <id> --reveal`",
			"`notes/board.md`",
		} {
			if !strings.Contains(maintDoc, token) {
				t.Errorf("playbook %s/maintenance.md missing %s", lang, token)
			}
		}
	}
	enEntry := playbookText("en", "entry.md")
	for _, token := range []string{"vault", "insights"} {
		if !strings.Contains(enEntry, token) {
			t.Errorf("playbook en/entry.md missing maintenance trigger pointer %q", token)
		}
	}
	zhEntry := playbookText("zh", "entry.md")
	for _, token := range []string{"加密库", "复盘洞察"} {
		if !strings.Contains(zhEntry, token) {
			t.Errorf("playbook zh/entry.md missing maintenance trigger pointer %q", token)
		}
	}
	enMaint := playbookText("en", "maintenance.md")
	for _, token := range []string{
		"System wakes and boilerplate are excluded",
		"private project names are redacted",
		"never paste plaintext secrets",
		"never echo revealed secrets",
	} {
		if !strings.Contains(enMaint, token) {
			t.Errorf("playbook en/maintenance.md missing guidance phrase %q", token)
		}
	}
	zhMaint := playbookText("zh", "maintenance.md")
	for _, token := range []string{
		"系统唤醒与模板样板会自动排除",
		"私有项目名脱敏",
		"绝不将明文密钥或凭据贴入",
		"绝不把解密后的明文回显到摘要、relay 或 Git",
	} {
		if !strings.Contains(zhMaint, token) {
			t.Errorf("playbook zh/maintenance.md missing guidance phrase %q", token)
		}
	}
}
