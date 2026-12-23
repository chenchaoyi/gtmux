package hqnudge

import (
	"github.com/chenchaoyi/gtmux/internal/driver"
	"strings"
	"testing"
)

func TestHWCP001AmbiguousWakeEvidence(t *testing.T) {
	const id = "#abc123"
	for _, frame := range []string{"redraw " + id, "› wake " + id + "\n\n⚠ unknown output", "› wake " + id + "\n\n  ⚠ 2 warnings · f2 to view"} {
		x := io{captureFull: func(string) string { return frame }}
		if ackConfirmed(x, "%hq", id, 0) {
			t.Errorf("false delivery for %q", frame)
		}
		x.receipt = func(string, string, int64) driver.Verdict { return driver.Confirmed }
		if !ackConfirmed(x, "%hq", id, 0) {
			t.Error("lost positive receipt")
		}
	}
}

func TestHWCP002CodexWakeRecovery(t *testing.T) {
	for _, mode := range []string{"normal", "swallowed", "edited", "delayed"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			f := &fake{fg: "codex", swallow: mode == "swallowed" || mode == "edited"}
			delays := 2
			f.render = func(d string) string {
				if d != "" && mode == "delayed" && delays > 0 {
					delays--
					return "redraw " + d
				}
				footer := ""
				if f.pastes > 0 {
					footer = "     ⚠ 2 warnings · f2 to view"
				}
				return "› " + strings.Join(wrap(d, 26), "\n  ") + "\n\n  GPT-6 medium · ~/work\n" + footer
			}
			const msg = "» · gtmux·tick  seq 100-200 │ 1 gone"
			deliver(f.io(), "%hq", msg)
			if f.swallow {
				if stuckCount(t) != 1 || f.enters != 1 {
					t.Fatalf("lost repair: stuck=%d enters=%d", stuckCount(t), f.enters)
				}
				f.swallow = false
				if mode == "edited" {
					f.draft += " user edit"
				}
				f.nano += int64(enterRepairBackoff)
				drain(f.io(), "%hq")
			}
			if f.pastes != 1 {
				t.Fatalf("pastes=%d", f.pastes)
			}
			if mode == "edited" {
				if f.enters != 1 || len(f.sent) != 0 || !strings.HasSuffix(f.draft, "user edit") {
					t.Fatal("touched user edit")
				}
				return
			}
			if len(f.sent) != 1 || body(t, f.sent[0]) != msg || stuckCount(t) != 0 || legacyUncertainCount() != 0 {
				t.Fatalf("sent=%v enters=%d draft=%q", f.sent, f.enters, f.draft)
			}
		})
	}
}
