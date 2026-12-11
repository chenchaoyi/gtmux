package advice

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/state"
)

// DefaultAdviceTTLSec is the default staleness window (7 days) after which an
// open standalone advice expires automatically to moot.
const DefaultAdviceTTLSec int64 = 7 * 86400

// User calibration override modes.
const (
	OverrideAuto   = ""       // automatic SilentEvo dual-window calibration (default)
	OverrideNormal = "normal" // force category active (clears auto-throttle)
	OverrideQuiet  = "quiet"  // force category suppressed/quiet
)

// EffectiveMode values surfaced across CLI and GUI calibration panels.
const (
	EffectiveModeNormal    = "normal"
	EffectiveModeThrottled = "throttled"
	EffectiveModeQuiet     = "quiet"
	EffectiveModeL3Ready   = "l3_ready"
)

// CanonicalProactiveCategories lists the built-in proactive categories that
// always appear in CalibrationSnapshot so users can tune any category even
// before enough samples accumulate.
var CanonicalProactiveCategories = []string{
	"neglect",
	"momentum",
	"hygiene",
	"autonomy_upgrade",
}

// CategoryOverride stores one user-selected proactivity override for a category.
type CategoryOverride struct {
	About     string `json:"about"`
	Mode      string `json:"mode"` // normal | quiet
	UpdatedAt int64  `json:"updated_at"`
	Reason    string `json:"reason,omitempty"`
}

// CalibrationSnapshot is the unified read projection returned by
// `GET /api/hq/calibration` and `gtmux hq calibration status --json`.
type CalibrationSnapshot struct {
	WindowDays     int                         `json:"window_days"`
	Tally          Tally                       `json:"tally"`
	Categories     []AboutStats                `json:"categories"`
	RecentFeedback []Advice                    `json:"recent_feedback"`
	Overrides      map[string]CategoryOverride `json:"overrides,omitempty"`
	ExpiredStale   int                         `json:"expired_stale,omitempty"`
}

// OverridesPath returns the private JSON file storing user calibration overrides
// beside advice.jsonl inside HQ's home directory.
func OverridesPath() string { return filepath.Join(Dir(), "calibration-overrides.json") }

// NormalizeOverrideMode canonicalizes a user override mode string.
// Accepts "", "auto", "default" (all clear override), "normal"/"active", or "quiet"/"mute".
func NormalizeOverrideMode(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto", "default":
		return OverrideAuto, true
	case OverrideNormal, "active":
		return OverrideNormal, true
	case OverrideQuiet, "mute", "muted":
		return OverrideQuiet, true
	default:
		return "", false
	}
}

type overridesFile struct {
	V         int                         `json:"v"`
	Overrides map[string]CategoryOverride `json:"overrides"`
}

// LoadOverrides reads the user calibration overrides map. Missing file returns
// an empty map and nil error.
func LoadOverrides() (map[string]CategoryOverride, error) {
	b, err := os.ReadFile(OverridesPath())
	if errors.Is(err, os.ErrNotExist) {
		return map[string]CategoryOverride{}, nil
	}
	if err != nil {
		return nil, err
	}
	var f overridesFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("calibration overrides: %w", err)
	}
	out := make(map[string]CategoryOverride, len(f.Overrides))
	for k, ov := range f.Overrides {
		key := strings.ToLower(strings.TrimSpace(k))
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(ov.About))
		}
		mode, ok := NormalizeOverrideMode(ov.Mode)
		if key == "" || !ok || mode == OverrideAuto {
			continue
		}
		ov.About = key
		ov.Mode = mode
		out[key] = ov
	}
	return out, nil
}

// SetOverride persists or clears a per-category user calibration override.
// Setting mode to "", "auto", or "default" removes the override.
func SetOverride(about, mode, reason string, now int64) (map[string]CategoryOverride, error) {
	key := strings.ToLower(strings.TrimSpace(about))
	if key == "" {
		return nil, fmt.Errorf("%w: category (about) is required", ErrInvalidInput)
	}
	if len(key) > aboutMax {
		return nil, fmt.Errorf("%w: about exceeds %d bytes", ErrInvalidInput, aboutMax)
	}
	normMode, ok := NormalizeOverrideMode(mode)
	if !ok {
		return nil, fmt.Errorf("%w: unknown override mode %q (want auto, normal, or quiet)", ErrInvalidInput, mode)
	}
	reason = strings.TrimSpace(reason)
	if len(reason) > wordsMax {
		return nil, fmt.Errorf("%w: reason exceeds %d bytes", ErrInvalidInput, wordsMax)
	}
	if now <= 0 {
		now = Now()
	}

	var result map[string]CategoryOverride
	err := withAdviceLock(func() error {
		cur, err := LoadOverrides()
		if err != nil {
			return fmt.Errorf("advice: cannot update overrides because %s is corrupt: %w", OverridesPath(), err)
		}
		if normMode == OverrideAuto {
			delete(cur, key)
		} else {
			cur[key] = CategoryOverride{
				About:     key,
				Mode:      normMode,
				UpdatedAt: now,
				Reason:    reason,
			}
		}
		payload, err := json.MarshalIndent(overridesFile{V: schemaV, Overrides: cur}, "", "  ")
		if err != nil {
			return err
		}
		payload = append(payload, '\n')
		if err := state.WritePrivateFile(OverridesPath(), payload); err != nil {
			return err
		}
		result = cur
		return nil
	})
	return result, err
}

// ExpireStale marks open advices older than ttlSec (default DefaultAdviceTTLSec)
// as Moot with an auto-expiry note. Re-running is idempotent.
func ExpireStale(now, ttlSec int64) (int, error) {
	if now <= 0 {
		now = Now()
	}
	if ttlSec <= 0 {
		ttlSec = DefaultAdviceTTLSec
	}
	cutoff := now - ttlSec
	days := ttlSec / 86400
	if days < 1 {
		days = 1
	}
	words := fmt.Sprintf("auto-expired after %dd", days)

	if _, err := os.Stat(Path()); errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	expired := 0
	err := withAdviceLock(func() error {
		live, err := List()
		if err != nil {
			return err
		}
		for _, a := range live {
			if a.Open() && a.At <= cutoff {
				if err := appendRecord(record{
					V:       schemaV,
					Op:      opMark,
					ID:      a.ID,
					At:      now,
					Outcome: Moot,
					Words:   words,
				}); err != nil {
					return err
				}
				expired++
			}
		}
		return nil
	})
	return expired, err
}

// ApplyOverrides overlays user calibration overrides onto computed AboutStats
// and sets EffectiveMode on every entry. Overridden categories with zero recent
// samples are appended so callers always observe the override.
func ApplyOverrides(stats []AboutStats, overrides map[string]CategoryOverride) []AboutStats {
	out := make([]AboutStats, len(stats))
	seen := make(map[string]int, len(stats))
	for i, st := range stats {
		key := strings.ToLower(strings.TrimSpace(st.About))
		if key == "" {
			key = "general"
		}
		st.About = key
		st.EffectiveMode = computeEffectiveMode(st)
		out[i] = st
		seen[key] = i
	}
	for key, ov := range overrides {
		k := strings.ToLower(strings.TrimSpace(key))
		mode, ok := NormalizeOverrideMode(ov.Mode)
		if k == "" || !ok || mode == OverrideAuto {
			continue
		}
		idx, exists := seen[k]
		if !exists {
			out = append(out, AboutStats{About: k, HoldState: HoldStateHold, HoldReason: "user-override"})
			idx = len(out) - 1
			seen[k] = idx
		}
		st := &out[idx]
		st.UserOverride = mode
		st.UserOverrideReason = ov.Reason
		switch mode {
		case OverrideQuiet:
			st.ShouldThrottle = true
			st.EligibleForL3 = false
			st.ThrottleRecovered = false
			st.HoldState = HoldStateHold
			st.HoldReason = "user-override"
			st.EffectiveMode = EffectiveModeQuiet
		case OverrideNormal:
			st.ShouldThrottle = false
			st.EligibleForL3 = false
			st.ThrottleRecovered = false
			st.HoldState = HoldStateHold
			st.HoldReason = "user-override"
			st.EffectiveMode = EffectiveModeNormal
		}
	}
	sortAboutStats(out)
	return out
}

func computeEffectiveMode(st AboutStats) string {
	switch st.UserOverride {
	case OverrideQuiet:
		return EffectiveModeQuiet
	case OverrideNormal:
		return EffectiveModeNormal
	}
	if st.ShouldThrottle {
		return EffectiveModeThrottled
	}
	if st.EligibleForL3 {
		return EffectiveModeL3Ready
	}
	return EffectiveModeNormal
}

func sortAboutStats(out []AboutStats) {
	sort.Slice(out, func(i, j int) bool {
		if out[i].ShouldThrottle != out[j].ShouldThrottle {
			return out[i].ShouldThrottle
		}
		if out[i].ThrottleRecovered != out[j].ThrottleRecovered {
			return out[i].ThrottleRecovered
		}
		if out[i].EligibleForL3 != out[j].EligibleForL3 {
			return out[i].EligibleForL3
		}
		if out[i].Given != out[j].Given {
			return out[i].Given > out[j].Given
		}
		return out[i].About < out[j].About
	})
}

// BuildCalibrationSnapshot computes the full user-facing calibration view
// (30-day default window), ensuring canonical proactive categories always appear
// alongside any observed or overridden categories, plus up to 20 recent feedback
// items (declined, omission, or items carrying user words).
func BuildCalibrationSnapshot(now, windowSec int64) (CalibrationSnapshot, error) {
	if now <= 0 {
		now = Now()
	}
	if windowSec <= 0 {
		windowSec = 30 * 86400
	}
	windowDays := int(windowSec / 86400)
	if windowDays < 1 {
		windowDays = 1
	}

	live, err := List()
	if err != nil {
		return CalibrationSnapshot{}, err
	}
	overrides, err := LoadOverrides()
	if err != nil {
		overrides = map[string]CategoryOverride{}
	}

	since := now - windowSec
	if since < 0 {
		since = 0
	}
	tally := Count(live, since)
	stats := StatsByAboutAt(live, now, since)
	stats = ApplyOverrides(stats, overrides)

	// Ensure canonical proactive categories always appear so users can view and
	// tune them even before 5 samples accumulate.
	present := make(map[string]bool, len(stats))
	for _, st := range stats {
		present[st.About] = true
	}
	for _, cat := range CanonicalProactiveCategories {
		if !present[cat] {
			st := AboutStats{
				About:         cat,
				HoldState:     HoldStateHold,
				HoldReason:    "insufficient-samples",
				EffectiveMode: EffectiveModeNormal,
			}
			stats = append(stats, st)
			present[cat] = true
		}
	}
	sortAboutStats(stats)

	// Collect recent feedback (omissions, declined, or user-annotated taken items).
	var feedback []Advice
	for _, a := range live {
		if a.Outcome == Omission || a.Outcome == Declined || (a.Outcome == Taken && strings.TrimSpace(a.Words) != "") {
			feedback = append(feedback, a)
		}
	}
	sort.Slice(feedback, func(i, j int) bool {
		ti := feedback[i].MarkAt
		if ti == 0 {
			ti = feedback[i].At
		}
		tj := feedback[j].MarkAt
		if tj == 0 {
			tj = feedback[j].At
		}
		if ti != tj {
			return ti > tj
		}
		return feedback[i].ID > feedback[j].ID
	})
	if len(feedback) > 20 {
		feedback = feedback[:20]
	}
	if feedback == nil {
		feedback = []Advice{}
	}
	if stats == nil {
		stats = []AboutStats{}
	}

	return CalibrationSnapshot{
		WindowDays:     windowDays,
		Tally:          tally,
		Categories:     stats,
		RecentFeedback: feedback,
		Overrides:      overrides,
	}, nil
}
