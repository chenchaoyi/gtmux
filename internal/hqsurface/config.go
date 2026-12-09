package hqsurface

import (
	"os"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/usercfg"
)

// The surfacing-threshold config (hq-attention-system §4): how high the bar sits for
// HQ to PRINT an item to the user. `surfaceTier` (critical|normal|quiet) is the
// minimum tier to surface; a `quiet` bool is a fast toggle equivalent to
// critical-only; `hqSchedule` enforces quiet hours and daily brief slots across
// surfaces without relying on soft LOCAL.md prose. Resolution order: env override
// → manual quiet → active quiet schedule → config surfaceTier → DefaultThreshold.

// DefaultThreshold is the surfacing bar when nothing is configured: surface NORMAL and
// above, matching today's attention level (this change is a de-flood, not a regression).
const DefaultThreshold = SurfaceNormal

// ScheduleConfig holds machine-enforced quiet hours and daily horizon brief slots
// in local 24-hour "HH:MM" format.
type ScheduleConfig struct {
	QuietStart   string `json:"quietStart,omitempty"`   // e.g. "23:00"
	QuietEnd     string `json:"quietEnd,omitempty"`     // e.g. "08:30"
	MorningBrief string `json:"morningBrief,omitempty"` // e.g. "09:30"
	EodBrief     string `json:"eodBrief,omitempty"`     // e.g. "18:30"
	WeekendQuiet bool   `json:"weekendQuiet,omitempty"`
}

// Active reports whether any schedule rule is configured.
func (s ScheduleConfig) Active() bool {
	return (s.QuietStart != "" && s.QuietEnd != "") || s.WeekendQuiet || s.MorningBrief != "" || s.EodBrief != ""
}

// ProactiveConfig controls Phase 3 off-pane sensors in `~/.config/gtmux/config.json`
// under `"hqProactive"`. Local read-only Git hygiene defaults on; PR/CI probing is
// strictly opt-in (`prWatch: true`) so default operation makes zero network calls.
type ProactiveConfig struct {
	GitWatch           *bool `json:"gitWatch,omitempty"`
	GitIntervalMinutes int   `json:"gitIntervalMinutes,omitempty"`
	GitUnpushedHours   int   `json:"gitUnpushedHours,omitempty"`
	PRWatch            bool  `json:"prWatch,omitempty"`
	PRIntervalMinutes  int   `json:"prIntervalMinutes,omitempty"`
}

// GitWatchEnabled reports whether offline local Git hygiene probing is active (default true).
func (p ProactiveConfig) GitWatchEnabled() bool {
	if p.GitWatch == nil {
		return true
	}
	return *p.GitWatch
}

// GitIntervalSec returns the Git hygiene cadence in seconds (default 20m).
func (p ProactiveConfig) GitIntervalSec() int64 {
	if p.GitIntervalMinutes <= 0 {
		return 20 * 60
	}
	return int64(p.GitIntervalMinutes) * 60
}

// GitUnpushedSec returns the stale unpushed-commit age threshold in seconds (default 24h).
func (p ProactiveConfig) GitUnpushedSec() int64 {
	if p.GitUnpushedHours <= 0 {
		return 24 * 3600
	}
	return int64(p.GitUnpushedHours) * 3600
}

// PRIntervalSec returns the opt-in PR/CI probe cadence in seconds (default 15m).
func (p ProactiveConfig) PRIntervalSec() int64 {
	if p.PRIntervalMinutes <= 0 {
		return 15 * 60
	}
	return int64(p.PRIntervalMinutes) * 60
}

type surfaceConfig struct {
	SurfaceTier *string         `json:"surfaceTier"`
	Quiet       *bool           `json:"quiet"`
	HQSchedule  ScheduleConfig  `json:"hqSchedule"`
	HQProactive ProactiveConfig `json:"hqProactive"`
}

// LoadProactive returns the configured `hqProactive` block from config.json.
func LoadProactive() ProactiveConfig {
	return loadSurfaceConfig().HQProactive
}

func loadSurfaceConfig() surfaceConfig {
	var c surfaceConfig
	_ = usercfg.Load(&c)
	return c
}

// LoadSchedule returns the configured hqSchedule (zero value when unconfigured).
func LoadSchedule() ScheduleConfig {
	return loadSurfaceConfig().HQSchedule
}

// ParseClockMinute parses a strict 24-hour "HH:MM" ASCII clock time into minutes
// since midnight [0, 1439]. Returns (-1, false) for invalid, signed, or empty input.
func ParseClockMinute(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if len(s) != 5 || s[2] != ':' {
		return -1, false
	}
	for _, idx := range []int{0, 1, 3, 4} {
		if s[idx] < '0' || s[idx] > '9' {
			return -1, false
		}
	}
	h := int(s[0]-'0')*10 + int(s[1]-'0')
	m := int(s[3]-'0')*10 + int(s[4]-'0')
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return -1, false
	}
	return h*60 + m, true
}

// InQuietHours reports whether now (evaluated in now's location) falls inside the
// configured quiet window (including overnight windows where QuietStart > QuietEnd)
// or enabled weekend quiet.
func InQuietHours(s ScheduleConfig, now time.Time) bool {
	if s.WeekendQuiet {
		if wd := now.Weekday(); wd == time.Saturday || wd == time.Sunday {
			return true
		}
	}
	startMin, okStart := ParseClockMinute(s.QuietStart)
	endMin, okEnd := ParseClockMinute(s.QuietEnd)
	if !okStart || !okEnd || startMin == endMin {
		return false
	}
	cur := now.Hour()*60 + now.Minute()
	if startMin < endMin {
		return cur >= startMin && cur < endMin
	}
	// Overnight window (e.g. 23:00 -> 08:30).
	return cur >= startMin || cur < endMin
}

// validTier reports whether a value names a known surfacing tier.
func validTier(v string) bool {
	switch v {
	case SurfaceCritical, SurfaceNormal, SurfaceQuiet:
		return true
	}
	return false
}

// ResolveThreshold returns the MINIMUM surfacing tier to show the user right now.
func ResolveThreshold() string {
	return ResolveThresholdAt(time.Now())
}

// ResolveThresholdAt returns the MINIMUM surfacing tier at `now`, resolved in order:
// env GTMUX_SURFACE_TIER → env GTMUX_QUIET → config `quiet:true` → active `hqSchedule`
// quiet hours (critical-only) → config `surfaceTier` → DefaultThreshold (normal).
func ResolveThresholdAt(now time.Time) string {
	if v := strings.TrimSpace(strings.ToLower(os.Getenv("GTMUX_SURFACE_TIER"))); validTier(v) {
		return v
	}
	if truthy(os.Getenv("GTMUX_QUIET")) {
		return SurfaceCritical
	}
	c := loadSurfaceConfig()
	if c.Quiet != nil && *c.Quiet {
		return SurfaceCritical
	}
	if InQuietHours(c.HQSchedule, now) {
		return SurfaceCritical
	}
	if c.SurfaceTier != nil {
		if v := strings.TrimSpace(strings.ToLower(*c.SurfaceTier)); validTier(v) {
			return v
		}
	}
	return DefaultThreshold
}

// QuietOn reports whether the resolved threshold is critical-only (quiet mode).
func QuietOn() bool { return ResolveThreshold() == SurfaceCritical }

func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "on", "yes":
		return true
	}
	return false
}
