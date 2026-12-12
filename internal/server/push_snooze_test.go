package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPSS001PushSnoozeSuppressesAlertsPersistsAndResumesOnExpiry(t *testing.T) {
	var (
		clockMu sync.Mutex
		now     = time.Unix(1_700_000_000, 0)
	)
	nowFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		clockMu.Lock()
		now = now.Add(d)
		clockMu.Unlock()
	}

	var (
		saveMu    sync.Mutex
		persisted []DeviceToken
		saveCalls int
	)
	saveFn := func(toks []DeviceToken) {
		saveMu.Lock()
		defer saveMu.Unlock()
		saveCalls++
		persisted = append([]DeviceToken(nil), toks...)
	}

	relay := &fakeRelay{}
	pm := NewPushManager(relay, nil, saveFn, "Mac", nil)
	pm.now = nowFn
	enroll := NewEnrollManager(nil, nil)
	share := NewShareManager(ShareState{}, nil)
	devA, ok := enroll.Redeem(enroll.Mint(), "phone-a")
	if !ok {
		t.Fatal("enroll device A")
	}
	s := New(Config{Addr: "127.0.0.1:0", Token: testToken}, Deps{Enroll: enroll, Share: share, Push: pm})
	h := s.Handler()

	// Register device A alert token + Live Activity token.
	if rr := post(t, h, "/api/push/register", devA.Token, `{"token":"tok-a","platform":"ios","env":"sandbox"}`); rr.Code != http.StatusOK {
		t.Fatalf("register device A = %d %s", rr.Code, rr.Body.String())
	}
	if rr := post(t, h, "/api/push/activity", devA.Token, `{"token":"act-a","env":"sandbox"}`); rr.Code != http.StatusOK {
		t.Fatalf("register activity A = %d %s", rr.Code, rr.Body.String())
	}

	// Snooze for 1800s.
	rr := post(t, h, "/api/push/snooze", devA.Token, `{"duration_sec":1800,"token":"tok-a"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("POST /api/push/snooze = %d %s, want 200", rr.Code, rr.Body.String())
	}
	if cc := rr.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", cc)
	}
	var resp struct {
		OK          bool  `json:"ok"`
		SnoozeUntil int64 `json:"snooze_until"`
		DurationSec int   `json:"duration_sec"`
		Matched     int   `json:"matched"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode snooze response: %v", err)
	}
	wantUntil := nowFn().Unix() + 1800
	if !resp.OK || resp.SnoozeUntil != wantUntil || resp.DurationSec != 1800 || resp.Matched != 1 {
		t.Fatalf("unexpected snooze response: %+v (want snooze_until=%d matched=1)", resp, wantUntil)
	}

	// GET /api/push/tokens exposes active snooze_until.
	tokRR := do(t, h, http.MethodGet, "/api/push/tokens", testToken)
	if tokRR.Code != http.StatusOK {
		t.Fatalf("GET /api/push/tokens = %d %s", tokRR.Code, tokRR.Body.String())
	}
	var tokList struct {
		Tokens []struct {
			DeviceID    string `json:"deviceId"`
			SnoozeUntil int64  `json:"snooze_until"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(tokRR.Body.Bytes(), &tokList); err != nil {
		t.Fatalf("decode /api/push/tokens: %v", err)
	}
	if len(tokList.Tokens) != 1 || tokList.Tokens[0].SnoozeUntil != wantUntil {
		t.Fatalf("tokens response = %+v, want active snooze_until=%d", tokList.Tokens, wantUntil)
	}

	// Routine foreground re-register preserves active snooze_until (and ignores forged snooze_until in body).
	if rr := post(t, h, "/api/push/register", devA.Token, `{"token":"tok-a","platform":"ios","env":"sandbox","snooze_until":1}`); rr.Code != http.StatusOK {
		t.Fatalf("re-register device A = %d %s", rr.Code, rr.Body.String())
	}
	if got := pm.Tokens(); len(got) != 1 || got[0].SnoozeUntil != wantUntil {
		t.Fatalf("re-register clobbered active snooze: %+v", got)
	}

	// While snoozed: visible alert pushes (waiting, done, error, hq-highlight) are suppressed.
	pm.dispatch(Alert{Kind: "waiting", Agent: "Claude Code", Task: "approve edit", Pane: "%1"})
	pm.dispatch(Alert{Kind: "done", Agent: "Claude Code", Task: "finished", Pane: "%1"})
	pm.dispatch(Alert{Kind: "error", Agent: "Claude Code", ErrorText: "command failed", Pane: "%1"})
	if n := pm.PushHQHighlight(HQNotifyRequest{Title: "HQ", Body: "Summary", Urgency: "high"}, "hq:dedup"); n != 0 {
		t.Fatalf("PushHQHighlight while snoozed tried %d, want 0", n)
	}
	if got := relay.intents(); len(got) != 0 {
		t.Fatalf("visible alerts leaked while snoozed: %+v", got)
	}

	// While snoozed: silent badge sync, silent dismiss, and Live Activity updates continue.
	pm.pushBadge(2)
	pm.pushDismissPane("%1", "", "")
	pm.PushLiveActivity(Tally{Waiting: 2, Working: 1})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var hasBadge, hasDismiss, hasLive bool
		for _, intent := range relay.intents() {
			if intent.Silent && intent.Badge != nil && *intent.Badge == 2 {
				hasBadge = true
			}
			if intent.Silent && intent.DismissPane == "%1" {
				hasDismiss = true
			}
			if intent.LiveActivity && intent.Token == "act-a" {
				hasLive = true
			}
		}
		if hasBadge && hasDismiss && hasLive {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	var hasBadge, hasDismiss, hasLive bool
	for _, intent := range relay.intents() {
		if intent.Silent && intent.Badge != nil && *intent.Badge == 2 {
			hasBadge = true
		}
		if intent.Silent && intent.DismissPane == "%1" {
			hasDismiss = true
		}
		if intent.LiveActivity && intent.Token == "act-a" {
			hasLive = true
		}
	}
	if !hasBadge || !hasDismiss || !hasLive {
		t.Fatalf("expected badge/dismiss/liveActivity while snoozed, got badge=%v dismiss=%v live=%v intents=%+v", hasBadge, hasDismiss, hasLive, relay.intents())
	}

	// Simulate `gtmux serve` restart: reload PushManager from persisted tokens.
	saveMu.Lock()
	snap := append([]DeviceToken(nil), persisted...)
	saveMu.Unlock()
	relay2 := &fakeRelay{}
	pm2 := NewPushManager(relay2, snap, saveFn, "Mac", nil)
	pm2.now = nowFn
	s2 := New(Config{Addr: "127.0.0.1:0", Token: testToken}, Deps{Enroll: enroll, Share: share, Push: pm2})

	// Still snoozed immediately after reload.
	pm2.dispatch(Alert{Kind: "waiting", Agent: "Claude Code", Task: "after restart", Pane: "%2"})
	if n := pm2.PushHQHighlight(HQNotifyRequest{Title: "HQ", Body: "After restart"}, "hq:dedup2"); n != 0 {
		t.Fatalf("PushHQHighlight after reload while snoozed tried %d, want 0", n)
	}
	if len(relay2.intents()) != 0 {
		t.Fatalf("alert leaked after restart reload while snoozed: %+v", relay2.intents())
	}

	// Advance clock to exact expiry (SnoozeUntil <= now) -> alerts resume automatically with zero client call.
	advance(1800 * time.Second)
	pm2.dispatch(Alert{Kind: "waiting", Agent: "Claude Code", Task: "resumed waiting", Pane: "%2"})
	if n := pm2.PushHQHighlight(HQNotifyRequest{Title: "HQ", Body: "Resumed HQ"}, "hq:dedup3"); n != 1 {
		t.Fatalf("PushHQHighlight after expiry tried %d, want 1", n)
	}
	gotAfter := relay2.intents()
	if len(gotAfter) != 2 || gotAfter[0].Kind != "waiting" || gotAfter[1].Kind != KindHQHighlight {
		t.Fatalf("expected waiting + hq-highlight after expiry, got %+v", gotAfter)
	}

	// GET /api/push/tokens omits snooze_until once expired.
	tokRR2 := do(t, s2.Handler(), http.MethodGet, "/api/push/tokens", testToken)
	if strings.Contains(tokRR2.Body.String(), "snooze_until") {
		t.Fatalf("expired snooze_until should be omitted from /api/push/tokens: %s", tokRR2.Body.String())
	}

	// Calling Snooze(0) when already clear does not trigger redundant persist writes.
	saveMu.Lock()
	beforeNoop := saveCalls
	saveMu.Unlock()
	if until, matched := pm2.Snooze(devA.ID, "", "tok-a", 1800, nowFn()); until == 0 || matched != 1 {
		t.Fatalf("re-snooze failed: until=%d matched=%d", until, matched)
	}
	if until, matched := pm2.Snooze(devA.ID, "", "tok-a", 0, nowFn()); until != 0 || matched != 1 {
		t.Fatalf("clear snooze failed: until=%d matched=%d", until, matched)
	}
	saveMu.Lock()
	afterClear := saveCalls
	saveMu.Unlock()
	if until, matched := pm2.Snooze(devA.ID, "", "tok-a", 0, nowFn()); until != 0 || matched != 1 {
		t.Fatalf("repeat clear failed: until=%d matched=%d", until, matched)
	}
	saveMu.Lock()
	afterRepeatClear := saveCalls
	saveMu.Unlock()
	if afterClear <= beforeNoop || afterRepeatClear != afterClear {
		t.Fatalf("expected persist only on state change: before=%d afterClear=%d afterRepeat=%d", beforeNoop, afterClear, afterRepeatClear)
	}
}

func TestPSS001PushSnoozeClearValidationGuestAndDeviceIsolation(t *testing.T) {
	relay := &fakeRelay{}
	pm := NewPushManager(relay, nil, nil, "Mac", nil)
	enroll := NewEnrollManager(nil, nil)
	share := NewShareManager(ShareState{}, nil)
	devA, ok := enroll.Redeem(enroll.Mint(), "phone-a")
	if !ok {
		t.Fatal("enroll device A")
	}
	devB, ok := enroll.Redeem(enroll.Mint(), "phone-b")
	if !ok {
		t.Fatal("enroll device B")
	}
	guest := enroll.MintGuest("guest", []string{"%1"}, nil, 0)
	s := New(Config{Addr: "127.0.0.1:0", Token: testToken}, Deps{Enroll: enroll, Share: share, Push: pm})
	h := s.Handler()

	// Register tokens for device A, device B, and master.
	if rr := post(t, h, "/api/push/register", devA.Token, `{"token":"tok-a","platform":"ios"}`); rr.Code != http.StatusOK {
		t.Fatalf("register A: %d", rr.Code)
	}
	if rr := post(t, h, "/api/push/register", devB.Token, `{"token":"tok-b","platform":"ios"}`); rr.Code != http.StatusOK {
		t.Fatalf("register B: %d", rr.Code)
	}
	if rr := post(t, h, "/api/push/register", testToken, `{"token":"tok-master","platform":"ios"}`); rr.Code != http.StatusOK {
		t.Fatalf("register master: %d", rr.Code)
	}

	// Non-POST returns 405.
	if rr := do(t, h, http.MethodGet, "/api/push/snooze", devA.Token); rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/push/snooze = %d, want 405", rr.Code)
	}

	// Guest share link returns 403 and mutates nothing.
	if rr := post(t, h, "/api/push/snooze", guest.Token, `{"duration_sec":1800}`); rr.Code != http.StatusForbidden {
		t.Fatalf("guest POST /api/push/snooze = %d, want 403", rr.Code)
	}

	// Validation: missing duration_sec, negative, >86400, empty token, >512B token, malformed JSON, trailing JSON -> 400.
	badBodies := []string{
		`{}`,
		`{"duration_sec":-1}`,
		`{"duration_sec":86401}`,
		`{"duration_sec":60,"token":""}`,
		`{"duration_sec":60,"token":"` + strings.Repeat("x", 513) + `"}`,
		`{"duration_sec":`,
		`{"duration_sec":60}{"duration_sec":60}`,
	}
	for _, body := range badBodies {
		if rr := post(t, h, "/api/push/snooze", devA.Token, body); rr.Code != http.StatusBadRequest {
			t.Fatalf("bad body %q = %d %s, want 400", body, rr.Code, rr.Body.String())
		}
	}

	// Oversized JSON body returns 413.
	huge := `{"duration_sec":60,"pad":"` + strings.Repeat("a", maxJSONControlBodyBytes+64) + `"}`
	reqHuge := httptest.NewRequest(http.MethodPost, "/api/push/snooze", strings.NewReader(huge))
	reqHuge.Header.Set("Authorization", "Bearer "+devA.Token)
	rrHuge := httptest.NewRecorder()
	h.ServeHTTP(rrHuge, reqHuge)
	if rrHuge.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body = %d %s, want 413", rrHuge.Code, rrHuge.Body.String())
	}

	// Device A cannot snooze Device B's token even by guessing tok-b.
	rrCross := post(t, h, "/api/push/snooze", devA.Token, `{"duration_sec":1800,"token":"tok-b"}`)
	if rrCross.Code != http.StatusOK {
		t.Fatalf("cross-device snooze = %d %s, want 200 with matched=0", rrCross.Code, rrCross.Body.String())
	}
	var crossResp struct {
		OK          bool  `json:"ok"`
		SnoozeUntil int64 `json:"snooze_until"`
		Matched     int   `json:"matched"`
	}
	if err := json.Unmarshal(rrCross.Body.Bytes(), &crossResp); err != nil {
		t.Fatalf("decode cross-device resp: %v", err)
	}
	if !crossResp.OK || crossResp.Matched != 0 || crossResp.SnoozeUntil != 0 {
		t.Fatalf("device A unexpectedly matched device B token: %+v", crossResp)
	}

	// Device A snoozes all its own tokens (omitting token); Device B and master still receive alerts.
	if rr := post(t, h, "/api/push/snooze", devA.Token, `{"duration_sec":1800}`); rr.Code != http.StatusOK {
		t.Fatalf("device A snooze all = %d %s", rr.Code, rr.Body.String())
	}
	pm.dispatch(Alert{Kind: "waiting", Agent: "Claude Code", Task: "needs review", Pane: "%1"})
	got := sentTo(relay)
	if strings.Contains(strings.Join(got, ","), "tok-a") {
		t.Fatalf("snoozed device A received alert: %v", got)
	}
	if !strings.Contains(strings.Join(got, ","), "tok-b") || !strings.Contains(strings.Join(got, ","), "tok-master") {
		t.Fatalf("unsnoozed device B and master should still receive alert, got %v", got)
	}

	// Device A clears snooze immediately with duration_sec: 0 -> receives next alert.
	rrClear := post(t, h, "/api/push/snooze", devA.Token, `{"duration_sec":0}`)
	if rrClear.Code != http.StatusOK {
		t.Fatalf("device A clear = %d %s", rrClear.Code, rrClear.Body.String())
	}
	var clearResp struct {
		OK          bool  `json:"ok"`
		SnoozeUntil int64 `json:"snooze_until"`
		DurationSec int   `json:"duration_sec"`
		Matched     int   `json:"matched"`
	}
	if err := json.Unmarshal(rrClear.Body.Bytes(), &clearResp); err != nil {
		t.Fatalf("decode clear resp: %v", err)
	}
	if !clearResp.OK || clearResp.SnoozeUntil != 0 || clearResp.DurationSec != 0 || clearResp.Matched != 1 {
		t.Fatalf("unexpected clear resp: %+v", clearResp)
	}

	// Master snoozes only origin:"master" tokens, leaving device A and device B untouched.
	if rr := post(t, h, "/api/push/snooze", testToken, `{"duration_sec":1800}`); rr.Code != http.StatusOK {
		t.Fatalf("master snooze = %d %s", rr.Code, rr.Body.String())
	}
	beforeCount := len(relay.intents())
	pm.dispatch(Alert{Kind: "waiting", Agent: "Claude Code", Task: "after clear", Pane: "%2"})
	afterTokens := sentTo(relay)[beforeCount:]
	joined := strings.Join(afterTokens, ",")
	if !strings.Contains(joined, "tok-a") || !strings.Contains(joined, "tok-b") || strings.Contains(joined, "tok-master") {
		t.Fatalf("expected tok-a + tok-b only after master snooze, got %v", afterTokens)
	}
}
