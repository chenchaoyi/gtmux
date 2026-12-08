package hqnudge

import (
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/driver"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
)

const (
	agySurveyScreen = "────────────────────────────────────────────────────────────\n" +
		"> previous wake #abc123\n\n" +
		"⚠ NOT_FOUND (code 404): Requested entity was not found.\n" +
		"Error ID: cd5a4747-d871-448b-bde0-a078bd5fd184-433\n\n" +
		" How's the CLI experience so far? Help us improve:\n" +
		" [1] Good  [2] Fine  [3] Bad  [0] Skip\n\n" +
		"? for shortcuts\n"

	claudeSurveyScreen = "How is Claude doing this session? (optional)\n" +
		"❯ 1. Bad\n" +
		"  2. Fine\n" +
		"  3. Good\n" +
		"  4. Dismiss\n"

	realApprovalScreen = "Run command: rm -rf /tmp/demo\n" +
		"  ❯ 1. Allow once\n" +
		"    2. Deny\n" +
		"    3. Skip\n" +
		"Enter to select · Esc to cancel\n"

	emptyBoxScreen = "────────────────────────────────────────────────────────────\n" +
		"│ > \n" +
		"────────────────────────────────────────────────────────────\n"
)

func TestDismissFeedbackSurvey_SingleKeypressUnblocksDrain(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := time.Unix(1_796_000_000, 0).UnixNano()

	screen := agySurveyScreen
	var sentKeys []string
	var pasted []string
	enters := 0
	receiptOK := false

	x := io{
		capture:      func(string) string { return screen },
		captureColor: func(string) string { return screen },
		captureFull:  func(string) string { return screen },
		sendKey: func(_ string, key string) error {
			sentKeys = append(sentKeys, key)
			if key == "0" {
				// Antigravity Ink TUI dismisses immediately on pressing "0".
				screen = emptyBoxScreen
			}
			return nil
		},
		paste: func(_ string, text string) error {
			pasted = append(pasted, text)
			screen = "────────────────────────────────────────────────────────────\n│ > " + text + "\n────────────────────────────────────────────────────────────\n"
			return nil
		},
		enter: func(string) error {
			enters++
			receiptOK = true
			screen = "history " + strings.Join(pasted, " ") + "\n" + emptyBoxScreen
			return nil
		},
		receipt: func(string, string, int64) driver.Verdict {
			if receiptOK {
				return driver.Confirmed
			}
			return driver.NoEvidence
		},
		sleep:      func() {},
		nowNano:    func() int64 { return now },
		inMode:     func(string) bool { return false },
		foreground: func(string) string { return "agy" },
		identity:   func(string) string { return "0123456789abcdef0123456789abcdef" },
		busy:       func(string) bool { return false },
	}

	line := hqwake.Line(hqwake.ClassDone, "work:0.0 (%5)", "1m", "done")
	enqueue(x, line)
	drain(x, "%33")

	if len(sentKeys) != 1 || sentKeys[0] != "0" {
		t.Fatalf("sentKeys = %v, want [\"0\"]", sentKeys)
	}
	if len(pasted) != 1 || !strings.Contains(pasted[0], "gtmux·done") {
		t.Fatalf("expected queued wake to drain immediately after survey dismiss, pasted = %v", pasted)
	}
	// Exactly 1 Enter — for submitting the wake batch, NOT a stray Enter after "0".
	if enters != 1 {
		t.Fatalf("enters = %d, want 1 (wake submit only, no stray Enter after single-keypress survey dismiss)", enters)
	}
	if hasPending() {
		t.Fatal("wake queue still pending after survey unblock")
	}

	recs, _ := events.ReadSince(0)
	foundSurveyAudit := false
	for _, r := range recs {
		if r.Event == events.AuditEventHQSurveyDismissed {
			foundSurveyAudit = true
			if !events.IsAudit(r) {
				t.Fatalf("survey audit record must satisfy IsAudit: %+v", r)
			}
		}
	}
	if !foundSurveyAudit {
		t.Fatalf("missing %s audit event; got %+v", events.AuditEventHQSurveyDismissed, recs)
	}
}

func TestDismissFeedbackSurvey_EnterConfirmedSurveySendsDigitThenEnter(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := time.Unix(1_796_000_000, 0).UnixNano()

	screen := claudeSurveyScreen
	var sentKeys []string
	enters := 0
	x := io{
		capture:      func(string) string { return screen },
		captureColor: func(string) string { return screen },
		sendKey: func(_ string, key string) error {
			sentKeys = append(sentKeys, key)
			// Survey stays visible until Enter confirms selection.
			return nil
		},
		enter: func(string) error {
			enters++
			screen = emptyBoxScreen
			return nil
		},
		sleep:      func() {},
		nowNano:    func() int64 { return now },
		inMode:     func(string) bool { return false },
		foreground: func(string) string { return "claude" },
		busy:       func(string) bool { return false },
	}

	if !dismissFeedbackSurvey(x, "%33") {
		t.Fatal("dismissFeedbackSurvey(Enter-confirmed) = false, want true")
	}
	if len(sentKeys) != 1 || sentKeys[0] != "4" {
		t.Fatalf("sentKeys = %v, want [\"4\"]", sentKeys)
	}
	if enters != 1 {
		t.Fatalf("enters = %d, want 1 for Enter-confirmed survey", enters)
	}
}

func TestDismissFeedbackSurvey_NeverTouchesApprovalCopyModeBusyOrShell(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := time.Unix(1_796_000_000, 0).UnixNano()

	cases := []struct {
		name   string
		screen string
		inMode bool
		busy   bool
		fg     string
	}{
		{"real-approval-menu", realApprovalScreen, false, false, "agy"},
		{"copy-mode", agySurveyScreen, true, false, "agy"},
		{"busy-active-or-waiting", agySurveyScreen, false, true, "agy"},
		{"bare-shell", agySurveyScreen, false, false, "zsh"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sent := 0
			enters := 0
			x := io{
				capture:      func(string) string { return tc.screen },
				captureColor: func(string) string { return tc.screen },
				sendKey:      func(string, string) error { sent++; return nil },
				enter:        func(string) error { enters++; return nil },
				sleep:        func() {},
				nowNano:      func() int64 { return now },
				inMode:       func(string) bool { return tc.inMode },
				foreground:   func(string) string { return tc.fg },
				busy:         func(string) bool { return tc.busy },
			}
			if dismissFeedbackSurvey(x, "%33") {
				t.Fatalf("%s: dismissFeedbackSurvey = true, want false", tc.name)
			}
			if sent != 0 || enters != 0 {
				t.Fatalf("%s: sent=%d enters=%d, want 0/0", tc.name, sent, enters)
			}
		})
	}
}

func TestDismissFeedbackSurvey_CooldownAndWindowBound(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	nowSec := int64(1_796_000_000)

	// Stuck TUI: survey never disappears after sending "0" + Enter.
	sent := 0
	x := io{
		capture:      func(string) string { return agySurveyScreen },
		captureColor: func(string) string { return agySurveyScreen },
		sendKey:      func(string, string) error { sent++; return nil },
		enter:        func(string) error { return nil },
		sleep:        func() {},
		nowNano:      func() int64 { return nowSec * int64(time.Second) },
		inMode:       func(string) bool { return false },
		foreground:   func(string) string { return "agy" },
		busy:         func(string) bool { return false },
	}

	// Attempt 1 at t=0.
	if dismissFeedbackSurvey(x, "%33") {
		t.Fatal("stuck TUI must return false")
	}
	if sent != 1 {
		t.Fatalf("attempt 1 sent=%d, want 1", sent)
	}

	// Inside 30s cooldown (t=20): blocked, zero keys sent.
	nowSec += 20
	dismissFeedbackSurvey(x, "%33")
	if sent != 1 {
		t.Fatalf("inside 30s cooldown sent=%d, want 1", sent)
	}

	// Attempt 2 at t=35 and Attempt 3 at t=70 succeed against cooldown.
	nowSec += 15
	dismissFeedbackSurvey(x, "%33")
	nowSec += 35
	dismissFeedbackSurvey(x, "%33")
	if sent != 3 {
		t.Fatalf("after 3 bounded attempts sent=%d, want 3", sent)
	}

	// Attempt 4 at t=110 (past 30s cooldown, still inside 5m window): capped at 3!
	nowSec += 40
	dismissFeedbackSurvey(x, "%33")
	if sent != 3 {
		t.Fatalf("exceeded 3-in-5m window cap: sent=%d, want 3", sent)
	}

	// After 5m window expires (t=301): budget resets and allows next attempt.
	nowSec += 200
	dismissFeedbackSurvey(x, "%33")
	if sent != 4 {
		t.Fatalf("after 5m window reset sent=%d, want 4", sent)
	}
}
