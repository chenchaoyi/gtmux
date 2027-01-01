package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/insights"
)

func captureStdoutRun(t *testing.T, fn func() int) (int, string) {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	code := fn()
	_ = w.Close()
	os.Stdout = orig
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return code, buf.String()
}

func TestINS003_CLIInsightsJSONAndSessions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	t.Setenv("CODEX_HOME", filepath.Join(home, "codex"))
	t.Setenv("AGY_HOME", filepath.Join(home, "agy"))
	t.Setenv("KIMI_CODE_HOME", filepath.Join(home, "kimi"))
	t.Setenv("DSH_HOME", filepath.Join(home, "dsh"))

	claudeFile := filepath.Join(home, ".claude", "projects", "demo", "s1.jsonl")
	if err := os.MkdirAll(filepath.Dir(claudeFile), 0o755); err != nil {
		t.Fatal(err)
	}
	ts := time.Now().Add(-30 * time.Minute).UTC().Format(time.RFC3339)
	log := fmt.Sprintf(`{"type":"user","sessionId":"s1","cwd":"/work/gtmux","timestamp":"%s","message":{"content":"Fix internal/app/app.go"}}`+"\n"+
		`{"type":"assistant","sessionId":"s1","timestamp":"%s","message":{"usage":{"input_tokens":500,"cache_read_input_tokens":1500,"output_tokens":120},"content":[{"type":"text","text":"Fixed."}]}}`+"\n", ts, ts)
	if err := os.WriteFile(claudeFile, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}

	code, out := captureStdoutRun(t, func() int {
		return cmdInsights([]string{"--days", "30", "--refresh", "--json"})
	})
	if code != 0 {
		t.Fatalf("cmdInsights --json exited %d: %s", code, out)
	}
	var rep insights.Report
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if rep.Summary.Sessions != 1 || rep.Summary.Prompts != 1 {
		t.Fatalf("unexpected CLI report summary: %+v", rep.Summary)
	}

	code2, out2 := captureStdoutRun(t, func() int {
		return cmdInsights([]string{"--sessions", "--json"})
	})
	if code2 != 0 {
		t.Fatalf("cmdInsights --sessions --json exited %d", code2)
	}
	var sres insights.SessionsResponse
	if err := json.Unmarshal([]byte(out2), &sres); err != nil {
		t.Fatalf("invalid sessions JSON: %v", err)
	}
	if sres.Total != 1 {
		t.Fatalf("sessions total = %d, want 1", sres.Total)
	}

	// Text mode exits 0 cleanly too.
	code3, textOut := captureStdoutRun(t, func() int {
		return cmdInsights([]string{"--days", "30"})
	})
	if code3 != 0 || textOut == "" {
		t.Fatalf("text mode failed: code=%d out=%q", code3, textOut)
	}
	if err := os.Remove(claudeFile); err != nil {
		t.Fatal(err)
	}
	code, out = captureStdoutRun(t, func() int { return cmdInsights([]string{"--sessions", "--refresh"}) })
	if code != 0 || !strings.Contains(out, "s1") || !(strings.Contains(out, "Original log removed") || strings.Contains(out, "原日志已清理")) {
		t.Fatal(out)
	}

}

func TestINS2_003_CLIInsightsReviewAndKBCapture(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	t.Setenv("CODEX_HOME", filepath.Join(home, "codex"))
	t.Setenv("AGY_HOME", filepath.Join(home, "agy"))
	t.Setenv("KIMI_CODE_HOME", filepath.Join(home, "kimi"))
	t.Setenv("DSH_HOME", filepath.Join(home, "dsh"))

	claudeFile := filepath.Join(home, ".claude", "projects", "demo", "s1.jsonl")
	if err := os.MkdirAll(filepath.Dir(claudeFile), 0o755); err != nil {
		t.Fatal(err)
	}
	ts := time.Now().Add(-30 * time.Minute).UTC().Format(time.RFC3339)
	log := fmt.Sprintf(`{"type":"user","sessionId":"s1","cwd":"/work/gtmux","timestamp":"%s","message":{"content":"Fix internal/app/app.go"}}`+"\n"+
		`{"type":"assistant","sessionId":"s1","timestamp":"%s","message":{"usage":{"input_tokens":500,"cache_read_input_tokens":2000,"output_tokens":120},"content":[{"type":"text","text":"Fixed."}]}}`+"\n", ts, ts)
	if err := os.WriteFile(claudeFile, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}

	// Generate review via CLI JSON.
	code, out := captureStdoutRun(t, func() int {
		return cmdInsights([]string{"review", "--days", "30", "--json"})
	})
	if code != 0 {
		t.Fatalf("cmdInsights review --json exited %d: %s", code, out)
	}
	var rev insights.ReviewReport
	if err := json.Unmarshal([]byte(out), &rev); err != nil {
		t.Fatalf("invalid review JSON: %v\n%s", err, out)
	}
	if rev.ID == "" || len(rev.Strengths) == 0 || len(rev.Recommendations) == 0 {
		t.Fatalf("unexpected CLI review: %+v", rev)
	}

	// Cached text mode works cleanly.
	code2, textOut := captureStdoutRun(t, func() int {
		return cmdInsights([]string{"review", "--cached"})
	})
	if code2 != 0 || textOut == "" {
		t.Fatalf("cmdInsights review --cached failed: code=%d out=%q", code2, textOut)
	}

	// loadOrSyncInsights attaches latest_review.
	rep, err := loadOrSyncInsights(30, "", "", false)
	if err != nil || rep.LatestReview == nil || rep.LatestReview.ID != rev.ID {
		t.Fatalf("expected LatestReview %q on report, got %+v err=%v", rev.ID, rep.LatestReview, err)
	}

	// captureInsightsKB records a candidate and marks recommendation saved.
	recID := rev.Recommendations[0].ID
	res, err := captureInsightsKB(rev.Recommendations[0].Topic, rev.Recommendations[0].Lesson, rev.ID, recID)
	if err != nil {
		t.Fatalf("captureInsightsKB failed: %v", err)
	}
	if res["saved_to_kb"] != true || res["marked"] != true {
		t.Fatalf("unexpected captureInsightsKB result: %+v", res)
	}
}
