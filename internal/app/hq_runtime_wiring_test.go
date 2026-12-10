package app

import (
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hq"
)

func TestPHRW001_SendAndReapL2FlagParsingAndYieldGuard(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	sa, code := parseSendArgs([]string{"--l2", "--observed-seq", "42", "--planned-at=1800000000", "%5", "continue"})
	if code != 0 || !sa.l2 || sa.observedSeq != 42 || sa.plannedAt != 1800000000 {
		t.Fatalf("parseSendArgs --l2 failed: sa=%+v code=%d", sa, code)
	}

	origSnap := reapYieldSnapshot
	reapYieldSnapshot = func(paneID, sessionName string, observedSeq int64) hq.YieldSnapshot {
		return hq.YieldSnapshot{
			ComposerClear: true,
			UserFocused:   true,
			FocusIdleSec:  10,
		}
	}
	defer func() { reapYieldSnapshot = origSnap }()

	now := int64(1_800_000_000)
	verdict, release := runReapYieldGuard(dispatch.Task{Pane: "%5", Session: "dev"}, 42, now-3, now)
	release()
	if !verdict.Yield || verdict.Reason != "active-user-focus" {
		t.Fatalf("runReapYieldGuard expected active-user-focus yield, got %+v", verdict)
	}
	recs := events.Read(3600, now+10)
	found := false
	for _, r := range recs {
		if r.Event == hq.AuditEventYielded && r.Pane == "%5" && strings.Contains(r.Summary, "active-user-focus") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected gtmux:audit:yielded from runReapYieldGuard, got %+v", recs)
	}
}

func TestPHRW004_HQProposalsAndNotifyHelpExitZero(t *testing.T) {
	t.Setenv("GTMUX_LANG", "en")

	outProp := captureP5Stdout(t, func() {
		if code := cmdHQProposals([]string{"--help"}); code != 0 {
			t.Fatalf("cmdHQProposals(--help) exit=%d, want 0", code)
		}
	})
	for _, tok := range []string{"list", "create", "act", "--harm"} {
		if !strings.Contains(outProp, tok) {
			t.Errorf("hq proposals --help missing %q in:\n%s", tok, outProp)
		}
	}

	if code := cmdHQProposals([]string{"create", "--help"}); code != 0 {
		t.Fatalf("cmdHQProposals(create --help) exit=%d, want 0", code)
	}
	if code := cmdHQNotify([]string{"--help"}); code != 0 {
		t.Fatalf("cmdHQNotify(--help) exit=%d, want 0", code)
	}
}
