package limits

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/i18n"
)

// AGY-LMT-001: Verify Antigravity JSON/TSV quota parsing, positive remainder clamping,
// disabled/epoch-zero handling, independent cache/backoff isolation from Claude, and
// limitsCommand="" behavior.
func TestAGYLMT001_ParseCacheBackoffAndIsolation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	agyHome := filepath.Join(home, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(agyHome, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGY_HOME", agyHome)

	now := time.Date(2026, 11, 29, 2, 30, 0, 0, time.UTC)

	jsonPayload := `{
	  "conversation_id": "",
	  "status": "SUCCESS",
	  "response": "",
	  "command": {
	    "name": "usage",
	    "data": {
	      "groups": [
	        {
	          "name": "Gemini Models",
	          "buckets": [
	            {"id": "gemini-weekly", "name": "Weekly Limit Remaining", "window": "weekly", "remaining_fraction": 0.2962319552898407, "reset_time": "2026-12-03T11:09:41Z"},
	            {"id": "gemini-5h", "name": "Five Hour Limit Remaining", "window": "5h", "remaining_fraction": 0.002, "reset_time": "2026-11-29T03:58:45Z"},
	            {"id": "gemini-disabled", "name": "Daily Limit Remaining", "window": "daily", "remaining_fraction": 0, "disabled": true}
	          ]
	        },
	        {
	          "name": "Claude and GPT models",
	          "buckets": [
	            {"id": "3p-weekly", "name": "Weekly Limit Remaining", "window": "weekly", "remaining_fraction": 0.5, "reset_time": "2026-12-04T08:41:23Z"},
	            {"id": "3p-5h", "name": "Five Hour Limit Remaining", "window": "5h", "remaining_fraction": 1, "reset_time": "1970-01-01T00:00:00Z"}
	          ]
	        }
	      ]
	    }
	  }
	}`

	wins := parseAgyQuota(jsonPayload, now)
	if len(wins) != 4 {
		t.Fatalf("parseAgyQuota count = %d, want 4: %+v", len(wins), wins)
	}
	if wins[0].Kind != KindWeekModel || wins[0].Model != "Gemini" || wins[0].PctUsed != 70 || wins[0].ResetUnix <= 0 {
		t.Fatalf("gemini weekly = %+v, want kind=week-model model=Gemini pct=70", wins[0])
	}
	if wins[1].Kind != KindSessionModel || wins[1].Model != "Gemini" || wins[1].PctUsed != 99 {
		t.Fatalf("gemini 5h = %+v, want kind=session-model model=Gemini pct=99 (clamped <100)", wins[1])
	}
	if wins[2].Kind != KindWeekModel || wins[2].Model != "Claude & GPT" || wins[2].PctUsed != 50 {
		t.Fatalf("3p weekly = %+v, want kind=week-model model=Claude & GPT pct=50", wins[2])
	}
	if wins[3].Kind != KindSessionModel || wins[3].Model != "Claude & GPT" || wins[3].PctUsed != 0 || wins[3].ResetUnix != 0 || wins[3].ResetAt != "" {
		t.Fatalf("3p unstarted 5h = %+v, want pct=0 and empty reset", wins[3])
	}

	// Verify OSC/ANSI prefix tolerance if a wrapper emits terminal title sequences.
	oscWins := parseAgyQuota("\x1b]2;export PATH=/usr/local/bin\x07\x1b[0m"+jsonPayload, now)
	if len(oscWins) != 4 || oscWins[0].PctUsed != 70 {
		t.Fatalf("OSC-prefixed JSON failed: %+v", oscWins)
	}

	// Verify 4-column TSV fallback including Disabled bucket skipping.
	tsvPayload := "Gemini Models\tWeekly Limit Remaining\t12%\t2026-12-03T11:09:41Z\n" +
		"Gemini Models\tFive Hour Limit Remaining\tDisabled\t1970-01-01T00:00:00Z\n" +
		"Claude and GPT models\tFive Hour Limit Remaining\t100%\t1970-01-01T00:00:00Z\n"
	tsvWins := parseAgyQuota(tsvPayload, now)
	if len(tsvWins) != 2 || tsvWins[0].PctUsed != 88 || tsvWins[1].PctUsed != 0 || tsvWins[1].ResetUnix != 0 {
		t.Fatalf("TSV fallback windows = %+v", tsvWins)
	}

	// Put Claude's limits.json into deep failure backoff; verify agy still probes independently.
	save(Report{TryAt: now.Unix() - 10, Fails: 12})
	prevRun := agyRunQuota
	prevLook := agyLookPath
	t.Cleanup(func() {
		agyRunQuota = prevRun
		agyLookPath = prevLook
	})
	agyLookPath = func(name string) string {
		if name == "agy" {
			return "/fixture/bin/agy"
		}
		return ""
	}
	calls := 0
	agyRunQuota = func(cfg Config, ts time.Time) ([]byte, error) {
		calls++
		return []byte(jsonPayload), nil
	}

	cfg := DefaultConfig
	cfg.Command = "false" // Claude fails/in backoff
	rep, ok := Get(cfg, false, now)
	if !ok || calls != 1 || len(rep.Windows) != 4 {
		t.Fatalf("Get with Claude in backoff: ok=%v calls=%d windows=%+v", ok, calls, rep.Windows)
	}
	if rep.Windows[0].AgentName != "Antigravity" || rep.Windows[0].Stale {
		t.Fatalf("stamped window = %+v, want AgentName=Antigravity Stale=false", rep.Windows[0])
	}
	if rep.Windows[1].Tier == TierFull {
		t.Fatalf("0.2%% remaining must not be TierFull: %+v", rep.Windows[1])
	}

	// Fresh cache hit within TTL must not re-invoke agy.
	rep2, ok := Get(cfg, false, now.Add(2*time.Minute))
	if !ok || calls != 1 || len(rep2.Windows) != 4 {
		t.Fatalf("cache hit: ok=%v calls=%d len=%d", ok, calls, len(rep2.Windows))
	}

	// Transient agy failure after TTL preserves last-good cached windows and enters backoff.
	agyRunQuota = func(cfg Config, ts time.Time) ([]byte, error) {
		calls++
		return nil, errors.New("agy transient failure")
	}
	tStale := now.Add(16 * time.Minute)
	repFail, ok := Get(cfg, false, tStale)
	if !ok || calls != 2 || len(repFail.Windows) != 4 {
		t.Fatalf("after transient failure: ok=%v calls=%d windows=%+v", ok, calls, repFail.Windows)
	}
	if repFail.Windows[0].ObservedAt != now.Unix() || !repFail.Windows[0].Stale {
		t.Fatalf("preserved cached window = %+v, want ObservedAt=%d Stale=true", repFail.Windows[0], now.Unix())
	}

	// Immediate poll within 1-minute backoff does not re-run agy.
	_, _ = Get(cfg, false, tStale.Add(20*time.Second))
	if calls != 2 {
		t.Fatalf("backoff ignored: calls=%d, want 2", calls)
	}

	// limitsCommand="" disables subprocess probes while still serving cached windows.
	disabledCfg := cfg
	disabledCfg.Command = ""
	repDisabled, ok := Get(disabledCfg, true, tStale.Add(2*time.Minute))
	if !ok || calls != 2 || len(repDisabled.Windows) != 4 {
		t.Fatalf("limitsCommand='' should serve cache without running agy: ok=%v calls=%d len=%d", ok, calls, len(repDisabled.Windows))
	}
}

// AGY-LMT-002: Verify CLI window naming for model-qualified 5-hour windows (session-model)
// in English and Chinese without colliding across model groups.
func TestAGYLMT002_SessionModelWindowName(t *testing.T) {
	gem := Window{
		Agent: "agy",
		Label: "agy 5h (Gemini)",
		Kind:  KindSessionModel,
		Model: "Gemini",
	}
	c3p := Window{
		Agent: "agy",
		Label: "agy 5h (Claude & GPT)",
		Kind:  KindSessionModel,
		Model: "Claude & GPT",
	}

	old := i18n.Lang()
	defer i18n.SetLang(old)

	i18n.SetLang("en")
	if got := Name(gem); got != "agy 5h (Gemini)" {
		t.Fatalf("en Name(gem) = %q, want %q", got, "agy 5h (Gemini)")
	}
	if got := Name(c3p); got != "agy 5h (Claude & GPT)" {
		t.Fatalf("en Name(c3p) = %q, want %q", got, "agy 5h (Claude & GPT)")
	}

	i18n.SetLang("zh")
	if got := Name(gem); got != "agy 5 小时（Gemini）" {
		t.Fatalf("zh Name(gem) = %q, want %q", got, "agy 5 小时（Gemini）")
	}
	if got := Name(c3p); got != "agy 5 小时（Claude & GPT）" {
		t.Fatalf("zh Name(c3p) = %q, want %q", got, "agy 5 小时（Claude & GPT）")
	}
}
