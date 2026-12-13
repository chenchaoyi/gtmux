package radar

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/limits"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// USG-POL-001: Collection.Usage() reads cached limits.json and cached balances
// while omitting expired windows and never spawning external probes.
func TestUSGPOL001_CollectionUsageUsesCachedLimitsWithoutSpawningProbes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))
	t.Setenv("AGY_CONFIG_DIR", filepath.Join(home, ".gemini", "config"))

	if err := os.MkdirAll(state.ConfigDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := state.MkdirAll(state.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}

	spawnedMarker := filepath.Join(home, "limits-probe-spawned")
	usageCfg, err := json.Marshal(map[string]any{
		"limitsCommand": "touch " + spawnedMarker,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state.ConfigDir(), "usage.json"), usageCfg, 0o600); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	staleAt := now.Add(-2 * time.Hour).Unix()
	cached := limits.Report{
		At: staleAt,
		Windows: []limits.Window{
			{
				Agent:      "claude",
				Label:      "claude session",
				Kind:       limits.KindSession,
				PctUsed:    88,
				ResetUnix:  now.Add(-5 * time.Minute).Unix(),
				ObservedAt: staleAt,
			},
			{
				Agent:      "claude",
				Label:      "claude week (all models)",
				Kind:       limits.KindWeekAll,
				PctUsed:    34,
				ResetUnix:  now.Add(48 * time.Hour).Unix(),
				ObservedAt: now.Add(-2 * time.Minute).Unix(),
			},
		},
	}
	rawLimits, err := json.Marshal(cached)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state.StorePath("limits.json"), rawLimits, 0o600); err != nil {
		t.Fatal(err)
	}

	dshRaw, err := json.Marshal(map[string]any{
		"source_id":  strings.Repeat("b", 32),
		"generation": 1,
		"status":     "ready",
		"account_id": strings.Repeat("a", 64),
		"wallets":    []limits.Wallet{{Currency: "CNY", Amount: "88.25", Kind: "recharge"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	limits.ObserveDSHAccount(dshRaw, now)

	withFixture(t, nil, func() {
		rep := NewCollection().Usage()

		if _, err := os.Stat(spawnedMarker); !os.IsNotExist(err) {
			t.Fatal("Collection.Usage() spawned external limits probe instead of reading cache")
		}

		var labels []string
		for _, w := range rep.Limits.Windows {
			labels = append(labels, w.Label)
		}
		if len(rep.Limits.Windows) != 1 || rep.Limits.Windows[0].Label != "claude week (all models)" || rep.Limits.Windows[0].PctUsed != 34 {
			t.Fatalf("expected only unexpired cached claude week window, got %+v (labels=%v)", rep.Limits.Windows, labels)
		}
		if rep.Limits.Windows[0].AgentName != "Claude Code" {
			t.Fatalf("expected AgentName=Claude Code, got %q", rep.Limits.Windows[0].AgentName)
		}
		if rep.Limits.DSHAccountStatus != "ready" {
			t.Fatalf("DSHAccountStatus = %q, want ready", rep.Limits.DSHAccountStatus)
		}
		if len(rep.Limits.Balances) != 1 || rep.Limits.Balances[0].AgentName != "DeepSeek Harness" || rep.Limits.Balances[0].Wallets[0].Amount != "88.25" {
			t.Fatalf("expected cached DSH balance preserved, got %+v", rep.Limits.Balances)
		}
	})
}
