package events

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// A refusal is not a failure. The draft guard declining to type into a pane that holds
// someone's unsubmitted line is the guard working, and recording it as `failed` put a red
// mark in the Diagnostics window on gtmux doing the right thing (2026-09-20).
func TestOutcomeSeparatesARefusalFromAFailure(t *testing.T) {
	cases := map[string]string{
		"landed":            diag.OK,
		"queued":            diag.OK,
		"sent":              diag.OK,
		"staged":            diag.OK,
		"failed":            diag.Failed,
		"refused-draft":     diag.Refused,
		"refused-duplicate": diag.Refused,
	}
	for state, want := range cases {
		if got := Outcome(state); got != want {
			t.Errorf("Outcome(%q) = %q, want %q", state, got, want)
		}
	}
}

// The sentence follows the outcome, and the two unverified paths keep their own wording.
func TestSendOutcomeKeepsItsSentences(t *testing.T) {
	if out, msg := sendOutcome("refused-draft"); out != diag.Refused || msg != "typing into a pane was refused" {
		t.Errorf("refused-draft → %q, %q", out, msg)
	}
	if out, msg := sendOutcome("staged"); out != diag.OK || msg != "typed into a pane without submitting" {
		t.Errorf("staged → %q, %q", out, msg)
	}
	if out, msg := sendOutcome("landed"); out != diag.OK || msg != "typed into a pane" {
		t.Errorf("landed → %q, %q", out, msg)
	}
}

// C2HQ-008: AuditWakeDropped logs routine supersession and offline expiry at diag.OK,
// capacity drops at diag.Refused, and unconfirmed channel failure at diag.Failed.
func TestC2HQ008_AuditWakeDroppedOutcomes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := time.Now().Unix()

	wantByReason := map[string]string{
		DropSuperseded:     diag.OK,
		DropExpiredOffline: diag.OK,
		DropEvicted:        diag.Refused,
		DropQueueFull:      diag.Refused,
		DropUnconfirmed:    diag.Failed,
	}
	for reason := range wantByReason {
		AuditWakeDropped(reason, "» · gtmux·tick │ test "+reason, now)
	}

	b, err := os.ReadFile(filepath.Join(state.LogsDir(), time.Now().Format("2006-01-02")+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if line == "" {
			continue
		}
		var rec diag.Entry
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("unmarshal log line %q: %v", line, err)
		}
		if rec.Event != "act.wake.dropped" {
			continue
		}
		key, _ := rec.Attrs["reason"].(string)
		if key == "" {
			key, _ = rec.Attrs["error"].(string)
		}
		seen[key] = rec.Outcome
	}
	for reason, want := range wantByReason {
		if got := seen[reason]; got != want {
			t.Errorf("AuditWakeDropped(%q) outcome = %q, want %q (seen=%v)", reason, got, want, seen)
		}
	}
}

// HQWTTL-001: DropExpiredDeadSession journals a routine expired-dead-session wake drop
// and logs act.wake.dropped at diag.OK.
func TestHQWTTL001_DropExpiredDeadSessionOutcome(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := time.Now().Unix()

	AuditWakeDropped(DropExpiredDeadSession, "» ◆ gtmux·waiting  old:0.0 (%9) │ stale", now)

	b, err := os.ReadFile(filepath.Join(state.LogsDir(), time.Now().Format("2006-01-02")+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if line == "" {
			continue
		}
		var rec diag.Entry
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("unmarshal log line %q: %v", line, err)
		}
		if rec.Event == "act.wake.dropped" && rec.Attrs["reason"] == DropExpiredDeadSession {
			found = true
			if rec.Outcome != diag.OK {
				t.Fatalf("DropExpiredDeadSession outcome = %q, want %q", rec.Outcome, diag.OK)
			}
		}
	}
	if !found {
		t.Fatalf("expected act.wake.dropped record for %q", DropExpiredDeadSession)
	}
}
