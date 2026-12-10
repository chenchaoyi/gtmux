package app

import (
	"encoding/json"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/limits"
	"github.com/chenchaoyi/gtmux/internal/server"
)

// CQH-002: config, devices, share, and push tokens publish atomically with 0600 permissions.
func TestCQH002AppPersistenceWritesAtomicallyWithPrivateMode(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	prevUmask := syscall.Umask(0)
	defer syscall.Umask(prevUmask)

	if err := writeConfigMap(map[string]any{"lang": "en"}); err != nil {
		t.Fatal(err)
	}
	saveDevices([]server.EnrolledDevice{})
	saveShareState(server.ShareState{})
	savePushTokens([]server.DeviceToken{})

	paths := []string{configPath(), devicesPath(), sharePath(), pushTokensPath()}
	before := make(map[string]os.FileInfo, len(paths))
	for _, p := range paths {
		if err := os.Chmod(p, 0o644); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		before[p] = info
	}

	if err := writeConfigMap(map[string]any{"lang": "zh"}); err != nil {
		t.Fatal(err)
	}
	saveDevices([]server.EnrolledDevice{{ID: "dev-1"}})
	saveShareState(server.ShareState{Enabled: true})
	savePushTokens([]server.DeviceToken{{Token: "tok-1"}})

	for _, p := range paths {
		after, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if after.Mode().Perm() != 0o600 {
			t.Errorf("%s mode = %o, want 0600", p, after.Mode().Perm())
		}
		if os.SameFile(before[p], after) {
			t.Errorf("%s kept original inode; expected atomic replacement", p)
		}
	}
}

// CQH-003: gtmux hq proposals act parses positional args and flags in any order,
// rejects unknown/extra arguments, and emits bilingual EN/ZH usage.
func TestCQH003HQProposalsActInterleavedFlagsAndBilingualHelp(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Cleanup(func() { i18n.SetLang("") })
	i18n.SetLang("en")
	now := time.Now().Unix()

	p1, err := hqProposalCreateWithAdvice(hqworkspace.ProposalInput{
		Category:       hqworkspace.ProposalCategoryHygiene,
		Summary:        "Clean stale branch",
		WhyNow:         "Merged 2 days ago",
		ProposedAction: "git branch -d feat/old",
		AutonomyLevel:  "L1",
		Reversibility:  hqworkspace.ProposalReversible,
	}, now)
	if err != nil {
		t.Fatalf("create p1: %v", err)
	}

	// Flags AFTER positional <id> <action> must all take effect.
	out := captureP5Stdout(t, func() {
		if err := cmdHQProposalsAct([]string{p1.ID, "dismiss", "--reason", "later", "--json"}); err != nil {
			t.Fatalf("cmdHQProposalsAct trailing flags failed: %v", err)
		}
	})
	var res hqProposalActResult
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &res); err != nil {
		t.Fatalf("expected valid JSON output from --json, got %q: %v", out, err)
	}
	if res.Proposal.Status != hqworkspace.ProposalStatusDismissed || res.Proposal.DecisionReason != "later" {
		t.Fatalf("unexpected proposal act result: %+v", res.Proposal)
	}

	// Flags BEFORE and BETWEEN positional <id> and <action>.
	p2, err := hqProposalCreateWithAdvice(hqworkspace.ProposalInput{
		Category:       hqworkspace.ProposalCategoryMomentum,
		Summary:        "Follow up PR review",
		WhyNow:         "Quiet for 12h",
		ProposedAction: "check PR comments",
		AutonomyLevel:  "L1",
		Reversibility:  hqworkspace.ProposalReversible,
	}, now)
	if err != nil {
		t.Fatalf("create p2: %v", err)
	}
	out2 := captureP5Stdout(t, func() {
		if err := cmdHQProposalsAct([]string{"--defer-hours", "6", p2.ID, "--reason=busy", "defer", "--json"}); err != nil {
			t.Fatalf("cmdHQProposalsAct mixed flags failed: %v", err)
		}
	})
	var res2 hqProposalActResult
	if err := json.Unmarshal([]byte(strings.TrimSpace(out2)), &res2); err != nil {
		t.Fatalf("expected valid JSON output, got %q: %v", out2, err)
	}
	if res2.Proposal.Status != hqworkspace.ProposalStatusDeferred || res2.Proposal.DecisionReason != "busy" {
		t.Fatalf("unexpected deferred result: %+v", res2.Proposal)
	}
	if delta := res2.Proposal.DeferUntil - now; delta < 6*3600-5 || delta > 6*3600+5 {
		t.Fatalf("defer duration = %ds, want ~%ds", delta, 6*3600)
	}

	// Reject unknown flags and extra positional args cleanly.
	if err := cmdHQProposalsAct([]string{p2.ID, "dismiss", "--bogus"}); err == nil {
		t.Fatal("expected error for unknown flag --bogus")
	}
	if err := cmdHQProposalsAct([]string{p2.ID, "dismiss", "extra-arg"}); err == nil {
		t.Fatal("expected error for extra positional argument")
	}
	if err := cmdHQProposalsList([]string{"extra-pos"}); err == nil {
		t.Fatal("expected error for unexpected positional argument in list")
	}

	// Bilingual EN and ZH usage output on --help for subcommands.
	i18n.SetLang("zh")
	zhAct := captureP5Stdout(t, func() {
		if code := cmdHQProposals([]string{"act", "--help"}); code != 0 {
			t.Fatalf("proposals act --help exit=%d, want 0", code)
		}
	})
	if !strings.Contains(zhAct, "用法：gtmux hq proposals") {
		t.Fatalf("expected ZH proposals usage, got:\n%s", zhAct)
	}
	zhNotify := captureP5Stdout(t, func() {
		if code := cmdHQNotify([]string{"--help"}); code != 0 {
			t.Fatalf("hq notify --help exit=%d, want 0", code)
		}
	})
	if !strings.Contains(zhNotify, "用法：gtmux hq notify") {
		t.Fatalf("expected ZH notify usage, got:\n%s", zhNotify)
	}
	i18n.SetLang("en")
	enNotify := captureP5Stdout(t, func() {
		if code := cmdHQNotify([]string{"--help"}); code != 0 {
			t.Fatalf("hq notify --help (en) exit=%d, want 0", code)
		}
	})
	if !strings.Contains(enNotify, "usage: gtmux hq notify") {
		t.Fatalf("expected EN notify usage, got:\n%s", enNotify)
	}
}

// CQH-004: gtmux limits footer timestamp uses the newest fresh source reading rather
// than inheriting an older cached Claude scrape timestamp.
func TestCQH004LimitsFooterUsesNewestFreshSourceReadAt(t *testing.T) {
	t.Cleanup(func() { i18n.SetLang("") })
	now := time.Unix(1_800_000_000, 0)
	old75d := now.Add(-75 * 24 * time.Hour).Unix()
	fresh2m := now.Add(-2 * time.Minute).Unix()
	fresh10s := now.Add(-10 * time.Second).Unix()

	mixed := limits.Report{
		At: old75d,
		Windows: []limits.Window{
			{Agent: "claude", Label: "claude week", PctUsed: 40, ObservedAt: old75d, Stale: true},
			{Agent: "codex", Label: "codex week", PctUsed: 25, ObservedAt: fresh2m, Stale: false},
			{Agent: "agy", Label: "agy 5h", PctUsed: 10, ObservedAt: fresh10s, Stale: false},
		},
	}
	if got := limitsFooterReadAt(mixed); got != fresh10s {
		t.Fatalf("limitsFooterReadAt(mixed) = %d, want fresh %d (not stale %d)", got, fresh10s, old75d)
	}
	i18n.SetLang("zh")
	footer := formatLimitsFooter(mixed, now)
	if !strings.Contains(footer, "刚刚读取") || strings.Contains(footer, "75d") {
		t.Fatalf("mixed ZH footer = %q, want fresh reading without 75d", footer)
	}

	// Filtered report keeping only Codex still carries Report.At = old75d.
	codexOnly := limits.Report{
		At: old75d,
		Windows: []limits.Window{
			{Agent: "codex", Label: "codex week", PctUsed: 25, ObservedAt: fresh2m, Stale: false},
		},
	}
	i18n.SetLang("en")
	if got := formatLimitsFooter(codexOnly, now); !strings.Contains(got, "read 2m ago") {
		t.Fatalf("codex-only EN footer = %q, want 'read 2m ago'", got)
	}

	// All stale windows fall back to newest observed timestamp, or Report.At when unset.
	allStale := limits.Report{
		At: old75d,
		Windows: []limits.Window{
			{Agent: "claude", Label: "claude week", PctUsed: 40, ObservedAt: old75d, Stale: true},
		},
	}
	if got := limitsFooterReadAt(allStale); got != old75d {
		t.Fatalf("limitsFooterReadAt(allStale) = %d, want %d", got, old75d)
	}
	legacy := limits.Report{At: fresh2m}
	if got := limitsFooterReadAt(legacy); got != fresh2m {
		t.Fatalf("limitsFooterReadAt(legacy) = %d, want %d", got, fresh2m)
	}
}
