package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"pgregory.net/rapid"
)

func TestPHP5002_HQNotifyFinalSlotReservedAgainstLowHarm(t *testing.T) {
	now := int64(1_800_000_000)
	ledger := HQNotifyLedger{
		SentAt:  []int64{now - 1200, now - 600}, // 2 of 3 hourly slots already used
		DedupAt: map[string]int64{},
	}

	// Low-harm push is suppressed on the final reserved slot.
	lowVerdict := EvaluateHQNotifyGate(HQNotifyGateInput{
		Req:        HQNotifyRequest{Title: "Minor tip", Body: "Clean branch", MatterID: "m-low", Urgency: "normal", HarmTier: "low"},
		Now:        now,
		Presence:   "away",
		MaxPerHour: 3,
		Ledger:     ledger,
	})
	if lowVerdict.Allow || lowVerdict.Reason != "harm-budget-reserved" {
		t.Fatalf("low-harm push on final slot = %+v, want suppressed with harm-budget-reserved", lowVerdict)
	}

	// High-harm push still gets through in the reserved final slot.
	highVerdict := EvaluateHQNotifyGate(HQNotifyGateInput{
		Req:        HQNotifyRequest{Title: "Deploy blocked", Body: "CI red on main", MatterID: "m-high", Urgency: "high", HarmTier: "high"},
		Now:        now + 10,
		Presence:   "away",
		MaxPerHour: 3,
		Ledger:     lowVerdict.Next,
	})
	if !highVerdict.Allow {
		t.Fatalf("high-harm push on reserved final slot was suppressed: %+v", highVerdict)
	}

	// 4th push (now at full cap 3/3) is rate-limited even for high harm (non-critical).
	fourth := EvaluateHQNotifyGate(HQNotifyGateInput{
		Req:        HQNotifyRequest{Title: "Another high", Body: "Details", MatterID: "m-high-2", Urgency: "high", HarmTier: "high"},
		Now:        now + 20,
		Presence:   "away",
		MaxPerHour: 3,
		Ledger:     highVerdict.Next,
	})
	if fourth.Allow || fourth.Reason != "rate-limited" {
		t.Fatalf("4th push past cap = %+v, want rate-limited", fourth)
	}
}

func TestPBT030_HQNotifyFinalSlotBudgetReservationInvariant(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		now := int64(1_800_000_000)
		maxPerHour := rapid.IntRange(2, 6).Draw(rt, "maxPerHour")
		ledger := HQNotifyLedger{DedupAt: map[string]int64{}}

		steps := rapid.IntRange(1, 20).Draw(rt, "steps")
		for i := 0; i < steps; i++ {
			now += rapid.Int64Range(1, 300).Draw(rt, "dt")
			harm := rapid.SampledFrom([]string{"low", "medium", "high"}).Draw(rt, "harm")

			// Count active sends in rolling hour before this call.
			inWinBefore := 0
			for _, ts := range ledger.SentAt {
				if now-ts < 3600 {
					inWinBefore++
				}
			}

			v := EvaluateHQNotifyGate(HQNotifyGateInput{
				Req: HQNotifyRequest{
					Title:    fmt.Sprintf("T-%d", i),
					Body:     "Summary",
					MatterID: fmt.Sprintf("m-%d", i),
					Urgency:  "normal",
					HarmTier: harm,
				},
				Now:        now,
				Presence:   "away",
				MaxPerHour: maxPerHour,
				Ledger:     ledger,
			})
			if harm == "low" && inWinBefore >= maxPerHour-1 && v.Allow {
				rt.Fatalf("low-harm push consumed reserved final slot (inWinBefore=%d, max=%d)", inWinBefore, maxPerHour)
			}
			if v.Allow {
				ledger = v.Next
			}
		}
	})
}

func TestPHRW002_HQNotifyVoISuppressionPreservesHourlyQuota(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	relay := &fakeRelay{}
	pm := NewPushManager(relay, nil, nil, "test-mac", nil)
	pm.Register(DeviceToken{Token: "deadbeef0123456789abcdef01234567", Platform: "ios", DeviceID: "dev-1", Origin: originMaster, Kinds: []string{"waiting"}})

	var audited []HQNotifyResult
	voiSkip := true

	srv := New(Config{Token: "master-secret"}, Deps{
		Push: pm,
		HQNotifyContext: func(now int64) (bool, string) {
			return false, "available"
		},
		HQNotifyVoI: func(req HQNotifyRequest, presence string, now int64) (bool, string) {
			if voiSkip {
				return true, "voi-user-actively-focused"
			}
			return false, ""
		},
		OnHQNotifyAudit: func(req HQNotifyRequest, res HQNotifyResult) {
			audited = append(audited, res)
		},
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	post := func(reqBody HQNotifyRequest) HQNotifyResult {
		b, _ := json.Marshal(reqBody)
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/hq/notify", bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer master-secret")
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status=%d, want 200", resp.StatusCode)
		}
		var out HQNotifyResult
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out
	}

	// Non-critical highlight suppressed by VoI: zero relay calls and hourly ledger untouched.
	res1 := post(HQNotifyRequest{Title: "Check pane", Body: "Done", Pane: "%5", MatterID: "m1"})
	if !res1.Suppressed || res1.Reason != "voi-user-actively-focused" || len(relay.intents()) != 0 {
		t.Fatalf("VoI suppression failed: res=%+v calls=%d", res1, len(relay.intents()))
	}
	if got := len(loadHQNotifyLedger().SentAt); got != 0 {
		t.Fatalf("VoI-suppressed push consumed hourly quota: SentAt=%d", got)
	}

	// Critical highlight bypasses VoI skip.
	res2 := post(HQNotifyRequest{Title: "Disk 0GB", Body: "Immediate action", Pane: "%5", MatterID: "m2", Urgency: "critical", HarmTier: "high"})
	if res2.Suppressed || res2.Sent != 1 || len(relay.intents()) != 1 {
		t.Fatalf("critical push should bypass VoI skip: res=%+v calls=%d", res2, len(relay.intents()))
	}
	if len(audited) != 2 {
		t.Fatalf("audited count=%d, want 2", len(audited))
	}
}
