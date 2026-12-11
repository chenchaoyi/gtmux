package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/connect"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/gorilla/websocket"
)

func TestR1H001_UnregisterByDeviceEndsLiveActivityAndPushToStartSkipsUnattributed(t *testing.T) {
	t.Run("unregister_by_device_dispatches_live_activity_end", func(t *testing.T) {
		relay := &fakeRelay{}
		pm := NewPushManager(relay, []DeviceToken{
			{Token: "alert-dev-1", Platform: "ios", Env: "production", DeviceID: "dev-1"},
		}, nil, "Studio", nil)
		pm.RegisterActivityFor("act-dev-1", "production", "dev-1")

		removed := pm.UnregisterByDevice("dev-1")
		if removed != 1 {
			t.Fatalf("UnregisterByDevice removed = %d, want 1", removed)
		}

		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			for _, it := range relay.intents() {
				if it.LiveActivity && it.Token == "act-dev-1" && it.Event == "end" {
					return
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("expected Live Activity end push for revoked device token act-dev-1, got %+v", relay.intents())
	})

	t.Run("push_to_start_skips_unattributed_tokens", func(t *testing.T) {
		relay := &fakeRelay{}
		pm := NewPushManager(relay, []DeviceToken{
			{Token: "unattr-alert", Platform: "ios", Env: "production", ActivityStartToken: "start-unattr"},
			{Token: "attr-alert", Platform: "ios", Env: "production", DeviceID: "dev-attr", ActivityStartToken: "start-attr"},
		}, nil, "Studio", nil)

		pm.PushLiveActivity(Tally{Working: 1})

		deadline := time.Now().Add(2 * time.Second)
		sawAttr := false
		for time.Now().Before(deadline) {
			for _, it := range relay.intents() {
				if it.Token == "start-unattr" {
					t.Fatalf("unattributed token must never receive Push-to-Start, got %+v", it)
				}
				if it.LiveActivity && it.Event == "start" && it.Token == "start-attr" {
					sawAttr = true
				}
			}
			if sawAttr {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if !sawAttr {
			t.Fatalf("expected attributed token start-attr to receive Push-to-Start, got %+v", relay.intents())
		}
	})
}

func TestR1H003_RemoteStreamAccessAuditAndInsightsHTTPHardening(t *testing.T) {
	t.Run("proxied_events_and_attach_record_access_and_preserve_flusher", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/events":
				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("event: ping\ndata: ok\n\n"))
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
			case "/api/attach":
				conn, err := upgrader.Upgrade(w, r, nil)
				if err != nil {
					return
				}
				defer conn.Close()
				_ = conn.WriteMessage(websocket.TextMessage, []byte("hello"))
				_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer upstream.Close()

		entry, err := connect.SaveRemote(upstream.URL, "remote-tok", "mac-b", nil)
		if err != nil {
			t.Fatalf("SaveRemote: %v", err)
		}
		local := New(Config{Token: "local-owner-tok", ServerName: "MacA"}, Deps{})
		localSrv := httptest.NewServer(local.Handler())
		defer localSrv.Close()

		// 1. Proxied SSE stream (/api/remote/<id>/api/events)
		req, _ := http.NewRequest(http.MethodGet, localSrv.URL+"/api/remote/"+entry.ID+"/api/events", nil)
		req.Header.Set("Authorization", "Bearer local-owner-tok")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("GET proxied events: %v", err)
		}
		buf := make([]byte, 64)
		n, _ := resp.Body.Read(buf)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(buf[:n]), "event: ping") {
			t.Fatalf("proxied SSE status=%d body=%q", resp.StatusCode, string(buf[:n]))
		}

		// 2. Proxied WebSocket attach (/api/remote/<id>/api/attach)
		wsURL := "ws" + strings.TrimPrefix(localSrv.URL, "http") + "/api/remote/" + entry.ID + "/api/attach?id=%251"
		wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"Authorization": {"Bearer local-owner-tok"}})
		if err != nil {
			t.Fatalf("WS dial proxied attach: %v", err)
		}
		_, msg, err := wsConn.ReadMessage()
		if err != nil || string(msg) != "hello" {
			t.Fatalf("WS read = %q err=%v", string(msg), err)
		}
		_ = wsConn.Close()

		// Wait briefly for server handler defer to flush close audit record.
		deadline := time.Now().Add(2 * time.Second)
		seen := map[string]bool{}
		for time.Now().Before(deadline) {
			page, _ := diag.ReadAccess(diag.AccessQuery{Origin: diag.AccessAll})
			for _, e := range page.Entries {
				seen[e.Operation] = true
			}
			if seen["live_open"] && seen["live_close"] && seen["attach_open"] && seen["attach_close"] {
				break
			}
			time.Sleep(15 * time.Millisecond)
		}
		for _, want := range []string{"live_open", "live_close", "attach_open", "attach_close"} {
			if !seen[want] {
				t.Fatalf("missing audited remote stream operation %q; seen=%v", want, seen)
			}
		}
	})

	t.Run("insights_handlers_no_store_json_405_and_strict_review_decode", func(t *testing.T) {
		var gotDays int
		s := New(Config{Token: "owner-tok"}, Deps{
			Insights: func(int, string, string, bool) (any, error) { return map[string]any{"ok": true}, nil },
			InsightsSessions: func(int, string, string, bool, int) (any, error) {
				return map[string]any{"ok": true}, nil
			},
			InsightsLatestReview: func() (any, error) { return map[string]any{"id": "rev-1"}, nil },
			InsightsGenerateReview: func(days int, _, _ string) (any, error) {
				gotDays = days
				return map[string]any{"days": days}, nil
			},
			InsightsCaptureKB: func(string, string, string, string) (any, error) {
				return map[string]any{"ok": true}, nil
			},
		})
		h := s.Handler()
		call := func(method, path string, body []byte) *httptest.ResponseRecorder {
			req := httptest.NewRequest(method, path, bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer owner-tok")
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			return rr
		}

		// All four endpoints emit Cache-Control: no-store and JSON 405 on disallowed methods.
		disallowed := []struct{ method, path string }{
			{http.MethodPost, "/api/insights"},
			{http.MethodPost, "/api/insights/sessions"},
			{http.MethodDelete, "/api/insights/review"},
			{http.MethodGet, "/api/insights/kb"},
		}
		for _, tc := range disallowed {
			rr := call(tc.method, tc.path, nil)
			if rr.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s status = %d, want 405", tc.method, tc.path, rr.Code)
			}
			if cc := rr.Header().Get("Cache-Control"); cc != "no-store" {
				t.Fatalf("%s %s Cache-Control = %q, want no-store", tc.method, tc.path, cc)
			}
			var body map[string]any
			if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil || body["error"] == "" {
				t.Fatalf("%s %s expected JSON error body, got %q", tc.method, tc.path, rr.Body.String())
			}
		}

		// Empty EOF body on POST /api/insights/review uses defaults.
		rrEmpty := call(http.MethodPost, "/api/insights/review", nil)
		if rrEmpty.Code != http.StatusOK || gotDays != 30 {
			t.Fatalf("empty POST /api/insights/review status=%d days=%d, want 200/30", rrEmpty.Code, gotDays)
		}
		if rrEmpty.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("expected Cache-Control: no-store on 200 review response")
		}

		// Malformed JSON returns 400.
		rrBad := call(http.MethodPost, "/api/insights/review", []byte(`{"days":`))
		if rrBad.Code != http.StatusBadRequest {
			t.Fatalf("malformed POST /api/insights/review status = %d, want 400", rrBad.Code)
		}

		// Oversized >32 KiB body returns 413.
		big := append([]byte(`{"project":"`), bytes.Repeat([]byte("a"), 33*1024)...)
		big = append(big, []byte(`"}`)...)
		rrBig := call(http.MethodPost, "/api/insights/review", big)
		if rrBig.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("oversized POST /api/insights/review status = %d, want 413", rrBig.Code)
		}
	})
}

func TestR1H004_ServerProbeBoundsAndAltURLFiltering(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	// Oversized >2 MiB upstream /api/agents response fails decode cleanly.
	huge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"status":"working","pad":"`))
		chunk := bytes.Repeat([]byte("x"), 64*1024)
		for i := 0; i < 40; i++ {
			_, _ = w.Write(chunk)
		}
		_, _ = w.Write([]byte(`"}]`))
	}))
	defer huge.Close()

	entry, err := connect.SaveRemote(huge.URL, "tok-huge", "huge-host", nil)
	if err != nil {
		t.Fatalf("SaveRemote huge: %v", err)
	}
	filteredEntry, err := connect.SaveRemote("https://filter-check.example/p0", "tok-filt", "filter-host", []string{
		"http://evil.example/p1",
		"https://localhost/p2",
		"https://127.0.0.1/p3",
		"https://[::1]/p4",
		"https://good-alt.example/p5",
	})
	if err != nil {
		t.Fatalf("SaveRemote filter: %v", err)
	}
	if len(filteredEntry.Alts) != 1 || filteredEntry.Alts[0] != "https://good-alt.example/p5" {
		t.Fatalf("unexpected saved alts = %v", filteredEntry.Alts)
	}

	s := New(Config{Token: "owner-tok"}, Deps{})
	// remoteCandidates also drops invalid alts even if injected directly in memory.
	cands := s.remoteCandidates(connect.RemoteEntry{
		ID:  "id1",
		URL: "https://primary.example",
		Alts: []string{
			"http://plain.example",
			"https://127.0.0.1:8443",
			"https://localhost:8443",
			"https://[::1]:8443",
			"https://valid.example/p1",
		},
	})
	if len(cands) != 2 || cands[0] != "https://primary.example" || cands[1] != "https://valid.example/p1" {
		t.Fatalf("remoteCandidates = %v, want only primary + https non-loopback alt", cands)
	}

	list := []remoteSummary{{ID: entry.ID, Name: entry.Name, URL: entry.URL}}
	s.probeRemotes(t.Context(), list)
	if list[0].Online || list[0].Error != "invalid response" {
		t.Fatalf("oversized probe = %+v, want offline with invalid response", list[0])
	}
}

func TestR1H005_AttachSanitizeTermAndEnrollValidTokenExpiry(t *testing.T) {
	if got := sanitizeTerm("-V"); got != "" {
		t.Fatalf("sanitizeTerm(-V) = %q, want empty", got)
	}
	if got := sanitizeTerm("--help"); got != "" {
		t.Fatalf("sanitizeTerm(--help) = %q, want empty", got)
	}
	if got := sanitizeTerm("xterm-256color"); got != "xterm-256color" {
		t.Fatalf("sanitizeTerm(xterm-256color) = %q, want xterm-256color", got)
	}
	if got := resolveTerm("-V"); got != "xterm-256color" {
		t.Fatalf("resolveTerm(-V) = %q, want xterm-256color", got)
	}

	now := time.Unix(1_800_000_000, 0)
	em := NewEnrollManager([]EnrolledDevice{
		{ID: "expired-1", Token: "tok-exp", Scope: scopeGuest, ExpiresAt: now.Unix() - 10},
		{ID: "live-1", Token: "tok-live", Scope: scopeGuest, ExpiresAt: now.Unix() + 60},
	}, nil)
	em.now = func() time.Time { return now }

	if em.ValidToken("tok-exp") {
		t.Fatal("ValidToken accepted an expired token")
	}
	if !em.ValidToken("tok-live") {
		t.Fatal("ValidToken rejected a non-expired token")
	}
}
