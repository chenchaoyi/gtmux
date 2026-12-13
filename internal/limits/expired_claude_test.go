package limits

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRLH004_GetOmitsExpiredCachedClaudeWindows(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)

	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	twoMonthsAgo := now.Add(-60 * 24 * time.Hour)
	twoHoursAgo := now.Add(-2 * time.Hour)

	// Seed a live Codex weekly window so we verify Codex still renders when
	// expired cached Claude windows are omitted.
	day := filepath.Join(codexHome, "sessions", "2026", "12", "13")
	if err := os.MkdirAll(day, 0o755); err != nil {
		t.Fatal(err)
	}
	codexLine := fmt.Sprintf(
		`{"timestamp":"%s","type":"event_msg","payload":{"type":"token_count","rate_limits":{"secondary":{"used_percent":25.0,"window_minutes":10080,"resets_at":%d}}}}`+"\n",
		now.Add(-time.Minute).UTC().Format(time.RFC3339),
		now.Add(48*time.Hour).Unix(),
	)
	if err := os.WriteFile(filepath.Join(day, "rollout-live.jsonl"), []byte(codexLine), 0o600); err != nil {
		t.Fatal(err)
	}

	// Case 1: All cached Claude windows expired (ResetUnix in past + 5h session
	// without ResetUnix observed 2 months ago). Command fails -> expired Claude
	// windows must be omitted; live Codex window remains; stale Warn cleared.
	save(Report{
		At:   twoMonthsAgo.Unix(),
		Warn: "claude week (all models) 95%",
		Windows: []Window{
			{
				Agent:      "claude",
				Label:      "claude week (all models)",
				Kind:       KindWeekAll,
				PctUsed:    95,
				ResetAt:    "Oct 19 at 10:59pm",
				ResetUnix:  twoMonthsAgo.Add(4 * 24 * time.Hour).Unix(),
				ObservedAt: twoMonthsAgo.Unix(),
			},
			{
				Agent:      "claude",
				Label:      "claude session",
				Kind:       KindSession,
				PctUsed:    80,
				ObservedAt: twoMonthsAgo.Unix(), // ResetUnix == 0, >5h old
			},
		},
	})

	failingCfg := Config{Command: "false", TTLMin: 15, NearMin: 5, NearPct: 70, WarnPct: 85}
	got, ok := Get(failingCfg, false, now)
	if !ok {
		t.Fatal("expected ok=true with live Codex window")
	}
	if len(got.Windows) != 1 || got.Windows[0].Agent != "codex" {
		t.Fatalf("expired claude windows should be omitted, got %+v", got.Windows)
	}
	if got.Warn != "" {
		t.Fatalf("stale Warn from expired claude window should clear, got %q", got.Warn)
	}

	// Same check with ReadCached: both expired ResetUnix and >5h session without ResetUnix omitted.
	cachedRep, ok := ReadCached(failingCfg, now)
	if !ok || len(cachedRep.Windows) != 1 || cachedRep.Windows[0].Agent != "codex" {
		t.Fatalf("ReadCached should omit expired claude windows, got %+v (ok=%v)", cachedRep.Windows, ok)
	}

	// Case 2: Mixed cache — one expired Claude week, one unexpired stale Claude week,
	// and one <5h-old Claude session without ResetUnix -> unexpired & <5h session kept.
	save(Report{
		At: twoHoursAgo.Unix(),
		Windows: []Window{
			{
				Agent:      "claude",
				Label:      "claude week (old)",
				Kind:       KindWeekModel,
				Model:      "Old",
				PctUsed:    99,
				ResetUnix:  now.Add(-time.Minute).Unix(),
				ObservedAt: twoHoursAgo.Unix(),
			},
			{
				Agent:      "claude",
				Label:      "claude week (all models)",
				Kind:       KindWeekAll,
				PctUsed:    42,
				ResetUnix:  now.Add(24 * time.Hour).Unix(),
				ObservedAt: twoHoursAgo.Unix(),
			},
			{
				Agent:      "claude",
				Label:      "claude session",
				Kind:       KindSession,
				PctUsed:    15,
				ObservedAt: twoHoursAgo.Unix(), // ResetUnix == 0, only 2h old (<5h)
			},
		},
	})

	disabledCfg := Config{Command: "", TTLMin: 15, NearMin: 5, NearPct: 70, WarnPct: 85}
	mixed, ok := Get(disabledCfg, false, now)
	if !ok {
		t.Fatal("expected ok=true for mixed unexpired cache")
	}
	byLabel := make(map[string]Window, len(mixed.Windows))
	for _, w := range mixed.Windows {
		byLabel[w.Label] = w
	}
	if _, hasOld := byLabel["claude week (old)"]; hasOld {
		t.Fatalf("expired claude week (old) should be omitted: %+v", mixed.Windows)
	}
	weekAll, hasWeek := byLabel["claude week (all models)"]
	if !hasWeek || !weekAll.Stale || weekAll.PctUsed != 42 {
		t.Fatalf("unexpired stale claude week should remain visible, got %+v", weekAll)
	}
	sess, hasSess := byLabel["claude session"]
	if !hasSess || sess.PctUsed != 15 {
		t.Fatalf("recent (<5h) session window without ResetUnix should remain visible, got %+v", sess)
	}

	// Case 3: With no Codex and only expired Claude windows, Get returns ok=false and empty windows.
	t.Setenv("CODEX_HOME", t.TempDir())
	save(Report{
		At: twoMonthsAgo.Unix(),
		Windows: []Window{
			{
				Agent:     "claude",
				Label:     "claude week (all models)",
				Kind:      KindWeekAll,
				PctUsed:   1,
				ResetUnix: twoMonthsAgo.Add(24 * time.Hour).Unix(),
			},
		},
	})
	emptyRep, ok := Get(disabledCfg, false, now)
	if ok || len(emptyRep.Windows) != 0 {
		t.Fatalf("only-expired claude cache should yield empty report + ok=false, got (%+v, %v)", emptyRep.Windows, ok)
	}

	// Case 4: Fresh live refresh still returns newly parsed Claude windows cleanly.
	freshCfg := Config{
		Command: `printf '%s\n' "Current session: 12% used · resets Dec 13 at 4:00pm (UTC)" "Current week (all models): 34% used · resets Dec 18 at 10:59pm (UTC)"`,
		TTLMin:  15, NearMin: 5, NearPct: 70, WarnPct: 85,
	}
	liveRep, ok := Get(freshCfg, true, now)
	if !ok || len(liveRep.Windows) != 2 {
		t.Fatalf("fresh live Get = (%+v, %v), want 2 claude windows", liveRep.Windows, ok)
	}
	if liveRep.Windows[0].Stale || liveRep.Windows[1].Stale {
		t.Fatalf("fresh live windows must not be stale: %+v", liveRep.Windows)
	}
}
