package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/connect"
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

func TestRemoteProxyFailoverAndUpstream401Isolation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Cleanup(connect.AllowInsecureAltsForTest())

	// Dead primary URL (closed test server).
	deadSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := deadSrv.URL
	deadSrv.Close()

	// Healthy alternate URL.
	altTok := "alt-remote-secret-token"
	altSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+altTok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		writeJSON(w, http.StatusOK, []map[string]any{
			{"pane_id": "%9", "agent": "Claude", "status": "working"},
		})
	}))
	defer altSrv.Close()

	// Revoked remote returning 401.
	revokedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "revoked"})
	}))
	defer revokedSrv.Close()

	entryFailover, err := connect.SaveRemote(deadURL, altTok, "alt-host", []string{altSrv.URL})
	if err != nil {
		t.Fatalf("SaveRemote failover: %v", err)
	}
	entryRevoked, err := connect.SaveRemote(revokedSrv.URL, "stale-tok", "revoked-host", nil)
	if err != nil {
		t.Fatalf("SaveRemote revoked: %v", err)
	}

	local := New(Config{Token: "local-owner-tok", ServerName: "MyMac"}, Deps{})
	h := local.Handler()
	doReq := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer local-owner-tok")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	// 1. Proxy fails over from dead primary URL to healthy alt URL.
	proxyRR := doReq(http.MethodGet, "/api/remote/"+entryFailover.ID+"/api/agents")
	if proxyRR.Code != http.StatusOK || !strings.Contains(proxyRR.Body.String(), "%9") {
		t.Fatalf("failover proxy = %d (%s), want 200 with %%9", proxyRR.Code, proxyRR.Body.String())
	}

	// 2. Probe also fails over to alt URL and reports online=true.
	probeRR := doReq(http.MethodGet, "/api/remotes?probe=1")
	if probeRR.Code != http.StatusOK {
		t.Fatalf("probe = %d (%s)", probeRR.Code, probeRR.Body.String())
	}
	var listResp remotesListResponse
	if err := json.Unmarshal(probeRR.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode probe: %v", err)
	}
	var sawAltOnline bool
	for _, r := range listResp.Remotes {
		if r.ID == entryFailover.ID && r.Online && r.Working == 1 {
			sawAltOnline = true
		}
	}
	if !sawAltOnline {
		t.Fatalf("expected failover remote online via alt URL, got %+v", listResp.Remotes)
	}

	// 3. Upstream 401 is translated to 502 so local browser never clears its owner token.
	revokedRR := doReq(http.MethodGet, "/api/remote/"+entryRevoked.ID+"/api/agents")
	if revokedRR.Code != http.StatusBadGateway {
		t.Fatalf("upstream 401 proxy status = %d (%s), want 502", revokedRR.Code, revokedRR.Body.String())
	}
	if !strings.Contains(revokedRR.Body.String(), `"remote_auth_error":true`) {
		t.Fatalf("upstream 401 body = %s, want remote_auth_error marker", revokedRR.Body.String())
	}
}

func TestRemoteProbeReusesKeepAliveTransportAndBudget(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if remoteProbeTimeoutSingle < 8*time.Second {
		t.Fatalf("remoteProbeTimeoutSingle = %v, want >= 8s for slow cold TLS handshakes", remoteProbeTimeoutSingle)
	}

	var mu sync.Mutex
	seenConns := make(map[string]struct{})
	remoteSrv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, []map[string]any{{"pane_id": "%1", "status": "idle"}})
	}))
	remoteSrv.Config.ConnState = func(c net.Conn, st http.ConnState) {
		if st == http.StateNew {
			mu.Lock()
			seenConns[c.RemoteAddr().String()] = struct{}{}
			mu.Unlock()
		}
	}
	remoteSrv.Start()
	defer remoteSrv.Close()

	if _, err := connect.SaveRemote(remoteSrv.URL, "keepalive-tok", "bwh", nil); err != nil {
		t.Fatalf("SaveRemote: %v", err)
	}
	local := New(Config{Token: "local-owner-tok", ServerName: "MyMac"}, Deps{})
	h := local.Handler()
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/remotes?probe=1", nil)
		req.Header.Set("Authorization", "Bearer local-owner-tok")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("probe %d = %d (%s)", i, rr.Code, rr.Body.String())
		}
	}
	mu.Lock()
	connCount := len(seenConns)
	mu.Unlock()
	if connCount != 1 {
		t.Fatalf("consecutive probes opened %d TCP connections, want 1 reused keep-alive connection", connCount)
	}
}
