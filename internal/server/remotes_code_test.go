package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/connect"
)

func TestC2GC006APIRemotesAddTargetWithCodeRedeemsOwnerAndRejectsGuest(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ownerTok := "api-owner-secret"
	guestTok := "api-guest-secret"
	redeemCalls := 0

	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/enroll":
			redeemCalls++
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			switch body["enrollCode"] {
			case "OWNER-API":
				writeJSON(w, http.StatusOK, map[string]string{"token": ownerTok, "serverName": "vps1"})
			case "GUEST-API":
				writeJSON(w, http.StatusOK, map[string]string{"token": guestTok, "serverName": "vps1"})
			default:
				w.WriteHeader(http.StatusUnauthorized)
			}
		case "/api/share":
			switch r.Header.Get("Authorization") {
			case "Bearer " + ownerTok:
				writeJSON(w, http.StatusOK, map[string]any{"all": true, "input": true})
			case "Bearer " + guestTok:
				writeJSON(w, http.StatusOK, map[string]any{"all": false, "input": false})
			default:
				w.WriteHeader(http.StatusUnauthorized)
			}
		case "/api/addresses":
			writeJSON(w, http.StatusOK, map[string]any{"addresses": []string{}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer remoteSrv.Close()

	srv := New(Config{Token: testToken, ServerName: "LocalMac"}, Deps{})
	h := srv.Handler()
	postRemotes := func(payload map[string]string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/remotes", bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+testToken)
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	// 1. Explicit guest fragment is rejected with 400 before redeeming.
	if rr := postRemotes(map[string]string{"target": remoteSrv.URL + "/#code=GUEST-API"}); rr.Code != http.StatusBadRequest {
		t.Fatalf("explicit #code= status = %d (%s), want 400", rr.Code, rr.Body.String())
	}
	if redeemCalls != 0 {
		t.Fatalf("explicit guest link redeemed code (%d calls)", redeemCalls)
	}

	// 2. Plain target + guest code redeems and is rejected with 403 at !capResp.All.
	if rr := postRemotes(map[string]string{"target": remoteSrv.URL, "code": "GUEST-API"}); rr.Code != http.StatusForbidden {
		t.Fatalf("guest target+code status = %d (%s), want 403", rr.Code, rr.Body.String())
	}
	if len(connect.ListRemotes()) != 0 {
		t.Fatalf("guest code saved remote: %+v", connect.ListRemotes())
	}

	// 3. Plain target + owner code redeems and persists remote.
	rr := postRemotes(map[string]string{"target": remoteSrv.URL, "code": "OWNER-API"})
	if rr.Code != http.StatusOK {
		t.Fatalf("owner target+code status = %d (%s), want 200", rr.Code, rr.Body.String())
	}
	remotes := connect.ListRemotes()
	if len(remotes) != 1 || remotes[0].ID != "vps1" {
		t.Fatalf("expected saved remote vps1, got %+v", remotes)
	}
}
