package ghostty

import (
	"strings"
	"testing"
)

func TestFocusLiteralScriptParity(t *testing.T) {
	// Exercise only the production predicate with synthetic strings. No
	// application dictionary, Automation permission or real tab is involved.
	definitions, _, ok := strings.Cut(literalFocusScript, "  tell application")
	_, predicate, found := strings.Cut(literalFocusScript, "set codepoints to")
	matcher, _, end := strings.Cut(predicate, "then")
	if !ok || !found || !end {
		t.Fatal("missing literal predicate")
	}
	script := definitions + "set tabName to item 2 of argv\nset codepoints to" + matcher + "then return \"ok\"\nreturn \"miss\"\nend run"
	for _, pair := range [][2]string{{"work", "work-2"}, {"work", "Work — test"}, {"work", "● work — tab"}, {"work", "work — tab"}, {"work", "work—tab"}, {"test", "test "}, {"-x", "-x"}, {"ζ", "ζ — test"}, {"é", "é"}, {"🍊", "🍊 — title"}, {"a\"b", "a\"b"}} {

		got, err := runFocusScript(script, pair[0], pair[1])
		if err != nil || (got == "ok") != literalSessionTitle(pair[1], pair[0]) {
			t.Errorf("session %q, title %q: %q %v", pair[0], pair[1], got, err)
		}
	}
}
