package server

import (
	"fmt"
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
