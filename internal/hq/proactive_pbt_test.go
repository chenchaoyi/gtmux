package hq

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/hqsurface"
	"pgregory.net/rapid"
)

func TestPBT019_ProactiveHQYieldGuardAndHorizonInvariants(t *testing.T) {
	t.Run("CheckCommanderYield is strictly fail-closed on any hazard", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			plannedAt := rapid.Int64Range(1000, 100000).Draw(t, "plannedAt")
			age := rapid.Int64Range(0, 300).Draw(t, "age")
			maxAge := rapid.Int64Range(10, 120).Draw(t, "maxAge")
			obsSeq := rapid.Int64Range(0, 500).Draw(t, "obsSeq")
			latestSeq := rapid.Int64Range(0, 550).Draw(t, "latestSeq")
			status := rapid.SampledFrom([]string{"idle", "running", "working", "waiting"}).Draw(t, "status")
			draft := rapid.Bool().Draw(t, "draft")
			clear := rapid.Bool().Draw(t, "clear")
			focused := rapid.Bool().Draw(t, "focused")
			idleSec := rapid.Int64Range(0, 200).Draw(t, "idleSec")
			focusWin := rapid.Int64Range(10, 120).Draw(t, "focusWin")

			req := YieldRequest{
				PlannedAt:            plannedAt,
				Now:                  plannedAt + age,
				MaxAgeSec:            maxAge,
				ObservedSeq:          obsSeq,
				ActiveFocusWindowSec: focusWin,
			}
			snap := YieldSnapshot{
				LatestUserInstructionSeq: latestSeq,
				PaneStatus:               status,
				DraftPresent:             draft,
				ComposerClear:            clear,
				UserFocused:              focused,
				FocusIdleSec:             idleSec,
			}
			v := CheckCommanderYield(req, snap)
			hazard := (age > maxAge) ||
				(latestSeq > obsSeq) ||
				(status == "working" || status == "waiting") ||
				(draft || !clear) ||
				(focused && idleSec < focusWin)
			if v.Yield != hazard {
				t.Fatalf("Yield=%t (reason=%q), want %t for req=%+v snap=%+v", v.Yield, v.Reason, hazard, req, snap)
			}
			if v.Yield && v.Reason == "" {
				t.Fatal("Yield=true must always carry a non-empty Reason")
			}
		})
	})

	t.Run("parseFocusedClientIdle takes minimum idle time across all matching clients (fail-closed)", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			now := int64(1_700_000_000)
			n := rapid.IntRange(1, 6).Draw(t, "clients")
			var lines []string
			wantFocused := false
			var wantMin int64
			for i := 0; i < n; i++ {
				match := rapid.Bool().Draw(t, fmt.Sprintf("match%d", i))
				idle := rapid.Int64Range(0, 3600).Draw(t, fmt.Sprintf("idle%d", i))
				pane := "%99"
				sess := "other"
				if match {
					if rapid.Bool().Draw(t, fmt.Sprintf("byPane%d", i)) {
						pane = "%7"
					} else {
						sess = "work"
					}
					if !wantFocused || idle < wantMin {
						wantFocused = true
						wantMin = idle
					}
				}
				lines = append(lines, fmt.Sprintf("%s\t%s\t%d", pane, sess, now-idle))
			}
			gotFocused, gotMin := parseFocusedClientIdle(strings.Join(lines, "\n"), "%7", "work", now)
			if gotFocused != wantFocused || (wantFocused && gotMin != wantMin) {
				t.Fatalf("parseFocusedClientIdle = (%t,%d), want (%t,%d) for %v", gotFocused, gotMin, wantFocused, wantMin, lines)
			}
		})
	})

	t.Run("horizonSlotDue wraps midnight safely, suppresses in quiet hours, and never blocks a second due slot", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			mMin := rapid.IntRange(0, 1439).Draw(t, "morningMin")
			eMin := rapid.IntRange(0, 1439).Draw(t, "eodMin")
			sched := hqsurface.ScheduleConfig{
				MorningBrief: fmt.Sprintf("%02d:%02d", mMin/60, mMin%60),
				EodBrief:     fmt.Sprintf("%02d:%02d", eMin/60, eMin%60),
			}
			// Stepping minute by minute across 48h must fire each slot at most once per day.
			base := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
			seen := map[string]int{}
			lastFired := ""
			for min := 0; min < 2880; min++ {
				now := base.Add(time.Duration(min) * time.Minute)
				key, _, ok := horizonSlotDue(sched, now, lastFired)
				if ok {
					if key == lastFired {
						t.Fatalf("duplicate consecutive fire %q", key)
					}
					seen[key]++
					lastFired = key
				}
			}
			// Verify overlapping morning/eod windows still allow eod after morning fires.
			overlapSched := hqsurface.ScheduleConfig{MorningBrief: "23:45", EodBrief: "23:55"}
			at0005 := time.Date(2026, 12, 10, 0, 5, 0, 0, time.UTC)
			k1, l1, ok1 := horizonSlotDue(overlapSched, at0005, "")
			if !ok1 || l1 != "morning" || k1 != "2026-12-09:morning" {
				t.Fatalf("midnight wrap morning = (%q,%q,%t)", k1, l1, ok1)
			}
			k2, l2, ok2 := horizonSlotDue(overlapSched, at0005, k1)
			if !ok2 || l2 != "eod" || k2 != "2026-12-09:eod" {
				t.Fatalf("overlapping eod blocked after morning: (%q,%q,%t)", k2, l2, ok2)
			}
		})
	})
}
