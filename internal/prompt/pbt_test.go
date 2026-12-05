package prompt

import (
	"strings"
	"testing"
	"unicode/utf8"

	"pgregory.net/rapid"
)

// TestPBT002_PromptParserAndHistoryIsolation verifies parser safety, contiguous
// numbering, ANSI cleanliness, bounded headlines, and resistance to quoted
// menus/trust text buried in scrollback history (Wave 1 PBT-002).
func TestPBT002_PromptParserAndHistoryIsolation(t *testing.T) {
	t.Run("arbitrary_capture_safety_and_structural_invariants", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			lines := rapid.SliceOfN(
				rapid.OneOf(
					rapid.String(),
					rapid.Just("❯ 1. Yes"),
					rapid.Just("  2. No"),
					rapid.Just("  3. Always allow"),
					rapid.Just("\x1b[31m1. Allow once\x1b[0m"),
					rapid.Just("Do you trust the files in this folder?"),
					rapid.Just("────────────────────────────────────────"),
					rapid.Just("❯ "),
				),
				0, 40,
			).Draw(rt, "lines")
			capture := strings.Join(lines, "\n")

			opts := ParseOptions(capture)
			for i, o := range opts {
				if o.N != i+1 {
					rt.Fatalf("non-contiguous option index at pos %d: got N=%d in %+v", i, o.N, opts)
				}
				if strings.ContainsRune(o.Label, '\x1b') {
					rt.Fatalf("option label retained raw ANSI escape: %q", o.Label)
				}
			}

			headline := PromptHeadline(capture)
			if utf8.RuneCountInString(headline) > 120 {
				rt.Fatalf("PromptHeadline exceeded 120 runes (%d): %q", utf8.RuneCountInString(headline), headline)
			}
			if strings.ContainsRune(headline, '\x1b') {
				rt.Fatalf("PromptHeadline retained raw ANSI escape: %q", headline)
			}

			_ = IsStartupGate(capture, "Claude Code")
			_ = IsStartupGate(capture, "Codex")
			_ = IsStartupGate(capture, "Antigravity")
		})
	})

	t.Run("scrollback_quoted_menu_above_clean_composer_is_ignored", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			// Even 0 lines above a boxed active composer, quoted trust/picker/menu
			// text in conversation history must never trigger a live gate or picker.
			fillerCount := rapid.IntRange(0, gateRegionLines+24).Draw(rt, "fillerCount")
			var b strings.Builder
			b.WriteString("Earlier assistant message quoting a menu:\n")
			b.WriteString("  1. First item in markdown list\n")
			b.WriteString("  2. Second item in markdown list\n")
			b.WriteString("  Do you trust the files in this folder?\n")
			b.WriteString("  Resume from summary (recommended)\n")
			for i := 0; i < fillerCount; i++ {
				b.WriteString("Ordinary completed output line with no menu.\n")
			}
			b.WriteString("────────────────────────────────────────\n")
			b.WriteString("❯ \n")
			b.WriteString("────────────────────────────────────────\n")
			b.WriteString("? for shortcuts\n")

			capture := b.String()
			if opts := ParseOptions(capture); len(opts) != 0 {
				rt.Fatalf("quoted scrollback menu above clean composer triggered ParseOptions: %+v", opts)
			}
			if IsStartupGate(capture, "Claude Code") {
				rt.Fatalf("quoted trust text above boxed composer (filler=%d) triggered IsStartupGate", fillerCount)
			}
			if IsStartupPicker(capture, "Claude Code") {
				rt.Fatalf("quoted picker text above boxed composer (filler=%d) triggered IsStartupPicker", fillerCount)
			}
		})
	})
}

// FuzzParseOptions exercises ParseOptions and PromptHeadline on arbitrary byte inputs
// (Wave 1 PBT-002).
func FuzzParseOptions(f *testing.F) {
	f.Add("Allow Bash?\n❯ 1. Yes\n  2. No\n")
	f.Add("\x1b[1;36m❯ 1. Proceed\x1b[0m\n  2. Cancel\n")
	f.Add("1. Markdown item\n2. Another item\n\n❯ \n")
	f.Fuzz(func(t *testing.T, capture string) {
		opts := ParseOptions(capture)
		for i, o := range opts {
			if o.N != i+1 {
				t.Fatalf("non-contiguous option number %d at index %d", o.N, i)
			}
			if strings.ContainsRune(o.Label, '\x1b') {
				t.Fatalf("option label contains raw ESC: %q", o.Label)
			}
		}
		if h := PromptHeadline(capture); utf8.RuneCountInString(h) > 120 {
			t.Fatalf("headline exceeded 120 runes: %q", h)
		}
	})
}

// FuzzIsStartupGate exercises IsStartupGate across agents on arbitrary captures
// (Wave 1 PBT-002).
func FuzzIsStartupGate(f *testing.F) {
	f.Add("Do you trust the files in this folder?\n❯ 1. Yes, proceed\n  2. No, exit\n", "Claude Code")
	f.Add("Normal idle prompt\n❯ \n", "Codex")
	f.Fuzz(func(t *testing.T, capture, agent string) {
		_ = IsStartupGate(capture, agent)
	})
}
