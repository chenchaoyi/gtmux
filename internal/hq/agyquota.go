package hq

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/ansi"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/limits"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

// Match the complete bottom sheet, including its separate blank composer.
// Never interpret a generic Escape hint, a choice label or older output alone.
var (
	quotaReset = regexp.MustCompile("^Wait until quota resets ([1-9]|1[0-2]):[0-5][0-9] (AM|PM)$")
	quotaModel = regexp.MustCompile("^auto · (Gemini (Carbon|Neon)) · (low|medium|high)$")
	quotaRule  = regexp.MustCompile("^─{10,}$")
	quotaBusy  = regexp.MustCompile(`(?i)esc (to )?(cancel|interrupt)|queued messages|alt\+m|running in background|run this command[?]|allow once|permission required`)
)

func quotaLines(frame string) []string {
	var lines []string
	for _, line := range strings.Split(ansi.Strip(frame), "\n") {
		if s := strings.Join(strings.Fields(line), " "); s != "" {
			lines = append(lines, s)
		}
	}
	return lines
}

func quotaSheet(frame string) string {
	lines := quotaLines(frame)
	if len(lines) < 14 || quotaBusy.MatchString(ansi.Strip(frame)) || strings.Count(ansi.Strip(frame), "esc close") != 1 {
		return ""
	}
	l := lines[len(lines)-14:]
	if !quotaRule.MatchString(l[0]) || l[1] != ">" || l[2] != l[0] ||
		l[3] != "Antigravity CLI quota limit reached" || l[4] != "Quota limit reached (Google AI Ultra)" ||
		l[5] != "You are subscribed to the best Google AI plan." ||
		l[6] != "> Add AI credits" || l[7] != "Purchase top-up credits in your browser" ||
		l[8] != "Switch model" || l[9] != "Continue with another available model (/model)" ||
		l[10] != "Not now" || !quotaReset.MatchString(l[11]) ||
		l[12] != "Keyboard: ↑/↓ navigate enter select esc close" {
		return ""
	}
	if m := quotaModel.FindStringSubmatch(l[13]); m != nil {
		return m[1]
	}
	return ""
}

func quotaRecovered(wins []limits.Window, after, now int64) int64 {
	var seen int64
	kinds := map[string]bool{}
	for _, w := range wins {
		if w.Agent != "agy" || w.Model != "" && w.Model != "Gemini" {
			continue
		}
		if w.Model != "Gemini" || w.Kind != limits.KindSessionModel && w.Kind != limits.KindWeekModel ||
			kinds[w.Kind] || w.Stale || w.ObservedAt <= after || w.ObservedAt > now || seen != 0 && seen != w.ObservedAt ||
			w.ResetUnix != 0 && w.ResetUnix <= now || w.PctUsed < 0 || w.PctUsed >= 100 {
			return 0
		}
		kinds[w.Kind] = true
		seen = w.ObservedAt
	}
	if len(kinds) != 2 {
		return 0
	}
	return seen
}

func quotaError(summary string) bool {
	return strings.HasPrefix(summary, "generating and executing: transport error (ResourceExhausted, HTTP 429): Individual quota reached")
}

func quotaIdle(p radar.Pane) bool {
	return state.IsPaneID(p.PaneID) && p.Agent == "Antigravity" && p.Role() == "" &&
		p.Status == "idle" && !p.Activity && !p.Bg &&
		p.BgCount == 0 && len(p.BgItems) == 0 && len(p.QueuedPrompts) == 0 && p.Errored && quotaError(p.ErrorText)
}

// An execution association establishes follow scope only. HQ still has to
// reconcile the actual instruction and affirm unfinished work on this plan.
func quotaScope(db hqworkspace.Database, sid string, failed int64) string {
	var scope string
	for _, m := range db.Matters {
		for _, a := range m.Participants {
			if a.Role != "execution" || a.RemovedAt != 0 || a.Until != 0 || a.Conversation.Agent != "agy" || a.Conversation.SessionID != sid {
				continue
			}
			if scope != "" || a.Conversation.HomeID != "" || a.From > failed || a.From <= 0 ||
				m.State != "open" || m.UserInput != nil || m.MergedInto != "" || hqworkspace.IsHeld(m) ||
				m.Responsibility != nil && m.Responsibility.ReviewRequired {
				return ""
			}
			// A replacement can take over before the original association
			// is retired. Its later removal does not rearm the old failure.
			if x := m.Responsibility; x != nil && x.Intent != nil && !a.Conversation.Same(x.Intent.Target) {
				return ""
			}
			for _, other := range m.Participants {
				if other.Role == "execution" && other.From >= failed && !a.Conversation.Same(other.Conversation) {
					return ""
				}
			}
			for _, msg := range db.Messages {
				if msg.MatterID != m.ID || msg.At < failed {
					continue
				}
				if msg.Speaker == "user" || msg.Target.SessionID != "" && !a.Conversation.Same(msg.Target) {
					return ""
				}
			}
			scope = fmt.Sprintf("%s/%d/%s", m.ID, m.Revision, a.ID)
		}
	}
	return scope
}

func quotaFailure(rows []events.Record, pane, sid string, seq int64) (events.Record, bool) {
	var failure events.Record
	for _, r := range rows {
		if r.Pane != pane && r.AgentSession != sid {
			continue
		}
		if r.Seq == seq && r.Pane == pane && r.AgentSession == sid && (r.Agent == "Antigravity" || r.Agent == "agy") && r.Event == "StopFailure" && r.Ts > 0 && quotaError(r.Summary) {
			failure = r
		} else if r.Seq > seq && (!events.IsControl(r) || r.Event == events.AuditEventSend || r.Origin == "instruction") {
			return events.Record{}, false
		}
	}
	return failure, failure.Seq > 0
}

const quotaContinue = "Resume the interrupted task within the original scope."

// The bounded tail anchors a plan to an actual step. A replayed prompt hook
// or an echoed line in scrollback is never sufficient to settle a send.
type quotaStep struct {
	Index   *int64 `json:"step_index"`
	Source  string `json:"source"`
	Type    string `json:"type"`
	Status  string `json:"status"`
	At      string `json:"created_at"`
	Content string `json:"content"`
}

func quotaTail(sid string) ([]quotaStep, error) {
	f, err := os.Open(transcript.LogPath("agy", sid))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	start := max(int64(0), info.Size()-(256<<10))
	buf := make([]byte, info.Size()-start)
	if _, err = f.ReadAt(buf, start); err != nil {
		return nil, err
	}
	lines := strings.Split(string(buf), "\n")
	if start > 0 {
		lines = lines[1:]
	}
	var steps []quotaStep
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var s quotaStep
		if json.Unmarshal([]byte(line), &s) != nil || s.Index == nil || *s.Index < 0 || len(steps) > 0 && *s.Index <= *steps[len(steps)-1].Index {
			return nil, fmt.Errorf("invalid-step")
		}
		steps = append(steps, s)
	}
	if len(steps) == 0 {
		return nil, fmt.Errorf("empty-tail")
	}
	return steps, nil
}

// Hook replay can assign another failure sequence to the same interrupted
// work. Advance the attempt boundary only on a real instruction or successful
// model step. Our own continuation cannot replenish its retry budget.
func quotaBoundary(steps []quotaStep) (int64, bool) {
	for i := len(steps) - 1; i >= 0; i-- {
		s := steps[i]
		if s.Type == "PLANNER_RESPONSE" && s.Source == "MODEL" && s.Status == "DONE" {
			return *s.Index, true
		}
		if s.Type == "USER_INPUT" && s.Source == "USER_EXPLICIT" {
			text := transcript.CleanAgyUserContent(s.Content)
			return *s.Index, text != "" && text != quotaContinue
		}
	}
	return 0, false
}

func quotaStarted(steps []quotaStep, anchor, submitted int64) bool {
	_, worked := quotaProgress(steps, anchor, submitted)
	return worked
}

func quotaProgress(steps []quotaStep, anchor, submitted int64) (received, worked bool) {
	for _, s := range steps {
		if *s.Index <= anchor {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, s.At)
		if err != nil || at.Unix() < submitted || s.Type == "ERROR_MESSAGE" || s.Status == "ERROR" {
			return false, false
		}
		switch s.Type {
		case "USER_INPUT":
			if received || s.Source != "USER_EXPLICIT" || transcript.CleanAgyUserContent(s.Content) != quotaContinue {
				return false, false
			}
			received = true
		case "PLANNER_RESPONSE":
			if !received || s.Source != "MODEL" {
				return false, false
			}
			worked = worked || s.Status == "DONE"
		}
	}
	return received, worked
}

func quotaHash(v any) string {
	b, _ := json.Marshal(v)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func quotaPath(sid string, seq int64, kind string) string {
	return state.StorePath("dispatch", "agy-quota", quotaHash([]any{sid, seq})+"."+kind)
}

func quotaUnclaimed(path string) bool {
	_, err := os.Lstat(path)
	return os.IsNotExist(err)
}

func quotaClaim(path string) error {
	if err := state.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := state.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = f.Sync(); err != nil {
		return err
	}
	return state.SyncPrivateDirectory(filepath.Dir(path))
}

// The ordinary send interlock still applies even though the episode claim
// additionally protects against restarts, concurrent supervisors and retries.
func quotaDuplicate(pane string, now int64) bool {
	h, at := dispatch.RecentSend(pane)
	return h == dispatch.PayloadHash(pane, quotaContinue) && at > 0 && now-at < dispatch.LoadTuning().ResendWindow
}
