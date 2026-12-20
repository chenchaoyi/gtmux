package insights

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestR1H002_SamplePackAndReviewRedactAllProjectFrictionAndSourceFields(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := time.Unix(1_800_000_000, 0)
	secretProj := "repo sk-proj-ABCDEFGHIJKLMNOP1234 alice@example.com"
	secretReason := "auth failed with Bearer tok_secret_value_1234567890"
	secretPath := "/Users/alice/.claude/projects/secret-sk-ant-1234567890abcdef1234/session.jsonl"

	idx := Index{
		Version: indexSchemaVersion,
		Files: map[string]fileEntry{
			secretPath: {
				Path:  secretPath,
				Agent: "claude",
				Summary: SessionSummary{
					SessionID:       "sess-1",
					Agent:           "claude",
					Project:         secretProj,
					SourcePath:      secretPath,
					FirstAt:         now.Unix() - 600,
					LastAt:          now.Unix() - 60,
					PromptCount:     5,
					TurnCount:       8,
					CorrectionCount: 2,
					FrictionScore:   40,
					FrictionReasons: []string{secretReason},
					Tools: map[string]ToolAccum{
						"bash": {Calls: 3, Errors: 2, TopError: "api_key=supersecretvalue99"},
					},
				},
			},
		},
	}

	opts := ReviewOptions{
		Now:     now,
		Days:    30,
		Project: secretProj,
	}
	pack := BuildRedactedSamplePack(idx, opts)

	rawPack, err := json.Marshal(pack)
	if err != nil {
		t.Fatalf("marshal pack: %v", err)
	}
	packStr := string(rawPack)
	for _, leaked := range []string{"sk-proj-ABCDEFGHIJKLMNOP1234", "alice@example.com", "tok_secret_value_1234567890", "sk-ant-1234567890abcdef1234", "supersecretvalue99", secretPath} {
		if strings.Contains(packStr, leaked) {
			t.Fatalf("BuildRedactedSamplePack leaked %q in %s", leaked, packStr)
		}
	}
	if len(pack.Report.Friction) == 0 || pack.Report.Friction[0].SourcePath != "" {
		t.Fatalf("expected Report.Friction[0].SourcePath cleared, got %+v", pack.Report.Friction)
	}
	if pack.RedactedHits < 8 {
		t.Fatalf("expected RedactedHits to count all newly masked fields (>=8), got %d", pack.RedactedHits)
	}

	dir := t.TempDir()
	rev, err := GenerateReview(dir, idx, ReviewOptions{
		Now:     now,
		Days:    30,
		Project: secretProj,
		Runner: func(p RedactedSamplePack) (ReviewReport, error) {
			return ReviewReport{
				Project:  secretProj,
				Headline: "review for " + secretProj,
				Strengths: []ReviewItem{
					{Title: "ok", Detail: "clean"},
				},
			}, nil
		},
	})
	if err != nil {
		t.Fatalf("GenerateReview: %v", err)
	}
	if strings.Contains(rev.Project, "sk-proj-ABCDEFGHIJKLMNOP1234") || strings.Contains(rev.Project, "alice@example.com") {
		t.Fatalf("GenerateReview failed to redact rev.Project: %q", rev.Project)
	}
}

func TestSAC007DetectToolErrorSampleUTF8Boundary(t *testing.T) {
	// Leading spaces keep "Error:" inside [:400] while CJK runes straddle byte 400
	// and TrimSpace keeps rune count < 96 so compactErrorSample returns the exact [:400] tail.
	for pad := 375; pad <= 385; pad++ {
		body := strings.Repeat(" ", pad) + "Error: 文件路径无法读取请检查权限设置"
		got := detectToolErrorSample(body)
		if got == "" {
			t.Fatalf("pad=%d: expected error sample, got empty", pad)
		}
		if !utf8.ValidString(got) {
			t.Fatalf("pad=%d: detectToolErrorSample produced invalid UTF-8: %q", pad, got)
		}
	}
}
