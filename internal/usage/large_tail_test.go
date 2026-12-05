package usage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUsageTailHandlesOversizedLinesAndWideNonUsageTail(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	ts := now.Format(time.RFC3339)

	// 1. Claude log: valid usage message followed by a single >1.2 MiB base64/tool line.
	claudeLog := filepath.Join(dir, "claude.jsonl")
	claudeUsage := `{"timestamp":"` + ts + `","message":{"role":"assistant","model":"claude-opus-4-6","usage":{"input_tokens":1200,"cache_read_input_tokens":80000,"output_tokens":450}}}` + "\n"
	bigLine := `{"type":"user","content":"` + strings.Repeat("A", 1_300_000) + `"}` + "\n"
	if err := os.WriteFile(claudeLog, []byte(claudeUsage+bigLine), 0o600); err != nil {
		t.Fatalf("write claude log: %v", err)
	}
	fi, err := os.Stat(claudeLog)
	if err != nil {
		t.Fatal(err)
	}
	msgs := tailMessages(claudeLog, fi.Size())
	if len(msgs) != 1 || msgs[0].ctxTokens() != 81200 {
		t.Fatalf("claude tailMessages over >1 MiB line = %+v, want 1 msg with ctx=81200", msgs)
	}

	// 2. Codex log: cumulative token_count followed by >1.4 MiB of non-usage event lines.
	codexLog := filepath.Join(dir, "codex.jsonl")
	codexUsage := `{"timestamp":"` + ts + `","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":150000,"cached_input_tokens":10000,"output_tokens":9500},"last_token_usage":{"input_tokens":45000,"cached_input_tokens":5000,"output_tokens":300},"model_context_window":200000}}}` + "\n"
	padLine := `{"timestamp":"` + ts + `","type":"response_item","payload":{"text":"` + strings.Repeat("B", 4000) + `"}}` + "\n"
	var sb strings.Builder
	sb.WriteString(codexUsage)
	for i := 0; i < 360; i++ {
		sb.WriteString(padLine)
	}
	if err := os.WriteFile(codexLog, []byte(sb.String()), 0o600); err != nil {
		t.Fatalf("write codex log: %v", err)
	}
	fi2, err := os.Stat(codexLog)
	if err != nil {
		t.Fatal(err)
	}
	cmsgs := tailMessages(codexLog, fi2.Size())
	if len(cmsgs) != 1 || !cmsgs[0].cumulative || cmsgs[0].totalOut != 9500 || cmsgs[0].ctxTokens() != 45000 {
		t.Fatalf("codex tailMessages over >1.4 MiB non-usage tail = %+v, want cumulative totalOut=9500 ctx=45000", cmsgs)
	}
}
