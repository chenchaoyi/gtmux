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

func TestC2GC002AuditSendFailureLogsUnredactedFailureCode(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	AuditSendFailure("%9", "failed", "synthetic payload", time.Now().Unix(), "outcome-unconfirmed", "unknown")

	matches, err := filepath.Glob(filepath.Join(state.Dir(), "logs", "*.jsonl"))
	if err != nil || len(matches) == 0 {
		t.Fatalf("expected diag log file, err=%v matches=%v", err, matches)
	}
	found := false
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
				t.Fatal(err)
			}
			if e.Event == "act.send" && e.Target == "%9" {
				if e.Attrs["failure_code"] != "outcome-unconfirmed" {
					t.Fatalf("failure_code missing or redacted: %+v", e.Attrs)
				}
				if _, hasCode := e.Attrs["code"]; hasCode {
					t.Fatalf("legacy redacted 'code' key still present: %+v", e.Attrs)
				}
				if e.Attrs["submission"] != "unknown" {
					t.Fatalf("submission missing: %+v", e.Attrs)
				}
				found = true
			}
		}
	}
	if !found {
		t.Fatal("did not find act.send diagnostic entry for %9")
	}
}
