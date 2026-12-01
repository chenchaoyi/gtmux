package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TER-003: Server hub emits kind=error SSE alert once on fresh errored-idle
// transition, and PushManager delivers error pushes to tokens subscribed to
// waiting (or all kinds) with options=0 and error_text copy.
func TestTER003_HubEmitsErrorAlertAndPushManagerRoutesToWaitingTokens(t *testing.T) {
	const errSummary = "NOT_FOUND (code 404): Requested entity was not found."
	snaps := [][]AgentStatus{
		{{PaneID: "%7", Agent: "Antigravity", Loc: "site:0.0", Task: "build site", Status: "working"}},
		{{PaneID: "%7", Agent: "Antigravity", Loc: "site:0.0", Task: "build site", Status: "idle", Errored: true, EndReason: "error", ErrorText: errSummary}},
		{{PaneID: "%7", Agent: "Antigravity", Loc: "site:0.0", Task: "build site", Status: "idle", Errored: true, EndReason: "error", ErrorText: errSummary}},
	}
	idx := 0
	statuses := func() []AgentStatus {
		s := snaps[idx]
		if idx < len(snaps)-1 {
			idx++
		}
		return s
	}

	var alerts []Alert
	h := newHub(statuses, time.Hour, func(a Alert) { alerts = append(alerts, a) })
	ch := h.subscribe(ClientInfo{})

	h.tick() // observe working
	h.tick() // working -> errored idle
	h.tick() // unchanged errored idle -> no duplicate alert

	if len(alerts) != 1 {
		t.Fatalf("alerts = %+v, want exactly 1 error alert", alerts)
	}
	if alerts[0].Kind != "error" || alerts[0].Pane != "%7" || alerts[0].ErrorText != errSummary {
		t.Fatalf("unexpected error alert = %+v", alerts[0])
	}

	// Verify SSE stream carries kind=error and error_text.
	var sseAlerts []Alert
	for _, ev := range drain(ch) {
		if ev.name == "alert" {
			var a Alert
			if err := json.Unmarshal(ev.data, &a); err != nil {
				t.Fatalf("decode SSE alert: %v", err)
			}
			sseAlerts = append(sseAlerts, a)
		}
	}
	if len(sseAlerts) != 1 || sseAlerts[0].Kind != "error" || sseAlerts[0].ErrorText != errSummary {
		t.Fatalf("SSE alerts = %+v, want 1 error alert with error_text", sseAlerts)
	}

	// PushManager must deliver kind=error to a device subscribed to ["waiting"]
	// (and to a wildcard device) with options=0 and error_text in the body.
	relay := &fakeRelay{}
	pm := NewPushManager(relay, nil, nil, "MacBook Pro", nil)
	pm.Register(DeviceToken{Origin: originMaster, Token: "tok-waiting", Platform: "ios", Kinds: []string{"waiting"}})
	pm.Register(DeviceToken{Origin: originMaster, Token: "tok-done-only", Platform: "ios", Kinds: []string{"done"}})
	pm.Register(DeviceToken{Origin: originMaster, Token: "tok-all", Platform: "ios"})

	pm.dispatch(alerts[0])
	intents := relay.intents()
	if len(intents) != 2 {
		t.Fatalf("relayed intents = %d (%+v), want 2 (waiting + wildcard, excluding done-only)", len(intents), intents)
	}
	for _, in := range intents {
		if in.Kind != "error" || (in.Options != nil && *in.Options != 0) || in.Pane != "%7" {
			t.Fatalf("unexpected PushIntent = %+v", in)
		}
		if !strings.Contains(in.Body, "NOT_FOUND (code 404)") {
			t.Fatalf("PushIntent body = %q, want error_text", in.Body)
		}
		if in.Token == "tok-done-only" {
			t.Fatalf("done-only token unexpectedly received error push: %+v", in)
		}
	}
}
