package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/connect"
)

func TestC2GC006RemotesAddURLWithCodeRedeemsOwnerAndRejectsGuest(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ownerTok := "owner-tok-url-code"
	guestTok := "guest-tok-url-code"
	redeemCalls := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/enroll":
			redeemCalls++
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			switch body["enrollCode"] {
			case "OWNER-CODE":
				_ = json.NewEncoder(w).Encode(map[string]string{"token": ownerTok, "serverName": "studio"})
			case "GUEST-CODE":
				_ = json.NewEncoder(w).Encode(map[string]string{"token": guestTok, "serverName": "studio"})
			default:
				w.WriteHeader(http.StatusUnauthorized)
			}
		case "/api/share":
			switch r.Header.Get("Authorization") {
			case "Bearer " + ownerTok:
				_ = json.NewEncoder(w).Encode(map[string]any{"all": true, "input": true})
			case "Bearer " + guestTok:
				_ = json.NewEncoder(w).Encode(map[string]any{"all": false, "input": false})
			default:
				w.WriteHeader(http.StatusUnauthorized)
			}
		case "/api/addresses":
			_ = json.NewEncoder(w).Encode(map[string]any{"addresses": []string{}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	// 1. Explicit guest share link fragments are refused before redemption.
	if rc := cmdRemotes([]string{"add", srv.URL + "/#code=GUEST-CODE"}); rc != 2 {
		t.Fatalf("explicit #code= share link rc = %d, want 2", rc)
	}
	if rc := cmdRemotes([]string{"add", srv.URL + "/#g=" + guestTok}); rc != 2 {
		t.Fatalf("explicit #g= share link rc = %d, want 2", rc)
	}
	if redeemCalls != 0 {
		t.Fatalf("explicit guest links must not redeem, saw %d calls", redeemCalls)
	}

	// 2. Bare URL + --code with a guest share code is rejected at GET /api/share (!all) without saving.
	if rc := cmdRemotes([]string{"add", srv.URL, "--code", "GUEST-CODE"}); rc != 1 {
		t.Fatalf("guest --code rc = %d, want 1", rc)
	}
	if got := connect.ListRemotes(); len(got) != 0 {
		t.Fatalf("guest code saved a remote: %+v", got)
	}

	// 3. Bare URL + --code with an owner pairing code succeeds and persists the remote.
	if rc := cmdRemotes([]string{"add", srv.URL, "--code", "OWNER-CODE"}); rc != 0 {
		t.Fatalf("owner --code rc = %d, want 0", rc)
	}
	got := connect.ListRemotes()
	if len(got) != 1 || got[0].ID != "studio" || got[0].Name != "studio" {
		t.Fatalf("expected persisted remote studio, got %+v", got)
	}
}
