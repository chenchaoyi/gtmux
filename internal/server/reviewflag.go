package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/state"
)

type reviewFlagRequest struct {
	Pane   string `json:"pane"`
	Action string `json:"action"`
}

// BumpAgents increments the SSE agents revision and broadcasts a refresh hint
// without emitting any alert or push notification.
func (s *Server) BumpAgents() {
	if s != nil && s.hub != nil {
		s.hub.bumpAgents()
	}
}

// AgentsRevision returns the current SSE agents stream revision.
func (s *Server) AgentsRevision() int {
	if s == nil || s.hub == nil {
		return 0
	}
	return s.hub.currentRev()
}

// handleReviewFlag mutates host-persisted human review/unread flags for owner
// and paired-device callers (`POST /api/review-flag`). Share guests are denied
// with 403 Forbidden. Mutations bump the SSE agents revision and never emit
// alerts, push notifications, or HQ wake events.
func (s *Server) handleReviewFlag(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("not allowed for a guest connection"))
		return
	}
	var req reviewFlagRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONControlBodyBytes)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid json body"))
		return
	}
	action := strings.TrimSpace(req.Action)
	pane := strings.TrimSpace(req.Pane)
	if pane != "" {
		setAccessPane(r, pane)
	}

	var err error
	changed := true
	switch action {
	case "mark":
		if !state.IsPaneID(pane) {
			writeJSON(w, http.StatusBadRequest, errBody("invalid pane id"))
			return
		}
		err = radar.MarkReviewFlag(pane, radar.ReviewSourceManual, time.Now())
	case "clear":
		if !state.IsPaneID(pane) {
			writeJSON(w, http.StatusBadRequest, errBody("invalid pane id"))
			return
		}
		err = radar.ClearReviewFlag(pane)
	case "auto_clear":
		if !state.IsPaneID(pane) {
			writeJSON(w, http.StatusBadRequest, errBody("invalid pane id"))
			return
		}
		changed, err = radar.AutoClearReviewFlag(pane)
	case "clear_all":
		err = radar.ClearAllReviewFlags()
	default:
		writeJSON(w, http.StatusBadRequest, errBody("invalid action"))
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody("review flag update failed"))
		return
	}
	if changed && s.hub != nil {
		s.hub.bumpAgents()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
