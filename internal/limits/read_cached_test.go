package limits

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestC2GC005ReadCachedNeverSpawnsAndFiltersStaleAndExpiredWindows(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)

	now := time.Unix(1_790_500_000, 0)
	// Write a cached limits.json containing one expired Claude window and one stale Claude window.
	if err := state.MkdirAll(state.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	staleAt := now.Add(-2 * time.Hour).Unix()
	cached := Report{
		At: staleAt,
		Windows: []Window{
			{Agent: "claude", Label: "claude session", Kind: KindSession, PctUsed: 100, ResetUnix: now.Add(-10 * time.Minute).Unix(), ObservedAt: staleAt},
			{Agent: "claude", Label: "claude week (all models)", Kind: KindWeekAll, PctUsed: 95, ResetUnix: now.Add(24 * time.Hour).Unix(), ObservedAt: staleAt},
		},
	}
	b, _ := json.Marshal(cached)
	if err := os.WriteFile(cachePath(), b, 0o600); err != nil {
		t.Fatal(err)
	}

	// Write a cached agy-limits.json with one fresh window and one expired window.
	agyRep := Report{
		At: now.Add(-2 * time.Minute).Unix(),
		Windows: []Window{
			{Agent: "agy", Label: "agy week (Gemini)", Kind: KindWeekModel, Model: "Gemini", PctUsed: 90, ResetUnix: now.Add(48 * time.Hour).Unix()},
			{Agent: "agy", Label: "agy 5h (Gemini)", Kind: KindSessionModel, Model: "Gemini", PctUsed: 100, ResetUnix: now.Add(-1 * time.Minute).Unix()},
		},
	}
	saveAgyCache(agyRep)

	// Write a live Codex rollout with an active window.
	day := filepath.Join(codexHome, "sessions", "2026", "09", "06")
	if err := os.MkdirAll(day, 0o755); err != nil {
		t.Fatal(err)
	}
	codexLine := `{"timestamp":"` + now.Add(-1*time.Minute).UTC().Format(time.RFC3339) + `","payload":{"type":"token_count","rate_limits":{"plan_type":"pro","primary":{"used_percent":40,"window_minutes":300,"resets_at":` + itoa64(now.Add(2*time.Hour).Unix()) + `},"secondary":{"used_percent":92,"window_minutes":10080,"resets_at":` + itoa64(now.Add(72*time.Hour).Unix()) + `}}}}` + "\n"
	if err := os.WriteFile(filepath.Join(day, "rollout-live.jsonl"), []byte(codexLine), 0o600); err != nil {
		t.Fatal(err)
	}

	// Guard against subprocess spawning: sentinel file created if command ever runs.
	spawnedMarker := filepath.Join(home, "spawned-marker")
	prevAgyRun := agyRunQuota
	agyRunQuota = func(Config, time.Time) ([]byte, error) {
		t.Fatal("ReadCached must never invoke agyRunQuota")
		return nil, nil
	}
	t.Cleanup(func() { agyRunQuota = prevAgyRun })

	cfg := DefaultConfig
	cfg.Command = "touch " + spawnedMarker

	rep, ok := ReadCached(cfg, now)
	if !ok {
		t.Fatal("expected ReadCached ok=true")
	}
	if _, err := os.Stat(spawnedMarker); !os.IsNotExist(err) {
		t.Fatal("ReadCached spawned external limits command")
	}

	byLabel := map[string]Window{}
	for _, w := range rep.Windows {
		byLabel[w.Label] = w
	}
	if _, hasExpiredClaude := byLabel["claude session"]; hasExpiredClaude {
		t.Fatalf("expired claude window should be dropped: %+v", rep.Windows)
	}
	if _, hasExpiredAgy := byLabel["agy 5h (Gemini)"]; hasExpiredAgy {
		t.Fatalf("expired agy window should be dropped: %+v", rep.Windows)
	}
	claudeWeek, ok := byLabel["claude week (all models)"]
	if !ok || !claudeWeek.Stale || claudeWeek.Tier != "" {
		t.Fatalf("stale claude week should have Stale=true and empty Tier, got %+v", claudeWeek)
	}
	agyWeek, ok := byLabel["agy week (Gemini)"]
	if !ok || agyWeek.Stale || agyWeek.Tier != TierWarn {
		t.Fatalf("fresh agy week at 90%% should be non-stale TierWarn, got %+v", agyWeek)
	}
	codexWeek, ok := byLabel["codex week"]
	if !ok || codexWeek.Stale || codexWeek.Tier != TierWarn || codexWeek.PctUsed != 92 {
		t.Fatalf("live codex week should be merged and TierWarn, got %+v", codexWeek)
	}
}

// USG-POL-001: ReadCached preserves cached DSH balances and status without spawning external probes.
func TestUSGPOL001_ReadCachedPreservesDSHBalances(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("DSH_HOME", t.TempDir())

	now := time.Unix(1_790_500_000, 0)
	obs := accountObservation{
		SourceID:   strings.Repeat("b", 32),
		Generation: 1,
		Status:     "ready",
		AccountID:  strings.Repeat("a", 64),
		Wallets:    []Wallet{{Currency: "CNY", Amount: "42.50", Kind: "recharge"}},
	}
	raw, err := json.Marshal(obs)
	if err != nil {
		t.Fatal(err)
	}
	ObserveDSHAccount(raw, now)

	spawnedMarker := filepath.Join(home, "spawned-marker")
	cfg := DefaultConfig
	cfg.Command = "touch " + spawnedMarker

	rep, ok := ReadCached(cfg, now)
	if !ok {
		t.Fatal("expected ReadCached ok=true for cached balance-only snapshot")
	}
	if _, err := os.Stat(spawnedMarker); !os.IsNotExist(err) {
		t.Fatal("ReadCached spawned external limits command")
	}
	if rep.DSHAccountStatus != "ready" {
		t.Fatalf("DSHAccountStatus = %q, want ready", rep.DSHAccountStatus)
	}
	if len(rep.Balances) != 1 || rep.Balances[0].AgentName != "DeepSeek Harness" || len(rep.Balances[0].Wallets) != 1 || rep.Balances[0].Wallets[0].Amount != "42.50" {
		t.Fatalf("cached balances not preserved: %+v", rep.Balances)
	}
}

func itoa64(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
