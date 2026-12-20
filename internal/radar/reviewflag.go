package radar

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

const (
	// ReviewSourceAuto marks an unattended non-supervisor turn completion.
	ReviewSourceAuto = "auto"
	// ReviewSourceManual marks a user-pinned review flag that persists across focus/view.
	ReviewSourceManual = "manual"
	// ReviewAutoMinWorkedSec filters transient blips from automatic unread marking.
	ReviewAutoMinWorkedSec = 3.0
)

// ReviewFlag is the per-pane human review/unread state stored under review-flags/<pane>.
type ReviewFlag struct {
	Source   string `json:"source"`
	MarkedAt int64  `json:"marked_at"`
}

// ReadReviewFlag returns the persisted review flag for one pane, if present and valid.
func ReadReviewFlag(pane string) (ReviewFlag, bool) {
	if !state.IsPaneID(pane) {
		return ReviewFlag{}, false
	}
	return readReviewFlagFile(state.ReviewFlagPath(pane))
}

func readReviewFlagFile(path string) (ReviewFlag, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return ReviewFlag{}, false
	}
	var f ReviewFlag
	if err := json.Unmarshal(b, &f); err != nil {
		return ReviewFlag{}, false
	}
	if f.Source != ReviewSourceAuto && f.Source != ReviewSourceManual {
		return ReviewFlag{}, false
	}
	return f, true
}

// ReadReviewFlags loads all persisted per-pane review flags. When livePanes is
// non-empty, flag files belonging to panes absent from livePanes are pruned.
func ReadReviewFlags(livePanes map[string]bool) map[string]ReviewFlag {
	dir := state.ReviewFlagsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	prune := len(livePanes) > 0
	out := make(map[string]ReviewFlag, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		pane := e.Name()
		if !state.IsPaneID(pane) {
			continue
		}
		path := filepath.Join(dir, pane)
		if prune && !livePanes[pane] {
			_ = os.Remove(path)
			continue
		}
		if f, ok := readReviewFlagFile(path); ok {
			out[pane] = f
		}
	}
	return out
}

// MarkReviewFlag persists a review flag for pane. Setting "auto" never downgrades
// an existing "manual" flag.
func MarkReviewFlag(pane, source string, now time.Time) error {
	if !state.IsPaneID(pane) {
		return fmt.Errorf("invalid pane ID: %q", pane)
	}
	if source != ReviewSourceAuto && source != ReviewSourceManual {
		return fmt.Errorf("invalid review flag source: %q", source)
	}
	if source == ReviewSourceAuto {
		if existing, ok := ReadReviewFlag(pane); ok && existing.Source == ReviewSourceManual {
			return nil
		}
	}
	if now.IsZero() {
		now = time.Now()
	}
	payload, err := json.Marshal(ReviewFlag{
		Source:   source,
		MarkedAt: now.Unix(),
	})
	if err != nil {
		return err
	}
	if err := state.WritePrivateFile(state.ReviewFlagPath(pane), payload); err != nil {
		return err
	}
	InvalidateAgentsSnapshot()
	return nil
}

// ClearReviewFlag removes any review flag ("auto" or "manual") for pane.
func ClearReviewFlag(pane string) error {
	if !state.IsPaneID(pane) {
		return fmt.Errorf("invalid pane ID: %q", pane)
	}
	err := os.Remove(state.ReviewFlagPath(pane))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	InvalidateAgentsSnapshot()
	return nil
}

// AutoClearReviewFlag clears a review flag only when its source is "auto".
// Existing "manual" flags are preserved untouched.
func AutoClearReviewFlag(pane string) (bool, error) {
	if !state.IsPaneID(pane) {
		return false, fmt.Errorf("invalid pane ID: %q", pane)
	}
	existing, ok := ReadReviewFlag(pane)
	if !ok || existing.Source != ReviewSourceAuto {
		return false, nil
	}
	err := os.Remove(state.ReviewFlagPath(pane))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	InvalidateAgentsSnapshot()
	return true, nil
}

// ClearAllReviewFlags removes every persisted pane review flag on this host.
func ClearAllReviewFlags() error {
	dir := state.ReviewFlagsDir()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var firstErr error
	removed := false
	for _, e := range entries {
		if e.IsDir() || !state.IsPaneID(e.Name()) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			if !errors.Is(err, os.ErrNotExist) && firstErr == nil {
				firstErr = err
			}
			continue
		}
		removed = true
	}
	if removed {
		InvalidateAgentsSnapshot()
	}
	return firstErr
}

// RecordTurnCompletion automatically marks an unattended non-supervisor pane as
// needing review when a completed turn ran for at least ReviewAutoMinWorkedSec.
// Existing manual flags are never downgraded.
func RecordTurnCompletion(pane string, isSupervisor, attended bool, workedSec float64, now time.Time) (bool, error) {
	if !state.IsPaneID(pane) {
		return false, fmt.Errorf("invalid pane ID: %q", pane)
	}
	if isSupervisor || attended || workedSec < ReviewAutoMinWorkedSec {
		return false, nil
	}
	if existing, ok := ReadReviewFlag(pane); ok && existing.Source == ReviewSourceManual {
		return false, nil
	}
	if err := MarkReviewFlag(pane, ReviewSourceAuto, now); err != nil {
		return false, err
	}
	return true, nil
}

// ApplyReviewFlags overlays persisted review flags onto panes. When livePanes
// is non-empty, stale flags for dead panes are pruned while reading.
func ApplyReviewFlags(panes []Pane, livePanes map[string]bool) {
	flags := ReadReviewFlags(livePanes)
	if len(flags) == 0 {
		return
	}
	for i := range panes {
		if f, ok := flags[panes[i].PaneID]; ok {
			panes[i].NeedsReview = true
			panes[i].ReviewSource = f.Source
			panes[i].ReviewAt = f.MarkedAt
		}
	}
}
