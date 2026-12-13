package hook

import (
	"time"

	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

var (
	reviewFlagAttended = tmux.Attended
	reviewFlagIsHQ     = func(pane string) bool {
		_, self := hqpane.FindOther(pane)
		return self
	}
	reviewFlagNow = time.Now
)

// applyReviewFlagForHook updates the human-side review flag on turn lifecycle
// boundaries without emitting any HQ wake events or push notifications.
func applyReviewFlagForHook(event, pane string, activePresent bool, turnStartTime time.Time) {
	if !state.IsPaneID(pane) {
		return
	}
	switch event {
	case "Stop":
		if !activePresent || turnStartTime.IsZero() {
			return
		}
		now := reviewFlagNow()
		workedSec := now.Sub(turnStartTime).Seconds()
		_, _ = radar.RecordTurnCompletion(pane, reviewFlagIsHQ(pane), reviewFlagAttended(pane), workedSec, now)
	case "UserPromptSubmit", "TurnStarted":
		_, _ = radar.AutoClearReviewFlag(pane)
	}
}
