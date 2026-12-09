package hqnudge

import (
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"time"

	"github.com/chenchaoyi/gtmux/internal/ansi"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/prompt"
	"github.com/chenchaoyi/gtmux/internal/state"
)

const (
	surveyDismissCooldownSec = 30
	surveyDismissWindowSec   = 5 * 60
	surveyDismissMaxInWindow = 3
)

type surveyDismissEntry struct {
	LastAttemptAt    int64 `json:"last_attempt_at"`
	WindowStart      int64 `json:"window_start"`
	AttemptsInWindow int   `json:"attempts_in_window"`
}

func surveyDismissStatePath() string {
	return state.WorkflowPath("hqwake", "hq-survey-dismiss.json")
}

// DismissFeedbackSurvey checks whether an optional CLI feedback survey with a
// verified Skip/Dismiss option is currently blocking the HQ pane and, if so,
// safely dismisses it under the shared HQ input lease. Returns true only when
// the survey was dismissed and the composer is subsequently confirmed empty.
func DismissFeedbackSurvey(pane string) bool {
	if pane == "" {
		return false
	}
	dismissed := false
	withHQInput(func() {
		dismissed = dismissFeedbackSurvey(prod, pane)
	})
	return dismissed
}

func dismissFeedbackSurvey(x io, pane string) bool {
	if pane == "" || !agentUp(x, pane) || wakeBusy(x, pane) {
		return false
	}
	if x.inMode != nil && x.inMode(pane) {
		return false
	}
	capture := legacyCaptureColor(x)
	if capture == nil {
		return false
	}
	s1 := ansi.StripDroppingFaint(capture(pane))
	if prompt.ActionableWaitingOptions(s1) != nil {
		return false
	}
	opt1, ok1 := prompt.FeedbackSurveyDismissOption(s1)
	if !ok1 {
		return false
	}
	if x.sleep != nil {
		x.sleep()
	}
	if !agentUp(x, pane) || wakeBusy(x, pane) || (x.inMode != nil && x.inMode(pane)) {
		return false
	}
	s2 := ansi.StripDroppingFaint(capture(pane))
	if prompt.ActionableWaitingOptions(s2) != nil {
		return false
	}
	opt2, ok2 := prompt.FeedbackSurveyDismissOption(s2)
	if !ok2 || opt2.N != opt1.N {
		return false
	}
	now := surveyNowSec(x)
	if !claimSurveyDismissBudget(pane, now) {
		return false
	}
	key := strconv.Itoa(opt2.N)
	if err := sendSurveyKey(x, pane, key); err != nil {
		return false
	}
	if x.sleep != nil {
		x.sleep()
	}
	// Some CLIs (e.g. Antigravity Ink TUI) dismiss immediately on the single
	// keypress "0"; others require Enter after selecting the option. Re-capture
	// and press Enter ONLY when the same survey is still visible on screen.
	s3 := ansi.StripDroppingFaint(capture(pane))
	if prompt.IsFeedbackSurvey(s3) && prompt.ActionableWaitingOptions(s3) == nil &&
		!wakeBusy(x, pane) && (x.inMode == nil || !x.inMode(pane)) {
		if opt3, ok3 := prompt.FeedbackSurveyDismissOption(s3); ok3 && opt3.N == opt2.N && x.enter != nil {
			if err := x.enter(pane); err != nil {
				return false
			}
			if x.sleep != nil {
				x.sleep()
			}
		}
	}
	if !boxEmpty(x, pane) {
		return false
	}
	events.AuditHQSurveyDismissed(pane, opt2.N, opt2.Label, surveyNowSec(x))
	return true
}

func sendSurveyKey(x io, pane, key string) error {
	if x.sendKey != nil {
		return x.sendKey(pane, key)
	}
	if x.paste != nil {
		return x.paste(pane, key)
	}
	return errors.New("no survey key writer configured")
}

func surveyNowSec(x io) int64 {
	if x.nowNano != nil {
		return x.nowNano() / int64(time.Second)
	}
	return time.Now().Unix()
}

func claimSurveyDismissBudget(pane string, now int64) bool {
	path := surveyDismissStatePath()
	entries := readSurveyDismissState(path)
	cur := entries[pane]
	if cur.LastAttemptAt > 0 && now >= cur.LastAttemptAt && now-cur.LastAttemptAt < surveyDismissCooldownSec {
		return false
	}
	if cur.WindowStart > 0 && now >= cur.WindowStart && now-cur.WindowStart < surveyDismissWindowSec {
		if cur.AttemptsInWindow >= surveyDismissMaxInWindow {
			return false
		}
		cur.AttemptsInWindow++
	} else {
		cur.WindowStart = now
		cur.AttemptsInWindow = 1
	}
	cur.LastAttemptAt = now
	entries[pane] = cur
	if err := writeSurveyDismissState(path, entries); err != nil {
		diag.ReportStoreFailure("hq-survey-dismiss", err)
		return false
	}
	return true
}

func readSurveyDismissState(path string) map[string]surveyDismissEntry {
	out := make(map[string]surveyDismissEntry)
	b, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	_ = json.Unmarshal(b, &out)
	if out == nil {
		out = make(map[string]surveyDismissEntry)
	}
	return out
}

func writeSurveyDismissState(path string, entries map[string]surveyDismissEntry) error {
	b, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	return state.WritePrivateFile(path, b)
}
