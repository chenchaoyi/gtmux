package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// drain non-blockingly collects every event currently buffered on ch.
func drain(ch chan sseEvent) []sseEvent {
	var out []sseEvent
	for {
		select {
		case ev := <-ch:
			out = append(out, ev)
		default:
			return out
		}
	}
}

// onClients fires with the live remote-viewer roster on connect/disconnect, and
// is heartbeated by tick() while clients are connected. The roster carries each
// viewer's identity (phone name / browser) — not just a count.
func TestHubClientRoster(t *testing.T) {
	var rosters [][]ClientInfo
	h := newHub(func() []AgentStatus { return nil }, time.Hour, nil)
	h.onClients = func(list []ClientInfo) { rosters = append(rosters, list) }

	a := h.subscribe(ClientInfo{Kind: "phone", Name: "My Phone", ConnectedAt: 1})
	b := h.subscribe(ClientInfo{Kind: "browser", Platform: "Safari 17 · macOS", ConnectedAt: 2})
	h.tick() // heartbeat while 2 connected → reports both
	h.unsubscribe(a)
	h.unsubscribe(b)
	h.tick() // none connected → no heartbeat

	wantLens := []int{1, 2, 2, 1, 0}
	if len(rosters) != len(wantLens) {
		t.Fatalf("rosters = %v, want %d emissions", rosters, len(wantLens))
	}
	for i, n := range wantLens {
		if len(rosters[i]) != n {
			t.Fatalf("roster[%d] len = %d, want %d", i, len(rosters[i]), n)
		}
	}
	// While both are connected the roster is sorted oldest-first and identifies each.
	full := rosters[1]
	if full[0].Name != "My Phone" || full[0].Kind != "phone" {
		t.Errorf("first viewer = %+v, want the phone", full[0])
	}
	if full[1].Kind != "browser" || full[1].Platform != "Safari 17 · macOS" {
		t.Errorf("second viewer = %+v, want the browser", full[1])
	}
}

// A phone behind a tunnel can leave a prior SSE connection lingering when it
// reconnects; the roster must collapse a device's connections into ONE entry
// (keyed by the enrolled device id), keeping the most-recent timestamp.
func TestHubClientDedup(t *testing.T) {
	h := newHub(func() []AgentStatus { return nil }, time.Hour, nil)
	var last []ClientInfo
	h.onClients = func(list []ClientInfo) { last = list }

	// same device (id "dev1"), two overlapping connections + a real second phone.
	h.subscribe(ClientInfo{Kind: "phone", Name: "gtmux • iPhone", DeviceID: "dev1", ConnectedAt: 100})
	h.subscribe(ClientInfo{Kind: "phone", Name: "gtmux • iPhone", DeviceID: "dev1", ConnectedAt: 250})
	h.subscribe(ClientInfo{Kind: "phone", Name: "Other", DeviceID: "dev2", ConnectedAt: 300})

	if len(last) != 2 {
		t.Fatalf("roster = %+v, want 2 (dev1 collapsed to one)", last)
	}
	var dev1 *ClientInfo
	for i := range last {
		if last[i].DeviceID == "dev1" {
			dev1 = &last[i]
		}
	}
	if dev1 == nil || dev1.ConnectedAt != 250 {
		t.Errorf("dev1 entry = %+v, want the newest connectedAt 250", dev1)
	}
}

func revOf(t *testing.T, ev sseEvent) int {
	t.Helper()
	var v struct {
		Rev int `json:"rev"`
	}
	if err := json.Unmarshal(ev.data, &v); err != nil {
		t.Fatalf("agents data %q: %v", ev.data, err)
	}
	return v.Rev
}

func TestHubDiffAndAlerts(t *testing.T) {
	snaps := [][]AgentStatus{
		{{PaneID: "%1", Agent: "Claude Code", Loc: "a:0.0", Task: "t1", Status: "working"}},
		{{PaneID: "%1", Agent: "Claude Code", Loc: "a:0.0", Task: "t1", Status: "idle", Confirmed: true}}, // working→idle = done
		{{PaneID: "%1", Status: "idle"}, {PaneID: "%2", Status: "waiting", Agent: "Codex"}},               // %2 new waiting
		{{PaneID: "%1", Status: "idle"}, {PaneID: "%2", Status: "waiting", Agent: "Codex"}},               // unchanged
	}
	i := 0
	statuses := func() []AgentStatus {
		s := snaps[i]
		if i < len(snaps)-1 {
			i++
		}
		return s
	}
	var alerts []Alert
	h := newHub(statuses, time.Hour, func(a Alert) { alerts = append(alerts, a) })
	ch := h.subscribe(ClientInfo{})

	h.tick() // first observe → agents rev1, no alert
	h.tick() // %1 working→idle → done alert + agents rev2
	h.tick() // %2 appears waiting → waiting alert + agents rev3
	h.tick() // no change → nothing

	got := drain(ch)
	// Expected interleaving: agents1, alert(done), agents2, alert(waiting), agents3.
	wantNames := []string{"agents", "alert", "agents", "alert", "agents"}
	if len(got) != len(wantNames) {
		t.Fatalf("got %d events %+v, want %d", len(got), names(got), len(wantNames))
	}
	for i, want := range wantNames {
		if got[i].name != want {
			t.Fatalf("event %d = %q, want %q (seq %v)", i, got[i].name, want, names(got))
		}
	}
	if r := revOf(t, got[0]); r != 1 {
		t.Fatalf("first rev = %d, want 1", r)
	}
	if r := revOf(t, got[4]); r != 3 {
		t.Fatalf("last rev = %d, want 3", r)
	}

	if len(alerts) != 2 || alerts[0].Kind != "done" || alerts[0].Pane != "%1" {
		t.Fatalf("alerts[0] = %+v, want done %%1", alerts)
	}
	if alerts[1].Kind != "waiting" || alerts[1].Pane != "%2" || alerts[1].Agent != "Codex" {
		t.Fatalf("alerts[1] = %+v, want waiting %%2 Codex", alerts[1])
	}
}

func TestHubDoesNotAlertForScreenOnlyIdle(t *testing.T) {
	state := AgentStatus{PaneID: "%7", Agent: "Claude Code", Status: "working"}
	var alerts []Alert
	h := newHub(func() []AgentStatus { return []AgentStatus{state} }, time.Hour, func(a Alert) { alerts = append(alerts, a) })
	h.tick()
	state.Status = "idle"
	h.tick()
	if len(alerts) != 0 {
		t.Fatalf("screen-only idle transition emitted completion alert: %+v", alerts)
	}
}

func names(evs []sseEvent) []string {
	out := make([]string, len(evs))
	for i, e := range evs {
		out[i] = e.name
	}
	return out
}

// TestHubRenudge verifies a pane that stays waiting re-alerts every renudge
// interval (Repeat=true), and that leaving waiting stops it.
func TestHubRenudge(t *testing.T) {
	working := []AgentStatus{{PaneID: "%1", Agent: "Claude Code", Loc: "a:0.0", Task: "approve?", Status: "working"}}
	waiting := []AgentStatus{{PaneID: "%1", Agent: "Claude Code", Loc: "a:0.0", Task: "approve?", Status: "waiting"}}
	cur := working
	var alerts []Alert
	h := newHub(func() []AgentStatus { return cur }, time.Hour, func(a Alert) { alerts = append(alerts, a) })
	now := time.Unix(0, 0)
	h.now = func() time.Time { return now }
	h.renudge = 5 * time.Minute

	h.tick() // observe working (prev set), no alert
	cur = waiting
	h.tick() // working→waiting: one fresh alert, clock starts at now=0
	if len(alerts) != 1 || alerts[0].Kind != "waiting" || alerts[0].Repeat {
		t.Fatalf("transition: got %+v, want 1 fresh waiting alert", alerts)
	}

	now = now.Add(2 * time.Minute) // inside the interval
	h.tick()
	if len(alerts) != 1 {
		t.Fatalf("re-nudged too early: %+v", alerts)
	}

	now = now.Add(4 * time.Minute) // 6m since the alert → past 5m
	h.tick()
	if len(alerts) != 2 || !alerts[1].Repeat || alerts[1].Pane != "%1" {
		t.Fatalf("expected a re-nudge (Repeat), got %+v", alerts)
	}

	now = now.Add(6 * time.Minute) // past the interval again
	h.tick()
	if len(alerts) != 3 || !alerts[2].Repeat {
		t.Fatalf("expected a second re-nudge, got %+v", alerts)
	}

	cur = working // you acted → no longer waiting
	h.tick()
	now = now.Add(30 * time.Minute)
	h.tick()
	if len(alerts) != 3 {
		t.Fatalf("nudged after leaving waiting: %+v", alerts)
	}
}

func TestHubTally(t *testing.T) {
	cur := []AgentStatus{
		{PaneID: "%1", Agent: "Claude Code", Loc: "proj:0.0", Task: "approve?", Status: "waiting"},
		{PaneID: "%2", Agent: "Codex", Loc: "proj:1.0", Status: "working"},
	}
	var tallies []Tally
	h := newHub(func() []AgentStatus { return cur }, time.Hour, nil)
	h.onTally = func(tl Tally) { tallies = append(tallies, tl) }

	h.tick() // first observation publishes the initial tally
	want0 := Tally{Waiting: 1, Working: 1, WaitingTitle: "approve?", WaitingSession: "proj", Items: []TallyItem{
		{Title: "approve?", Status: "waiting"},
		{Title: "proj", Status: "working"},
	}}
	if len(tallies) != 1 || !tallyEqual(tallies[0], want0) {
		t.Fatalf("initial tally = %+v", tallies)
	}

	h.tick() // unchanged → no new tally push
	if len(tallies) != 1 {
		t.Fatalf("tally pushed without a change: %+v", tallies)
	}

	cur = []AgentStatus{{PaneID: "%2", Agent: "Codex", Loc: "proj:1.0", Status: "idle"}}
	h.tick() // counts changed → push once
	if len(tallies) != 2 || !tallyEqual(tallies[1], Tally{Idle: 1}) {
		t.Fatalf("changed tally = %+v", tallies)
	}
}

// The supervisor (HQ) is a meta-layer: it must never count toward the WORKER tally the
// lockscreen shows, nor set the "who's waiting" headline — even when HQ itself is
// waiting (hq-meta-layer).
func TestHubTallyExcludesSupervisor(t *testing.T) {
	cur := []AgentStatus{
		// HQ itself waiting — must NOT count, must NOT set the headline.
		{PaneID: "%1", Agent: "Claude Code", Loc: "hq:0.0", Task: "your call?", Status: "waiting", Role: "supervisor"},
		{PaneID: "%7", Agent: "Claude Code", Loc: "api:0.0", Task: "run tests?", Status: "waiting"},
		{PaneID: "%2", Agent: "Codex", Loc: "worker:0.0", Status: "working"},
	}
	var tallies []Tally
	h := newHub(func() []AgentStatus { return cur }, time.Hour, nil)
	h.onTally = func(tl Tally) { tallies = append(tallies, tl) }

	h.tick()
	if len(tallies) != 1 {
		t.Fatalf("want one tally, got %+v", tallies)
	}
	got := tallies[0]
	if got.Waiting != 1 { // the worker only —HQ excluded
		t.Errorf("Waiting = %d, want 1 (HQ must not count)", got.Waiting)
	}
	if got.Working != 1 {
		t.Errorf("Working = %d, want 1", got.Working)
	}
	// The headline is the WORKER, never HQ, even though HQ sorts first.
	if got.WaitingSession != "api" || got.WaitingTitle != "run tests?" {
		t.Errorf("headline = %q/%q, want api/run tests? (HQ must not hijack it)", got.WaitingSession, got.WaitingTitle)
	}
}

// TestHubNilStatuses verifies the loop is a safe no-op without a status source.
func TestHubNilStatuses(t *testing.T) {
	h := newHub(nil, time.Hour, nil)
	ch := h.subscribe(ClientInfo{})
	h.tick()
	if got := drain(ch); len(got) != 0 {
		t.Fatalf("nil statuses emitted %v", names(got))
	}
	if h.currentRev() != 0 {
		t.Fatalf("rev advanced without statuses")
	}
}

// browserPlatform sniffs a coarse "<Browser> · <OS>" label; order matters since
// Edge/Chrome UAs also contain "Safari"/"Chrome".
func TestBrowserPlatform(t *testing.T) {
	cases := map[string]string{
		"": "",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15":                   "Safari 17 · macOS",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1": "Safari 17 · iPhone",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36 Edg/120.0.0.0":           "Edge 120 · Windows",
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36":                                   "Chrome 120 · Linux",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:121.0) Gecko/20100101 Firefox/121.0":                                                        "Firefox 121 · Windows",
	}
	for ua, want := range cases {
		if got := browserPlatform(ua); got != want {
			t.Errorf("browserPlatform(%q) = %q, want %q", ua, got, want)
		}
	}
}

// sanitizeClientTag keeps only a short "iOS 17.5"-shaped string, dropping control
// chars, other scripts, and a wall of text (the tag is untrusted client input).
func TestSanitizeClientTag(t *testing.T) {
	cases := map[string]string{
		"iOS 17.5":                           "iOS 17.5",
		"Android 14":                         "Android 14",
		"":                                   "",
		"  iOS 17.5  ":                       "iOS 17.5",
		"iOS 17.5\n\x1b[31mHACK":             "iOS 17.531mHACK",          // control/ESC/[ stripped, letters kept
		"iOS 危险 17.5":                        "iOS  17.5",                // non-ASCII dropped
		"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA": "AAAAAAAAAAAAAAAAAAAAAAAA", // capped at 24
	}
	for in, want := range cases {
		if got := sanitizeClientTag(in); got != want {
			t.Errorf("sanitizeClientTag(%q) = %q, want %q", in, got, want)
		}
	}
}

// clientInfo resolves a device token to its enrolled phone (name + kind), and any
// other token (the shared master secret a browser uses) to an anonymous browser.
func TestClientInfoIdentity(t *testing.T) {
	en := NewEnrollManager([]EnrolledDevice{{ID: "a", Token: "tok-phone", Name: "My Phone"}}, nil)
	s := New(Config{Addr: "x", Token: "master"}, Deps{Enroll: en})

	rp := httptest.NewRequest(http.MethodGet, "/api/events", nil)
	rp.Header.Set("Authorization", "Bearer tok-phone")
	rp.Header.Set("X-Gtmux-Client", "iOS 17.5")
	if info := s.clientInfo(rp); info.Kind != "phone" || info.Name != "My Phone" || info.Platform != "iOS 17.5" {
		t.Errorf("device token → %+v, want phone 'My Phone' / 'iOS 17.5'", info)
	}

	rb := httptest.NewRequest(http.MethodGet, "/api/events", nil)
	rb.Header.Set("Authorization", "Bearer master")
	rb.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15")
	info := s.clientInfo(rb)
	if info.Kind != "browser" || info.Name != "" || info.Platform != "Safari 17 · macOS" {
		t.Errorf("master token → %+v, want anonymous 'Safari · macOS' browser", info)
	}
}

// clientPlatform is the lean roster label: the app's self-reported X-Gtmux-Client tag
// wins; a browser (no tag) falls back to a User-Agent sniff. It differs from clientInfo
// only in being a bare string for the paired-device list.
func TestClientPlatform(t *testing.T) {
	s := New(Config{Addr: "x", Token: "master"}, Deps{})

	rp := httptest.NewRequest(http.MethodGet, "/api/agents", nil)
	rp.Header.Set("X-Gtmux-Client", "iOS 17.5")
	if got := s.clientPlatform(rp); got != "iOS 17.5" {
		t.Errorf("app tag → %q, want 'iOS 17.5'", got)
	}

	rb := httptest.NewRequest(http.MethodGet, "/api/agents", nil)
	rb.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15")
	if got := s.clientPlatform(rb); got != "Safari 17 · macOS" {
		t.Errorf("browser UA → %q, want 'Safari 17 · macOS'", got)
	}
}

// SetPlatform records a device's platform in-memory, ignores blanks (so a header-less
// request never clobbers a known tag), and only writes on a change.
func TestSetPlatform(t *testing.T) {
	en := NewEnrollManager([]EnrolledDevice{{ID: "a", Token: "tok", Name: "Phone"}}, nil)

	en.SetPlatform("tok", "iOS 17.5")
	if d, _ := en.DeviceByToken("tok"); d.Platform != "iOS 17.5" {
		t.Fatalf("after set → %q, want 'iOS 17.5'", d.Platform)
	}
	// A blank tag (request without the header) must not erase the known one.
	en.SetPlatform("tok", "")
	if d, _ := en.DeviceByToken("tok"); d.Platform != "iOS 17.5" {
		t.Errorf("blank set clobbered → %q, want 'iOS 17.5'", d.Platform)
	}
	// An unknown token is a silent no-op.
	en.SetPlatform("nope", "Android 14")
	if _, ok := en.DeviceByToken("nope"); ok {
		t.Errorf("unknown token created an entry")
	}
	// The roster surfaces the platform.
	if got := en.Devices(); len(got) != 1 || got[0].Platform != "iOS 17.5" {
		t.Errorf("roster = %+v, want one device with platform 'iOS 17.5'", got)
	}
}

func TestEventsSSEStream(t *testing.T) {
	s := New(Config{Addr: "127.0.0.1:0", Token: testToken}, Deps{
		AgentStatuses: func() []AgentStatus { return nil },
	})
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	// /api/events is auth-guarded like every other /api/* route.
	resp, err := http.Get(ts.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no token = %d, want 401", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/events", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content-type = %q, want text/event-stream", ct)
	}

	// The handler syncs a just-connected client with an initial agents event.
	got := readEvent(t, bufio.NewReader(resp.Body))
	if !strings.Contains(got, "event: agents") || !strings.Contains(got, `"rev"`) {
		t.Fatalf("initial event = %q", got)
	}
}

// readEvent reads one SSE frame (lines up to the blank separator).
func readEvent(t *testing.T, br *bufio.Reader) string {
	t.Helper()
	var b strings.Builder
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("read sse: %v", err)
		}
		if line == "\n" {
			return b.String()
		}
		b.WriteString(line)
	}
}

func TestTopTallyItems(t *testing.T) {
	waiters := []AgentStatus{
		{Task: "fix the bug", Status: "waiting", Since: 940},
		{Task: "review PR", Status: "waiting", Since: 880},
	}
	workers := []AgentStatus{
		{Task: "run tests", Status: "working", Since: 760},
		{Task: "build", Status: "working", Since: 700},
	}
	items, more := topTallyItems(waiters, workers)
	// cap 3: both waiters (newest first) + the newest worker. Since is the epoch
	// the state started, verbatim (the widget renders the relative time locally).
	if len(items) != 3 {
		t.Fatalf("len(items) = %d, want 3", len(items))
	}
	if items[0].Title != "fix the bug" || items[0].Status != "waiting" || items[0].Since != 940 {
		t.Errorf("items[0] = %+v", items[0])
	}
	if items[1].Title != "review PR" || items[1].Since != 880 {
		t.Errorf("items[1] = %+v", items[1])
	}
	if items[2].Status != "working" || items[2].Since != 760 { // waiters before workers
		t.Errorf("items[2] = %+v", items[2])
	}
	if more != 1 { // 4 active − 3 shown
		t.Errorf("more = %d, want 1", more)
	}
}

func TestTopTallyItemsTitleFallback(t *testing.T) {
	// no task → falls back to the session from loc
	items, _ := topTallyItems([]AgentStatus{{Loc: "mysess:1.0", Status: "waiting", Since: 900}}, nil)
	if len(items) != 1 || items[0].Title != "mysess" {
		t.Fatalf("title fallback = %+v", items)
	}
}

// The fast tick (hq-wake-reliability) runs the HQ nudge drain from the hub's single
// goroutine, well ahead of the resource-sampling slow tick — a knock queued behind a
// half-typed HQ draft must land in seconds, not on a df/ps cadence.
func TestHubFastTick(t *testing.T) {
	if fastTickInterval >= slowTickInterval {
		t.Fatalf("the drain backstop must be faster than the sampler: fast=%v slow=%v",
			fastTickInterval, slowTickInterval)
	}
	fast, slow := make(chan struct{}, 8), make(chan struct{}, 8)
	h := newHub(func() []AgentStatus { return nil }, time.Hour, nil)
	h.fastEvery = 10 * time.Millisecond // the real cadence, without the real wait
	h.onFastTick = func() { fast <- struct{}{} }
	h.onSlowTick = func() { slow <- struct{}{} }

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go h.run(ctx)

	for i := 0; i < 2; i++ {
		select {
		case <-fast:
		case <-time.After(2 * time.Second):
			t.Fatalf("the fast tick should fire repeatedly; got %d of 2", i)
		}
	}
	<-slow // the slow tick's initial evaluation
	select {
	case <-slow:
		t.Fatal("the slow tick must keep its own (much slower) cadence")
	default:
	}
}

// The VERSION is what makes a browser row identify anything: "Safari 17 · macOS" describes
// half the machines on a network. Each browser's version lives behind a different token,
// and the order they are tested in matters — every Chromium browser also says "Chrome",
// and Safari's own `Safari/605` is the WebKit build, not the Safari version a person means.
func TestBrowserPlatformCarriesTheVersion(t *testing.T) {
	for _, tc := range []struct{ ua, want string }{
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15", "Safari 17 · macOS"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36", "Chrome 141 · macOS"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36 Edg/141.0.0.0", "Edge 141 · Windows"},
		{"Mozilla/5.0 (X11; Linux x86_64; rv:130.0) Gecko/20100101 Firefox/130.0", "Firefox 130 · Linux"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) CriOS/141.0.0.0 Mobile Safari/604.1", "Chrome 141 · iPhone"},
		{"Mozilla/5.0 (iPad) FxiOS/130.0 Mobile Safari/604.1", "Firefox 130 · iPad"},
		{"Mozilla/5.0 (iPhone) EdgiOS/141.0 Mobile Safari/604.1", "Edge 141 · iPhone"},
		{"Mozilla/5.0 (Linux; Android 14) Chrome/141.0 EdgA/141.0", "Edge 141 · Android"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1", "Safari 17 · iPhone"},
	} {
		if got := browserPlatform(tc.ua); got != tc.want {
			t.Errorf("browserPlatform(%.40s…) = %q, want %q", tc.ua, got, tc.want)
		}
	}
}

// A User-Agent is attacker-controlled text that lands in the Mac's UI. The version read
// is bounded and stops at the first non-digit, so a hostile UA cannot push a wall of
// characters into a device row.
func TestMajorVersionIsBounded(t *testing.T) {
	if got := majorVersion("X/99999999999", "X/"); got != "9999" {
		t.Errorf("majorVersion capped at 4 digits, got %q", got)
	}
	if got := majorVersion("X/12abc", "X/"); got != "12" {
		t.Errorf("majorVersion must stop at the first non-digit, got %q", got)
	}
	if got := majorVersion("no token here", "X/"); got != "" {
		t.Errorf("a missing token must yield nothing, got %q", got)
	}
}

// X-Forwarded-For is a string the caller chose unless the caller is our own tunnel client,
// which reaches serve over loopback. Trusting it unconditionally — as this did — let
// anyone on the network write the address the paired-device roster reports. Measured on a
// live serve before the fix: a request from the same machine carrying
// `X-Forwarded-For: 8.8.8.8` made the roster say 8.8.8.8.
func TestClientIPTrustsForwardedForOnlyFromLoopback(t *testing.T) {
	req := func(remote, xff string) *http.Request {
		r := httptest.NewRequest("GET", "/api/agents", nil)
		r.RemoteAddr = remote
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		return r
	}
	// Our own tunnel client: the header is the only way the real address can arrive.
	if got := clientIP(req("127.0.0.1:5321", "203.0.113.9")); got != "203.0.113.9" {
		t.Errorf("loopback peer: got %q, want the forwarded address", got)
	}
	// A LAN caller claiming to be someone else must be reported as ITSELF.
	if got := clientIP(req("192.168.1.50:5321", "8.8.8.8")); got != "192.168.1.50" {
		t.Errorf("LAN peer: got %q, want its own address — the header is not evidence", got)
	}
	// No header, loopback peer: the truth is loopback.
	if got := clientIP(req("127.0.0.1:5321", "")); got != "127.0.0.1" {
		t.Errorf("got %q, want 127.0.0.1", got)
	}
	// A chain: the RIGHTMOST entry is the one our own proxy wrote. Cloudflare APPENDS the
	// address it saw to whatever the caller sent, so everything to the left of it is the
	// caller's own choice. This used to take the leftmost as "the original client", which
	// is only true when every hop is trusted — and here only the last one is.
	if got := clientIP(req("[::1]:5321", "10.0.0.1, 203.0.113.9")); got != "203.0.113.9" {
		t.Errorf("got %q, want the rightmost address, the one our proxy appended", got)
	}
	// A trailing separator names nobody; the peer is the truth then.
	if got := clientIP(req("127.0.0.1:5321", "203.0.113.9, ")); got != "127.0.0.1" {
		t.Errorf("got %q, want the peer when the last entry is empty", got)
	}
}

// One client cannot be a new caller on every request (found in the 2026-09-22 self-check).
// Through the tunnel the forwarded-for chain arrives as "<whatever the caller sent>, <what
// our proxy saw>", and the limiter keyed on the FIRST entry. Measured with the real
// functions: one client rotating that entry got 60 wrong codes through in a minute, never
// met its per-caller limit of 10, and used up the whole machine's allowance, which locks
// every other person out of pairing for as long as it keeps going.
func TestOneClientCannotRotateItsWayPastTheRedeemLimit(t *testing.T) {
	l := newRedeemLimiter()
	passed := 0
	for i := 0; i < 50; i++ {
		r := httptest.NewRequest("POST", "/api/enroll", nil)
		r.RemoteAddr = "127.0.0.1:51000"
		r.Header.Set("X-Forwarded-For", fmt.Sprintf("10.9.%d.%d, 203.0.113.9", i/200, i%200))
		ip := clientIP(r)
		if !l.allow(ip) {
			continue
		}
		passed++
		l.failed(ip)
	}
	if passed != l.perIP {
		t.Errorf("one client got %d wrong codes past the limiter, want %d", passed, l.perIP)
	}
}

func TestInterruptedAndFailedTurnsDoNotEmitDoneAlerts(t *testing.T) {
	for _, reason := range []string{"interrupted", "error"} {
		t.Run(reason, func(t *testing.T) {
			state := AgentStatus{PaneID: "%19", Agent: "Codex", Status: "working"}
			var alerts []Alert
			h := newHub(func() []AgentStatus { return []AgentStatus{state} }, time.Hour, func(a Alert) { alerts = append(alerts, a) })
			ch := h.subscribe(ClientInfo{})
			h.tick()
			drain(ch)
			state.Status, state.EndReason = "idle", reason
			h.tick()
			if len(alerts) != 0 {
				t.Fatalf("non-success caused alerts: %+v", alerts)
			}
			if got := drain(ch); len(got) != 1 || got[0].name != "agents" {
				t.Fatalf("idle radar change must still reach viewers: %+v", got)
			}
			state.Status, state.EndReason = "working", ""
			h.tick()
			drain(ch)
			state.Status, state.Confirmed = "idle", true
			h.tick()
			if len(alerts) != 1 || alerts[0].Kind != "done" {
				t.Fatalf("next successful turn must alert: %+v", alerts)
			}
		})
	}
}

// BG-SUB-004: Server completion hub withholds premature done alerts while a.Bg is
// active and emits done once background work settles on confirmed idle.
func TestBGSUB004_BackgroundRunningWithholdsDoneAlertUntilSettled(t *testing.T) {
	st := AgentStatus{PaneID: "%12", Agent: "Antigravity", Status: "working", Since: 100}
	var alerts []Alert
	h := newHub(func() []AgentStatus { return []AgentStatus{st} }, time.Hour, func(a Alert) { alerts = append(alerts, a) })
	ch := h.subscribe(ClientInfo{})
	h.tick()
	drain(ch)

	// Main turn stops with 3 subagents still running: confirmed idle + bg=true must NOT fire done.
	st.Status, st.Confirmed, st.CompletionID, st.CompletedAt = "idle", true, "c-1", 110*int64(time.Second)
	st.Bg, st.BgCount, st.BgText = true, 3, "Mobile Settings UX Auditor"
	h.tick()
	if len(alerts) != 0 {
		t.Fatalf("idle+bg emitted premature alerts: %+v", alerts)
	}

	// Subagents finish and bg clears on confirmed idle: armed completion now fires once.
	st.Bg, st.BgCount, st.BgText = false, 0, ""
	h.tick()
	if len(alerts) != 1 || alerts[0].Kind != "done" {
		t.Fatalf("expected 1 done alert once bg settled, got %+v", alerts)
	}

	// Subsequent identical idle poll does not duplicate the done alert.
	h.tick()
	if len(alerts) != 1 {
		t.Fatalf("duplicate done alert after settle: %+v", alerts)
	}
}
