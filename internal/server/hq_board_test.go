package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSBP001_HandleHQBoardStructuredNoStoreAndMethodGuard(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	s := New(Config{Token: "owner"}, Deps{
		HQBoardJSON: func() ([]byte, error) {
			return json.Marshal(map[string]any{
				"exists":     true,
				"updated_at": 1760000000,
				"text":       "# Board",
				"structured": map[string]any{
					"version": 1,
					"fleet":   map[string]any{"decisions": 1, "total_live": 3},
				},
			})
		},
	})

	// GET returns 200 with Cache-Control: no-store and additive structured field.
	req := httptest.NewRequest(http.MethodGet, "/api/hq/board", nil)
	req.Header.Set("Authorization", "Bearer owner")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", cc)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if body["exists"] != true || body["text"] != "# Board" || body["structured"] == nil {
		t.Fatalf("unexpected board payload: %+v", body)
	}

	// POST is rejected with 405 Method Not Allowed.
	postReq := httptest.NewRequest(http.MethodPost, "/api/hq/board", nil)
	postReq.Header.Set("Authorization", "Bearer owner")
	pw := httptest.NewRecorder()
	s.Handler().ServeHTTP(pw, postReq)
	if pw.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on POST /api/hq/board, got %d", pw.Code)
	}
}
