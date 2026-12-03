package hqsurface

import (
	"os"
	"path/filepath"
	"testing"
)

func writeConfig(t *testing.T, body string) {
	t.Helper()
	dir := filepath.Join(os.Getenv("HOME"), ".config", "gtmux")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveThresholdDefault(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GTMUX_SURFACE_TIER", "")
	t.Setenv("GTMUX_QUIET", "")
	if got := ResolveThreshold(); got != SurfaceNormal {
		t.Fatalf("default threshold = %q, want normal", got)
	}
	if QuietOn() {
		t.Error("default should not be quiet")
	}
}

func TestResolveThresholdPrecedence(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	// config quiet:true → critical-only.
	writeConfig(t, `{"quiet":true}`)
	t.Setenv("GTMUX_SURFACE_TIER", "")
	t.Setenv("GTMUX_QUIET", "")
	if got := ResolveThreshold(); got != SurfaceCritical {
		t.Fatalf("config quiet → %q, want critical", got)
	}
	if !QuietOn() {
		t.Error("QuietOn should be true when quiet:true")
	}

	// config surfaceTier wins over the default (but not over quiet).
	writeConfig(t, `{"surfaceTier":"quiet"}`)
	if got := ResolveThreshold(); got != SurfaceQuiet {
		t.Fatalf("config surfaceTier=quiet → %q", got)
	}

	// env GTMUX_QUIET overrides config.
	writeConfig(t, `{"surfaceTier":"quiet"}`)
	t.Setenv("GTMUX_QUIET", "1")
	if got := ResolveThreshold(); got != SurfaceCritical {
		t.Fatalf("env GTMUX_QUIET → %q, want critical", got)
	}

	// env GTMUX_SURFACE_TIER wins over everything.
	t.Setenv("GTMUX_SURFACE_TIER", "normal")
	if got := ResolveThreshold(); got != SurfaceNormal {
		t.Fatalf("env GTMUX_SURFACE_TIER=normal → %q, want normal", got)
	}
	// An invalid env tier is ignored (falls through to GTMUX_QUIET=1 → critical).
	t.Setenv("GTMUX_SURFACE_TIER", "bogus")
	if got := ResolveThreshold(); got != SurfaceCritical {
		t.Fatalf("invalid env tier should fall through, got %q", got)
	}
}
