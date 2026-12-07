package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dsh"
	"github.com/chenchaoyi/gtmux/internal/sessionpolicy"
)

// fakeRelay records every intent it is asked to send.
type fakeRelay struct {
	mu   sync.Mutex
	sent []PushIntent
	err  error
}

func (f *fakeRelay) Send(i PushIntent) error {
	f.mu.Lock()
	f.sent = append(f.sent, i)
	f.mu.Unlock()
	return f.err
}

func (f *fakeRelay) intents() []PushIntent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]PushIntent(nil), f.sent...)
}

// A device's APNs env (sandbox for dev builds, production for App Store) rides on
// every intent so ONE relay can route to the right APNs endpoint per token.
func TestPushEnvForwarded(t *testing.T) {
	relay := &fakeRelay{}
	pm := NewPushManager(relay, nil, nil, "Mac", nil)
	pm.Register(DeviceToken{Origin: originMaster, Token: "prod-tok", Platform: "ios", Env: "production"})
	pm.Register(DeviceToken{Origin: originMaster, Token: "dev-tok", Platform: "ios", Env: "sandbox"})

	pm.dispatch(Alert{Pane: "%1", Kind: "waiting", Agent: "Codex"})
	pm.pushBadge(1)
	byTok := map[string]string{}
	for _, in := range relay.intents() {
		byTok[in.Token] = in.Env // both the alert and the silent-badge intent per token
	}
	if byTok["prod-tok"] != "production" || byTok["dev-tok"] != "sandbox" {
		t.Fatalf("env not forwarded per token: %+v", byTok)
	}

	// Live Activity tokens carry their env too.
	relay2 := &fakeRelay{}
	pm2 := NewPushManager(relay2, nil, nil, "Mac", nil)
	pm2.RegisterActivity("act-prod", "production")
	pm2.PushLiveActivity(Tally{Waiting: 1})
	var got []PushIntent
	for i := 0; i < 200; i++ {
		if got = relay2.intents(); len(got) >= 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if len(got) != 1 || got[0].Env != "production" || !got[0].LiveActivity {
		t.Fatalf("activity intent env = %+v", got)
	}
}

func TestPushManagerDispatch(t *testing.T) {
	relay := &fakeRelay{}
	var saved [][]DeviceToken
	pm := NewPushManager(relay, nil, func(d []DeviceToken) { saved = append(saved, d) }, "MacBook Pro", nil)

	pm.Register(DeviceToken{Origin: originMaster, Token: "tok-a", Platform: "ios"})
	pm.Register(DeviceToken{Origin: originMaster, Token: "tok-b"}) // platform defaults to ios

	if got := len(pm.Tokens()); got != 2 {
		t.Fatalf("tokens = %d, want 2", got)
	}
	if len(saved) != 2 {
		t.Fatalf("save called %d times, want 2", len(saved))
	}
	for _, d := range pm.Tokens() {
		if d.Platform != "ios" {
			t.Fatalf("platform = %q, want ios (default)", d.Platform)
		}
	}

	// dispatch is the synchronous core OnAlert runs in a goroutine.
	pm.dispatch(Alert{Pane: "%3", Kind: "waiting", Agent: "Codex", Task: "build"})
	got := relay.intents()
	if len(got) != 2 {
		t.Fatalf("intents = %d, want 2 (one per token)", len(got))
	}
	for _, in := range got {
		if in.Pane != "%3" || in.Kind != "waiting" {
			t.Fatalf("intent pane/kind = %+v", in)
		}
		if !strings.Contains(in.Title, "Codex") || in.Body != "build" {
			t.Fatalf("fallback copy = %q / %q", in.Title, in.Body)
		}
		if in.Subtitle != "MacBook Pro" {
			t.Fatalf("subtitle = %q, want the server name 'MacBook Pro'", in.Subtitle)
		}
	}
}

func TestPushManagerDropsStaleDoneAlert(t *testing.T) {
	relay := &fakeRelay{}
	pm := NewPushManager(relay, nil, nil, "Mac", nil)
	pm.Register(DeviceToken{Origin: originMaster, Token: "tok", Platform: "ios"})

	current := []AgentStatus{{PaneID: "%1", Status: "working"}}
	pm.SetStatusSource(func() []AgentStatus {
		return append([]AgentStatus(nil), current...)
	})
	done := Alert{Pane: "%1", Kind: "done", Agent: "Codex"}

	// The hub may observe idle and queue a push, then the same pane can start a
	// new turn before the asynchronous dispatch runs.
	pm.dispatch(done)
	if got := len(relay.intents()); got != 0 {
		t.Fatalf("stale done alert sent while pane is working: %d intents", got)
	}

	current = []AgentStatus{{PaneID: "%1", Status: "idle", Confirmed: true}}
	pm.dispatch(done)
	if got := len(relay.intents()); got != 1 {
		t.Fatalf("current done alert sent %d intents, want 1", got)
	}

	current = []AgentStatus{{PaneID: "%1", Status: "idle", Confirmed: true, EndReason: "error"}}
	pm.dispatch(done)
	if got := len(relay.intents()); got != 1 {
		t.Fatalf("errored done alert sent %d intents, want no additional push", got)
	}
}

func TestQueuedDoneRequiresSameCompletionAndInstance(t *testing.T) {
	done := Alert{Pane: "%1", Kind: "done", Agent: "Codex", CompletionID: "one", Instance: "original"}
	valid := AgentStatus{PaneID: "%1", Agent: "Codex", Status: "idle", Confirmed: true, CompletionID: "one", Instance: "original"}
	for _, tc := range []struct {
		name   string
		change func(*AgentStatus)
	}{
		{"newer completed turn", func(s *AgentStatus) { s.CompletionID = "two" }},
		{"replacement pane owner", func(s *AgentStatus) { s.Instance = "replacement" }},
		{"another agent", func(s *AgentStatus) { s.Agent = "Claude Code" }},
		{"unconfirmed idle", func(s *AgentStatus) { s.Confirmed = false }},
		{"missing pane", func(s *AgentStatus) { s.PaneID = "%2" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			relay := &fakeRelay{}
			pm := NewPushManager(relay, nil, nil, "Mac", nil)
			pm.Register(DeviceToken{Origin: originMaster, Token: "tok", Platform: "ios"})
			current := valid
			tc.change(&current)
			pm.SetStatusSource(func() []AgentStatus { return []AgentStatus{current} })
			pm.dispatch(done)
			if got := relay.intents(); len(got) != 0 {
				t.Fatalf("stale completion was sent: %+v", got)
			}
		})
	}
}

type onSendRelay struct{ send func(PushIntent) error }

func (r onSendRelay) Send(i PushIntent) error { return r.send(i) }

func TestDoneRecheckedBetweenSlowDeviceDeliveries(t *testing.T) {
	current := AgentStatus{PaneID: "%1", Agent: "Codex", Status: "idle", Confirmed: true, CompletionID: "one"}
	sent := 0
	pm := NewPushManager(onSendRelay{send: func(PushIntent) error {
		sent++
		// A slow first delivery returns after the agent has started another turn.
		current.Status = "working"
		return nil
	}}, nil, nil, "Mac", nil)
	pm.Register(DeviceToken{Origin: originMaster, Token: "a", Platform: "ios"})
	pm.Register(DeviceToken{Origin: originMaster, Token: "b", Platform: "ios"})
	pm.SetStatusSource(func() []AgentStatus { return []AgentStatus{current} })
	pm.dispatch(Alert{Pane: "%1", Kind: "done", Agent: "Codex", CompletionID: "one"})
	if sent != 1 {
		t.Fatalf("sent %d pushes; the second device must not get the now-stale completion", sent)
	}
}

func TestPushManagerUnregister(t *testing.T) {
	relay := &fakeRelay{}
	var saves int
	pm := NewPushManager(relay, nil, func([]DeviceToken) { saves++ }, "Mac", nil)
	pm.Register(DeviceToken{Origin: originMaster, Token: "tok-a", Platform: "ios"})
	pm.Register(DeviceToken{Origin: originMaster, Token: "tok-b", Platform: "ios"})
	saves = 0 // count only the unregister-driven persists below

	// Removing a server drops exactly that device's token and persists once.
	pm.Unregister("tok-a")
	if got := len(pm.Tokens()); got != 1 {
		t.Fatalf("tokens after unregister = %d, want 1", got)
	}
	if saves != 1 {
		t.Fatalf("save called %d times on a real unregister, want 1", saves)
	}

	// The dropped token no longer receives alerts or silent-badge pushes.
	pm.dispatch(Alert{Pane: "%1", Kind: "waiting", Agent: "Codex"})
	pm.pushBadge(1)
	for _, in := range relay.intents() {
		if in.Token == "tok-a" {
			t.Fatalf("unregistered token still pushed: %+v", in)
		}
	}

	// Idempotent: unknown token and empty token are no-ops (no persist).
	pm.Unregister("tok-a") // already gone
	pm.Unregister("")
	if saves != 1 {
		t.Fatalf("save called %d times, want 1 (no-op unregisters must not persist)", saves)
	}
	if got := len(pm.Tokens()); got != 1 {
		t.Fatalf("tokens = %d, want 1 (tok-b remains)", got)
	}
}

func TestPushManagerUnregisterActivity(t *testing.T) {
	relay := &fakeRelay{}
	pm := NewPushManager(relay, nil, nil, "Mac", nil)
	pm.RegisterActivity("act-tok", "production")

	// Removing the server pushes an END for the held activity token (so a card this
	// Mac was keeping alive on the lock screen disappears), carrying its env.
	pm.UnregisterActivity("act-tok")
	var got []PushIntent
	for i := 0; i < 200; i++ {
		if got = relay.intents(); len(got) >= 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if len(got) != 1 || got[0].Token != "act-tok" || got[0].Event != "end" ||
		!got[0].LiveActivity || got[0].Env != "production" {
		t.Fatalf("end intent = %+v", got)
	}

	// The dropped token no longer receives tally UPDATES.
	pm.PushLiveActivity(Tally{Waiting: 1})
	time.Sleep(30 * time.Millisecond)
	for _, in := range relay.intents() {
		if in.Token == "act-tok" && in.Event == "update" {
			t.Fatalf("unregistered activity token still got a tally update: %+v", in)
		}
	}

	// Unknown / empty tokens are no-ops (no END pushed).
	before := len(relay.intents())
	pm.UnregisterActivity("nope")
	pm.UnregisterActivity("")
	time.Sleep(10 * time.Millisecond)
	if after := len(relay.intents()); after != before {
		t.Fatalf("no-op unregister pushed intents: %d -> %d", before, after)
	}
}

func TestPushLiveActivity(t *testing.T) {
	relay := &fakeRelay{}
	pm := NewPushManager(relay, nil, nil, "", nil)

	// No activity registered → no push.
	pm.PushLiveActivity(Tally{Waiting: 1})
	if got := len(relay.intents()); got != 0 {
		t.Fatalf("intents with no activity = %d, want 0", got)
	}

	pm.RegisterActivity("act-tok-1", "production")
	pm.RegisterActivity("act-tok-2", "sandbox")
	pm.RegisterActivity("", "") // ignored

	pm.PushLiveActivity(Tally{Waiting: 2, Working: 1, Idle: 3, WaitingTitle: "refactor api"})

	// Dispatch is async; poll until both activity tokens are pushed.
	var got []PushIntent
	for i := 0; i < 200; i++ {
		got = relay.intents()
		if len(got) >= 2 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if len(got) != 2 {
		t.Fatalf("intents = %d, want 2 (one per activity token)", len(got))
	}
	for _, in := range got {
		if !in.LiveActivity || in.Event != "update" {
			t.Fatalf("intent not a LA update: %+v", in)
		}
		if in.ContentState["waiting"] != 2 || in.ContentState["working"] != 1 ||
			in.ContentState["idle"] != 3 || in.ContentState["waitingTitle"] != "refactor api" {
			t.Fatalf("content-state = %+v", in.ContentState)
		}
		if in.Token != "act-tok-1" && in.Token != "act-tok-2" {
			t.Fatalf("unexpected token %q", in.Token)
		}
		// Every LA push carries a future stale-date (~40m ahead) so a dead server's
		// card dims to "offline" instead of freezing forever.
		now := time.Now().Unix()
		if in.StaleDate < now+25*60 || in.StaleDate > now+55*60 {
			t.Fatalf("StaleDate = %d, want ~40m ahead of now=%d", in.StaleDate, now)
		}
	}
}

// TestWaitingAlertCollapses: a waiting push carries the pane as its collapse-id so
// a re-nudge replaces the prior banner instead of stacking a second one.
func TestWaitingAlertCollapses(t *testing.T) {
	relay := &fakeRelay{}
	pm := NewPushManager(relay, []DeviceToken{{Token: "t", Origin: originMaster}}, nil, "", nil)
	pm.dispatch(Alert{Pane: "%7", Kind: "waiting", Agent: "Claude"})
	got := relay.intents()
	if len(got) != 1 || got[0].CollapseID != "%7" {
		t.Fatalf("waiting intent collapse-id = %+v, want %q", got, "%7")
	}
}

// TestOnTallyBadgeSync: every tally change fans a silent, absolute-badge push to
// all devices (so a second/offline phone syncs its red dot to the waiting count).
func TestOnTallyBadgeSync(t *testing.T) {
	relay := &fakeRelay{}
	pm := NewPushManager(relay, []DeviceToken{{Token: "a", Origin: originMaster}, {Token: "b", Origin: originMaster}}, nil, "", nil)
	pm.OnTally(Tally{Waiting: 2, Working: 1})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		silent := 0
		for _, in := range relay.intents() {
			if in.Silent {
				silent++
			}
		}
		if silent == 2 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	silent := 0
	for _, in := range relay.intents() {
		if !in.Silent {
			continue
		}
		silent++
		if in.Badge == nil || *in.Badge != 2 {
			t.Errorf("badge = %v, want 2", in.Badge)
		}
		if in.Title != "" || in.Body != "" {
			t.Errorf("silent badge push must carry no alert copy: %+v", in)
		}
	}
	if silent != 2 {
		t.Fatalf("silent badge pushes = %d, want 2 (one per device)", silent)
	}
}

func TestPushManagerFormatter(t *testing.T) {
	relay := &fakeRelay{}
	pm := NewPushManager(relay, []DeviceToken{{Token: "t", Origin: originMaster}}, nil, "",
		func(a Alert) (string, string, int) { return "T:" + a.Kind, "B:" + a.Agent, 3 })
	pm.dispatch(Alert{Kind: "done", Agent: "Claude"})
	got := relay.intents()
	if len(got) != 1 || got[0].Title != "T:done" || got[0].Body != "B:Claude" {
		t.Fatalf("formatter intent = %+v", got)
	}
}

func TestHandleRegister(t *testing.T) {
	relay := &fakeRelay{}
	pm := NewPushManager(relay, nil, nil, "", nil)
	s := New(Config{Addr: "127.0.0.1:0", Token: testToken}, Deps{Push: pm})
	h := s.Handler()

	// GET → 405
	if rr := do(t, h, http.MethodGet, "/api/push/register", testToken); rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET register = %d, want 405", rr.Code)
	}
	// no token → 401 (auth applies)
	if rr := do(t, h, http.MethodPost, "/api/push/register", ""); rr.Code != http.StatusUnauthorized {
		t.Fatalf("no auth = %d, want 401", rr.Code)
	}

	// good POST stores the token
	req := httptest.NewRequest(http.MethodPost, "/api/push/register", strings.NewReader(`{"token":"abc","platform":"ios"}`))
	req.Header.Set("Authorization", "Bearer "+testToken)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("register = %d, want 200", rr.Code)
	}
	if toks := pm.Tokens(); len(toks) != 1 || toks[0].Token != "abc" {
		t.Fatalf("stored tokens = %+v", pm.Tokens())
	}

	// bad body → 400
	req = httptest.NewRequest(http.MethodPost, "/api/push/register", strings.NewReader(`{"platform":"ios"}`))
	req.Header.Set("Authorization", "Bearer "+testToken)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("empty token = %d, want 400", rr.Code)
	}
}

func TestHandleRegisterPushDisabled(t *testing.T) {
	s := New(Config{Addr: "127.0.0.1:0", Token: testToken}, Deps{}) // no Push
	req := httptest.NewRequest(http.MethodPost, "/api/push/register", strings.NewReader(`{"token":"x"}`))
	req.Header.Set("Authorization", "Bearer "+testToken)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("push disabled = %d, want 503", rr.Code)
	}
}

func TestHTTPRelaySend(t *testing.T) {
	var gotBody PushIntent
	var gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	r := NewHTTPRelay(ts.URL, "relay-secret")
	if err := r.Send(PushIntent{Token: "t", Title: "hi", Pane: "%1"}); err != nil {
		t.Fatalf("send: %v", err)
	}
	if gotAuth != "Bearer relay-secret" {
		t.Fatalf("relay auth = %q", gotAuth)
	}
	if gotBody.Token != "t" || gotBody.Title != "hi" || gotBody.Pane != "%1" {
		t.Fatalf("relay body = %+v", gotBody)
	}

	// empty URL → no-op, no error
	if err := NewHTTPRelay("", "").Send(PushIntent{Token: "t"}); err != nil {
		t.Fatalf("empty url send: %v", err)
	}
}

func TestHTTPRelaySendNon2xx(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer ts.Close()
	if err := NewHTTPRelay(ts.URL, "").Send(PushIntent{Token: "t"}); err == nil {
		t.Fatalf("non-2xx should error")
	}
}

// --- push-token-device-binding ---

// UnregisterByDevice drops EVERY token bound to a device id (a device may register
// more than once across reinstalls), persists once, and treats an empty id as a no-op
// so a legacy revoke can't blanket-drop the UNLINKED tokens.
func TestUnregisterByDevice(t *testing.T) {
	saves := 0
	pm := NewPushManager(nil, nil, func([]DeviceToken) { saves++ }, "Mac", nil)
	pm.Register(DeviceToken{Token: "t1", DeviceID: "dev-A"})
	pm.Register(DeviceToken{Token: "t2", DeviceID: "dev-A"}) // same device, reinstalled
	pm.Register(DeviceToken{Token: "t3", DeviceID: "dev-B"})
	pm.Register(DeviceToken{Token: "legacy"}) // unlinked (empty id)
	saves = 0

	if n := pm.UnregisterByDevice("dev-A"); n != 2 {
		t.Fatalf("removed %d, want 2 (both of dev-A's tokens)", n)
	}
	if got := len(pm.Tokens()); got != 2 {
		t.Fatalf("remaining %d, want 2 (dev-B + legacy)", got)
	}
	if saves != 1 {
		t.Fatalf("persisted %d times, want 1", saves)
	}
	saves = 0
	if n := pm.UnregisterByDevice(""); n != 0 || saves != 0 {
		t.Fatalf("empty-id removed %d / saves %d, want 0/0 (must not touch unlinked)", n, saves)
	}
}

// Forget's selectors: orphans drops only unlinked tokens; a deviceId drops that
// device's; all drops everything.
func TestPushForgetSelectors(t *testing.T) {
	mk := func() *PushManager {
		pm := NewPushManager(nil, nil, nil, "Mac", nil)
		pm.Register(DeviceToken{Token: "a", DeviceID: "dev-A"})
		pm.Register(DeviceToken{Token: "b", DeviceID: "dev-B"})
		pm.Register(DeviceToken{Token: "leg1"})
		pm.Register(DeviceToken{Token: "leg2"})
		return pm
	}
	pm := mk()
	if n := pm.Forget("", true, false); n != 2 || len(pm.Tokens()) != 2 {
		t.Fatalf("orphans removed %d / remaining %d, want 2/2", n, len(pm.Tokens()))
	}
	pm = mk()
	if n := pm.Forget("dev-A", false, false); n != 1 || len(pm.Tokens()) != 3 {
		t.Fatalf("deviceId removed %d / remaining %d, want 1/3", n, len(pm.Tokens()))
	}
	pm = mk()
	if n := pm.Forget("", false, true); n != 4 || len(pm.Tokens()) != 0 {
		t.Fatalf("all removed %d / remaining %d, want 4/0", n, len(pm.Tokens()))
	}
}

func TestRedactToken(t *testing.T) {
	full := "0123456789abcdef0123456789abcdef"
	r := redactToken(full)
	if r == full {
		t.Fatal("redactToken returned the FULL token (must never leak it)")
	}
	prefix := strings.TrimSuffix(r, "…")
	if !strings.HasPrefix(full, prefix) || len(prefix) > 12 {
		t.Fatalf("redacted %q must be a short prefix of the token", r)
	}
}

// bindingServer wires Enroll + Push so the handler-level binding + master-only gates
// can be exercised with real scopes.
func bindingServer(t *testing.T) (h http.Handler, push *PushManager, devTok, devID, guestTok string) {
	t.Helper()
	enroll := NewEnrollManager(nil, nil)
	push = NewPushManager(nil, nil, nil, "Mac", nil)
	s := New(Config{Addr: "127.0.0.1:0", Token: testToken}, Deps{
		Enroll:     enroll,
		Push:       push,
		AgentsJSON: func() ([]byte, error) { return []byte("[]"), nil },
	})
	dev, _ := enroll.Redeem(enroll.Mint(), "phone")
	g := enroll.MintGuest("alice", []string{"%1"}, nil, 0)
	return s.Handler(), push, dev.Token, dev.ID, g.Token
}

// Register binds the token to the CALLER's enrolled device (from the bearer token,
// not the body), and revoking that device drops the token.
func TestPushRegisterBindsAndRevokeDrops(t *testing.T) {
	h, push, devTok, devID, _ := bindingServer(t)

	if rr := post(t, h, "/api/push/register", devTok, `{"token":"apns-XYZ","platform":"ios"}`); rr.Code != http.StatusOK {
		t.Fatalf("register = %d, want 200", rr.Code)
	}
	toks := push.Tokens()
	if len(toks) != 1 || toks[0].DeviceID != devID {
		t.Fatalf("token not bound to the caller's device: %+v (want deviceId %q)", toks, devID)
	}
	// Revoking the device drops its push token.
	if rr := post(t, h, "/api/devices/revoke", testToken, `{"id":"`+devID+`"}`); rr.Code != http.StatusOK {
		t.Fatalf("revoke = %d, want 200", rr.Code)
	}
	if got := len(push.Tokens()); got != 0 {
		t.Fatalf("revoke left %d push token(s), want 0", got)
	}
}

// The token store is MASTER-only: a device or guest is refused on tokens + forget.
func TestPushTokensForgetMasterOnly(t *testing.T) {
	h, _, devTok, _, guestTok := bindingServer(t)

	if rr := do(t, h, http.MethodGet, "/api/push/tokens", testToken); rr.Code != http.StatusOK {
		t.Fatalf("master GET /api/push/tokens = %d, want 200", rr.Code)
	}
	for _, tok := range []string{devTok, guestTok} {
		if rr := do(t, h, http.MethodGet, "/api/push/tokens", tok); rr.Code != http.StatusForbidden {
			t.Fatalf("non-master GET /api/push/tokens = %d, want 403", rr.Code)
		}
		if rr := post(t, h, "/api/push/forget", tok, `{"all":true}`); rr.Code != http.StatusForbidden {
			t.Fatalf("non-master POST /api/push/forget = %d, want 403", rr.Code)
		}
	}
}

// GET /api/push/tokens never returns the full token — only a redacted prefix.
func TestPushTokensRedacted(t *testing.T) {
	h, _, devTok, _, _ := bindingServer(t)
	_ = post(t, h, "/api/push/register", devTok, `{"token":"apns-SECRET-FULL-TOKEN-VALUE","platform":"ios"}`)
	rr := do(t, h, http.MethodGet, "/api/push/tokens", testToken)
	if strings.Contains(rr.Body.String(), "apns-SECRET-FULL-TOKEN-VALUE") {
		t.Fatalf("GET /api/push/tokens leaked the full token: %s", rr.Body.String())
	}
}

// A Live Activity that stops updating is invisible from every side: the card keeps its
// own timers running, so it reads as a session working for hours rather than as a lost
// connection. ActivityStatus is what makes the link inspectable — and its ZERO state is
// the one that matters, because "the Mac holds no token" is exactly the failure.
func TestActivityStatusReportsTheLink(t *testing.T) {
	pm := NewPushManager(nil, nil, nil, "mac", nil)

	acts, last := pm.ActivityStatus()
	if len(acts) != 0 || last != 0 {
		t.Fatalf("a fresh manager holds nothing: %v, last=%d", acts, last)
	}

	pm.RegisterActivity("act-tok", "sandbox")
	acts, _ = pm.ActivityStatus()
	if len(acts) != 1 || acts["act-tok"].Env != "sandbox" {
		t.Fatalf("registration not reported: %+v", acts)
	}
	if acts["act-tok"].RegisteredAt == 0 {
		t.Error("a registration must carry when it happened — 'since when' is the question asked of a stale card")
	}

	pm.UnregisterActivity("act-tok")
	if acts, _ := pm.ActivityStatus(); len(acts) != 0 {
		t.Fatalf("unregister left %v", acts)
	}
}

// The lock-screen card is not late because the Mac is slow. Measured 2026-09-10: the
// Mac re-evaluates every 1.5s, pushes only on a real change (once a minute on this
// fleet), and the relay answered every one of them OK. What was missing was anything
// that RE-SENDS — so a card that missed one push, or was born after the last one, stayed
// wrong until the fleet happened to change again.
func TestARegisteredActivityIsHandedTheCurrentState(t *testing.T) {
	f := &fakeRelay{}
	p := &PushManager{relay: f}
	p.OnTally(Tally{Waiting: 2, Working: 1})
	f.mu.Lock()
	f.sent = nil
	f.mu.Unlock()

	// A card born now — the app relaunched, the phone rebooted, or it switched to this
	// Mac. It used to show whatever the app rendered locally until the fleet changed.
	p.RegisterActivity("tok-new", "sandbox")
	waitFor(t, func() bool { return len(sentLive(f)) > 0 })
	got := sentLive(f)[0]
	if got.Token != "tok-new" {
		t.Errorf("pushed to %q, want the newly registered activity", got.Token)
	}
	if w, _ := got.ContentState["waiting"].(int); w != 2 {
		t.Errorf("pushed waiting=%v, want the tally the Mac already knew", got.ContentState["waiting"])
	}
}

func TestAReconnectedPhoneIsHandedTheCurrentState(t *testing.T) {
	f := &fakeRelay{}
	p := &PushManager{relay: f}
	p.RegisterActivity("tok", "sandbox")
	p.OnTally(Tally{Waiting: 1})
	waitFor(t, func() bool { return len(sentLive(f)) > 0 })
	f.mu.Lock()
	f.sent = nil
	f.mu.Unlock()

	p.RepushLast() // the phone came back; its card may predate the last push
	waitFor(t, func() bool { return len(sentLive(f)) > 0 })
}

// A token APNs has buried must be forgotten, not pushed to forever. A phone that moves
// between Macs leaves exactly that behind: it ends its card and starts a new one, and
// the Mac it left keeps a registration for an activity that no longer exists.
func TestADeadActivityTokenIsDropped(t *testing.T) {
	f := &fakeRelay{err: &APNsError{Status: 410}}
	p := &PushManager{relay: f}
	p.RegisterActivity("tok-dead", "sandbox")
	p.PushLiveActivity(Tally{Waiting: 1})
	waitFor(t, func() bool {
		acts, _ := p.ActivityStatus()
		return len(acts) == 0
	})
}

func TestAnOrdinaryFailureKeepsTheToken(t *testing.T) {
	// The relay being down, or a phone in a lift, is not a verdict about the token.
	f := &fakeRelay{err: errors.New("relay status 502")}
	p := &PushManager{relay: f}
	p.RegisterActivity("tok", "sandbox")
	p.PushLiveActivity(Tally{Waiting: 1})
	waitFor(t, func() bool { return len(sentLive(f)) > 0 })
	if acts, _ := p.ActivityStatus(); len(acts) != 1 {
		t.Errorf("token dropped on a transient failure: %d left, want 1", len(acts))
	}
}

func sentLive(f *fakeRelay) []PushIntent {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []PushIntent
	for _, i := range f.sent {
		if i.LiveActivity && i.Event == "update" {
			out = append(out, i)
		}
	}
	return out
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition never became true")
}

func TestAndroidRevokedTokenRetiredButTransientFailureRetained(t *testing.T) {
	for _, code := range []string{"UNREGISTERED", "REJECTED"} {
		t.Run(code, func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, 502, map[string]any{"error": "fcm", "status": 404, "code": code, "message": "private-provider-detail"})
			}))
			defer provider.Close()
			pm := NewPushManager(NewHTTPRelay(provider.URL, "synthetic"), nil, nil, "Synthetic host", nil)
			pm.Register(DeviceToken{Token: "synthetic-android", Platform: "android", Origin: originMaster})
			pm.Test()
			want := 1
			if code == "UNREGISTERED" {
				want = 0
			}
			if len(pm.Tokens()) != want {
				t.Fatalf("tokens=%d want=%d", len(pm.Tokens()), want)
			}
		})
	}
}
func TestAndroidBadgeCarriesOwnerAndNoAPNsEnvironment(t *testing.T) {
	relay := &fakeRelay{}
	pm := NewPushManager(relay, nil, nil, "Synthetic host", nil)
	pm.Register(DeviceToken{Token: "synthetic-android", Platform: "android", Origin: originMaster})
	pm.pushBadge(0)
	row := relay.intents()[0]
	if row.Platform != "android" || row.Subtitle != "Synthetic host" || row.Env != "" || !row.Silent || row.Badge == nil || *row.Badge != 0 {
		t.Fatalf("wrong Android badge contract: %+v", row)
	}
}

func TestPushManagerRespectsNativeDshConsent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))

	const sid = "native-dsh-sess-1"
	sessDir := filepath.Join(dsh.Home(), "sessions", "project", sid)
	if err := os.MkdirAll(sessDir, 0o700); err != nil {
		t.Fatalf("mkdir dsh session: %v", err)
	}
	raw := `{"type":"session","version":4,"id":"` + sid + `","cwd":"/project"}` + "\n" +
		`{"type":"user/message","time":2000,"data":{"role":"user","source":{"kind":"user"}}}` + "\n"
	if err := os.WriteFile(filepath.Join(sessDir, "session.v4.jsonl"), []byte(raw), 0o600); err != nil {
		t.Fatalf("write dsh fixture: %v", err)
	}
	if _, err := sessionpolicy.SaveFor("dsh", sid, sessionpolicy.Settings{HQ: true, Notify: true}); err != nil {
		t.Fatalf("save dsh session policy: %v", err)
	}
	// Ensure codex policy for the same session ID does NOT grant consent.
	if v := sessionpolicy.GetFor("codex", sid); v.HQ || v.Notify {
		t.Fatalf("unexpected codex consent for dsh session: %+v", v)
	}

	relay := &fakeRelay{}
	pm := NewPushManager(relay, nil, nil, "Mac", nil)
	pm.Register(DeviceToken{Origin: originMaster, Token: "tok-dsh", Platform: "ios"})

	pm.dispatch(Alert{
		Kind:      "waiting",
		Agent:     "DeepSeek Harness",
		Client:    "unconfirmed",
		SessionID: sid,
		HomeID:    dsh.HomeID(),
		Task:      "approve command",
	})
	got := relay.intents()
	if len(got) != 1 || got[0].Token != "tok-dsh" {
		t.Fatalf("native dsh waiting push dropped or malformed: %+v", got)
	}
}

func TestDUX002PushRecoveryResetsConsecutiveFailures(t *testing.T) {
	f := &fakeRelay{err: errors.New("relay status 502")}
	pm := NewPushManager(f, nil, nil, "Mac", nil)
	pm.Register(DeviceToken{Origin: originMaster, Token: "dev-tok", Platform: "ios"})
	pm.RegisterActivity("act-tok", "sandbox")

	// Transient failures accumulate both total and consecutive counters.
	pm.PushLiveActivity(Tally{Waiting: 1})
	waitFor(t, func() bool {
		actConsec, _, _, _ := pm.DeliveryStats()
		return actConsec > 0
	})
	pm.sendNotification(PushIntent{Token: "dev-tok", Platform: "ios", Title: "test"})
	actFails, _, pushFails, _ := pm.FailureStats()
	actConsec, _, pushConsec, _ := pm.DeliveryStats()
	if actFails == 0 || actConsec == 0 || pushFails == 0 || pushConsec == 0 {
		t.Fatalf("expected non-zero failure counts before recovery: totals=(%d,%d) consec=(%d,%d)", actFails, pushFails, actConsec, pushConsec)
	}

	// Recovery: relay starts succeeding -> consecutive failure streaks reset to 0 while totals remain observable.
	f.mu.Lock()
	f.err = nil
	f.mu.Unlock()
	pm.PushLiveActivity(Tally{Working: 1})
	waitFor(t, func() bool {
		c, lastOK, _, _ := pm.DeliveryStats()
		return c == 0 && lastOK > 0
	})
	pm.sendNotification(PushIntent{Token: "dev-tok", Platform: "ios", Title: "recovered"})
	actConsec, actLastOK, pushConsec, pushLastOK := pm.DeliveryStats()
	if actConsec != 0 || actLastOK == 0 || pushConsec != 0 || pushLastOK == 0 {
		t.Fatalf("expected consecutive failures to reset on delivery success, got consec=(%d,%d) lastOK=(%d,%d)", actConsec, pushConsec, actLastOK, pushLastOK)
	}
	actFailsAfter, _, pushFailsAfter, _ := pm.FailureStats()
	if actFailsAfter != actFails || pushFailsAfter != pushFails {
		t.Fatalf("lifetime totals should stay preserved after recovery: before=(%d,%d) after=(%d,%d)", actFails, pushFails, actFailsAfter, pushFailsAfter)
	}
}
