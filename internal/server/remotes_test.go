package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestRemotesCRUDAndOwnerProxy verifies SSD-002: owner-only /api/remotes CRUD
// and /api/remote/<id>/api/* reverse proxying deny share guests, inject the
// remote's owner token without leaking it, block recursive/non-API paths, and
// forward HTTP + SSE cleanly.
func TestRemotesCRUDAndOwnerProxy(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	// Fake remote gtmux server that answers enroll, share, addresses, agents, and SSE events.
	remoteTok := "remote-owner-secret-token-xyz"
	var sawRemoteAuth string
	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/enroll":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["enrollCode"] != "PAIR-1234" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"token": remoteTok, "serverName": "bwh"})
		case "/api/share":
			if r.Header.Get("Authorization") != "Bearer "+remoteTok {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"all": true, "input": true, "panes": []string{}, "view_panes": []string{}})
		case "/api/addresses":
			writeJSON(w, http.StatusOK, map[string]any{"addresses": []string{}})
		case "/api/agents":
			sawRemoteAuth = r.Header.Get("Authorization")
			if sawRemoteAuth != "Bearer "+remoteTok {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			writeJSON(w, http.StatusOK, []map[string]any{
				{"pane_id": "%7", "agent": "Codex", "status": "waiting"},
				{"pane_id": "%8", "agent": "Claude", "status": "idle"},
			})
		case "/api/events":
			if r.Header.Get("Authorization") != "Bearer "+remoteTok {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "event: agents\ndata: []\n\n")
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer remoteSrv.Close()

	enroll := NewEnrollManager(nil, nil)
	share := NewShareManager(ShareState{}, nil)
	share.OnBroadcast(enroll.BroadcastGuestScopes)
	on := true
	share.SetConfig(&on, nil, nil)
	guest := enroll.MintGuest("guest", []string{"%1"}, []string{"%1"}, 0)
	srv := New(Config{Token: "local-owner-tok", ServerName: "MyMac"}, Deps{Enroll: enroll, Share: share})
	h := srv.Handler()

	doReq := func(method, path, tok string, body any) *httptest.ResponseRecorder {
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req := httptest.NewRequest(method, path, rdr)
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	// 1. Share guest is forbidden from listing, adding, or proxying remotes.
	if rr := doReq(http.MethodGet, "/api/remotes", guest.Token, nil); rr.Code != http.StatusForbidden {
		t.Fatalf("guest GET /api/remotes = %d, want 403", rr.Code)
	}
	if rr := doReq(http.MethodPost, "/api/remotes", guest.Token, map[string]string{"target": remoteSrv.URL}); rr.Code != http.StatusForbidden {
		t.Fatalf("guest POST /api/remotes = %d, want 403", rr.Code)
	}
	if rr := doReq(http.MethodGet, "/api/remote/bwh/api/agents", guest.Token, nil); rr.Code != http.StatusForbidden {
		t.Fatalf("guest GET /api/remote/... = %d, want 403", rr.Code)
	}

	// 2. Owner adds remote via pair link -> redeems code, captures serverName, never leaks token.
	addRR := doReq(http.MethodPost, "/api/remotes", "local-owner-tok", map[string]string{
		"target": remoteSrv.URL + "/#c=PAIR-1234",
	})
	if addRR.Code != http.StatusOK {
		t.Fatalf("owner POST /api/remotes = %d (%s)", addRR.Code, addRR.Body.String())
	}
	if strings.Contains(addRR.Body.String(), remoteTok) {
		t.Fatalf("POST /api/remotes leaked remote token: %s", addRR.Body.String())
	}

	// 3. Owner GET /api/remotes?probe=1 reports online status & waiting count without token.
	listRR := doReq(http.MethodGet, "/api/remotes?probe=1", "local-owner-tok", nil)
	if listRR.Code != http.StatusOK {
		t.Fatalf("owner GET /api/remotes?probe=1 = %d (%s)", listRR.Code, listRR.Body.String())
	}
	if strings.Contains(listRR.Body.String(), remoteTok) {
		t.Fatalf("GET /api/remotes leaked remote token: %s", listRR.Body.String())
	}
	var listResp remotesListResponse
	if err := json.Unmarshal(listRR.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if listResp.Local.Name != "MyMac" || len(listResp.Remotes) != 1 {
		t.Fatalf("unexpected list response: %+v", listResp)
	}
	if !listResp.Remotes[0].Online || listResp.Remotes[0].Waiting != 1 || listResp.Remotes[0].Total != 2 {
		t.Fatalf("expected probed online remote with 1 waiting/2 total, got %+v", listResp.Remotes[0])
	}

	// 4. Owner proxy forwards /api/agents and SSE /api/events with remote bearer token.
	proxyRR := doReq(http.MethodGet, "/api/remote/bwh/api/agents", "local-owner-tok", nil)
	if proxyRR.Code != http.StatusOK || !strings.Contains(proxyRR.Body.String(), "%7") {
		t.Fatalf("proxy GET agents = %d (%s)", proxyRR.Code, proxyRR.Body.String())
	}
	if sawRemoteAuth != "Bearer "+remoteTok {
		t.Fatalf("upstream saw auth %q, want remote bearer token", sawRemoteAuth)
	}
	sseRR := doReq(http.MethodGet, "/api/remote/bwh/api/events", "local-owner-tok", nil)
	if sseRR.Code != http.StatusOK || !strings.Contains(sseRR.Body.String(), "event: agents") {
		t.Fatalf("proxy SSE events = %d (%s)", sseRR.Code, sseRR.Body.String())
	}

	// 5. Security guards: unknown remote -> 404, non-API -> 404, recursive proxy -> 400.
	if rr := doReq(http.MethodGet, "/api/remote/unknown/api/agents", "local-owner-tok", nil); rr.Code != http.StatusNotFound {
		t.Fatalf("unknown remote = %d, want 404", rr.Code)
	}
	if rr := doReq(http.MethodGet, "/api/remote/bwh/etc/passwd", "local-owner-tok", nil); rr.Code != http.StatusNotFound {
		t.Fatalf("non-API proxy path = %d, want 404", rr.Code)
	}
	if rr := doReq(http.MethodGet, "/api/remote/bwh/api/remote/other/api/agents", "local-owner-tok", nil); rr.Code != http.StatusBadRequest {
		t.Fatalf("recursive proxy = %d, want 400", rr.Code)
	}

	// 6. Owner rename & delete.
	if rr := doReq(http.MethodPatch, "/api/remotes", "local-owner-tok", map[string]string{"id": "bwh", "name": "BWH VPS"}); rr.Code != http.StatusOK {
		t.Fatalf("PATCH /api/remotes = %d (%s)", rr.Code, rr.Body.String())
	}
	if rr := doReq(http.MethodDelete, "/api/remotes?id=bwh", "local-owner-tok", nil); rr.Code != http.StatusOK {
		t.Fatalf("DELETE /api/remotes = %d (%s)", rr.Code, rr.Body.String())
	}
}
