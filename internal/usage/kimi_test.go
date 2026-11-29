package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// USG-CMP-001: Kimi Code wire.jsonl step.end + llm.request records feed per-session
// token deltas, stated context window fractions, and per-agent Activity.Series splits.
func TestUSGCMP001_KimiWireTokenAndWindowAndScopedDaily(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	kimiHome := filepath.Join(home, ".kimi-code")
	t.Setenv("KIMI_CODE_HOME", kimiHome)

	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.Local)
	t1 := now.Add(-4 * time.Minute).UnixMilli()
	t2 := now.Add(-1 * time.Minute).UnixMilli()

	sessDir := filepath.Join(kimiHome, "sessions", "wdhash", "kimi-sess-1", "agents", "main")
	if err := os.MkdirAll(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	wirePath := filepath.Join(sessDir, "wire.jsonl")
	wire := `{"type":"metadata","protocol_version":"1.5"}` + "\n" +
		`{"type":"llm.request","agentId":"main","model":"kimi-k2.5","maxTokens":128000,"time":` + formatInt(t1-1000) + `}` + "\n" +
		`{"type":"context.append_loop_event","agentId":"main","event":{"type":"step.end","usage":{"inputOther":2000,"output":600,"inputCacheRead":10000,"inputCacheCreation":0}},"time":` + formatInt(t1) + `}` + "\n" +
		`{"type":"llm.request","agentId":"main","model":"kimi-k2.5","maxTokens":128000,"time":` + formatInt(t2-1000) + `}` + "\n" +
		`{"type":"context.append_loop_event","agentId":"main","event":{"type":"step.end","usage":{"inputOther":4000,"output":900,"inputCacheRead":28000,"inputCacheCreation":0}},"time":` + formatInt(t2) + `}` + "\n"
	if err := os.WriteFile(wirePath, []byte(wire), 0o600); err != nil {
		t.Fatal(err)
	}

	got, ok := ForSession("kimi", "kimi-sess-1", now)
	if !ok {
		t.Fatal("ForSession(kimi) = false, want true")
	}
	if got.OutTok != 1500 || got.InTok != 6000 {
		t.Fatalf("Kimi OutTok/InTok = %d/%d, want 1500/6000", got.OutTok, got.InTok)
	}
	if got.Window != 128000 || got.CtxTok != 32000 {
		t.Fatalf("Kimi Window/CtxTok = %d/%d, want 128000/32000", got.Window, got.CtxTok)
	}
	if got.CtxFrac < 0.249 || got.CtxFrac > 0.251 {
		t.Fatalf("Kimi CtxFrac = %v, want 0.25", got.CtxFrac)
	}

	UpdateDaily(now)
	hist := DailyHistory(now, map[string]string{"kimi": "Kimi Code"})
	if hist.TodayOut != 1500 || hist.WeekOut != 1500 {
		t.Fatalf("DailyHistory today/week = %d/%d, want 1500/1500", hist.TodayOut, hist.WeekOut)
	}
	if hist.Activity == nil || len(hist.Activity.Series) != 1 || hist.Activity.Series[0].ByAgent["kimi"] != 1500 {
		t.Fatalf("Activity.Series = %+v, want single day with ByAgent[kimi]=1500", hist.Activity)
	}
}

func formatInt(n int64) string {
	const digits = "0123456789"
	if n == 0 {
		return "0"
	}
	var buf [24]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = digits[n%10]
		n /= 10
	}
	return string(buf[i:])
}
