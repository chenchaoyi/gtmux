package server

import (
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
