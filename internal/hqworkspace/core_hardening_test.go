package hqworkspace

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// CQH-007: truncateUTF8Bytes and delivery/drive evidence truncation preserve valid
// UTF-8 rune boundaries without splitting multi-byte CJK/emoji sequences.
func TestCQH007WorkspaceEvidenceRuneSafeTruncation(t *testing.T) {
	// 1. Direct boundary checks across 1-byte, 3-byte (CJK), and 4-byte (emoji) runes.
	for _, sample := range []string{
		"a" + strings.Repeat("中", 1500),
		"ab" + strings.Repeat("中", 1500),
		strings.Repeat("😀", 1200),
	} {
		out := truncateUTF8Bytes(sample, 4096)
		if len(out) > 4096 {
			t.Fatalf("len(out) = %d, want <= 4096", len(out))
		}
		if !utf8.ValidString(out) {
			t.Fatalf("truncateUTF8Bytes produced invalid UTF-8 (len=%d)", len(out))
		}
		if len(out) < 4092 {
			t.Fatalf("truncated too aggressively: len=%d", len(out))
		}
	}

	longEvidence := "a" + strings.Repeat("中", 1500) // 4501 bytes; byte 4096 lands mid-rune.

	// 2. End-to-end delivery.go Pump evidence truncation on multi-byte UTF-8.
	t.Run("delivery_pump_evidence_utf8_safe", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		s := New(t.TempDir())
		if _, err := s.Start("m-utf8", "UTF-8 matter", "msg-utf8", "check status", 100); err != nil {
			t.Fatalf("Start: %v", err)
		}
		target := Conversation{Agent: "codex", SessionID: "s1", Pane: "%1"}
		done, err := s.Pump(DeliveryIO{
			Resolve: func() (Conversation, string) { return target, "" },
			Send: func(Conversation, string) Delivery {
				return Delivery{State: "landed", Evidence: longEvidence}
			},
		}, 102)
		if err != nil || !done {
			t.Fatalf("Pump failed: done=%v err=%v", done, err)
		}
		d, err := s.Read()
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
		gotEv := d.Messages["msg-utf8"].Evidence
		if len(gotEv) == 0 || len(gotEv) > 4096 || !utf8.ValidString(gotEv) {
			t.Fatalf("delivery evidence invalid or over cap: len=%d valid=%v", len(gotEv), utf8.ValidString(gotEv))
		}
	})

	// 3. End-to-end drive.go DriveIntent evidence truncation on multi-byte UTF-8.
	t.Run("drive_intent_evidence_utf8_safe", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		s, p := goalFixture(t)
		goalPlan(t, s, p, 103, "")
		attempt, err := s.DriveIntent("goal-one", p.Intent.ID, phaseRevision(t, s), 104, func(Conversation, string, string, func() bool) Delivery {
			return Delivery{State: "landed", Evidence: longEvidence}
		})
		if err != nil {
			t.Fatalf("DriveIntent: %v", err)
		}
		if len(attempt.Evidence) == 0 || len(attempt.Evidence) > 4096 || !utf8.ValidString(attempt.Evidence) {
			t.Fatalf("drive evidence invalid or over cap: len=%d valid=%v", len(attempt.Evidence), utf8.ValidString(attempt.Evidence))
		}
	})
}
