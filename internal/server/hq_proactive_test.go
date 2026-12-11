package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestUDC004CalibrationEndpoints(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var gotOverride HQCalibrationOverrideRequest
	var gotOmission HQCalibrationOmissionRequest
	srv := New(Config{Token: "master-secret"}, Deps{
		HQCalibration: func() ([]byte, error) {
			return []byte(`{"window_days":30,"tally":{"given":4,"taken":3},"categories":[{"about":"hygiene","effectiveMode":"normal"}],"recent_feedback":[]}`), nil
		},
		HQCalibrationOverride: func(req HQCalibrationOverrideRequest) ([]byte, error) {
			gotOverride = req
			return []byte(`{"window_days":30,"categories":[{"about":"hygiene","userOverride":"quiet","effectiveMode":"quiet"}],"recent_feedback":[]}`), nil
		},
		HQCalibrationOmission: func(req HQCalibrationOmissionRequest) ([]byte, error) {
			gotOmission = req
			return []byte(`{"id":"a99","snapshot":{"window_days":30,"tally":{"omissions":1},"categories":[],"recent_feedback":[]}}`), nil
		},
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Owner GET /api/hq/calibration succeeds.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/hq/calibration", nil)
	req.Header.Set("Authorization", "Bearer master-secret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/hq/calibration failed: resp=%v err=%v", resp, err)
	}
	_ = resp.Body.Close()

	// Owner POST /api/hq/calibration/override validates and round-trips.
	ovBody, _ := json.Marshal(HQCalibrationOverrideRequest{About: "hygiene", Mode: "quiet", Reason: "weekends only"})
	reqOv, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/hq/calibration/override", bytes.NewReader(ovBody))
	reqOv.Header.Set("Authorization", "Bearer master-secret")
	respOv, err := http.DefaultClient.Do(reqOv)
	if err != nil || respOv.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/hq/calibration/override failed: resp=%v err=%v", respOv, err)
	}
	_ = respOv.Body.Close()
	if gotOverride.About != "hygiene" || gotOverride.Mode != "quiet" {
		t.Fatalf("unexpected override payload: %+v", gotOverride)
	}

	// Owner POST /api/hq/calibration/omission validates and round-trips.
	omBody, _ := json.Marshal(HQCalibrationOmissionRequest{What: "Missed disk 96% alert", About: "hygiene", Harm: "high", Why: "Disk filled during build"})
	reqOm, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/hq/calibration/omission", bytes.NewReader(omBody))
	reqOm.Header.Set("Authorization", "Bearer master-secret")
	respOm, err := http.DefaultClient.Do(reqOm)
	if err != nil || respOm.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/hq/calibration/omission failed: resp=%v err=%v", respOm, err)
	}
	_ = respOm.Body.Close()
	if gotOmission.What != "Missed disk 96% alert" || gotOmission.Harm != "high" {
		t.Fatalf("unexpected omission payload: %+v", gotOmission)
	}

	// Unauthenticated requests fail closed (401).
	reqNoAuth, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/hq/calibration", nil)
	respNoAuth, err := http.DefaultClient.Do(reqNoAuth)
	if err != nil || respNoAuth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /api/hq/calibration expected 401, got %v err=%v", respNoAuth, err)
	}
	_ = respNoAuth.Body.Close()
}

func TestSCV003ProactiveEndpointsJSONErrorsNoStoreAndGuestAuth(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	enroll := NewEnrollManager(nil, nil)
	guest := enroll.MintGuest("visitor", []string{"%1"}, nil, 0)

	srv := New(Config{Token: "master-secret"}, Deps{
		Enroll: enroll,
		HQProposals: func(all bool) ([]byte, error) {
			return []byte(`{"proposals":[]}`), nil
		},
		HQProposalAct: func(req HQProposalActRequest) ([]byte, error) {
			return []byte(`{"proposal":{"id":"p1"}}`), nil
		},
		HQCalibration: func() ([]byte, error) {
			return []byte(`{"window_days":30,"tally":{},"categories":[],"recent_feedback":[]}`), nil
		},
		HQCalibrationOverride: func(req HQCalibrationOverrideRequest) ([]byte, error) {
			if req.Mode == "bogus" {
				return nil, fmt.Errorf("%w: unknown override mode", ErrBadRequest)
			}
			if req.About == "corrupt" {
				return nil, errors.New("corrupt overrides file")
			}
			return []byte(`{"window_days":30,"tally":{},"categories":[],"recent_feedback":[]}`), nil
		},
		HQCalibrationOmission: func(req HQCalibrationOmissionRequest) ([]byte, error) {
			if req.Harm == "extreme" {
				return nil, fmt.Errorf("%w: unknown harm tier", ErrBadRequest)
			}
			if req.What == "disk-err" {
				return nil, errors.New("disk full")
			}
			return []byte(`{"id":"a1","snapshot":{"window_days":30,"tally":{},"categories":[],"recent_feedback":[]}}`), nil
		},
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	doReq := func(method, path, tok, body string) (*http.Response, map[string]any) {
		t.Helper()
		var rdr *strings.Reader
		if body != "" {
			rdr = strings.NewReader(body)
		} else {
			rdr = strings.NewReader("")
		}
		req, _ := http.NewRequest(method, ts.URL+path, rdr)
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("%s %s Cache-Control = %q, want no-store", method, path, cc)
		}
		if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Fatalf("%s %s Content-Type = %q, want application/json", method, path, ct)
		}
		var out map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("%s %s invalid JSON response: %v", method, path, err)
		}
		return resp, out
	}

	// Owner 200s carry Cache-Control: no-store.
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/hq/proposals", ""},
		{http.MethodGet, "/api/hq/calibration", ""},
		{http.MethodPost, "/api/hq/calibration/override", `{"about":"hygiene","mode":"quiet"}`},
		{http.MethodPost, "/api/hq/calibration/omission", `{"what":"Missed CI break"}`},
	} {
		resp, _ := doReq(tc.method, tc.path, "master-secret", tc.body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s %s = %d, want 200", tc.method, tc.path, resp.StatusCode)
		}
	}

	// Guest receives JSON 403 on all proactive HQ endpoints.
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/hq/proposals", ""},
		{http.MethodPost, "/api/hq/proposals/act", `{"id":"p1","action":"approve"}`},
		{http.MethodGet, "/api/hq/calibration", ""},
		{http.MethodPost, "/api/hq/calibration/override", `{"about":"hygiene","mode":"quiet"}`},
		{http.MethodPost, "/api/hq/calibration/omission", `{"what":"Missed"}`},
		{http.MethodPost, "/api/hq/notify", `{"title":"T","body":"B"}`},
	} {
		resp, out := doReq(tc.method, tc.path, guest.Token, tc.body)
		if resp.StatusCode != http.StatusForbidden || out["error"] == "" {
			t.Fatalf("guest %s %s = %d %v, want 403 with JSON error", tc.method, tc.path, resp.StatusCode, out)
		}
	}

	// Wrong method -> 405 JSON; validation error -> 400 JSON; storage error -> 500 JSON; oversized body -> 400 JSON.
	checks := []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, "/api/hq/calibration", `{}`, http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/hq/calibration/override", ``, http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/hq/calibration/override", `{"about":"hygiene","mode":"bogus"}`, http.StatusBadRequest},
		{http.MethodPost, "/api/hq/calibration/override", `{"about":"corrupt","mode":"quiet"}`, http.StatusInternalServerError},
		{http.MethodPost, "/api/hq/calibration/omission", `{"what":"x","harm":"extreme"}`, http.StatusBadRequest},
		{http.MethodPost, "/api/hq/calibration/omission", `{"what":"disk-err"}`, http.StatusInternalServerError},
		{http.MethodPost, "/api/hq/calibration/omission", `{"what":"` + strings.Repeat("a", 20<<10) + `"}`, http.StatusBadRequest},
	}
	for _, tc := range checks {
		resp, out := doReq(tc.method, tc.path, "master-secret", tc.body)
		if resp.StatusCode != tc.want || out["error"] == "" {
			t.Fatalf("%s %s = %d %v, want %d with JSON error", tc.method, tc.path, resp.StatusCode, out, tc.want)
		}
	}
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
