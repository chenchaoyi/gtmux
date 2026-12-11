package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const maxInsightsDays = 36500

func parseInsightsDays(raw string, fallback int) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		if errors.Is(err, strconv.ErrRange) && !strings.HasPrefix(raw, "-") {
			return maxInsightsDays
		}
		return fallback
	}
	if n < 0 {
		return fallback
	}
	if n > maxInsightsDays {
		return maxInsightsDays
	}
	return n
}

func (s *Server) handleInsights(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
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
	days := parseInsightsDays(q.Get("days"), 30)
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
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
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
	days := parseInsightsDays(q.Get("days"), 30)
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

func (s *Server) handleInsightsReview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		if s.deps.InsightsLatestReview == nil {
			writeJSON(w, http.StatusServiceUnavailable, errBody("insights review unavailable"))
			return
		}
		rev, err := s.deps.InsightsLatestReview()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody(err.Error()))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"review": rev})
	case http.MethodPost:
		if s.deps.InsightsGenerateReview == nil {
			writeJSON(w, http.StatusServiceUnavailable, errBody("insights review unavailable"))
			return
		}
		var body struct {
			Days    *int   `json:"days"`
			Agent   string `json:"agent"`
			Project string `json:"project"`
		}
		if r.Body != nil {
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
				var maxErr *http.MaxBytesError
				if errors.As(err, &maxErr) {
					writeJSON(w, http.StatusRequestEntityTooLarge, errBody("request body too large"))
					return
				}
				writeJSON(w, http.StatusBadRequest, errBody("invalid json body"))
				return
			}
		}
		days := 30
		if body.Days != nil && *body.Days >= 0 {
			days = *body.Days
			if days > maxInsightsDays {
				days = maxInsightsDays
			}
		}
		out, err := s.deps.InsightsGenerateReview(days, strings.TrimSpace(body.Agent), strings.TrimSpace(body.Project))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody(err.Error()))
			return
		}
		writeJSON(w, http.StatusOK, out)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
	}
}

func (s *Server) handleInsightsKB(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errBody("method not allowed"))
		return
	}
	if callerScope(r.Context()) == scopeGuest {
		writeJSON(w, http.StatusForbidden, errBody("forbidden: not shared"))
		return
	}
	if s.deps.InsightsCaptureKB == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody("insights kb capture unavailable"))
		return
	}
	var body struct {
		Topic            string `json:"topic"`
		Lesson           string `json:"lesson"`
		ReviewID         string `json:"review_id"`
		RecommendationID string `json:"recommendation_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&body); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errBody("request body too large"))
			return
		}
		writeJSON(w, http.StatusBadRequest, errBody("invalid json body"))
		return
	}
	body.Topic = strings.TrimSpace(body.Topic)
	body.Lesson = strings.TrimSpace(body.Lesson)
	if body.Topic == "" || body.Lesson == "" {
		writeJSON(w, http.StatusBadRequest, errBody("topic and lesson are required"))
		return
	}
	out, err := s.deps.InsightsCaptureKB(
		body.Topic,
		body.Lesson,
		strings.TrimSpace(body.ReviewID),
		strings.TrimSpace(body.RecommendationID),
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, out)
}
