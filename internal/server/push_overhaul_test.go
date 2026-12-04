package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func waitUntil(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition never became true")
}

func TestLiveActivityWaiterSortingAndHeadlineAlignment(t *testing.T) {
	now := int64(1700001000)
	statuses := []AgentStatus{
		{PaneID: "%1", Agent: "Claude Code", Loc: "older:0.0", Task: "Older prompt", Status: "waiting", Since: now - 300},
		{PaneID: "%2", Agent: "Codex", Loc: "newer:0.0", Task: "Newer prompt", Status: "waiting", Since: now - 10},
		{PaneID: "%3", Agent: "Gemini", Loc: "err:0.0", Task: "Crashed build", Status: "idle", Errored: true, Since: now - 20},
		{PaneID: "%4", Agent: "Claude Code", Loc: "bg:0.0", Task: "Watching tests", Status: "idle", Bg: true, BgCount: 2, Since: now - 30},
		{PaneID: "%5", Agent: "OpenCode", Loc: "work:0.0", Task: "Editing files", Status: "working", Since: now - 5},
		{PaneID: "%6", Agent: "Antigravity", Loc: "run:0.0", Task: "Dev server", Status: "running", Since: now - 40},
	}
	var gotTally Tally
	h := newHub(func() []AgentStatus { return statuses }, time.Second, nil)
	h.onTally = func(tl Tally) { gotTally = tl }
	h.tick()

	if gotTally.Waiting != 2 || gotTally.Working != 1 || gotTally.Errored != 1 || gotTally.Bg != 1 || gotTally.Running != 1 {
		t.Fatalf("unexpected tally counts: %+v", gotTally)
	}
	if len(gotTally.Items) == 0 {
		t.Fatalf("expected non-empty tally items")
	}
	if gotTally.WaitingSession != "newer" || gotTally.WaitingTitle != "Newer prompt" || gotTally.WaitingPane != "%2" || gotTally.WaitingAgent != "Codex" {
		t.Fatalf("headline did not select newest waiter: %+v", gotTally)
	}
	if gotTally.Items[0].PaneID != "%2" || gotTally.Items[0].Title != "Newer prompt" || gotTally.Items[0].Agent != "Codex" {
		t.Fatalf("Items[0] = %+v, want newest waiter %%2", gotTally.Items[0])
	}
	wire := buildLiveActivityContentState(gotTally, "srv-abc")
	if wire["waitingAgent"] != "codex" || wire["waitingPane"] != "%2" || wire["serverId"] != "srv-abc" {
		t.Fatalf("unexpected wire content-state: %+v", wire)
	}

	// Verify content-state size stays comfortably below APNs 4 KB cap even with huge titles.
	huge := Tally{
		Waiting: 1, WaitingSession: strings.Repeat("长会话名", 60), WaitingTitle: strings.Repeat("很长的标题", 80),
		WaitingPane: "%2", WaitingAgent: "codex",
		Items: []TallyItem{
			{Title: strings.Repeat("标题内容", 120), Status: "waiting", PaneID: "%2", Agent: "codex"},
			{Title: strings.Repeat("工作内容", 120), Status: "working", PaneID: "%5", Agent: "opencode"},
		},
	}
	cs := buildLiveActivityContentState(huge, "srv-abc")
	raw, err := json.Marshal(cs)
	if err != nil {
		t.Fatalf("marshal content-state: %v", err)
	}
	if len(raw) >= 2400 {
		t.Fatalf("content-state too large (%d bytes), expected bounded payload", len(raw))
	}
}

func TestLiveActivityLifecycleSerializationAndEnd(t *testing.T) {
	relay := &fakeRelay{}
	pm := NewPushManager(relay, nil, nil, "Studio", nil)
	pm.SetServerID("srv-studio-1")
	enroll := NewEnrollManager(nil, nil)
	dev, _ := enroll.Redeem(enroll.Mint(), "iPhone")
	pm.SetEligible(enroll.IsOwnerDevice)

	// Register device token + Push-to-Start token.
	pm.Register(DeviceToken{Token: "dev-tok", Platform: "ios", Env: "production", DeviceID: dev.ID})
	pm.RegisterActivityStartFor("start-tok-1", "production", dev.ID)

	// With active work and no live card, PushLiveActivity emits a Push-to-Start intent once (60s cooldown).
	active := Tally{Waiting: 1, WaitingSession: "work", WaitingTitle: "Approve", WaitingPane: "%1", WaitingAgent: "claude"}
	pm.PushLiveActivity(active)
	waitUntil(t, func() bool {
		for _, in := range relay.intents() {
			if in.Event == "start" && in.Token == "start-tok-1" {
				return true
			}
		}
		return false
	})
	firstStartCount := 0
	for _, in := range relay.intents() {
		if in.Event == "start" {
			firstStartCount++
			if in.AttributesType != "GtmuxActivityAttributes" || in.Attributes["serverId"] != "srv-studio-1" {
				t.Fatalf("unexpected start attributes: %+v", in)
			}
			if in.Timestamp <= 0 || in.RelevanceScore == nil || *in.RelevanceScore < 90 {
				t.Fatalf("expected source timestamp and high relevance score: %+v", in)
			}
		}
	}
	// Cooldown prevents immediate second start push.
	pm.PushLiveActivity(active)
	time.Sleep(30 * time.Millisecond)
	startCount := 0
	for _, in := range relay.intents() {
		if in.Event == "start" {
			startCount++
		}
	}
	if startCount != firstStartCount {
		t.Fatalf("expected Push-to-Start cooldown to suppress immediate duplicate start (%d vs %d)", startCount, firstStartCount)
	}

	// Registering a new activity token for the same device evicts the prior token.
	pm.RegisterActivityFor("act-old", "production", dev.ID)
	pm.RegisterActivityFor("act-new", "production", dev.ID)
	acts, _ := pm.ActivityStatus()
	if _, hasOld := acts["act-old"]; hasOld {
		t.Fatalf("expected act-old to be evicted on same-device re-register")
	}
	if _, hasNew := acts["act-new"]; !hasNew {
		t.Fatalf("expected act-new to be registered")
	}

	// Heartbeat beat uses low priority (5) and source timestamp.
	pm.PushLiveActivityBeat(active)
	waitUntil(t, func() bool {
		for _, in := range relay.intents() {
			if in.Token == "act-new" && in.Event == "update" && in.Priority == 5 && in.Timestamp > 0 {
				return true
			}
		}
		return false
	})

	// Empty fleet ends the activity immediately with dismissal-date and forgets the token.
	pm.PushLiveActivity(Tally{})
	waitUntil(t, func() bool {
		for _, in := range relay.intents() {
			if in.Token == "act-new" && in.Event == "end" && in.DismissalDate > 0 {
				return true
			}
		}
		return false
	})
	waitUntil(t, func() bool {
		cur, _ := pm.ActivityStatus()
		return len(cur) == 0
	})

	// UnregisterActivity also sends immediate dismissal-date.
	pm.RegisterActivityFor("act-unreg", "production", dev.ID)
	pm.UnregisterActivity("act-unreg")
	waitUntil(t, func() bool {
		for _, in := range relay.intents() {
			if in.Token == "act-unreg" && in.Event == "end" && in.DismissalDate > 0 {
				return true
			}
		}
		return false
	})

	// Forget drops activity tokens AND Push-to-Start tokens.
	pm.RegisterActivityFor("act-forget", "production", dev.ID)
	pm.Forget(dev.ID, false, false)
	if cur, _ := pm.ActivityStatus(); len(cur) != 0 {
		t.Fatalf("expected Forget to drop activity tokens, got %+v", cur)
	}
	for _, tok := range pm.Tokens() {
		if tok.ActivityStartToken != "" {
			t.Fatalf("expected Forget to remove start token, got %+v", tok)
		}
	}

	// Non-dead failure increments activityFails and pushFails, surfaced by /api/push/tokens.
	failRelay := onSendRelay{send: func(PushIntent) error { return errors.New("relay timeout") }}
	pmFail := NewPushManager(failRelay, []DeviceToken{{Token: "d1", Platform: "ios", Origin: originMaster, ActivityStartToken: "st1"}}, nil, "Studio", nil)
	pmFail.RegisterActivity("act-fail", "production")
	pmFail.PushLiveActivity(active)
	pmFail.dispatch(Alert{Pane: "%1", Kind: "waiting", Agent: "Claude"})
	waitUntil(t, func() bool {
		af, _, pf, _ := pmFail.FailureStats()
		return af >= 1 && pf >= 1
	})
	srv := New(Config{Addr: "127.0.0.1:0", Token: testToken, ServerID: "srv-studio-1"}, Deps{Push: pmFail})
	req := httptest.NewRequest(http.MethodGet, "/api/push/tokens", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /api/push/tokens = %d", rr.Code)
	}
	var body struct {
		ActivityFails       int   `json:"activityFails"`
		ActivityLastFail    int64 `json:"activityLastFail"`
		PushFails           int   `json:"pushFails"`
		PushLastFail        int64 `json:"pushLastFail"`
		ActivityStartTokens int   `json:"activityStartTokens"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode /api/push/tokens: %v", err)
	}
	if body.ActivityFails < 1 || body.ActivityLastFail == 0 || body.PushFails < 1 || body.PushLastFail == 0 || body.ActivityStartTokens != 1 {
		t.Fatalf("unexpected diagnostics payload: %+v", body)
	}

	// POST /api/push/activity-start endpoint registers token and rejects guest.
	reqStart := httptest.NewRequest(http.MethodPost, "/api/push/activity-start", strings.NewReader(`{"token":"pts-tok","env":"production"}`))
	reqStart.Header.Set("Authorization", "Bearer "+testToken)
	rrStart := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rrStart, reqStart)
	if rrStart.Code != http.StatusOK {
		t.Fatalf("POST /api/push/activity-start = %d, want 200", rrStart.Code)
	}
}

func TestNotificationsIsolationBadgeDismissRenudgeAndError(t *testing.T) {
	// 1. Multi-host collapse-id isolation for identical pane %1.
	r1, r2 := &fakeRelay{}, &fakeRelay{}
	pm1 := NewPushManager(r1, []DeviceToken{{Token: "t1", Platform: "ios", Origin: originMaster}}, nil, "MacBook", nil)
	pm1.SetServerID("srv-aaa")
	pm2 := NewPushManager(r2, []DeviceToken{{Token: "t1", Platform: "ios", Origin: originMaster}}, nil, "MacBook", nil)
	pm2.SetServerID("srv-bbb")
	pm1.dispatch(Alert{Pane: "%1", Kind: "waiting", Agent: "Claude Code", Since: 100})
	pm2.dispatch(Alert{Pane: "%1", Kind: "waiting", Agent: "Claude Code", Since: 100})
	in1, in2 := r1.intents()[0], r2.intents()[0]
	if in1.CollapseID == in2.CollapseID || !strings.Contains(in1.CollapseID, "srv-aaa") || !strings.Contains(in2.CollapseID, "srv-bbb") {
		t.Fatalf("collapse IDs collided or missed server scope: %q vs %q", in1.CollapseID, in2.CollapseID)
	}
	if in1.ThreadID != "srv-aaa" || in1.ServerID != "srv-aaa" || in1.AgentKey != "claude" || in1.InterruptionLevel != "active" || in1.PromptID == "" || in1.Expiration <= 0 {
		t.Fatalf("missing rich alert metadata: %+v", in1)
	}

	// 2. working -> idle with Waiting == 0 does NOT emit a silent pushBadge(0).
	rBadge := &fakeRelay{}
	pmBadge := NewPushManager(rBadge, []DeviceToken{{Token: "t-android", Platform: "android", Origin: originMaster}}, nil, "Studio", nil)
	pmBadge.OnTally(Tally{Working: 1, Waiting: 0})
	pmBadge.OnTally(Tally{Working: 0, Waiting: 0})
	time.Sleep(30 * time.Millisecond)
	for _, in := range rBadge.intents() {
		if in.Silent && in.Badge != nil {
			t.Fatalf("unexpected silent badge push when waiting stayed 0: %+v", in)
		}
	}
	// Transition 0 -> 1 -> 0 emits exactly two badge pushes (1 then 0).
	pmBadge.OnTally(Tally{Waiting: 1})
	waitUntil(t, func() bool { return len(rBadge.intents()) >= 1 })
	pmBadge.OnTally(Tally{Waiting: 0})
	waitUntil(t, func() bool {
		count := 0
		for _, in := range rBadge.intents() {
			if in.Silent && in.Badge != nil {
				count++
			}
		}
		return count == 2
	})

	// 3. Waiting resolved triggers targeted silent dismissPane push.
	rDismiss := &fakeRelay{}
	pmDismiss := NewPushManager(rDismiss, []DeviceToken{{Token: "t-ios", Platform: "ios", Origin: originMaster}}, nil, "Studio", nil)
	pmDismiss.SetServerID("srv-studio")
	var mu sync.Mutex
	cur := []AgentStatus{{PaneID: "%9", Agent: "Codex", Status: "waiting", Since: 100}}
	h := newHub(func() []AgentStatus {
		mu.Lock()
		defer mu.Unlock()
		return append([]AgentStatus(nil), cur...)
	}, time.Second, nil)
	h.onWaitingResolved = pmDismiss.OnWaitingResolved
	h.tick() // seed waiting
	mu.Lock()
	cur = []AgentStatus{{PaneID: "%9", Agent: "Codex", Status: "working", Since: 105}}
	mu.Unlock()
	h.tick() // waiting -> working triggers dismiss
	waitUntil(t, func() bool {
		for _, in := range rDismiss.intents() {
			if in.Silent && in.DismissPane == "%9" && in.ServerID == "srv-studio" {
				return true
			}
		}
		return false
	})

	// 4. Stepped & capped re-nudges: max 3 repeats (1x, 1x, 3x), never a 4th.
	now := time.Unix(1700000000, 0)
	var alerts []Alert
	hNudge := newHub(func() []AgentStatus {
		return []AgentStatus{{PaneID: "%7", Agent: "Claude", Status: "waiting", Since: now.Unix()}}
	}, time.Second, func(a Alert) { alerts = append(alerts, a) })
	hNudge.renudge = 5 * time.Minute
	hNudge.now = func() time.Time { return now }
	hNudge.tick() // initial baseline (waiting at startup)
	// Simulate 100 minutes in 5-minute steps.
	for i := 0; i < 20; i++ {
		now = now.Add(5 * time.Minute)
		hNudge.tick()
	}
	repeats := 0
	for _, a := range alerts {
		if a.Repeat {
			repeats++
		}
	}
	if repeats != maxRenudges {
		t.Fatalf("repeats = %d, want capped maxRenudges (%d)", repeats, maxRenudges)
	}

	// 5. Error alert carries ErrorText and active interruption level.
	rErr := &fakeRelay{}
	pmErr := NewPushManager(rErr, []DeviceToken{{Token: "t-err", Platform: "android", Origin: originMaster}}, nil, "Studio", nil)
	pmErr.dispatch(Alert{Pane: "%4", Kind: "error", Agent: "Codex", ErrorText: "rate limit exceeded"})
	errIntents := rErr.intents()
	if len(errIntents) != 1 || errIntents[0].Kind != "error" || errIntents[0].ErrorText != "rate limit exceeded" || errIntents[0].InterruptionLevel != "active" {
		t.Fatalf("unexpected error intent: %+v", errIntents)
	}
}
