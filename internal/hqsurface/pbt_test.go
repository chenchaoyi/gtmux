package hqsurface

import (
	"fmt"
	"testing"
	"time"

	"pgregory.net/rapid"
)

func TestPBT019_QuietHoursWrapAndStrictClockParsing(t *testing.T) {
	t.Run("ParseClockMinute rejects signed or non-digit strings and accepts every valid HH:MM", func(t *testing.T) {
		for _, bad := range []string{"+1:00", "-0:05", "+0:+9", "24:00", "12:60", " 1:00", "ab:cd", ""} {
			if _, ok := ParseClockMinute(bad); ok {
				t.Fatalf("ParseClockMinute(%q) unexpectedly succeeded", bad)
			}
		}
		rapid.Check(t, func(t *rapid.T) {
			h := rapid.IntRange(0, 23).Draw(t, "h")
			m := rapid.IntRange(0, 59).Draw(t, "m")
			s := fmt.Sprintf("%02d:%02d", h, m)
			got, ok := ParseClockMinute(s)
			if !ok || got != h*60+m {
				t.Fatalf("ParseClockMinute(%q) = (%d,%t), want (%d,true)", s, got, ok, h*60+m)
			}
		})
	})

	t.Run("InQuietHours covers exact (end-start) mod 1440 minutes per weekday and all 2880 weekend minutes when enabled", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			start := rapid.IntRange(0, 1439).Draw(t, "start")
			end := rapid.IntRange(0, 1439).Draw(t, "end")
			sched := ScheduleConfig{
				QuietStart: fmt.Sprintf("%02d:%02d", start/60, start%60),
				QuietEnd:   fmt.Sprintf("%02d:%02d", end/60, end%60),
			}
			// Sample all 1440 minutes of a Wednesday (2026-12-09).
			base := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
			quietCount := 0
			for min := 0; min < 1440; min++ {
				if InQuietHours(sched, base.Add(time.Duration(min)*time.Minute)) {
					quietCount++
				}
			}
			want := (end - start + 1440) % 1440
			if quietCount != want {
				t.Fatalf("window %s..%s quiet minutes = %d, want %d", sched.QuietStart, sched.QuietEnd, quietCount, want)
			}
			if start != end {
				if !InQuietHours(sched, base.Add(time.Duration(start)*time.Minute)) {
					t.Fatalf("start boundary %s must be inclusive", sched.QuietStart)
				}
				if InQuietHours(sched, base.Add(time.Duration(end)*time.Minute)) {
					t.Fatalf("end boundary %s must be exclusive", sched.QuietEnd)
				}
			}
		})
	})

	t.Run("WeekendQuiet covers every Saturday and Sunday minute regardless of weekday window", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			dayOffset := rapid.IntRange(0, 1).Draw(t, "day") // Sat or Sun
			min := rapid.IntRange(0, 1439).Draw(t, "min")
			ts := time.Date(2026, 12, 12+dayOffset, min/60, min%60, 0, 0, time.UTC)
			if !InQuietHours(ScheduleConfig{WeekendQuiet: true}, ts) {
				t.Fatalf("WeekendQuiet missed %v", ts)
			}
		})
	})
}
