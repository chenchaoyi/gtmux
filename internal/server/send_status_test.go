package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUSU001SendStatusHandlerEnforcesScopeAndReturnsDeliveryState(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	enroll := NewEnrollManager(nil, nil)
	share := NewShareManager(ShareState{}, nil)
	srv := New(Config{Token: testToken}, Deps{
		Enroll: enroll,
		Share:  share,
		SendStatus: func(id, sendID string) (string, InputReceipt) {
			if id == "%9" && sendID == "s-confirmed" {
				return "confirmed", InputReceipt{State: "accepted", SendID: sendID}
			}
			if id == "%9" && sendID == "s-flight" {
				return "in_flight", InputReceipt{SendID: sendID}
			}
			return "unknown", InputReceipt{SendID: sendID}
		},
	})
	h := srv.Handler()
	guestReadOnly := enroll.MintGuest("guest-ro", []string{"%9"}, nil, 0).Token
	guestWithInput := enroll.MintGuest("guest-rw", []string{"%9"}, []string{"%9"}, 0).Token

	// Missing parameters -> 400
	req := httptest.NewRequest(http.MethodGet, "/api/send/status?id=%259", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing send_id: got %d", rec.Code)
	}

	// Guest without input enabled -> 403
	req = httptest.NewRequest(http.MethodGet, "/api/send/status?id=%259&send_id=s-confirmed", nil)
	req.Header.Set("Authorization", "Bearer "+guestReadOnly)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("read-only guest: got %d", rec.Code)
	}

	// Guest with input share enabled -> confirmed
	on := true
	share.SetConfig(&on, &[]string{"%9"}, nil)
	req = httptest.NewRequest(http.MethodGet, "/api/send/status?id=%259&send_id=s-confirmed", nil)
	req.Header.Set("Authorization", "Bearer "+guestWithInput)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("confirmed: got %d", rec.Code)
	}
	var body sendStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "confirmed" || body.SendID != "s-confirmed" || body.Delivery == nil || body.Delivery.State != "accepted" {
		t.Fatalf("unexpected confirmed body: %+v", body)
	}

	// Owner -> in_flight
	req = httptest.NewRequest(http.MethodGet, "/api/send/status?id=%259&send_id=s-flight", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("in_flight: got %d", rec.Code)
	}
	body = sendStatusResponse{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "in_flight" || body.Delivery != nil {
		t.Fatalf("unexpected in_flight body: %+v", body)
	}

	// Owner -> unknown
	req = httptest.NewRequest(http.MethodGet, "/api/send/status?id=%259&send_id=s-missing", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unknown: got %d", rec.Code)
	}
	body = sendStatusResponse{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "unknown" || body.Delivery != nil {
		t.Fatalf("unexpected unknown body: %+v", body)
	}
}
