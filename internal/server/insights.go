package server

import (
	"net/http"
	"strconv"
	"strings"
)

func (s *Server) handleInsights(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	if s.deps.Insights == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("insights unavailable"))
		return
	}
	q := r.URL.Query()
	days := 30
	if raw := strings.TrimSpace(q.Get("days")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			days = n
		}
	}
	agent := strings.TrimSpace(q.Get("agent"))
	project := strings.TrimSpace(q.Get("project"))
	refresh := q.Get("refresh") == "1" || strings.EqualFold(q.Get("refresh"), "true")

	out, err := s.deps.Insights(days, agent, project, refresh)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleInsightsSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	if s.deps.InsightsSessions == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("insights unavailable"))
		return
	}
	q := r.URL.Query()
	days := 30
	if raw := strings.TrimSpace(q.Get("days")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			days = n
		}
	}
	limit := 50
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	agent := strings.TrimSpace(q.Get("agent"))
	project := strings.TrimSpace(q.Get("project"))
	frictionOnly := q.Get("friction_only") == "1" || strings.EqualFold(q.Get("friction_only"), "true")

	out, err := s.deps.InsightsSessions(days, agent, project, frictionOnly, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, out)
}
