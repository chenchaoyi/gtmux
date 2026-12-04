package dispatch

import (
	"strings"
	"testing"
	"unicode"

	"pgregory.net/rapid"
)

// TestPBT001_DispatchDraftWrapAndFaintInvariants verifies three core dispatch safety
// invariants across randomized payloads, terminal widths, user edits, and ANSI SGR-2
// faint suggestions (Wave 1 PBT-001).
func TestPBT001_DispatchDraftWrapAndFaintInvariants(t *testing.T) {
	t.Run("full_width_wrap_roundtrip", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			useBox := rapid.Bool().Draw(rt, "useBox")
			// Inside a bordered composer box, box-chrome glyphs inside the payload
			// (such as wake's " │ " separator) must still round-trip across all widths.
			// In a borderless readline prompt, a continuation line starting with a bare
			// prompt marker (❯/›/>) is physically indistinguishable from a new prompt.
			alphabet := "abcdefghijklmnopqrstuvwxyz0123456789-_/.:#%任务确认"
			if useBox {
				alphabet += "│┃❯›>"
			}
			parts := rapid.SliceOfN(
				rapid.StringOfN(rapid.RuneFrom([]rune(alphabet)), 1, 16, 16),
				1, 12,
			).Draw(rt, "parts")
			// Real wake/dispatch payloads end with non-chrome content (e.g. a batch #id
			// or prompt text). A bare prompt marker (❯/›/>) sitting alone on the very
			// last wrapped row is intentionally stripped and trimmed away as an empty
			// trailing box row; keeping a non-chrome terminator lets chrome glyphs
			// land freely on any interior row edge (including blank middle rows).
			tail := rapid.StringOfN(rapid.RuneFrom([]rune("abcdefghijklmnopqrstuvwxyz0123456789")), 1, 8, 8).Draw(rt, "tail")
			payload := strings.Join(parts, " ") + " " + tail
			if withoutSpace(payload) == "" {
				return
			}
			width := rapid.IntRange(20, 240).Draw(rt, "width")

			wrapped := wrapRunes(payload, width)
			var b strings.Builder
			b.WriteString("Previous conversation line\n")
			if useBox {
				border := strings.Repeat("─", width+4)
				b.WriteString("╭" + border + "╮\n")
				for i, row := range wrapped {
					prefix := "  "
					if i == 0 {
						prefix = "❯ "
					}
					b.WriteString("│ " + prefix + row + " │\n")
				}
				b.WriteString("╰" + border + "╯\n")
			} else {
				for i, row := range wrapped {
					if i == 0 {
						b.WriteString("❯ " + row + "\n")
					} else {
						b.WriteString("  " + row + "\n")
					}
				}
			}

			_, draft, structured := SplitInputRegion(b.String())
			if !structured {
				rt.Fatalf("expected structured input region for width=%d useBox=%v", width, useBox)
			}
			if !DraftIsExactly(draft, payload) {
				rt.Fatalf("wrap inverse failed at width=%d useBox=%v: payload=%q draft=%q", width, useBox, payload, draft)
			}
		})
	})

	t.Run("user_edit_always_refuses", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			payload := rapid.StringOfN(rapid.RuneFrom([]rune("abcdefghijklmnopqrstuvwxyz0123456789")), 4, 40, 40).Draw(rt, "payload")
			extra := rapid.StringOfN(rapid.RuneFrom([]rune("ABCDEFGHIJKLMNOPQRSTUVWXYZ")), 1, 6, 6).Draw(rt, "extra")
			mode := rapid.IntRange(0, 2).Draw(rt, "mode")

			var mutated string
			switch mode {
			case 0: // prefix typed before payload
				mutated = extra + " " + payload
			case 1: // suffix typed after payload
				mutated = payload + " " + extra
			default: // interior edit
				mid := len(payload) / 2
				mutated = payload[:mid] + extra + payload[mid:]
			}
			if DraftIsExactly(mutated, payload) {
				rt.Fatalf("expected user-edited draft to be refused: payload=%q mutated=%q", payload, mutated)
			}
		})
	})

	t.Run("sgr2_faint_ghost_is_empty_while_normal_text_survives", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			ghost := rapid.StringOfN(rapid.RuneFrom([]rune("abcdefghijklmnopqrstuvwxyz 0123456789?/-")), 1, 48, 48).Draw(rt, "ghost")
			border := strings.Repeat("─", 60)

			// Faint ghost suggestion only -> must read as empty box.
			faintCapture := "Conversation history\n╭" + border + "╮\n│ ❯ \x1b[2m" + ghost + "\x1b[0m │\n╰" + border + "╯\n"
			draft, structured := DraftOfColored(faintCapture)
			if !structured {
				rt.Fatalf("expected structured box for faint capture")
			}
			if draft != "" {
				rt.Fatalf("expected SGR-2 faint ghost %q to read as empty draft, got %q", ghost, draft)
			}

			// Normal brightness user input -> must be preserved verbatim (ignoring surrounding whitespace).
			typed := strings.TrimSpace(rapid.StringOfN(rapid.RuneFrom([]rune("abcdefghijklmnopqrstuvwxyz0123456789")), 2, 32, 32).Draw(rt, "typed"))
			if typed == "" || isOnlySpace(typed) {
				return
			}
			normalCapture := "Conversation history\n╭" + border + "╮\n│ ❯ " + typed + "\x1b[2m" + ghost + "\x1b[0m │\n╰" + border + "╯\n"
			got, ok := DraftOfColored(normalCapture)
			if !ok {
				rt.Fatalf("expected structured box for normal capture")
			}
			if !DraftIsExactly(got, typed) {
				rt.Fatalf("expected normal user text %q to survive alongside faint ghost, got %q", typed, got)
			}
		})
	})
}

func wrapRunes(s string, width int) []string {
	runes := []rune(s)
	if len(runes) == 0 {
		return []string{""}
	}
	var out []string
	for len(runes) > 0 {
		n := width
		if n > len(runes) {
			n = len(runes)
		}
		out = append(out, string(runes[:n]))
		runes = runes[n:]
	}
	return out
}

func isOnlySpace(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}
