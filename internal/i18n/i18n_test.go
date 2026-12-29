package i18n

import (
	"strings"
	"testing"
)

func TestTrAndSetLang(t *testing.T) {
	defer SetLang("en")

	SetLang("en")
	if got := Tr("hello", "你好"); got != "hello" {
		t.Errorf("en Tr = %q, want %q", got, "hello")
	}
	SetLang("zh")
	if got := Tr("hello", "你好"); got != "你好" {
		t.Errorf("zh Tr = %q, want %q", got, "你好")
	}
	// Unknown values are ignored — language stays put.
	SetLang("fr")
	if Lang() != "zh" {
		t.Errorf("after SetLang(fr) Lang = %q, want zh (unchanged)", Lang())
	}
}

func TestDispWidth(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"你好", 4}, // two CJK runes, width 2 each
		{"A\u200d你\ufe0fB", 4},
		{"\u200b\u200c\ufe0e", 0},
		{"a你b", 4},     // 1 + 2 + 1
		{"✳ idle", 6},  // ✳ is narrow here (not in a wide block)
		{"日本語テスト", 12}, // 6 wide runes
	}
	for _, c := range cases {
		if got := DispWidth(c.in); got != c.want {
			t.Errorf("DispWidth(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestPadRight(t *testing.T) {
	cases := []struct {
		in    string
		width int
		want  string
	}{
		{"ab", 5, "ab   "},      // pad to 5 columns
		{"你好", 5, "你好 "},        // display width 4 → one trailing space
		{"abcdef", 3, "abcdef"}, // already wider than the field → unchanged
		{"", 2, "  "},
	}
	for _, c := range cases {
		got := PadRight(c.in, c.width)
		if got != c.want {
			t.Errorf("PadRight(%q, %d) = %q, want %q", c.in, c.width, got, c.want)
		}
		// Padded result must reach the requested display width (when padding applies).
		if DispWidth(c.in) < c.width && DispWidth(got) != c.width {
			t.Errorf("PadRight(%q, %d) display width = %d, want %d", c.in, c.width, DispWidth(got), c.width)
		}
	}
}

func TestPl(t *testing.T) {
	defer SetLang("en")

	SetLang("en")
	if got := Pl(1, "window"); got != "1 window" {
		t.Errorf("en Pl(1) = %q, want %q", got, "1 window")
	}
	if got := Pl(3, "window"); got != "3 windows" {
		t.Errorf("en Pl(3) = %q, want %q", got, "3 windows")
	}
	SetLang("zh")
	if got := Pl(3, "window"); got != "3 window" {
		t.Errorf("zh Pl(3) = %q, want %q (no pluralization)", got, "3 window")
	}
}

func TestPadLeft(t *testing.T) {
	cases := []struct {
		in    string
		width int
		want  string
	}{
		{"ab", 5, "   ab"},
		{"你好", 5, " 你好"},
		{"abcdef", 3, "abcdef"}, // already wider than the field → unchanged
		{"", 2, "  "},
	}
	for _, c := range cases {
		got := PadLeft(c.in, c.width)
		if got != c.want {
			t.Errorf("PadLeft(%q, %d) = %q, want %q", c.in, c.width, got, c.want)
		}
		if DispWidth(c.in) < c.width && DispWidth(got) != c.width {
			t.Errorf("PadLeft(%q, %d) display width = %d, want %d", c.in, c.width, DispWidth(got), c.width)
		}
	}
}

func TestTruncDisp(t *testing.T) {
	cases := []struct {
		in    string
		width int
		want  string
	}{
		{"", 5, ""},
		{"abc", 5, "abc"},      // fits, unchanged
		{"abcdef", 5, "abcd…"}, // cut + ellipsis, total width 5
		{"你好世界", 5, "你好…"},     // wide runes: 2+2 fits in 4, +… = 5
		{"abcdef", 0, ""},      // no room at all
	}
	for _, c := range cases {
		got := TruncDisp(c.in, c.width)
		if got != c.want {
			t.Errorf("TruncDisp(%q, %d) = %q, want %q", c.in, c.width, got, c.want)
		}
		if got != c.in && DispWidth(got) > c.width {
			t.Errorf("TruncDisp(%q, %d) display width = %d, exceeds %d", c.in, c.width, DispWidth(got), c.width)
		}
	}
}

// NO_COLOR wins over everything: it is the standing convention for opting out, and a
// caller that honours it only when it feels like it does not honour it.
func TestColorEnabledRespectsNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	if ColorEnabled() {
		t.Error("NO_COLOR set but colour still enabled")
	}
	// (Under `go test` stdout is a pipe, so the tty half of the gate is exercised by the
	// pty check in the change's verification rather than here.)
}

func TestWrapBreaksEnglishAtSpaces(t *testing.T) {
	got := WrapDisp("the quick brown fox jumps over the lazy dog", 20)
	for _, l := range got {
		if DispWidth(l) > 20 {
			t.Errorf("line %q is %d columns, want at most 20", l, DispWidth(l))
		}
		if strings.HasPrefix(l, " ") || strings.HasSuffix(l, " ") {
			t.Errorf("line %q keeps a margin space", l)
		}
	}
	if joined := strings.Join(got, " "); joined != "the quick brown fox jumps over the lazy dog" {
		t.Errorf("wrapping changed the words: %q", joined)
	}
}

func TestWrapBreaksChineseBetweenCharacters(t *testing.T) {
	const s = "这是一段没有空格的中文，它必须按字换行，否则整段会挤成一行。"
	got := WrapDisp(s, 20)
	if len(got) < 2 {
		t.Fatalf("a %d-column line was not wrapped to 20: %q", DispWidth(s), got)
	}
	for _, l := range got {
		if DispWidth(l) > 20 {
			t.Errorf("line %q is %d columns, want at most 20", l, DispWidth(l))
		}
	}
	if joined := strings.Join(got, ""); joined != s {
		t.Errorf("wrapping lost or added characters:\n got %q\nwant %q", joined, s)
	}
}

func TestALineNeverOpensWithClosingPunctuation(t *testing.T) {
	// The break would land right before the comma at 20 columns.
	got := WrapDisp("九个汉字刚好十八列，后面还有别的字。", 20)
	for _, l := range got {
		r := []rune(l)
		if len(r) == 0 {
			continue
		}
		if strings.ContainsRune("、。，：；！？）》」』", r[0]) {
			t.Errorf("line %q opens with closing punctuation", l)
		}
		if DispWidth(l) > 20 {
			t.Errorf("line %q is %d columns, want at most 20", l, DispWidth(l))
		}
	}
}

func TestWrapKeepsAnExistingLineBreak(t *testing.T) {
	got := WrapDisp("first\n\nsecond", 40)
	if len(got) != 3 || got[0] != "first" || got[1] != "" || got[2] != "second" {
		t.Errorf("paragraph breaks did not survive: %q", got)
	}
}

// A variation selector picks how the glyph before it is drawn and takes no column of
// its own. Counting it shifted every aligned column after it by one.
func TestAPresentationSelectorTakesNoColumn(t *testing.T) {
	if got := DispWidth("⚠︎"); got != 1 {
		t.Errorf("DispWidth(\"⚠\\uFE0E\") = %d, want 1", got)
	}
	if got := DispWidth("⏸︎ ok"); got != DispWidth("⏸ ok") {
		t.Errorf("the selector changed the width: %d vs %d", got, DispWidth("⏸︎ ok"))
	}
	if got := PadRight("⚠︎", 4); DispWidth(got) != 4 {
		t.Errorf("PadRight produced %d columns, want 4", DispWidth(got))
	}
}
