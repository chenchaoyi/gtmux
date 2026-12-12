// Package codexrpc addresses input to a verified local Codex thread.
// It never discovers conversations, resumes threads or enables remote control.
package codexrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/transcript"
)

type Target struct {
	HomeID, ThreadID string
	BackendPID       int
	BackendStart     string
}

type Input struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	Path string `json:"path,omitempty"`
}

// InputTimeout also bounds final durable preparation performed by the caller.
const InputTimeout = 8 * time.Second

// Outcome describes transport acceptance, never model execution or completion.
// Once Attempted is true, missing confirmation must not authorize a fresh send.
type Outcome struct {
	Accepted, Attempted, Unsupported bool
	QueueID, Reason                  string
	ActiveTurnID, StartedTurnID      string
	// AcknowledgedTurnID is the wake RPC's returned turn. It does not prove this
	// request caused a new turn: an external writer may win after idle sampling.
	AcknowledgedTurnID string
}

type wireError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type wireResponse struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *wireError      `json:"error"`
}

// matchesID checks for an exact JSON integer id matching want. Server-initiated
// requests may carry string IDs and notifications omit id; both are skipped.
func (r wireResponse) matchesID(want int) bool {
	raw := bytes.TrimSpace(r.ID)
	if len(raw) == 0 || raw[0] == '"' || bytes.Equal(raw, []byte("null")) {
		return false
	}
	got, err := strconv.Atoi(string(raw))
	return err == nil && got == want
}

// isStaleTurnSteerError recognizes pre-execution turn/steer rejections caused by
// expectedTurnId mismatch or an already-inactive turn so callers classify them
// as SubmissionNotSubmitted instead of sealing an uncertain receipt.
func isStaleTurnSteerError(e *wireError) bool {
	if e == nil {
		return false
	}
	combined := strings.ToLower(e.Message + " " + string(e.Data))
	if strings.TrimSpace(combined) == "" {
		return false
	}
	for _, needle := range []string{
		"expectedturnid",
		"expected_turn_id",
		"expected turn",
		"turn mismatch",
		"turn_mismatch",
		"stale turn",
		"no active turn",
		"inactive turn",
		"turn is not active",
		"turn not active",
		"not in progress",
		"already completed",
		"turn has completed",
		"turn completed",
	} {
		if strings.Contains(combined, needle) {
			return true
		}
	}
	return false
}

type connection struct {
	peerPID   int
	peerStart string
	reader    io.Reader
	writer    io.Writer
	close     func()
}

var connect = connectLocal

// QueueInputs requires the caller's existing identity/access checks and a stable user
// message ID. The configured home is rechecked against the server before input, and check
// (when non-nil) revalidates the exact destination immediately before the first mutating write.
func QueueInputs(ctx context.Context, target Target, messageID string, inputs []Input, check func() bool) Outcome {
	return submitInputs(ctx, target, messageID, inputs, check, queuedInput, nil)
}

// ImageInputs supplements an exact active turn when the loaded server explicitly
// supports it. Older servers keep their queue semantics. Existing queue entries
// are never consumed, deleted or resubmitted by this path.
func ImageInputs(ctx context.Context, target Target, messageID string, inputs []Input, check func() bool) Outcome {
	return submitInputs(ctx, target, messageID, inputs, check, imageInput, nil)
}

// UserInputs delivers explicit phone input to a loaded idle or eligible active
// thread. It never resumes a thread or consumes/replays existing queued inputs.
func UserInputs(ctx context.Context, target Target, messageID string, inputs []Input, check func() bool) Outcome {
	return submitInputs(ctx, target, messageID, inputs, check, userInput, nil)
}

// IdleWakeInputs samples exact loaded-idle metadata before one ordinary start.
// This is a best-effort precondition, not atomic idle-only submission. Known busy
// or unknown state refuses; no persistent queue, steer, retry or fallback exists.
func IdleWakeInputs(ctx context.Context, target Target, messageID string, inputs []Input, check func() bool) Outcome {
	return submitInputs(ctx, target, messageID, inputs, check, wakeInput, nil)
}

type inputPolicy uint8

const (
	queuedInput inputPolicy = iota
	imageInput
	userInput
	coordinationInput
	wakeInput
)

// CoordinationNotice addresses an eligible exact active turn only. It never
// starts idle work, resumes a thread or falls back to persistent queued input.
// check atomically claims a small notification for this turn, not a full reply.
func CoordinationNotice(ctx context.Context, target Target, messageID, text string, check func(string) bool) Outcome {
	if check == nil {
		return Outcome{Reason: "notice-guard-required"}
	}
	return submitInputs(ctx, target, messageID, []Input{{Type: "text", Text: text}}, nil, coordinationInput, check)
}

func submitInputs(ctx context.Context, target Target, messageID string, inputs []Input, check func() bool, policy inputPolicy, coordination func(string) bool) Outcome {
	bytes := 0
	valid := len(inputs) > 0 && len(inputs) <= 17
	for _, input := range inputs {
		switch input.Type {
		case "text":
			valid = valid && input.Text != ""
			bytes += len(input.Text)
		case "localImage":
			valid = valid && filepath.IsAbs(input.Path) && len(input.Path) < 4096
		default:
			valid = false
		}
	}
	if target.HomeID == "" || target.HomeID != transcript.CodexHomeID() || target.ThreadID == "" ||
		len(target.ThreadID) > 256 || messageID == "" || len(messageID) > 256 || !valid || bytes > 1<<20 {
		return Outcome{Reason: "invalid-input-target"}
	}
	ctx, cancel := context.WithTimeout(ctx, InputTimeout)
	defer cancel()
	c, err := connect(ctx)
	if err != nil {
		return Outcome{Reason: "local-proxy-unavailable"}
	}
	defer c.close()
	if target.BackendPID > 0 && (c.peerPID != target.BackendPID || c.peerStart != target.BackendStart) {
		return Outcome{Reason: "backend-changed"}
	}
	w := newWire(c)
	if reason := w.initialize(ctx, target.HomeID); reason != "" {
		return Outcome{Reason: reason}
	}
	send := w.send
	read := func(id int) (wireResponse, error) { return w.read(ctx, id) }
	var r wireResponse
	id, turnID, startIdle := 2, "", false
	if policy != queuedInput {
		var why string
		turnID, startIdle, id, why = inputTurnPlan(target.ThreadID, id, send, read, policy == userInput || policy == wakeInput)
		if why != "" {
			return Outcome{Reason: why}
		}
	}
	if policy == wakeInput && !startIdle {
		return Outcome{Reason: "wake-loaded-idle-required"}
	}
	checkInput := func() string {
		if ctx.Err() != nil {
			return "input-deadline"
		}
		if check != nil && !check() {
			if ctx.Err() != nil {
				return "input-deadline"
			}
			return "target-changed"
		}
		if ctx.Err() != nil {
			return "input-deadline"
		}
		return ""
	}
	if ctx.Err() != nil {
		return Outcome{Reason: "input-deadline"}
	}
	if coordination != nil {
		if turnID == "" || startIdle {
			return Outcome{Reason: "notice-active-turn-required"}
		}
		if !coordination(turnID) {
			return Outcome{Reason: "notice-coalesced-or-target-changed"}
		}
	}
	if why := checkInput(); why != "" {
		return Outcome{Reason: why}
	}
	result := Outcome{Attempted: true, Reason: "acceptance-unconfirmed"}
	if startIdle {
		if send(id, "turn/start", map[string]any{"threadId": target.ThreadID, "clientUserMessageId": messageID, "input": inputs}) != nil {
			return result
		}
		r, err = read(id)
		if err != nil {
			return result
		}
		if r.Error == nil {
			var accepted struct {
				Turn struct{ ID, Status string } `json:"turn"`
			}
			if json.Unmarshal(r.Result, &accepted) != nil || accepted.Turn.ID == "" || len(accepted.Turn.ID) > 256 || (accepted.Turn.Status != "inProgress" && accepted.Turn.Status != "completed") {
				return result
			}
			if policy == wakeInput {
				return Outcome{Accepted: true, Attempted: true, AcknowledgedTurnID: accepted.Turn.ID}
			}
			return Outcome{Accepted: true, Attempted: true, StartedTurnID: accepted.Turn.ID}
		}
		if policy == wakeInput {
			if r.Error.Code == -32601 {
				return Outcome{Unsupported: true, Reason: "wake-start-unsupported"}
			}
			return result
		}
		// A definitive unknown-method rejection is the only safe legacy fallback.
		if r.Error.Code != -32601 {
			return result
		}
		id++
		if why := checkInput(); why != "" {
			return Outcome{Reason: why}
		}
	}
	if turnID != "" {
		if send(id, "turn/steer", map[string]any{"threadId": target.ThreadID, "expectedTurnId": turnID, "clientUserMessageId": messageID, "input": inputs}) != nil {
			return result
		}
		r, err = read(id)
		if err != nil {
			return result
		}
		if r.Error == nil {
			var accepted struct {
				TurnID string `json:"turnId"`
			}
			if json.Unmarshal(r.Result, &accepted) != nil || accepted.TurnID != turnID {
				return result
			}
			return Outcome{Accepted: true, Attempted: true, ActiveTurnID: turnID}
		}
		if isStaleTurnSteerError(r.Error) {
			return Outcome{Reason: "input-turn-changed"}
		}
		if coordination != nil {
			return result
		}
		// Only a definitive unknown-method response permits legacy queue fallback.
		// A timeout, rejection or generic error must never duplicate this input.
		if r.Error.Code != -32601 {
			return result
		}
		id++
		if why := checkInput(); why != "" {
			return Outcome{Reason: why}
		}
	}
	if send(id, "thread/queue/add", map[string]any{
		"threadId": target.ThreadID, "clientUserMessageId": messageID,
		"input": inputs,
	}) != nil {
		return result
	}
	r, err = read(id)
	if err != nil {
		return result
	}
	if r.Error != nil {
		// Method-not-found and invalid parameters are pre-execution rejections.
		// A generic server error can follow a persisted enqueue; do not replay it.
		if r.Error.Code == -32601 || r.Error.Code == -32602 {
			return Outcome{Unsupported: r.Error.Code == -32601, Reason: "queue-rejected"}
		}
		return result
	}
	var accepted struct {
		Submission struct {
			ID        string `json:"id"`
			MessageID string `json:"clientUserMessageId"`
		} `json:"queuedSubmission"`
	}
	if json.Unmarshal(r.Result, &accepted) != nil || accepted.Submission.ID == "" || accepted.Submission.MessageID != messageID {
		return result
	}
	return Outcome{Accepted: true, Attempted: true, QueueID: accepted.Submission.ID}
}
