package hq

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strconv"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/dispatchbridge"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/state"
)

const (
	// selfHealRecentErrorSec counts a recent HQ crash as unfinished work even if
	// unread events were already acked right before the aborted turn.
	selfHealRecentErrorSec = 30 * 60
	// selfHealRotateCooldownSec caps automatic self-heal rotations to at most
	// once every 15 minutes so a persistent upstream outage cannot loop resets.
	selfHealRotateCooldownSec = 15 * 60
)

type selfHealState struct {
	PaneID            string `json:"pane_id,omitempty"`
	SessionID         string `json:"session_id,omitempty"`
	LastEpisodeKey    string `json:"last_episode_key,omitempty"`
	EpisodeActed      bool   `json:"episode_acted,omitempty"`
	ConsecutiveErrors int    `json:"consecutive_errors,omitempty"`
	LastRetryAt       int64  `json:"last_retry_at,omitempty"`
	LastRotateAt      int64  `json:"last_rotate_at,omitempty"`
}

type selfHealAction int

const (
	selfHealNone   selfHealAction = iota // no action
	selfHealRetry                        // Layer 2: enqueue one bounded recovery wake
	selfHealRotate                       // Layer 3: trigger guarded HQ session rotation
)

type selfHealInput struct {
	Now             int64
	PaneID          string
	Agent           string
	SessionID       string
	Status          string
	Errored         bool
	ErrorText       string
	Since           int64
	InMode          bool
	ActiveMarker    bool
	WaitingMarker   bool
	RotationPending bool
	BoxEmpty        bool
	CanRotate       bool
	HasWork         bool
}

var (
	selfHealFindPane         = hqpane.Find
	selfHealSessionRef       = hqSessionRef
	selfHealDismissSurvey    = hqnudge.DismissFeedbackSurvey
	selfHealReach            = func(pane string) (dispatch.ReachReason, bool) { return dispatch.Reach(dispatchbridge.DispatchIO(pane)) }
	selfHealDeliverWake      = hqnudge.Deliver
	selfHealRequestRotation  = RequestHQRotationWithOptions
	selfHealProcessRotation  = ProcessPendingHQRotation
	selfHealWorkspacePending = func() bool {
		pending, err := hqworkspace.New(state.HQHome()).HasPendingMessages()
		return err == nil && pending
	}
)

func selfHealStatePath() string {
	return state.WorkflowPath("hqwake", "hq-selfheal.json")
}

func readSelfHealState() (selfHealState, bool) {
	b, err := os.ReadFile(selfHealStatePath())
	if err != nil {
		return selfHealState{}, false
	}
	var st selfHealState
	if err := json.Unmarshal(b, &st); err != nil {
		return selfHealState{}, false
	}
	return st, true
}

func writeSelfHealState(st selfHealState) {
	b, err := json.Marshal(st)
	if err != nil {
		return
	}
	if err := state.WritePrivateFile(selfHealStatePath(), b); err != nil {
		diag.ReportStoreFailure("hq-selfheal", err)
	}
}

// isTransientHQError reports whether an HQ turn error looks like a transient
// API/network/upstream failure (404/429/5xx/EOF/timeout/connection loss) rather
// than a hard billing, quota, authentication, permission, or context-length
// error that retrying cannot fix.
func isTransientHQError(errText string) bool {
	s := strings.ToLower(strings.TrimSpace(errText))
	if s == "" {
		return false
	}
	for _, code := range []string{"401", "403"} {
		if hasWordToken(s, code) {
			return false
		}
	}
	for _, excl := range []string{
		"quota", "billing", "credit", "unauthorized", "unauthenticated",
		"forbidden", "invalid api key", "api_key", "authentication",
		"auth failed", "auth error", "invalid auth",
		"permission denied", "account suspended",
		"context length", "context_length",
	} {
		if strings.Contains(s, excl) {
			return false
		}
	}
	for _, code := range []string{"404", "429", "500", "502", "503", "504", "eof"} {
		if hasWordToken(s, code) {
			return true
		}
	}
	for _, pat := range []string{
		"not_found", "not found",
		"timeout", "timed out",
		"connection lost", "connection reset",
		"transport error", "temporarily unavailable",
		"overloaded", "service unavailable",
	} {
		if strings.Contains(s, pat) {
			return true
		}
	}
	return false
}

// hasWordToken reports whether tok appears in s bounded on both sides by
// non-alphanumeric characters (or string edges), so HTTP status codes like
// "404" match "(code 404)" and "HTTP 404" without false-matching hex UUIDs.
func hasWordToken(s, tok string) bool {
	if tok == "" || len(s) < len(tok) {
		return false
	}
	for offset := 0; offset <= len(s)-len(tok); {
		idx := strings.Index(s[offset:], tok)
		if idx < 0 {
			return false
		}
		start := offset + idx
		end := start + len(tok)
		beforeOK := start == 0 || !isASCIIAlnum(s[start-1])
		afterOK := end == len(s) || !isASCIIAlnum(s[end])
		if beforeOK && afterOK {
			return true
		}
		offset = start + 1
	}
	return false
}

func isASCIIAlnum(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func selfHealEpisodeKey(paneID, sessionID string, since int64, errText string) string {
	norm := strings.ToLower(strings.Join(strings.Fields(errText), " "))
	sum := sha256.Sum256([]byte(paneID + "\x00" + sessionID + "\x00" + strconv.FormatInt(since, 10) + "\x00" + norm))
	return hex.EncodeToString(sum[:8])
}

func shortSelfHealError(errText string) string {
	s := strings.Join(strings.Fields(errText), " ")
	runes := []rune(s)
	if len(runes) > 100 {
		return strings.TrimSpace(string(runes[:99])) + "…"
	}
	if s == "" {
		return "transient error"
	}
	return s
}

// selfHealDecide is the pure Layer 2 / Layer 3 state machine (no I/O, no clock).
//
// Invariants:
//   - Session ID or pane changes reset session-scoped error streaks while keeping
//     LastRotateAt so a broken upstream cannot induce a rotation storm.
//   - A clean non-errored idle turn resets ConsecutiveErrors and episode state.
//   - Non-transient errors, non-idle statuses, unsafe panes (copy-mode, draft,
//     active/waiting markers, pending rotation), and idle panes with no work
//     never trigger retry or rotation.
//   - Episode #1 on a session triggers at most one Layer 2 recovery wake;
//     episode #2+ with no intervening clean turn triggers at most one Layer 3
//     guarded rotation per 15-minute cooldown when the agent supports rotation.
func selfHealDecide(in selfHealInput, st selfHealState) (selfHealAction, selfHealState) {
	if in.PaneID == "" {
		return selfHealNone, st
	}
	sessionChanged := (st.PaneID != "" && in.PaneID != st.PaneID) ||
		(st.SessionID != "" && in.SessionID != "" && in.SessionID != st.SessionID)
	if sessionChanged {
		st.PaneID = in.PaneID
		st.SessionID = in.SessionID
		st.LastEpisodeKey = ""
		st.EpisodeActed = false
		st.ConsecutiveErrors = 0
		st.LastRetryAt = 0
	} else {
		if st.PaneID == "" {
			st.PaneID = in.PaneID
		}
		if st.SessionID == "" && in.SessionID != "" {
			st.SessionID = in.SessionID
		}
	}

	if in.Status == "idle" && !in.Errored {
		st.ConsecutiveErrors = 0
		st.LastEpisodeKey = ""
		st.EpisodeActed = false
		return selfHealNone, st
	}
	if in.Status != "idle" || !in.Errored {
		return selfHealNone, st
	}
	if !isTransientHQError(in.ErrorText) {
		return selfHealNone, st
	}
	if in.InMode || in.ActiveMarker || in.WaitingMarker || in.RotationPending || !in.BoxEmpty {
		return selfHealNone, st
	}
	if !in.HasWork {
		return selfHealNone, st
	}

	epKey := selfHealEpisodeKey(in.PaneID, in.SessionID, in.Since, in.ErrorText)
	if epKey == st.LastEpisodeKey && st.EpisodeActed {
		return selfHealNone, st
	}
	if epKey != st.LastEpisodeKey {
		st.LastEpisodeKey = epKey
		st.EpisodeActed = false
		st.ConsecutiveErrors++
	}

	if st.ConsecutiveErrors <= 1 {
		st.EpisodeActed = true
		st.LastRetryAt = in.Now
		return selfHealRetry, st
	}
	if !in.CanRotate {
		st.EpisodeActed = true
		return selfHealNone, st
	}
	if st.LastRotateAt > 0 && in.Now >= st.LastRotateAt && in.Now-st.LastRotateAt < selfHealRotateCooldownSec {
		return selfHealNone, st
	}
	st.EpisodeActed = true
	st.LastRotateAt = in.Now
	return selfHealRotate, st
}

// hqSelfHealSweep runs on the 20s serve slow tick using the already-cached
// radar snapshot. It unblocks idle HQ feedback surveys (Layer 1), enqueues one
// bounded recovery wake on a transient HQ turn crash (Layer 2), and triggers
// guarded auto-rotation when consecutive crashes prove the session is broken
// (Layer 3).
func hqSelfHealSweep(now int64, gather func() []radar.Pane) {
	pane := selfHealFindPane()
	if pane == "" {
		return
	}
	var sup *radar.Pane
	for _, p := range gather() {
		if p.PaneID == pane || (sup == nil && p.Role() == "supervisor" && p.PaneID != "") {
			cp := p
			sup = &cp
			if p.PaneID == pane {
				break
			}
		}
	}
	if sup == nil {
		return
	}
	activeMarker := state.Exists(state.ActivePath(pane))
	waitingMarker := state.Exists(state.WaitingPath(pane))

	// Layer 1 (paced on slow tick when idle): clear an optional CLI feedback
	// survey blocking the HQ composer even before wakes pile up.
	if sup.Status == "idle" && !activeMarker && !waitingMarker {
		_ = selfHealDismissSurvey(pane)
	}

	st, hadFile := readSelfHealState()
	agent, sid := selfHealSessionRef(pane)

	in := selfHealInput{
		Now:           now,
		PaneID:        pane,
		Agent:         agent,
		SessionID:     sid,
		Status:        sup.Status,
		Errored:       sup.Errored,
		ErrorText:     sup.ErrorText,
		Since:         sup.Since,
		ActiveMarker:  activeMarker,
		WaitingMarker: waitingMarker,
	}

	// Only probe Reach, rotation-pending, and unread/workspace work when HQ is
	// actually idle with a transient error — zero extra I/O on healthy ticks.
	if sup.Status == "idle" && sup.Errored && isTransientHQError(sup.ErrorText) && !activeMarker && !waitingMarker {
		in.RotationPending = hasPendingHQRotation()
		if !in.RotationPending {
			why, ok := selfHealReach(pane)
			if !ok && why == dispatch.ReachFeedbackSurvey {
				if selfHealDismissSurvey(pane) {
					why, ok = selfHealReach(pane)
				}
			}
			in.InMode = why == dispatch.ReachCopyMode
			in.BoxEmpty = ok
		}
		in.CanRotate = sid != "" && rotateInput(agent) != ""
		in.HasWork = selfHealHasWork(pane, sup.Since, now)
	}

	action, next := selfHealDecide(in, st)
	short := shortSelfHealError(sup.ErrorText)

	switch action {
	case selfHealRetry:
		writeSelfHealState(next)
		events.AuditHQSelfHealRetry(pane, agent, sid, short, now)
		selfHealDeliverWake(pane, hqwake.Line(hqwake.ClassHQRecover, "",
			"previous HQ turn aborted on transient error ("+short+"); re-check reconcile/events/board and resume"))
	case selfHealRotate:
		_, ok, why := selfHealRequestRotation(RotationOptions{
			SelfHeal: true,
			Reason:   "consecutive HQ errors (" + short + ")",
		})
		if ok {
			writeSelfHealState(next)
			events.AuditHQSelfHealRotate(pane, agent, sid, short, now)
			selfHealProcessRotation()
			return
		}
		next.LastRotateAt = st.LastRotateAt
		if why == rotationInputBusyMsg {
			next.EpisodeActed = false
		}
		writeSelfHealState(next)
		diag.For("hq").Info("hq.selfheal.rotate_deferred", "HQ self-heal rotation not queued",
			"pane", pane, "agent", agent, "reason", why)
	default:
		if hadFile && next != st {
			writeSelfHealState(next)
		}
	}
}

func hasPendingHQRotation() bool {
	_, exists, err := readRotationRequest()
	return err != nil || exists
}

func selfHealHasWork(pane string, since, now int64) bool {
	if since > 0 && now >= since && now-since <= selfHealRecentErrorSec {
		return true
	}
	if hqnudge.PendingFor(pane) {
		return true
	}
	if selfHealWorkspacePending() {
		return true
	}
	wm := hqwake.Consumed()
	if wm != hqwake.WatermarkUnset && events.CurrentSeq() > wm {
		if unreadScan(wm, pane).N > 0 {
			return true
		}
	}
	return false
}
