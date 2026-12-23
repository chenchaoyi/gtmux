package hqnudge

import (
	"strings"
	"testing"
)

func TestGTS002EditedWake(t *testing.T) {
	for _, history := range []string{"wake #abc1234", "wake #abc123"} {
		x := io{captureFull: func(string) string { return history + "\n" + boxWith("") }}
		r := attemptRecord{}
		if history == "wake #abc123" {
			r.PriorMatches = 1
		}
		if ackConfirmed(r.fenced(x), "%hq", "#abc123", 0) {
			t.Fatal("stale batch in history")
		}
	}
	for _, extra := range []string{"\n\n  user edit", "\n  > edit", "\n  ❯ edit", "\n  › edit", "\n  ▌ edit", ""} {
		t.Run(extra, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			f := &fake{fg: "codex"}
			f.render = func(d string) string {
				if d != "" {
					d += extra
				}
				return "› " + d + "\n\n  GPT-6.3-Astra high · ~/work/\n  project\n  ⚠ 2 warnings · f2\n  to view\n  ← for agents\n  ? for shortcuts"
			}
			deliver(f.io(), "%hq", "» · gtmux·tick  seq 100-200 │ 1 gone")
			if f.pastes != 1 || (extra == "" && f.enters != 1) || (extra != "" && f.enters != 0) {
				t.Fatalf("pastes %d enters %d", f.pastes, f.enters)
			}
			if extra != "" && ackConfirmed(f.io(), "%hq", strings.TrimSpace(idOf(t, f.draft)), 0) {
				t.Fatal("edited wake acknowledged")
			}
		})
	}
}
