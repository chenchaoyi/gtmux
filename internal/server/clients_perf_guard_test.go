package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPerfGuardHubClientsHeartbeatThrottledAndResourceEndpointOwnerOnly(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	h := newHub(func() []AgentStatus { return nil }, time.Hour, nil)
	h.now = func() time.Time { return now }

	emissions := 0
	h.onClients = func([]ClientInfo) { emissions++ }

	ch := h.subscribe(ClientInfo{Kind: "phone", Name: "Owner iPhone", ConnectedAt: 1})
	if emissions != 1 {
		t.Fatalf("subscribe emissions = %d, want 1", emissions)
	}

	// First tick establishes the heartbeat timestamp; subsequent ticks inside
	// clientsHeartbeatInterval must emit zero redundant writes.
	h.tick()
	if emissions != 2 {
		t.Fatalf("initial heartbeat emissions = %d, want 2", emissions)
	}
	for i := 0; i < 3; i++ {
		now = now.Add(1500 * time.Millisecond)
		h.tick()
	}
	if emissions != 2 {
		t.Fatalf("throttled ticks emitted %d total (want 2, zero redundant inside 5s)", emissions)
	}

	// Advancing past clientsHeartbeatInterval emits once more.
	now = now.Add(time.Second)
	h.tick()
	if emissions != 3 {
		t.Fatalf("post-interval heartbeat emissions = %d, want 3", emissions)
	}

	// Disconnect emits immediately regardless of the heartbeat window.
	h.unsubscribe(ch)
	if emissions != 4 {
		t.Fatalf("unsubscribe emissions = %d, want 4", emissions)
	}

	// Owner-only GET /api/resource: 200 for owner, 403 for guest, 503 when unwired.
	t.Setenv("HOME", t.TempDir())
	payload := `{"machine":{"tier":"normal","disk_use_pct":40}}`
	enroll := NewEnrollManager(nil, nil)
	guestTok := enroll.MintGuest("g", nil, nil, 0).Token
	srv := New(Config{Token: "owner-tok"}, Deps{
		Enroll:       enroll,
		ResourceJSON: func() ([]byte, error) { return []byte(payload), nil },
	})
	handler := srv.Handler()

	ownerReq := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
	ownerReq.Header.Set("Authorization", "Bearer owner-tok")
	ownerRes := httptest.NewRecorder()
	handler.ServeHTTP(ownerRes, ownerReq)
	if ownerRes.Code != http.StatusOK || ownerRes.Body.String() != payload {
		t.Fatalf("owner GET /api/resource = %d %q, want 200 %q", ownerRes.Code, ownerRes.Body.String(), payload)
	}

	guestReq := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
	guestReq.Header.Set("Authorization", "Bearer "+guestTok)
	guestRes := httptest.NewRecorder()
	handler.ServeHTTP(guestRes, guestReq)
	if guestRes.Code != http.StatusForbidden {
		t.Fatalf("guest GET /api/resource = %d, want 403", guestRes.Code)
	}

	unwired := New(Config{Token: "owner-tok"}, Deps{}).Handler()
	unwiredRes := httptest.NewRecorder()
	unwired.ServeHTTP(unwiredRes, ownerReq)
	if unwiredRes.Code != http.StatusServiceUnavailable {
		t.Fatalf("unwired GET /api/resource = %d, want 503", unwiredRes.Code)
	}
}
