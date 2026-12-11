package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestINS003_InsightsEndpointsOwnerAllowedGuestForbidden(t *testing.T) {
	var gotDays int
	var gotAgent, gotProject string
	var gotRefresh, gotFrictionOnly bool
	var gotLimit int

	enroll := NewEnrollManager(nil, nil)
	guestTok := enroll.MintGuest("guest", []string{"%1"}, nil, 0).Token

	s := New(Config{Addr: "127.0.0.1:0", Token: testToken}, Deps{
		Enroll: enroll,
		Insights: func(days int, agent, project string, refresh bool) (any, error) {
			gotDays, gotAgent, gotProject, gotRefresh = days, agent, project, refresh
			return map[string]any{"days": days, "summary": map[string]any{"prompts": 42}}, nil
		},
		InsightsSessions: func(days int, agent, project string, frictionOnly bool, limit int) (any, error) {
			gotDays, gotAgent, gotProject, gotFrictionOnly, gotLimit = days, agent, project, frictionOnly, limit
			return map[string]any{"total": 1, "sessions": []any{}}, nil
		},
	})
	h := s.Handler()

	// Owner GET /api/insights
	req := httptest.NewRequest(http.MethodGet, "/api/insights?days=7&agent=codex&project=gtmux&refresh=1", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner /api/insights status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if gotDays != 7 || gotAgent != "codex" || gotProject != "gtmux" || !gotRefresh {
		t.Fatalf("unexpected params: days=%d agent=%q project=%q refresh=%v", gotDays, gotAgent, gotProject, gotRefresh)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}

	// Owner GET /api/insights/sessions
	req2 := httptest.NewRequest(http.MethodGet, "/api/insights/sessions?days=14&friction_only=1&limit=25", nil)
	req2.Header.Set("Authorization", "Bearer "+testToken)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("owner /api/insights/sessions status = %d, want 200", rec2.Code)
	}
	if gotDays != 14 || !gotFrictionOnly || gotLimit != 25 {
		t.Fatalf("unexpected sessions params: days=%d frictionOnly=%v limit=%d", gotDays, gotFrictionOnly, gotLimit)
	}

	// Guest token must receive 403 on both routes.
	for _, path := range []string{"/api/insights", "/api/insights/sessions"} {
		greq := httptest.NewRequest(http.MethodGet, path, nil)
		greq.Header.Set("Authorization", "Bearer "+guestTok)
		grec := httptest.NewRecorder()
		h.ServeHTTP(grec, greq)
		if grec.Code != http.StatusForbidden {
			t.Fatalf("guest %s status = %d, want 403", path, grec.Code)
		}
	}
}

func TestINS2_003_InsightsReviewAndKBEndpointsAuth(t *testing.T) {
	var gotTopic, gotLesson, gotRecID string
	var gotDays int

	enroll := NewEnrollManager(nil, nil)
	guestTok := enroll.MintGuest("guest", []string{"%1"}, nil, 0).Token

	s := New(Config{Addr: "127.0.0.1:0", Token: testToken}, Deps{
		Enroll: enroll,
		InsightsLatestReview: func() (any, error) {
			return map[string]any{"id": "rev-1", "headline": "Cached review"}, nil
		},
		InsightsGenerateReview: func(days int, agent, project string) (any, error) {
			gotDays = days
			return map[string]any{"id": "rev-2", "days": days, "redacted_hits": 2}, nil
		},
		InsightsCaptureKB: func(topic, lesson, reviewID, recID string) (any, error) {
			gotTopic, gotLesson, gotRecID = topic, lesson, recID
			return map[string]any{"ok": true, "saved_to_kb": true}, nil
		},
	})
	h := s.Handler()

	// Owner GET /api/insights/review
	reqGet := httptest.NewRequest(http.MethodGet, "/api/insights/review", nil)
	reqGet.Header.Set("Authorization", "Bearer "+testToken)
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("owner GET /api/insights/review = %d, want 200", recGet.Code)
	}

	// Owner POST /api/insights/review
	reqPost := httptest.NewRequest(http.MethodPost, "/api/insights/review", bytes.NewBufferString(`{"days":14,"agent":"codex"}`))
	reqPost.Header.Set("Authorization", "Bearer "+testToken)
	recPost := httptest.NewRecorder()
	h.ServeHTTP(recPost, reqPost)
	if recPost.Code != http.StatusOK || gotDays != 14 {
		t.Fatalf("owner POST /api/insights/review = %d days=%d, want 200/14", recPost.Code, gotDays)
	}

	// Owner POST /api/insights/kb
	reqKB := httptest.NewRequest(http.MethodPost, "/api/insights/kb", bytes.NewBufferString(`{"topic":"workflow","lesson":"Include file paths","review_id":"rev-2","recommendation_id":"rec-1"}`))
	reqKB.Header.Set("Authorization", "Bearer "+testToken)
	recKB := httptest.NewRecorder()
	h.ServeHTTP(recKB, reqKB)
	if recKB.Code != http.StatusOK || gotTopic != "workflow" || gotLesson != "Include file paths" || gotRecID != "rec-1" {
		t.Fatalf("owner POST /api/insights/kb = %d topic=%q lesson=%q rec=%q", recKB.Code, gotTopic, gotLesson, gotRecID)
	}

	// Owner POST /api/insights/kb rejects missing fields with 400.
	reqBad := httptest.NewRequest(http.MethodPost, "/api/insights/kb", bytes.NewBufferString(`{"topic":""}`))
	reqBad.Header.Set("Authorization", "Bearer "+testToken)
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("bad /api/insights/kb = %d, want 400", recBad.Code)
	}

	// Guest token must receive 403 on GET/POST /api/insights/review and POST /api/insights/kb.
	cases := []struct{ method, path, body string }{
		{http.MethodGet, "/api/insights/review", ""},
		{http.MethodPost, "/api/insights/review", `{"days":30}`},
		{http.MethodPost, "/api/insights/kb", `{"topic":"workflow","lesson":"x"}`},
	}
	for _, tc := range cases {
		greq := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
		greq.Header.Set("Authorization", "Bearer "+guestTok)
		grec := httptest.NewRecorder()
		h.ServeHTTP(grec, greq)
		if grec.Code != http.StatusForbidden {
			t.Fatalf("guest %s %s = %d, want 403", tc.method, tc.path, grec.Code)
		}
	}
}

func TestR3H001_InsightsEndpointsClampHugeDays(t *testing.T) {
	var gotInsightsDays, gotSessionsDays, gotReviewDays int
	s := New(Config{Addr: "127.0.0.1:0", Token: testToken}, Deps{
		Insights: func(days int, agent, project string, refresh bool) (any, error) {
			gotInsightsDays = days
			return map[string]any{"days": days}, nil
		},
		InsightsSessions: func(days int, agent, project string, frictionOnly bool, limit int) (any, error) {
			gotSessionsDays = days
			return map[string]any{"total": 0, "sessions": []any{}}, nil
		},
		InsightsGenerateReview: func(days int, agent, project string) (any, error) {
			gotReviewDays = days
			return map[string]any{"days": days}, nil
		},
	})
	h := s.Handler()

	// Huge in-range int64 days on GET /api/insights.
	req := httptest.NewRequest(http.MethodGet, "/api/insights?days=999999999", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || gotInsightsDays != maxInsightsDays {
		t.Fatalf("GET /api/insights?days=999999999 => status=%d days=%d, want 200/%d", rec.Code, gotInsightsDays, maxInsightsDays)
	}

	// Overflowing decimal string on GET /api/insights/sessions.
	req2 := httptest.NewRequest(http.MethodGet, "/api/insights/sessions?days=99999999999999999999999", nil)
	req2.Header.Set("Authorization", "Bearer "+testToken)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || gotSessionsDays != maxInsightsDays {
		t.Fatalf("GET /api/insights/sessions overflow => status=%d days=%d, want 200/%d", rec2.Code, gotSessionsDays, maxInsightsDays)
	}

	// Huge days on POST /api/insights/review.
	req3 := httptest.NewRequest(http.MethodPost, "/api/insights/review", bytes.NewBufferString(`{"days":999999999}`))
	req3.Header.Set("Authorization", "Bearer "+testToken)
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK || gotReviewDays != maxInsightsDays {
		t.Fatalf("POST /api/insights/review huge days => status=%d days=%d, want 200/%d", rec3.Code, gotReviewDays, maxInsightsDays)
	}
}
