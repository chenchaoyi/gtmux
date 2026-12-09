package hq

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/state"
	"pgregory.net/rapid"
)

func TestIsTransientHQError(t *testing.T) {
	positives := []string{
		"⚠ NOT_FOUND (code 404): Requested entity was not found.",
		"HTTP 404 Not Found",
		"429 Too Many Requests",
		"500 Internal Server Error",
		"502 Bad Gateway",
		"503 Service Unavailable",
		"504 Gateway Timeout",
		"unexpected EOF reading stream",
		"request timed out after 30s",
		"Connection lost while streaming",
		"read tcp: connection reset by peer",
		"transport error: stream closed",
		"upstream temporarily unavailable",
		"server overloaded, retry later",
	}
	for _, s := range positives {
		if !isTransientHQError(s) {
			t.Errorf("isTransientHQError(%q) = false, want true", s)
		}
	}

	negatives := []string{
		"",
		"quota exceeded for project",
		"429 quota exceeded — upgrade billing plan",
		"billing account disabled",
		"insufficient credit balance",
		"401 Unauthorized: invalid token",
		"403 Forbidden: access denied",
		"invalid api key provided",
		"missing api_key environment variable",
		"authentication failed",
		"permission denied reading workspace",
		"account suspended by administrator",
		"maximum context length exceeded",
		"unknown failure (Error ID: dead404beef-500abc)",
		"error in thereof clause",
	}
	for _, s := range negatives {
		if isTransientHQError(s) {
			t.Errorf("isTransientHQError(%q) = true, want false", s)
		}
	}
}

func TestWakeHeldCauseAndNoticeForFeedbackSurvey(t *testing.T) {
	cause := "the HQ pane %33 has an optional CLI feedback survey blocking the composer"
	prevLang := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(prevLang) })

	i18n.SetLang("en")
	msgEN := wakeNotifyMessage(cause)
	if !strings.Contains(strings.ToLower(msgEN), "feedback survey") || !strings.Contains(msgEN, "0/Skip") {
		t.Fatalf("wakeNotifyMessage(EN) = %q, want feedback survey + 0/Skip guidance", msgEN)
	}
	if strings.Contains(msgEN, "waiting for your input") {
		t.Fatalf("wakeNotifyMessage(EN) = %q, must not say waiting for user input", msgEN)
	}

	i18n.SetLang("zh")
	dispZH := wakeHeldCauseDisplay(cause)
	if !strings.Contains(dispZH, "评分条") {
		t.Fatalf("wakeHeldCauseDisplay(ZH) = %q, want 评分条", dispZH)
	}
	msgZH := wakeNotifyMessage(cause)
	if !strings.Contains(msgZH, "评分条") || !strings.Contains(msgZH, "Skip") {
		t.Fatalf("wakeNotifyMessage(ZH) = %q, want 评分条 + Skip guidance", msgZH)
	}
}

func TestHQSelfHealSweep_Layer2RetryThenLayer3RotateAndUnreadExclusion(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	oldFind := selfHealFindPane
	oldSess := selfHealSessionRef
	oldDismiss := selfHealDismissSurvey
	oldReach := selfHealReach
	oldDeliver := selfHealDeliverWake
	oldRotate := selfHealRequestRotation
	oldProcess := selfHealProcessRotation
	oldWS := selfHealWorkspacePending
	t.Cleanup(func() {
		selfHealFindPane = oldFind
		selfHealSessionRef = oldSess
		selfHealDismissSurvey = oldDismiss
		selfHealReach = oldReach
		selfHealDeliverWake = oldDeliver
		selfHealRequestRotation = oldRotate
		selfHealProcessRotation = oldProcess
		selfHealWorkspacePending = oldWS
	})

	now := int64(1_796_000_000)
	pane := "%33"
	sessionID := "agy-sess-1"
	surveyBlocking := true
	var delivered []string
	var rotateOpts []RotationOptions
	processCalls := 0

	selfHealFindPane = func() string { return pane }
	selfHealSessionRef = func(string) (string, string) { return "agy", sessionID }
	selfHealDismissSurvey = func(string) bool {
		if surveyBlocking {
			surveyBlocking = false
			return true
		}
		return false
	}
	selfHealReach = func(string) (dispatch.ReachReason, bool) {
		if surveyBlocking {
			return dispatch.ReachFeedbackSurvey, false
		}
		return "", true
	}
	selfHealDeliverWake = func(_ string, msg string) { delivered = append(delivered, msg) }
	selfHealRequestRotation = func(opts RotationOptions) (rotationRequest, bool, string) {
		rotateOpts = append(rotateOpts, opts)
		return rotationRequest{Pane: pane, Agent: "agy", Retiring: sessionID, SelfHeal: opts.SelfHeal}, true, ""
	}
	selfHealProcessRotation = func() { processCalls++ }
	selfHealWorkspacePending = func() bool { return false }

	// Anchor watermark before self-heal runs so we can verify audit events add 0 unread debt.
	wm := events.CurrentSeq()
	hqwake.Consume(wm)

	erroredRow := func(since int64, errText string) func() []radar.Pane {
		return func() []radar.Pane {
			return []radar.Pane{{
				PaneID:    pane,
				Agent:     "Antigravity",
				Status:    "idle",
				Errored:   true,
				ErrorText: errText,
				Since:     since,
			}}
		}
	}

	// Episode 1: survey is dismissed first, then Layer 2 sends ONE bounded hq-recover wake.
	hqSelfHealSweep(now, erroredRow(now-10, "⚠ NOT_FOUND (code 404): Requested entity was not found."))
	if surveyBlocking {
		t.Fatal("expected Layer 1 survey dismissal to clear blocking survey")
	}
	if len(delivered) != 1 || !strings.Contains(delivered[0], "gtmux·"+hqwake.ClassHQRecover) {
		t.Fatalf("episode 1 delivered = %v, want 1 hq-recover wake", delivered)
	}
	if len(rotateOpts) != 0 {
		t.Fatalf("episode 1 must not rotate, got %+v", rotateOpts)
	}

	// Same episode on subsequent ticks must NEVER re-send.
	hqSelfHealSweep(now+20, erroredRow(now-10, "⚠ NOT_FOUND (code 404): Requested entity was not found."))
	hqSelfHealSweep(now+40, erroredRow(now-10, "⚠ NOT_FOUND (code 404): Requested entity was not found."))
	if len(delivered) != 1 || len(rotateOpts) != 0 {
		t.Fatalf("same episode repeated action: delivered=%d rotates=%d", len(delivered), len(rotateOpts))
	}

	// Episode 2 (after recovery wake failed with a fresh 404 on the SAME session): Layer 3 rotates!
	hqSelfHealSweep(now+60, erroredRow(now+55, "⚠ NOT_FOUND (code 404): Requested entity was not found."))
	if len(delivered) != 1 {
		t.Fatalf("episode 2 must rotate instead of retrying again, delivered=%d", len(delivered))
	}
	if len(rotateOpts) != 1 || !rotateOpts[0].SelfHeal {
		t.Fatalf("episode 2 rotateOpts = %+v, want 1 SelfHeal rotation", rotateOpts)
	}
	if processCalls != 1 {
		t.Fatalf("processCalls = %d, want 1", processCalls)
	}

	// Episode 3 within 15m cooldown must NOT rotate again.
	hqSelfHealSweep(now+120, erroredRow(now+115, "⚠ NOT_FOUND (code 404): Requested entity was not found."))
	if len(rotateOpts) != 1 {
		t.Fatalf("cooldown violated: rotateOpts=%d, want 1", len(rotateOpts))
	}

	// Session ID changes after rotation → consecutive error streak resets.
	sessionID = "agy-sess-2"
	hqSelfHealSweep(now+140, func() []radar.Pane {
		return []radar.Pane{{PaneID: pane, Agent: "Antigravity", Status: "idle", Errored: false, Since: now + 135}}
	})
	st, ok := readSelfHealState()
	if !ok || st.SessionID != "agy-sess-2" || st.ConsecutiveErrors != 0 {
		t.Fatalf("after session change state = (%+v, %v), want session agy-sess-2 and 0 consecutive errors", st, ok)
	}

	// Audit records written by self-heal must contribute ZERO unread consumption debt.
	tally := unreadScan(wm, pane)
	if tally.N != 0 {
		t.Fatalf("self-heal audit records leaked into HQ unread debt: N=%d groups=%+v", tally.N, tally.Groups)
	}
}

func TestRotationTurnFinished_AllowsSelfHealWithoutFinishedMarker(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	pane := "%33"
	now := time.Unix(1_796_000_000, 0)
	noBoundary := func(string) (string, time.Time) { return "", time.Time{} }

	// Normal agy rotation without FinishedPath is held.
	normalReq := rotationRequest{Pane: pane, Agent: "agy", Retiring: "s1"}
	if rotationTurnFinished(normalReq, noBoundary, now) {
		t.Fatal("normal rotation without FinishedPath must wait")
	}

	// SelfHeal rotation on an idle crashed pane (no ActivePath, no WaitingPath, no FinishedPath) proceeds.
	healReq := rotationRequest{Pane: pane, Agent: "agy", Retiring: "s1", SelfHeal: true}
	if !rotationTurnFinished(healReq, noBoundary, now) {
		t.Fatal("SelfHeal rotation on idle crashed pane must be allowed when neither active nor waiting")
	}

	// ActivePath or WaitingPath still blocks even a SelfHeal rotation.
	if err := state.Touch(state.ActivePath(pane)); err != nil {
		t.Fatal(err)
	}
	if rotationTurnFinished(healReq, noBoundary, now) {
		t.Fatal("ActivePath must still block SelfHeal rotation")
	}
	state.Remove(state.ActivePath(pane))
	if err := state.Touch(state.WaitingPath(pane)); err != nil {
		t.Fatal(err)
	}
	if rotationTurnFinished(healReq, noBoundary, now) {
		t.Fatal("WaitingPath must still block SelfHeal rotation")
	}
	state.Remove(state.WaitingPath(pane))

	// Codex SelfHeal accepts turn_aborted past rotationReadyDelay.
	codexHeal := rotationRequest{Pane: pane, Agent: "codex", Retiring: "cx-1", SelfHeal: true}
	abortedAt := now.Add(-rotationReadyDelay - time.Second)
	if !rotationTurnFinished(codexHeal, func(string) (string, time.Time) { return "turn_aborted", abortedAt }, now) {
		t.Fatal("Codex SelfHeal rotation must accept settled turn_aborted boundary")
	}
}

func TestSelfHealStateMachinePBT(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		now := int64(1_796_000_000)
		pane := "%33"
		sessionIdx := 1
		sessionID := fmt.Sprintf("sess-%d", sessionIdx)
		var st selfHealState

		actedEpisodes := map[string]int{}
		lastRotateAt := int64(0)
		retriesSinceReset := 0

		steps := rapid.IntRange(15, 60).Draw(rt, "steps")
		for step := 0; step < steps; step++ {
			now += rapid.Int64Range(1, 600).Draw(rt, fmt.Sprintf("dt_%d", step))
			kind := rapid.IntRange(0, 5).Draw(rt, fmt.Sprintf("kind_%d", step))

			in := selfHealInput{
				Now:             now,
				PaneID:          pane,
				Agent:           "agy",
				SessionID:       sessionID,
				CanRotate:       rapid.Bool().Draw(rt, fmt.Sprintf("canRotate_%d", step)),
				BoxEmpty:        rapid.Bool().Draw(rt, fmt.Sprintf("boxEmpty_%d", step)),
				InMode:          rapid.Bool().Draw(rt, fmt.Sprintf("inMode_%d", step)),
				ActiveMarker:    rapid.Bool().Draw(rt, fmt.Sprintf("active_%d", step)),
				WaitingMarker:   rapid.Bool().Draw(rt, fmt.Sprintf("waiting_%d", step)),
				RotationPending: rapid.Bool().Draw(rt, fmt.Sprintf("rotPend_%d", step)),
				HasWork:         rapid.Bool().Draw(rt, fmt.Sprintf("hasWork_%d", step)),
			}

			switch kind {
			case 0: // clean idle turn
				in.Status = "idle"
				in.Errored = false
			case 1: // working
				in.Status = "working"
				in.Errored = false
			case 2: // transient error (new episode)
				in.Status = "idle"
				in.Errored = true
				in.Since = now - 5
				in.ErrorText = rapid.SampledFrom([]string{
					"NOT_FOUND (code 404)",
					"502 Bad Gateway",
					"connection reset by peer",
					"unexpected EOF",
				}).Draw(rt, fmt.Sprintf("terr_%d", step))
			case 3: // repeat exact previous episode if any
				in.Status = "idle"
				in.Errored = true
				in.Since = now - 5
				if st.LastEpisodeKey != "" {
					// Use fixed timestamp 1000 so repeated draws hit same episode key.
					in.Since = 1000
					in.ErrorText = "NOT_FOUND (code 404)"
				} else {
					in.ErrorText = "NOT_FOUND (code 404)"
				}
			case 4: // non-transient error (must never act)
				in.Status = "idle"
				in.Errored = true
				in.Since = now - 5
				in.ErrorText = rapid.SampledFrom([]string{
					"quota exceeded",
					"401 Unauthorized",
					"403 Forbidden",
					"invalid api key",
					"billing disabled",
				}).Draw(rt, fmt.Sprintf("nterr_%d", step))
			case 5: // session rotated to a new session ID
				sessionIdx++
				sessionID = fmt.Sprintf("sess-%d", sessionIdx)
				in.SessionID = sessionID
				in.Status = "idle"
				in.Errored = false
			}

			prevSession := st.SessionID
			action, next := selfHealDecide(in, st)

			// Invariant 1: non-transient, non-idle, unsafe box, or no-work NEVER acts.
			unsafe := in.Status != "idle" || !in.Errored || !isTransientHQError(in.ErrorText) ||
				in.InMode || in.ActiveMarker || in.WaitingMarker || in.RotationPending || !in.BoxEmpty || !in.HasWork
			if unsafe && action != selfHealNone {
				rt.Fatalf("step %d: acted (%v) in unsafe/ineligible state: %+v", step, action, in)
			}

			// Invariant 2: clean idle or session change resets consecutive error streak.
			if (in.Status == "idle" && !in.Errored) || (prevSession != "" && in.SessionID != prevSession) {
				if in.Status == "idle" && !in.Errored && next.ConsecutiveErrors != 0 {
					rt.Fatalf("step %d: clean idle did not reset consecutive errors: %+v", step, next)
				}
				retriesSinceReset = 0
			}

			// Invariant 3: at most one action per distinct episode.
			if action != selfHealNone {
				ep := selfHealEpisodeKey(in.PaneID, in.SessionID, in.Since, in.ErrorText)
				actedEpisodes[ep]++
				if actedEpisodes[ep] > 1 {
					rt.Fatalf("step %d: episode %s acted %d times", step, ep, actedEpisodes[ep])
				}
			}

			// Invariant 4: at most one retry before clean turn/session change.
			if action == selfHealRetry {
				retriesSinceReset++
				if retriesSinceReset > 1 {
					rt.Fatalf("step %d: multiple retries (%d) without clean turn or session reset", step, retriesSinceReset)
				}
			}

			// Invariant 5: rotation respects CanRotate and 15-minute cooldown.
			if action == selfHealRotate {
				if !in.CanRotate {
					rt.Fatalf("step %d: rotated when CanRotate=false", step)
				}
				if lastRotateAt > 0 && now-lastRotateAt < selfHealRotateCooldownSec {
					rt.Fatalf("step %d: rotation violated 15m cooldown (dt=%ds)", step, now-lastRotateAt)
				}
				lastRotateAt = now
			}

			st = next
		}
	})
}
