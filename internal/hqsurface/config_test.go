package hqsurface

import (
	"os"
	"path/filepath"
	"testing"
	"time"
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

func TestPHQ003_ScheduleQuietHoursAndOverrides(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GTMUX_SURFACE_TIER", "")
	t.Setenv("GTMUX_QUIET", "")

	// Overnight quiet window 23:00 -> 08:30.
	writeConfig(t, `{"hqSchedule":{"quietStart":"23:00","quietEnd":"08:30","morningBrief":"09:30","eodBrief":"18:30"}}`)
	tLate := time.Date(2026, 12, 9, 23, 30, 0, 0, time.Local)   // Wed 23:30
	tNight := time.Date(2026, 12, 10, 2, 15, 0, 0, time.Local)  // Thu 02:15
	tDay := time.Date(2026, 12, 10, 10, 0, 0, 0, time.Local)    // Thu 10:00
	tEnd := time.Date(2026, 12, 10, 8, 30, 0, 0, time.Local)    // boundary exclusive

	if got := ResolveThresholdAt(tLate); got != SurfaceCritical {
		t.Fatalf("23:30 threshold = %q, want critical", got)
	}
	if got := ResolveThresholdAt(tNight); got != SurfaceCritical {
		t.Fatalf("02:15 threshold = %q, want critical", got)
	}
	if got := ResolveThresholdAt(tEnd); got != SurfaceNormal {
		t.Fatalf("08:30 boundary threshold = %q, want normal", got)
	}
	if got := ResolveThresholdAt(tDay); got != SurfaceNormal {
		t.Fatalf("10:00 threshold = %q, want normal", got)
	}

	// Explicit env override still wins over quiet hours.
	t.Setenv("GTMUX_SURFACE_TIER", "normal")
	if got := ResolveThresholdAt(tNight); got != SurfaceNormal {
		t.Fatalf("env override during quiet hours = %q, want normal", got)
	}
	t.Setenv("GTMUX_SURFACE_TIER", "")

	// Same-day window and weekend quiet.
	sameDay := ScheduleConfig{QuietStart: "13:00", QuietEnd: "14:00", WeekendQuiet: true}
	if !InQuietHours(sameDay, time.Date(2026, 12, 9, 13, 15, 0, 0, time.Local)) {
		t.Fatal("same-day 13:15 should be inside 13:00-14:00")
	}
	if InQuietHours(sameDay, time.Date(2026, 12, 9, 14, 15, 0, 0, time.Local)) {
		t.Fatal("same-day 14:15 should be outside 13:00-14:00")
	}
	sat := time.Date(2026, 12, 12, 11, 0, 0, 0, time.Local) // Saturday
	if !InQuietHours(sameDay, sat) {
		t.Fatal("Saturday should be quiet when weekendQuiet=true")
	}
}
