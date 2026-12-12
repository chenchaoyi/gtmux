package routing

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/limits"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestC2GC005ResolveLiveIgnoresStaleAndExpiredLimitsAndUsesToolpath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", t.TempDir())

	// Install fake claude binary inside ~/.local/bin (discovered by toolpath.Look
	// even when PATH is minimal like launchd's /usr/bin:/bin).
	localBin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(localBin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"claude", "codex"} {
		bin := filepath.Join(localBin, name)
		if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", "/usr/bin:/bin")

	// Write a stale & expired Claude 100% limits.json snapshot; ResolveLive must
	// ignore it via limits.ReadCached instead of forcing a bogus fallback to codex.
	now := time.Now()
	staleAt := now.Add(-3 * time.Hour).Unix()
	rep := limits.Report{
		At: staleAt,
		Windows: []limits.Window{
			{
				Agent:      "claude",
				Label:      "claude week (all models)",
				Kind:       limits.KindWeekAll,
				PctUsed:    100,
				Tier:       limits.TierFull,
				ResetUnix:  now.Add(-1 * time.Hour).Unix(),
				ObservedAt: staleAt,
			},
		},
	}
	if err := state.MkdirAll(state.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(rep)
	if err := os.WriteFile(state.StorePath("limits.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}

	// Ensure usage.json configures a custom preset preferring claude then codex.
	res, err := ResolveLive(Request{Preset: "standard"})
	if err != nil {
		t.Fatalf("ResolveLive failed: %v", err)
	}
	if res.Profile.Agent != "claude" {
		t.Fatalf("ResolveLive fell back away from claude on stale/expired snapshot: got agent=%q reason=%q", res.Profile.Agent, res.Reason)
	}
	if res.QuotaState != QuotaUnknown {
		t.Fatalf("expected QuotaUnknown after dropping expired/stale window, got %q", res.QuotaState)
	}
}
