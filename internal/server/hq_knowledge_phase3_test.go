package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestKBP3002ReviseAndHistoryOwnerOnlyAndConflictStatus(t *testing.T) {
	currentRev := "rev-1"
	enroll := NewEnrollManager(nil, nil)
	guest := enroll.MintGuest("guest", []string{"%1"}, []string{"%1"}, 0)
	guestTok := guest.Token

	s := New(Config{Token: "owner-tok"}, Deps{
		Enroll: enroll,
		HQKnowledgeRevise: func(req KnowledgeReviseRequest) (KnowledgeReviseResult, error) {
			if req.BaseRevision != currentRev {
				return KnowledgeReviseResult{}, fmt.Errorf("%w: stale rev %s", ErrKnowledgeConflict, req.BaseRevision)
			}
			currentRev = "rev-2"
			return KnowledgeReviseResult{
				ProposalID:      "prop-123",
				Committed:       true,
				Entries:         []string{req.ID},
				PendingCarriers: []string{req.ID},
			}, nil
		},
		HQKnowledgeHistory: func(id string, reveal bool) ([]byte, error) {
			return json.Marshal(map[string]any{
				"id": id,
				"revisions": []map[string]any{
					{"revision": "rev-2", "id": id, "at": 2000, "op": "supersede", "title": "After", "current": true, "body": map[bool]string{true: "secret", false: ""}[reveal]},
					{"revision": "rev-1", "id": id, "at": 1000, "op": "add", "title": "Before"},
				},
			})
		},
	})

	// Guest receives 403 on both revise and history.
	req := httptest.NewRequest(http.MethodPost, "/api/hq/knowledge/revise", bytes.NewBufferString(`{"id":"pitfalls/a","base_revision":"rev-1","title":"T","body":"B"}`))
	req.Header.Set("Authorization", "Bearer "+guestTok)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("guest revise: want 403, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/hq/knowledge/history?id=pitfalls/a", nil)
	req.Header.Set("Authorization", "Bearer "+guestTok)
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("guest history: want 403, got %d", rec.Code)
	}

	// Owner valid CAS revise returns 200 with pending_carriers.
	req = httptest.NewRequest(http.MethodPost, "/api/hq/knowledge/revise", bytes.NewBufferString(`{"id":"pitfalls/a","base_revision":"rev-1","title":"After","body":"Updated","why":"fix typo"}`))
	req.Header.Set("Authorization", "Bearer owner-tok")
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner revise: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var revResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &revResp); err != nil {
		t.Fatalf("decode revise response: %v", err)
	}
	if revResp["ok"] != true || revResp["proposal_id"] != "prop-123" {
		t.Fatalf("unexpected revise response: %+v", revResp)
	}

	// Owner stale CAS revise returns 409 Conflict.
	req = httptest.NewRequest(http.MethodPost, "/api/hq/knowledge/revise", bytes.NewBufferString(`{"id":"pitfalls/a","base_revision":"rev-1","title":"Stale","body":"Old"}`))
	req.Header.Set("Authorization", "Bearer owner-tok")
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale revise: want 409, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Owner history returns 200 with newest-first revisions, Cache-Control: no-store, and respects reveal param.
	req = httptest.NewRequest(http.MethodGet, "/api/hq/knowledge/history?id=pitfalls/a&reveal=1", nil)
	req.Header.Set("Authorization", "Bearer owner-tok")
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner history: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("history Cache-Control: want no-store, got %q", got)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"secret"`)) {
		t.Fatalf("expected revealed history body, got %s", rec.Body.String())
	}
}

func TestKBMH002EntryAndHistorySetNoStoreAndPropagateVaultLocked(t *testing.T) {
	s := New(Config{Token: "owner-tok"}, Deps{
		HQKnowledgeEntryWithReveal: func(id string, reveal bool) ([]byte, bool, error) {
			b, err := json.Marshal(map[string]any{
				"id":           id,
				"title":        "Vault secret",
				"body":         "",
				"sensitive":    true,
				"encrypted":    true,
				"vault_locked": reveal,
			})
			return b, true, err
		},
		HQKnowledgeHistory: func(id string, reveal bool) ([]byte, error) {
			return json.Marshal(map[string]any{"id": id, "revisions": []any{}})
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/hq/knowledge/entry?id=accounts/a&reveal=1", nil)
	req.Header.Set("Authorization", "Bearer owner-tok")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("entry want 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("entry Cache-Control: want no-store, got %q", got)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"vault_locked":true`)) {
		t.Fatalf("expected vault_locked:true in response, got %s", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/hq/knowledge/history?id=accounts/a", nil)
	req.Header.Set("Authorization", "Bearer owner-tok")
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("history Cache-Control: code=%d header=%q", rec.Code, rec.Header().Get("Cache-Control"))
	}
}
