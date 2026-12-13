package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/radar"
)

func TestReviewFlagEndpointOwnerAndGuestBoundaries(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := time.Unix(1700002000, 0)
	if err := radar.MarkReviewFlag("%12", radar.ReviewSourceAuto, now); err != nil {
		t.Fatal(err)
	}

	enroll := NewEnrollManager(nil, nil)
	share := NewShareManager(ShareState{Enabled: true}, nil)
	guestDev := enroll.MintGuest("Guest Link", []string{"%12"}, nil, 0)
	guestTok := guestDev.Token
	pairedDev, ok := enroll.Redeem(enroll.Mint(), "Phone")
	if !ok {
		t.Fatal("Redeem paired device failed")
	}
	pairedTok := pairedDev.Token

	var alerts []Alert
	s := New(Config{Token: "owner-tok"}, Deps{
		Enroll: enroll,
		Share:  share,
		AgentsJSON: func() ([]byte, error) {
			panes := []radar.Pane{{PaneID: "%12", Agent: "Claude Code", Status: "idle", Loc: "dev:0.0"}}
			radar.ApplyReviewFlags(panes, nil)
			return radar.AgentsJSONBytesFromPanes(panes)
		},
		OnAlert: func(a Alert) {
			alerts = append(alerts, a)
		},
	})
	h := s.Handler()

	// Guest GET /api/agents strips needs_review, review_source, and review_at.
	req := httptest.NewRequest(http.MethodGet, "/api/agents", nil)
	req.Header.Set("Authorization", "Bearer "+guestTok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("guest GET /api/agents status = %d", rec.Code)
	}
	var guestRows []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &guestRows); err != nil || len(guestRows) != 1 {
		t.Fatalf("guest rows decode: err=%v body=%s", err, rec.Body.String())
	}
	for _, forbidden := range []string{"needs_review", "review_source", "review_at"} {
		if _, present := guestRows[0][forbidden]; present {
			t.Fatalf("guest /api/agents leaked %s: %+v", forbidden, guestRows[0])
		}
	}

	// Owner GET /api/agents sees review flag fields.
	req = httptest.NewRequest(http.MethodGet, "/api/agents", nil)
	req.Header.Set("Authorization", "Bearer owner-tok")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var ownerRows []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &ownerRows); err != nil || len(ownerRows) != 1 {
		t.Fatalf("owner rows decode: err=%v body=%s", err, rec.Body.String())
	}
	if ownerRows[0]["needs_review"] != true || ownerRows[0]["review_source"] != "auto" {
		t.Fatalf("owner /api/agents missing review fields: %+v", ownerRows[0])
	}

	// Guest POST /api/review-flag is rejected with 403 Forbidden.
	post := func(tok, method string, body any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/api/review-flag", bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer "+tok)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := post(guestTok, http.MethodPost, map[string]string{"pane": "%12", "action": "clear"}); w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for guest POST /api/review-flag, got %d", w.Code)
	}
	if _, ok := radar.ReadReviewFlag("%12"); !ok {
		t.Fatalf("guest 403 must not mutate host review flag")
	}

	// Method and input validation.
	if w := post("owner-tok", http.MethodGet, nil); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET, got %d", w.Code)
	}
	if w := post("owner-tok", http.MethodPost, map[string]string{"pane": "bad", "action": "mark"}); w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid pane, got %d", w.Code)
	}
	if w := post("owner-tok", http.MethodPost, map[string]string{"pane": "%12", "action": "unknown"}); w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid action, got %d", w.Code)
	}

	// Paired device auto_clear clears auto flag and bumps SSE rev with zero alerts.
	revBefore := s.hub.currentRev()
	if w := post(pairedTok, http.MethodPost, map[string]string{"pane": "%12", "action": "auto_clear"}); w.Code != http.StatusOK {
		t.Fatalf("paired auto_clear status = %d body=%s", w.Code, w.Body.String())
	}
	if _, ok := radar.ReadReviewFlag("%12"); ok {
		t.Fatalf("expected %%12 auto flag cleared")
	}
	if s.hub.currentRev() <= revBefore {
		t.Fatalf("expected SSE agents rev to bump on auto_clear")
	}

	// Owner mark sets manual; auto_clear preserves manual; clear_all removes all.
	if w := post("owner-tok", http.MethodPost, map[string]string{"pane": "%12", "action": "mark"}); w.Code != http.StatusOK {
		t.Fatalf("owner mark status = %d", w.Code)
	}
	if w := post("owner-tok", http.MethodPost, map[string]string{"pane": "%12", "action": "auto_clear"}); w.Code != http.StatusOK {
		t.Fatalf("owner auto_clear on manual status = %d", w.Code)
	}
	if f, ok := radar.ReadReviewFlag("%12"); !ok || f.Source != radar.ReviewSourceManual {
		t.Fatalf("expected manual flag preserved after auto_clear, got %+v ok=%v", f, ok)
	}
	if w := post("owner-tok", http.MethodPost, map[string]string{"action": "clear_all"}); w.Code != http.StatusOK {
		t.Fatalf("owner clear_all status = %d", w.Code)
	}
	if flags := radar.ReadReviewFlags(nil); len(flags) != 0 {
		t.Fatalf("expected all flags cleared, got %+v", flags)
	}
	if len(alerts) != 0 {
		t.Fatalf("review-flag mutations must never emit alerts/pushes, got %+v", alerts)
	}
}
