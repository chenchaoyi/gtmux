package routing

import (
	"os"
	"path/filepath"

	"errors"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/limits"
)

func fakeLookPath(installed ...string) func(string) (string, error) {
	set := map[string]bool{}
	for _, k := range installed {
		set[k] = true
	}
	return func(bin string) (string, error) {
		if set[bin] {
			return "/usr/local/bin/" + bin, nil
		}
		return "", errors.New("not found")
	}
}

func TestMER001_DialectTranslationAndValidation(t *testing.T) {
	for _, flag := range []string{"-p chosen", "-p=chosen", "--profile chosen", "--profile=chosen", ""} {
		base := strings.TrimSpace("codex " + flag)
		want := base
		if flag == "" {
			want += " -p fallback"
		}
		got, err := ApplyLaunchCommand(base, Profile{Agent: "codex", ProviderProfile: "fallback"})
		if err != nil || got != want {
			t.Errorf("profile precedence for %q: got %q, %v, want %q", base, got, err, want)
		}
	}
	// Claude effort + model + extra_args
	cmd, err := ApplyLaunchCommand("claude", Profile{
		Agent:     "claude",
		Model:     "opus",
		Effort:    "high",
		ExtraArgs: []string{"--fallback-model", "sonnet"},
	})
	if err != nil {
		t.Fatalf("claude ApplyLaunchCommand failed: %v", err)
	}
	want := "claude --model opus --effort high --fallback-model sonnet"
	if cmd != want {
		t.Fatalf("claude cmd = %q, want %q", cmd, want)
	}

	// Codex effort + provider profile + extra_args with quotes
	cmd, err = ApplyLaunchCommand("codex --no-alt-screen", Profile{
		Agent:           "codex",
		Model:           "gpt-5.4",
		Effort:          "xhigh",
		ProviderProfile: "work",
		ExtraArgs:       []string{"-c", `service_tier="fast"`},
	})
	if err != nil {
		t.Fatalf("codex ApplyLaunchCommand failed: %v", err)
	}
	if !strings.Contains(cmd, `-m gpt-5.4`) || !strings.Contains(cmd, `-c 'model_reasoning_effort="xhigh"'`) || !strings.Contains(cmd, `-p work`) || !strings.Contains(cmd, `service_tier="fast"`) {
		t.Fatalf("codex cmd missing expected flags: %q", cmd)
	}

	// Antigravity effort + model
	cmd, err = ApplyLaunchCommand("agy", Profile{Agent: "agy", Model: "gemini-pro", Effort: "max"})
	if err != nil {
		t.Fatalf("agy ApplyLaunchCommand failed: %v", err)
	}
	if cmd != "agy --model gemini-pro --effort max" {
		t.Fatalf("agy cmd = %q", cmd)
	}

	// Kimi provider profile works, explicit effort fails clearly
	cmd, err = ApplyLaunchCommand("kimi", Profile{Agent: "kimi", Model: "k2", ProviderProfile: "code"})
	if err != nil || cmd != "kimi --model k2 --agent code" {
		t.Fatalf("kimi cmd = %q, err = %v", cmd, err)
	}
	if err := ValidateEffort("kimi", "high"); err == nil || !strings.Contains(err.Error(), "does not support CLI --effort") {
		t.Fatalf("expected unsupported effort error for kimi, got %v", err)
	}
	if err := ValidateEffort("claude", "bogus"); err == nil || !strings.Contains(err.Error(), "supported: low, medium, high, max") {
		t.Fatalf("expected valid choices in error for claude, got %v", err)
	}
	if err := ValidateProfile(Profile{Agent: "dsh", Model: "x"}, false); err == nil || !strings.Contains(err.Error(), "dst") {
		t.Fatalf("expected DSH model refusal, got %v", err)
	}
}

func TestMER001_ZeroConfigPresetsAndQuotaFallback(t *testing.T) {
	// Zero-config preset resolves on pinned codex without hardcoded model name.
	res, err := Resolve(Request{For: "spawn", Preset: "deep", Agent: "codex"}, Env{
		LookPath: fakeLookPath("codex"),
	})
	if err != nil {
		t.Fatalf("zero-config deep codex failed: %v", err)
	}
	if res.Profile.Agent != "codex" || res.Profile.Model != "" || res.Profile.Effort != "high" {
		t.Fatalf("unexpected zero-config deep result: %+v", res.Profile)
	}
	if !strings.Contains(res.LaunchCmd, `model_reasoning_effort="high"`) {
		t.Fatalf("launch cmd missing codex effort: %q", res.LaunchCmd)
	}

	// Zero-config preset omits effort cleanly on non-effort agent (kimi) instead of failing.
	res, err = Resolve(Request{For: "spawn", Preset: "standard", Agent: "kimi"}, Env{
		LookPath: fakeLookPath("kimi"),
	})
	if err != nil {
		t.Fatalf("zero-config preset on kimi should omit effort cleanly, got: %v", err)
	}
	if res.Profile.Effort != "" || len(res.Notes) == 0 {
		t.Fatalf("expected omitted effort + note for kimi, got effort=%q notes=%v", res.Profile.Effort, res.Notes)
	}

	// Tight primary quota selects healthy second candidate in configured candidate chain.
	cfg := Config{
		QuotaWarnPct: 80,
		Presets: map[string]PresetConfig{
			"deep": {
				Effort:         "high",
				FallbackEffort: "medium",
				Candidates: []Profile{
					{Agent: "claude", Effort: "high"},
					{Agent: "codex", Effort: "high", ExtraArgs: []string{"-c", `service_tier="fast"`}},
				},
			},
		},
	}
	rep := limits.Report{
		Windows: []limits.Window{
			{Agent: "claude", Label: "claude 5h", PctUsed: 92, Tier: limits.TierWarn},
			{Agent: "codex", Label: "codex week", PctUsed: 35},
		},
	}
	res, err = Resolve(Request{For: "spawn", Preset: "deep"}, Env{
		Config:    cfg,
		Limits:    rep,
		HasLimits: true,
		LookPath:  fakeLookPath("claude", "codex"),
	})
	if err != nil {
		t.Fatalf("candidate fallback failed: %v", err)
	}
	if res.Profile.Agent != "codex" || !res.QuotaFallback || res.Profile.Effort != "high" {
		t.Fatalf("expected healthy codex fallback, got %+v", res)
	}

	// Pinned agent under tight quota steps down to fallbackEffort unless --effort is explicitly forced.
	res, err = Resolve(Request{For: "hq", Preset: "cruise", Agent: "claude"}, Env{
		Config:    cfg,
		Limits:    rep,
		HasLimits: true,
		LookPath:  fakeLookPath("claude"),
	})
	if err != nil {
		t.Fatalf("cruise step-down failed: %v", err)
	}
	if res.Profile.Effort != "low" || !res.QuotaFallback {
		t.Fatalf("expected cruise step-down medium->low, got %+v", res)
	}

	// Explicit --effort overrides step-down and stays high.
	res, err = Resolve(Request{For: "hq", Preset: "cruise", Agent: "claude", Effort: "high"}, Env{
		Config:    cfg,
		Limits:    rep,
		HasLimits: true,
		LookPath:  fakeLookPath("claude"),
	})
	if err != nil {
		t.Fatalf("explicit effort failed: %v", err)
	}
	if res.Profile.Effort != "high" || res.QuotaFallback {
		t.Fatalf("explicit effort should not be stepped down, got %+v", res)
	}

	// Unknown preset is rejected clearly.
	if _, err := Resolve(Request{Preset: "nonexistent"}, Env{LookPath: fakeLookPath("claude")}); err == nil {
		t.Fatal("expected error for unknown preset")
	}
}

func TestVRJ001EffortCompatibility(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("CODEX_HOME", home)
	t.Setenv("PATH", bin)
	mock := func(help string) {
		if err := os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\necho '"+help+"'\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	p := Profile{Agent: "codex", Effort: "medium"}
	check := func(want string) {
		t.Helper()
		cmd, err := ApplyLaunchCommand("codex", p)
		if err != nil || !strings.Contains(cmd, want) {
			t.Fatalf("want %s, got %q, %v", want, cmd, err)
		}
	}
	mock("--profile <CONFIG_PROFILE_V2>")
	path := filepath.Join(home, "gtmux-effort-medium.config.toml")
	if _, err := launchCommand("codex", p, false, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("preview wrote profile")
	}
	check("--profile gtmux-effort-medium")
	check("--profile gtmux-effort-medium")
	if b, err := os.ReadFile(path); err != nil || string(b) != "model_reasoning_effort = \"medium\"\n" {
		t.Fatalf("bad profile %q", b)
	}
	if err := os.WriteFile(path, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	check("model_reasoning_effort=")
	if b, _ := os.ReadFile(path); string(b) != "existing" {
		t.Fatal("overwrote user profile")
	}
	mock("--effort <LEVEL>")
	check("--effort medium")
	mock("--profile <PROFILE>")
	check("model_reasoning_effort=")
	if _, err := os.Stat(filepath.Join(home, "config.toml")); !os.IsNotExist(err) {
		t.Fatal("changed user defaults")
	}
}
