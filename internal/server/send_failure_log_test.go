package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/panecommands"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func readDiagLogEntries(t *testing.T) []diag.Entry {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(state.Dir(), "logs", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var out []diag.Entry
	for _, p := range matches {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			if line == "" {
				continue
			}
			var e diag.Entry
			if err := json.Unmarshal([]byte(line), &e); err != nil {
				t.Fatalf("bad diag jsonl line %q: %v", line, err)
			}
			out = append(out, e)
		}
	}
	return out
}

func TestC2GC002SendFailureLogsUnredactedFailureCodeAndSafeReason(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if !diag.IsCredentialKey("code") {
		t.Fatal("credential key 'code' must remain redacted in diag")
	}

	s := New(Config{Token: testToken}, Deps{
		SendWithReceipt: func(id, text, key string, enter bool, sendID string) (InputReceipt, error) {
			if text == "unsafe-reason" {
				return InputReceipt{}, &SendError{
					Code:       SendOutcomeUnconfirmed,
					Message:    "send outcome unconfirmed",
					Submission: "unknown",
					Reason:     "raw prompt leak with spaces",
				}
			}
			return InputReceipt{}, &SendError{
				Code:       SendInputUnavailable,
				Message:    "input state unavailable",
				Submission: "not-submitted",
				Reason:     "codex-input-refused:input-turn-changed",
			}
		},
		RunCommand: func(req panecommands.CommandRequest) (InputReceipt, error) {
			return InputReceipt{}, &SendError{
				Code:       SendTargetChanged,
				Message:    "target changed",
				Submission: "not-submitted",
				Reason:     "expected-conversation-changed",
			}
		},
	})

	rr := post(t, s.Handler(), "/api/send", testToken, `{"id":"%1","text":"hello","enter":true}`)
	if rr.Code != 400 {
		t.Fatalf("send status = %d", rr.Code)
	}
	rrUnsafe := post(t, s.Handler(), "/api/send", testToken, `{"id":"%2","text":"unsafe-reason","enter":true}`)
	if rrUnsafe.Code != 400 {
		t.Fatalf("unsafe send status = %d", rrUnsafe.Code)
	}
	rrCmd := post(t, s.Handler(), "/api/command", testToken, `{"id":"%3","kind":"command","slash":"/clear"}`)
	if rrCmd.Code != 400 {
		t.Fatalf("command status = %d", rrCmd.Code)
	}

	// Verify credential key "code" is still redacted when explicitly logged.
	diag.For("serve").Info("test.pair.code", "synthetic credential check", "code", "SECRET-PAIR-9999")

	entries := readDiagLogEntries(t)
	var sawSendSafe, sawSendUnsafe, sawCmd, sawRedactedCode bool
	for _, e := range entries {
		if e.Event == "test.pair.code" {
			if e.Attrs["code"] != diag.Redacted {
				t.Fatalf("credential key 'code' was not redacted: %+v", e.Attrs)
			}
			sawRedactedCode = true
		}
		if e.Event != "act.send" {
			continue
		}
		switch e.Target {
		case "%1":
			if e.Attrs["failure_code"] != SendInputUnavailable {
				t.Fatalf("send failure_code missing or redacted: %+v", e.Attrs)
			}
			if _, hasCode := e.Attrs["code"]; hasCode {
				t.Fatalf("legacy redacted key 'code' still emitted: %+v", e.Attrs)
			}
			if e.Attrs["reason"] != "codex-input-refused:input-turn-changed" {
				t.Fatalf("safe reason missing from act.send: %+v", e.Attrs)
			}
			sawSendSafe = true
		case "%2":
			if e.Attrs["failure_code"] != SendOutcomeUnconfirmed {
				t.Fatalf("unsafe send failure_code missing: %+v", e.Attrs)
			}
			if _, hasReason := e.Attrs["reason"]; hasReason {
				t.Fatalf("unsafe prose reason leaked into act.send: %+v", e.Attrs)
			}
			sawSendUnsafe = true
		case "%3":
			if e.Attrs["failure_code"] != SendTargetChanged {
				t.Fatalf("command failure_code missing or redacted: %+v", e.Attrs)
			}
			if e.Attrs["reason"] != "expected-conversation-changed" {
				t.Fatalf("command reason missing: %+v", e.Attrs)
			}
			sawCmd = true
		}
	}
	if !sawSendSafe || !sawSendUnsafe || !sawCmd || !sawRedactedCode {
		t.Fatalf("missing expected log assertions: safe=%t unsafe=%t cmd=%t redacted=%t", sawSendSafe, sawSendUnsafe, sawCmd, sawRedactedCode)
	}
}
