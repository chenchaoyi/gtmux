package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/server"
)

func TestSharedAPNSContract(t *testing.T) {
	var fixtures []struct {
		Name    string
		Now     int64
		Intent  pushRequest
		Payload map[string]any
		Headers map[string]string
	}
	body, err := os.ReadFile("../api/testdata/apns-contract.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, f := range fixtures {
		t.Run(f.Name, func(t *testing.T) {
			payload, headers := apnsRequest(f.Intent, "jwt-abc", "com.gtmux.app", f.Now)
			body, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			var normalized map[string]any
			if err := json.Unmarshal(body, &normalized); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(normalized, f.Payload) || !reflect.DeepEqual(headers, f.Headers) {
				t.Fatalf("wire contract differs: %s %#v", body, headers)
			}
		})
	}
}

func TestGoRelayRetiresAPNSGoneThroughRealClient(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	apple := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(410)
		io.WriteString(w, `{"reason":"Unregistered"}`)
	}))
	defer apple.Close()
	p, err := newAPNSPusher(apple.URL, "com.gtmux.app", "K", "T", mustP8(t, key))
	if err != nil {
		t.Fatal(err)
	}
	relay := httptest.NewServer((&relayServer{token: "fixture-secret", pushers: map[string]Pusher{"ios": p}}).handler())
	defer relay.Close()
	err = server.NewHTTPRelay(relay.URL+"/push", "fixture-secret").Send(server.PushIntent{Token: validTestToken, Platform: "ios"})
	var gone *server.APNsError
	if !errors.As(err, &gone) || !gone.Gone() || gone.Status != 410 {
		t.Fatalf("dead-token verdict lost: %v", err)
	}
}

func TestAPNSLiveActivityUsesDedicatedWireType(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	var topic, kind, priority string
	var payload map[string]any
	apple := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		topic = r.Header.Get("apns-topic")
		kind = r.Header.Get("apns-push-type")
		priority = r.Header.Get("apns-priority")
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		w.WriteHeader(200)
	}))
	defer apple.Close()
	p, err := newAPNSPusher(apple.URL, "com.gtmux.app", "K", "T", mustP8(t, key))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Push(context.Background(), pushRequest{Token: validTestToken, LiveActivity: true, ContentState: map[string]any{"waiting": 2}, StaleDate: 1700002400}); err != nil {
		t.Fatal(err)
	}
	aps, _ := payload["aps"].(map[string]any)
	if topic != "com.gtmux.app.push-type.liveactivity" || kind != "liveactivity" || priority != "10" || aps["event"] != "update" || aps["alert"] != nil {
		t.Fatalf("live activity degraded to an alert: %s %s %s %#v", topic, kind, priority, payload)
	}
	for _, base := range []string{apnsProd, apnsSandbox} {
		p.baseURL = base
		if p.endpoint("sandbox") != apnsSandbox || p.endpoint("production") != apnsProd || p.endpoint("") != base {
			t.Fatal("per-token environment was ignored")
		}
	}
}

func TestAPNSContractRejectsNonHexTokensBeforeGateway(t *testing.T) {
	hits := 0
	apple := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		w.WriteHeader(200)
	}))
	defer apple.Close()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	p, err := newAPNSPusher(apple.URL, "com.gtmux.app", "K", "T", mustP8(t, key))
	if err != nil {
		t.Fatal(err)
	}
	relay := httptest.NewServer((&relayServer{token: "fixture-secret", pushers: map[string]Pusher{"ios": p}}).handler())
	defer relay.Close()
	if err := server.NewHTTPRelay(relay.URL+"/", "fixture-secret").Send(server.PushIntent{Token: "non-hex-token", Platform: "ios"}); err == nil {
		t.Fatal("expected non-hex APNs token to fail")
	}
	if hits != 0 {
		t.Fatalf("gateway received %d requests for invalid token", hits)
	}
}

func TestLAN001_APNSLiveActivityAndAlertExtensions(t *testing.T) {
	empty := ""
	score := 90.0
	payload, headers := apnsRequest(pushRequest{
		Token:          validTestToken,
		LiveActivity:   true,
		Event:          &empty,
		Timestamp:      1699999990,
		Priority:       5,
		RelevanceScore: &score,
		ContentState:   map[string]any{"waiting": 1},
	}, "jwt-abc", "com.gtmux.app", 1700000000)
	aps := payload["aps"].(map[string]any)
	if aps["event"] != "update" || aps["timestamp"] != int64(1699999990) || aps["relevance-score"] != 90.0 || headers["apns-priority"] != "5" {
		t.Fatalf("unexpected live activity request: %#v %#v", payload, headers)
	}

	alertPayload, alertHeaders := apnsRequest(pushRequest{
		Token:             validTestToken,
		Kind:              "done",
		Sound:             "none",
		ThreadID:          "srv1",
		InterruptionLevel: "passive",
		Expiration:        1700000120,
		AgentKey:          "agy",
		ServerID:          "srv1",
	}, "jwt-abc", "com.gtmux.app", 1700000000)
	aaps := alertPayload["aps"].(map[string]any)
	if _, hasSound := aaps["sound"]; hasSound {
		t.Fatalf("sound=none must omit aps.sound: %#v", aaps)
	}
	if aaps["thread-id"] != "srv1" || aaps["interruption-level"] != "passive" || alertHeaders["apns-expiration"] != "1700000120" || alertPayload["agentKey"] != "agy" {
		t.Fatalf("unexpected alert extensions: %#v %#v", alertPayload, alertHeaders)
	}
}
