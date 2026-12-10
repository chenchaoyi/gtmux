package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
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
}
