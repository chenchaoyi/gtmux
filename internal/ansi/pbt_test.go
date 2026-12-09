package ansi

import (
	"fmt"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestPBT020_StripAndFaintDropRowPreservationAndECMA48Resets(t *testing.T) {
	t.Run("extended 256/truecolor/colon params never toggle faint and ECMA-48 empty/leading-zero resets clear faint", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			r := rapid.IntRange(0, 255).Draw(t, "r")
			g := rapid.IntRange(0, 255).Draw(t, "g")
			b := rapid.IntRange(0, 255).Draw(t, "b")
			idx := rapid.IntRange(0, 255).Draw(t, "idx")
			intro := rapid.SampledFrom([]string{"38", "48", "58"}).Draw(t, "intro")
			resetSeq := rapid.SampledFrom([]string{
				"\x1b[0m", "\x1b[m", "\x1b[22m", "\x1b[00m", "\x1b[022m", "\x1b[2;m", "\x1b[2;0m", "\x1b[2;22m",
			}).Draw(t, "reset")
			faintSeq := rapid.SampledFrom([]string{"\x1b[2m", "\x1b[02m", "\x1b[002m"}).Draw(t, "faint")

			// Extended colors must never turn faint on.
			tc := fmt.Sprintf("\x1b[%s;2;%d;%d;%dmvisible\x1b[%s;5;%dmkeep\x1b[%s:2::%d:%d:%dmcolon",
				intro, r, g, b, intro, idx, intro, r, g, b)
			if got := StripDroppingFaint(tc); got != "visiblekeepcolon" {
				t.Fatalf("extended color flipped faint: %q -> %q", tc, got)
			}

			// Faint followed by any ECMA-48 reset must restore normal visibility.
			seq := faintSeq + "ghost\nline2" + resetSeq + "real"
			got := StripDroppingFaint(seq)
			if got != "\nreal" {
				t.Fatalf("faint/reset invariant failed for %q: got %q, want %q", seq, got, "\nreal")
			}
		})
	})

	t.Run("idempotence, zero residual ESC, and exact newline conservation", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			chunks := rapid.SliceOfN(rapid.SampledFrom([]string{
				"hello", "世界", "\n", " ", "123",
				"\x1b[2m", "\x1b[02m", "\x1b[0m", "\x1b[m", "\x1b[2;m", "\x1b[22m",
				"\x1b[38;2;2;2;2m", "\x1b[38;5;2m", "\x1b[38:2::2:0:22m",
				"\x1b]0;title\x07", "\x1b]8;;https://example.com\x1b\\", "\x1b[1;31m",
			}), 0, 24).Draw(t, "chunks")
			in := strings.Join(chunks, "")

			s1 := Strip(in)
			if strings.ContainsRune(s1, 0x1b) {
				t.Fatalf("Strip left ESC in %q", s1)
			}
			if Strip(s1) != s1 {
				t.Fatalf("Strip not idempotent on %q", in)
			}

			f1 := StripDroppingFaint(in)
			if strings.ContainsRune(f1, 0x1b) {
				t.Fatalf("StripDroppingFaint left ESC in %q", f1)
			}
			if StripDroppingFaint(f1) != f1 {
				t.Fatalf("StripDroppingFaint not idempotent on %q", in)
			}
			if strings.Count(f1, "\n") != strings.Count(s1, "\n") {
				t.Fatalf("StripDroppingFaint dropped newline: in=%q strip=%q faint=%q", in, s1, f1)
			}
		})
	})
}

func FuzzStripDroppingFaint(f *testing.F) {
	f.Add("\x1b[2mghost\n\x1b[0mreal")
	f.Add("\x1b[2;mafter")
	f.Add("\x1b[02mghost\x1b[00mreal")
	f.Add("\x1b[38;2;2;2;2mtruecolor")
	f.Add("\x1b[")
	f.Fuzz(func(t *testing.T, s string) {
		out := StripDroppingFaint(s)
		if StripDroppingFaint(out) != out {
			t.Fatalf("not idempotent for %q -> %q", s, out)
		}
		if strings.ContainsRune(out, 0x1b) {
			t.Fatalf("residual ESC for %q -> %q", s, out)
		}
	})
}
