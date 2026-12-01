package hook

import (
	"encoding/json"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/agentclient"
	"github.com/chenchaoyi/gtmux/internal/state"
)

var terminalForSession = agentclient.ForSession

// classifyPayload keeps an agent's terminal outcome separate from a normal Stop.
// Tool failures and recoverable errors do not end the parent turn.
func classifyPayload(agent, event, tool string, raw []byte) Class {
	c := classify(agent, event, tool)
	var p struct {
		Status           string `json:"status"`
		Recoverable      *bool  `json:"recoverable"`
		NotificationType string `json:"notification_type"`
	}
	_ = json.Unmarshal(raw, &p)
	if agent == "gemini" && event == "Notification" {
		if p.NotificationType == "ToolPermission" {
			return Class{Lifecycle: "Waiting", Kind: KindPermission, Actionable: true}
		}
		return Class{}
	}
	if agent == "cursor" && c.Lifecycle == "Stop" {
		switch p.Status {
		case "aborted":
			return Class{Lifecycle: "Interrupt"}
		case "error":
			return Class{Lifecycle: "StopFailure"}
		case "completed":
			return c
		default:
			return Class{}
		}
	}
	if agent == "copilot" && (event == "ErrorOccurred" || event == "errorOccurred") {
		if p.Recoverable != nil && !*p.Recoverable {
			return Class{Lifecycle: "StopFailure"}
		}
		return Class{}
	}
	if agent == "agy" {
		return classifyAgyPayload(event, c, raw)
	}
	return c
}

func hookError(raw json.RawMessage, fallback string) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var object struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &object) == nil && object.Message != "" {
		return object.Message
	}
	return fallback
}

// A cancellation/error must survive the server's independent working-to-idle
// poller. A subsequent actual turn clears it; queued input does not.
func applyTurnOutcome(event, pane, errorText string) {
	path := state.TurnOutcomePath(pane)
	errPath := state.TurnErrorPath(pane)
	switch event {
	case "Interrupt":
		_ = state.WriteMarker(path, "interrupted")
		state.Remove(errPath)
	case "StopFailure":
		_ = state.WriteMarker(path, "error")
		if msg := clampData(strings.TrimSpace(errorText), 160); msg != "" {
			_ = state.WriteMarker(errPath, msg)
		} else {
			state.Remove(errPath)
		}
	case "Stop", "UserPromptSubmit", "TurnStarted", "SessionStart", "SessionEnd":
		state.Remove(path)
		state.Remove(errPath)
	}
}

func turnOutcome(event string) string {
	switch strings.TrimSpace(event) {
	case "Interrupt":
		return "interrupted"
	case "StopFailure":
		return "error"
	default:
		return ""
	}
}

func staleTurnEvent(event, current, incoming string) bool {
	return event != "UserPromptSubmit" && event != "TurnStarted" && event != "SessionStart" && event != "SessionEnd" &&
		current != "" && incoming != "" && current != incoming
}

func acceptPaneTurn(event, pane, turnID string, sameSessionTurn bool) bool {
	if staleTurnEvent(event, state.ReadMarker(state.TurnIDPath(pane)), turnID) {
		return false
	}
	// A tool callback delivered after cancellation cannot restart the cancelled
	// turn. Only a real prompt/turn-start event may do that.
	if (event == "Resumed" || event == "Waiting" || event == "Stop" || event == "PostCompact") && !state.Exists(state.ActivePath(pane)) && state.Exists(state.TurnOutcomePath(pane)) {
		return false
	}
	switch event {
	case "UserPromptSubmit", "TurnStarted":
		if turnID != "" {
			_ = state.WriteMarker(state.TurnIDPath(pane), turnID)
		} else {
			state.Remove(state.TurnIDPath(pane))
		}
	case "SessionEnd":
		state.Remove(state.TurnIDPath(pane))
	case "SessionStart":
		if !sameSessionTurn {
			state.Remove(state.TurnIDPath(pane))
		}
	}
	return true
}

// Only explicit same-turn completion proof fences a late Codex rearm. Legacy
// callbacks without a turn ID stay conservative; a real new prompt clears the
// old identity/completion through acceptPaneTurn/applyState as before.
func completedCodexRearm(event, pane, sid, turn string) bool {
	if (event != "Resumed" && event != "PostCompact") || pane == "" || sid == "" || turn == "" ||
		state.ReadMarker(state.TurnIDPath(pane)) != turn || state.Exists(state.WaitingPath(pane)) {
		return false
	}
	if active := state.ReadMarker(state.ActivePath(pane)); active != "" && active != sid {
		return false
	}
	completed, ok := state.ReadCompletion(pane)
	return ok && completed.Agent == "codex" && completed.SessionID == sid && completed.TurnID == turn
}
