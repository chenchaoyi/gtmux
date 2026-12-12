package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/panecommands"
)

func (s *Server) handlePaneCommands(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, errBody("missing id"))
		return
	}
	setAccessPane(r, id)
	if !s.mayReachPane(w, r, id) {
		return
	}
	if s.deps.PaneCommands == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("pane commands not available"))
		return
	}
	cat, err := s.deps.PaneCommands(id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			writeJSON(w, http.StatusNotFound, errBody(err.Error()))
			return
		}
		writeJSON(w, http.StatusInternalServerError, errBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, cat)
}

func (s *Server) handleCommand(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if s.deps.RunCommand == nil && s.deps.RunCommandContext == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("command execution not available"))
		return
	}
	var req panecommands.CommandRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("bad json"))
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	req.Kind = strings.ToLower(strings.TrimSpace(req.Kind))
	if req.ID == "" {
		writeJSON(w, http.StatusBadRequest, errBody("missing id"))
		return
	}
	setAccessPane(r, req.ID)
	if !s.mayInputPane(r, req.ID) {
		lg.Act("act.send", actorOf(r.Context()), req.ID, diag.Refused,
			"running a command in a pane was refused: input is not shared for it", "reason", "not-shared")
		writeJSON(w, http.StatusForbidden, errBody("input not shared for this pane"))
		return
	}
	if req.Kind == "" {
		if len(req.Skills) > 0 {
			req.Kind = "skill"
		} else {
			req.Kind = "command"
		}
	}
	switch req.Kind {
	case "skill":
		if len(req.Skills) == 0 && strings.TrimSpace(req.Prompt) == "" {
			writeJSON(w, http.StatusBadRequest, errBody("nothing to send"))
			return
		}
	case "control", "tui", "custom", "command":
		if strings.TrimSpace(req.Slash) == "" && strings.TrimSpace(req.Action) == "" {
			writeJSON(w, http.StatusBadRequest, errBody("missing command"))
			return
		}
	default:
		writeJSON(w, http.StatusBadRequest, errBody("invalid command kind"))
		return
	}

	var (
		got InputReceipt
		err error
	)
	if s.deps.RunCommandContext != nil {
		got, err = s.deps.RunCommandContext(r.Context(), req)
	} else {
		got, err = s.deps.RunCommand(req)
	}
	if err != nil {
		body := sendFailureBody(err, req.SendID)
		outcome := diag.Failed
		if body["submission"] == "not-submitted" {
			outcome = diag.Refused
		}
		kv := []any{"error", err, "failure_code", body["code"], "submission", body["submission"], "kind", req.Kind}
		if reason := sendFailureReason(err); reason != "" {
			kv = append(kv, "reason", reason)
		}
		lg.Act("act.send", actorOf(r.Context()), req.ID, outcome, "command for a pane was not confirmed", kv...)
		writeJSON(w, http.StatusBadRequest, body)
		return
	}
	var receipt *InputReceipt
	if got.State == "queued" || got.State == "accepted" || got.State == "submitted" {
		got.SendID = req.SendID
		receipt = &got
	}
	lg.Act("act.send", actorOf(r.Context()), req.ID, diag.OK, "accepted command for a pane",
		"kind", req.Kind, "via", via(r), "delivery", receiptState(receipt))
	s.writeSendResponse(w, req.ID, receipt)
}
