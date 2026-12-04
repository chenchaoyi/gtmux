package resource

import (
	"testing"

	"pgregory.net/rapid"
)

// TestPBT005_ResourceSeverityMonotonicityAndFailSafe verifies severity monotonicity
// across disk, battery, and load, 0-remaining critical fail-safe, AC exemption, and
// incomplete-reading detection (Wave 1 PBT-005).
func TestPBT005_ResourceSeverityMonotonicityAndFailSafe(t *testing.T) {
	cfgGen := func(rt *rapid.T) config {
		diskRed := rapid.IntRange(2, 20).Draw(rt, "diskRed")
		diskAmber := diskRed + rapid.IntRange(1, 40).Draw(rt, "diskGap")
		battRed := rapid.IntRange(5, 25).Draw(rt, "battRed")
		battAmber := battRed + rapid.IntRange(1, 30).Draw(rt, "battGap")
		loadAmber := rapid.Float64Range(0.5, 2.0).Draw(rt, "loadAmber")
		loadRed := loadAmber + rapid.Float64Range(0.1, 3.0).Draw(rt, "loadGap")
		return config{
			DiskRedGB:       diskRed,
			DiskAmberGB:     diskAmber,
			BatteryRedPct:   battRed,
			BatteryAmberPct: battAmber,
			LoadAmber:       loadAmber,
			LoadRed:         loadRed,
		}
	}

	t.Run("disk_battery_load_monotonicity", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			cfg := cfgGen(rt)

			// Disk: more free GB (with valid DiskUsePct > 0) must never increase severity.
			d1 := rapid.IntRange(0, 100).Draw(rt, "d1")
			d2 := d1 + rapid.IntRange(0, 100).Draw(rt, "dDelta")
			t1 := diskTier(Machine{DiskFreeGB: d1, DiskUsePct: 50}, cfg)
			t2 := diskTier(Machine{DiskFreeGB: d2, DiskUsePct: 50}, cfg)
			if t2 > t1 {
				rt.Fatalf("disk tier increased as free GB rose (%d->%d): %v -> %v", d1, d2, t1, t2)
			}
			// Valid 0GB free with non-zero DiskUsePct must always be TierRed.
			if got := diskTier(Machine{DiskFreeGB: 0, DiskUsePct: 100}, cfg); got != TierRed {
				rt.Fatalf("expected valid 0GB free disk to be TierRed, got %v", got)
			}

			// Battery: higher percent while draining must never increase severity.
			b1 := rapid.IntRange(0, 100).Draw(rt, "b1")
			b2 := min(100, b1+rapid.IntRange(0, 100-b1).Draw(rt, "bDelta"))
			bt1 := batteryTier(Machine{Battery: &Battery{Present: true, OnAC: false, Percent: b1}}, cfg)
			bt2 := batteryTier(Machine{Battery: &Battery{Present: true, OnAC: false, Percent: b2}}, cfg)
			if bt2 > bt1 {
				rt.Fatalf("battery tier increased as charge rose (%d%%->%d%%): %v -> %v", b1, b2, bt1, bt2)
			}
			// Valid 0% draining battery must always be TierRed.
			if got := batteryTier(Machine{Battery: &Battery{Present: true, OnAC: false, Percent: 0}}, cfg); got != TierRed {
				rt.Fatalf("expected 0%% draining battery to be TierRed, got %v", got)
			}
			// On AC or absent battery must always be TierNormal regardless of percent.
			if got := batteryTier(Machine{Battery: &Battery{Present: true, OnAC: true, Percent: b1}}, cfg); got != TierNormal {
				rt.Fatalf("expected OnAC battery (%d%%) to be TierNormal, got %v", b1, got)
			}
			if got := batteryTier(Machine{Battery: &Battery{Present: false, OnAC: false, Percent: b1}}, cfg); got != TierNormal {
				rt.Fatalf("expected absent battery to be TierNormal, got %v", got)
			}

			// Load: higher load ratio must never decrease severity.
			l1 := rapid.Float64Range(0, 8).Draw(rt, "l1")
			l2 := l1 + rapid.Float64Range(0, 8).Draw(rt, "lDelta")
			lt1 := loadTier(l1, cfg)
			lt2 := loadTier(l2, cfg)
			if lt2 < lt1 {
				rt.Fatalf("load tier decreased as load rose (%.2f->%.2f): %v -> %v", l1, l2, lt1, lt2)
			}
		})
	})

	t.Run("incomplete_readings_never_claim_complete", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			r := Readings{
				Disk:                 rapid.Bool().Draw(rt, "disk"),
				Memory:               rapid.Bool().Draw(rt, "mem"),
				Load:                 rapid.Bool().Draw(rt, "load"),
				Battery:              rapid.Bool().Draw(rt, "batt"),
				BatteryNotApplicable: rapid.Bool().Draw(rt, "battNA"),
			}
			m := Machine{Read: r}
			want := r.Disk && r.Memory && r.Load && (r.Battery || r.BatteryNotApplicable)
			if m.Complete() != want {
				rt.Fatalf("Complete()=%v want=%v for readings=%+v", m.Complete(), want, r)
			}
		})
	})
}
