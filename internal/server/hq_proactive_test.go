package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"pgregory.net/rapid"
)

func TestPHP2004_HQNotifyGatesAuthQuietPresenceRateCapAndDedup(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	relay := &fakeRelay{}
	pm := NewPushManager(relay, nil, nil, "test-mac", nil)
	pm.Register(DeviceToken{Token: "deadbeef0123456789abcdef01234567", Platform: "ios", DeviceID: "dev-1", Origin: originMaster, Kinds: []string{"waiting"}})

	quietActive := false
	presence := "away"
	var audited []HQNotifyResult

	srv := New(Config{Token: "master-secret"}, Deps{
		Push: pm,
		HQNotifyContext: func(now int64) (bool, string) {
			return quietActive, presence
		},
		OnHQNotifyAudit: func(req HQNotifyRequest, res HQNotifyResult) {
			audited = append(audited, res)
		},
		HQProposals: func(all bool) ([]byte, error) {
			return []byte(`{"proposals":[{"id":"prop-1","status":"open"}]}`), nil
		},
		HQProposalAct: func(req HQProposalActRequest) ([]byte, error) {
			return json.Marshal(map[string]any{"proposal": map[string]any{"id": req.ID, "status": "approved"}})
		},
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	postNotify := func(tok string, body HQNotifyRequest) (*http.Response, HQNotifyResult) {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/hq/notify", bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var out HQNotifyResult
		if resp.StatusCode == http.StatusOK {
			_ = json.NewDecoder(resp.Body).Decode(&out)
		}
		_ = resp.Body.Close()
		return resp, out
	}

	// 1. Unauthorized token is rejected.
	if resp, _ := postNotify("wrong", HQNotifyRequest{Title: "T", Body: "B"}); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d, want 401", resp.StatusCode)
	}

	// 2. Quiet hours suppress non-critical highlights with zero relay calls.
	quietActive = true
	resp, out := postNotify("master-secret", HQNotifyRequest{Title: "PR green", Body: "Ready to merge", MatterID: "m1"})
	if resp.StatusCode != http.StatusOK || !out.Suppressed || out.Reason != "quiet-hours" || len(relay.intents()) != 0 {
		t.Fatalf("quiet suppression failed: status=%d out=%+v calls=%d", resp.StatusCode, out, len(relay.intents()))
	}

	// 3. DeepFocus suppresses non-critical highlights.
	quietActive = false
	presence = "deep_focus"
	_, out = postNotify("master-secret", HQNotifyRequest{Title: "PR green", Body: "Ready to merge", MatterID: "m1"})
	if !out.Suppressed || out.Reason != "deep-focus" || len(relay.intents()) != 0 {
		t.Fatalf("deep-focus suppression failed: out=%+v calls=%d", out, len(relay.intents()))
	}

	// 4. Away delivers kind=hq-highlight; repeat within dedup cooldown suppresses.
	presence = "away"
	_, out = postNotify("master-secret", HQNotifyRequest{Title: "PR green", Body: "Ready to merge", MatterID: "m1"})
	if out.Suppressed || out.Sent != 1 || out.Channel != KindHQHighlight || len(relay.intents()) != 1 {
		t.Fatalf("away delivery failed: out=%+v calls=%d", out, len(relay.intents()))
	}
	if got := relay.intents()[0]; got.Kind != KindHQHighlight || got.Pane != "hq:matter:m1" {
		t.Fatalf("sent PushIntent = %+v, want kind=hq-highlight pane=hq:matter:m1", got)
	}
	_, out = postNotify("master-secret", HQNotifyRequest{Title: "PR green", Body: "Ready to merge", MatterID: "m1"})
	if !out.Suppressed || out.Reason != "dedup-cooldown" || len(relay.intents()) != 1 {
		t.Fatalf("dedup suppression failed: out=%+v calls=%d", out, len(relay.intents()))
	}

	// 5. Rolling hourly cap (default 3/h) suppresses the 4th unique highlight.
	for i, mid := range []string{"m2", "m3"} {
		_, out = postNotify("master-secret", HQNotifyRequest{Title: "Update " + mid, Body: "Summary", MatterID: mid})
		if out.Suppressed || out.Sent != 1 {
			t.Fatalf("notify #%d (%s) failed: %+v", i+2, mid, out)
		}
	}
	_, out = postNotify("master-secret", HQNotifyRequest{Title: "Update m4", Body: "Summary", MatterID: "m4"})
	if !out.Suppressed || out.Reason != "rate-limited" || len(relay.intents()) != 3 {
		t.Fatalf("rate-limit suppression failed: out=%+v calls=%d", out, len(relay.intents()))
	}
	if len(audited) != 7 {
		t.Fatalf("audited count = %d, want 7", len(audited))
	}

	// 6. Proposals GET and POST /act endpoints work for master.
	reqGet, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/hq/proposals", nil)
	reqGet.Header.Set("Authorization", "Bearer master-secret")
	respGet, err := http.DefaultClient.Do(reqGet)
	if err != nil || respGet.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/hq/proposals failed: resp=%v err=%v", respGet, err)
	}
	_ = respGet.Body.Close()

	actBody, _ := json.Marshal(HQProposalActRequest{ID: "prop-1", Action: "approve"})
	reqAct, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/hq/proposals/act", bytes.NewReader(actBody))
	reqAct.Header.Set("Authorization", "Bearer master-secret")
	respAct, err := http.DefaultClient.Do(reqAct)
	if err != nil || respAct.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/hq/proposals/act failed: resp=%v err=%v", respAct, err)
	}
	_ = respAct.Body.Close()
}

func TestPBT025_HQNotifyGateRateQuietAndDedupInvariants(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		ledger := HQNotifyLedger{DedupAt: map[string]int64{}}
		now := int64(1_700_000_000)
		maxPerHour := rapid.IntRange(1, 5).Draw(rt, "maxPerHour")
		var sentTimes []int64

		steps := rapid.IntRange(1, 25).Draw(rt, "steps")
		for i := 0; i < steps; i++ {
			now += rapid.Int64Range(0, 900).Draw(rt, "dt")
			quiet := rapid.Bool().Draw(rt, "quiet")
			presence := rapid.SampledFrom([]string{"deep_focus", "breakpoint", "available", "away"}).Draw(rt, "presence")
			awayOnly := rapid.Bool().Draw(rt, "awayOnly")
			matter := rapid.SampledFrom([]string{"m1", "m2", "m3", "m4", "m5", "m6"}).Draw(rt, "matter")

			v := EvaluateHQNotifyGate(HQNotifyGateInput{
				Req:         HQNotifyRequest{Title: "T " + matter, Body: "B", MatterID: matter, Urgency: "normal", AwayOnly: awayOnly},
				Now:         now,
				QuietActive: quiet,
				Presence:    presence,
				MaxPerHour:  maxPerHour,
				DedupSec:    7200,
				Ledger:      ledger,
			})
			if quiet && v.Allow {
				rt.Fatal("non-critical notify bypassed quiet hours")
			}
			if presence == "deep_focus" && v.Allow {
				rt.Fatal("non-critical notify bypassed deep_focus")
			}
			if awayOnly && presence != "away" && v.Allow {
				rt.Fatalf("awayOnly notify allowed during presence=%s", presence)
			}
			if v.Allow {
				ledger = v.Next
				sentTimes = append(sentTimes, now)
				// Count sends in rolling (now-3600, now] window.
				inWin := 0
				for _, ts := range sentTimes {
					if now-ts < 3600 {
						inWin++
					}
				}
				if inWin > maxPerHour {
					rt.Fatalf("rolling hourly cap exceeded: %d > %d", inWin, maxPerHour)
				}
			}
		}
	})
}
