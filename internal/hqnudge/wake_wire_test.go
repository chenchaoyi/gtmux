package hqnudge

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/chenchaoyi/gtmux/internal/driver"
)

func TestWakeSegmentOwnership(t *testing.T) {
	for _, scenario := range []string{"ok", "edited", "target", "copy", "folded", "busy"} {
		t.Run(scenario, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			f := &fake{}
			x := f.io()
			msg := "abc" + strings.Repeat("🥝λ", 300)
			paste := x.paste
			var segments []string
			x.paste = func(pane, s string) error {
				segments = append(segments, s)
				if !utf8.ValidString(s) || len(s) > maxBatchChars {
					t.Fatalf("invalid segment of %d bytes", len(s))
				}
				err := paste(pane, s)
				switch scenario {
				case "edited":
					f.draft += "manual"
				case "copy":
					f.inMode = true
				case "folded":
					f.draft = "[Pasted Content 123 chars]"
				}
				return err
			}
			identity := x.identity
			x.identity = func(p string) string {
				if scenario == "target" && f.pastes > 0 {
					return strings.Repeat("a", 32)
				}
				return identity(p)
			}
			x.busy = func(string) bool { return scenario == "busy" && f.pastes > 0 }
			deliver(x, "%hq", msg)
			if scenario == "ok" {
				if f.enters != 1 || len(f.sent) != 1 || len(segments) < 3 || strings.Join(segments, "") != f.sent[0] || !strings.HasPrefix(f.sent[0], msg+" · #") {
					t.Fatalf("bad segmented delivery: %d pastes, %d submits", f.pastes, f.enters)
				}
			} else {
				f.nano += int64(time.Minute)
				drain(x, "%hq")
				if f.enters != 0 || f.pastes != 1 || legacyUncertainCount() != 1 {
					t.Fatal("interruption permitted input or replay")
				}
			}
		})
	}
}

func TestWakeFoldedHealth(t *testing.T) {
	for _, kind := range []string{"chip", "foreign", "changed"} {
		t.Run(kind, func(t *testing.T) {
			f, id := seedStrandedLegacyUncertain(t)
			before := f.enters
			f.nano += int64(time.Minute)
			chip := fmt.Sprintf("[Pasted Content %d chars]", utf8.RuneCountInString(f.draft))
			f.draft = chip
			if kind == "foreign" {
				f.draft = "[Pasted Content 3 chars]"
			}
			if kind == "changed" {
				f.onCapture = func(f *fake) {
					if f.draft == chip {
						f.draft = "manual"
					} else {
						f.draft = chip
					}
				}
			}
			hasAlert := func() bool {
				for _, v := range ReadHealth(f.io().nowNano() / int64(time.Second)).Issues {
					if v.Reason == "terminal-draft-blocked" {
						return true
					}
				}
				return false
			}
			drain(f.io(), "%hq")
			if hasAlert() != (kind == "chip") || f.enters != before || f.pastes != 1 {
				t.Fatal("wrong alert or unsafe key on unverified input")
			}
			f.receipt = confirmOnly(id)
			drain(f.io(), "%hq")
			if hasAlert() || legacyUncertainCount() != 0 || f.enters != before {
				t.Fatal("late receipt did not clear without input")
			}
		})
	}
}

func TestWakeRepairLateReceipt(t *testing.T) {
	for _, rescue := range []bool{false, true} {
		t.Run(fmt.Sprint(rescue), func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			var f *fake
			if rescue {
				f, _ = seedStrandedLegacyUncertain(t)
			} else {
				f = &fake{swallow: true}
				deliver(f.io(), "%hq", "delayed receipt")
			}
			f.nano += int64(time.Minute)
			before := f.enters
			frames := 0
			f.onCapture = func(*fake) { frames++ }
			f.receipt = func(string, string, int64) driver.Verdict {
				if frames >= 3 {
					return driver.Confirmed
				}
				return driver.NoEvidence
			}
			drain(f.io(), "%hq")
			if f.enters != before || f.pastes != 1 || stuckCount(t) != 0 || legacyUncertainCount() != 0 {
				t.Fatalf("late receipt lost at %d frames, %d new keys", frames, f.enters-before)
			}
		})
	}
}
