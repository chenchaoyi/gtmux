package ghostty

import (
	"errors"
	"runtime"
	"strings"
	"testing"
)

func TestFocusSessionCalls(t *testing.T) {
	for _, tc := range []struct{ first, second, want string }{
		{"ok", "", "ok"},
		{"error", "", ""},
		{"1\t1\tother — work", "", "notfound"},
		{"1\t2\t● work — tab  ", "● work — tab  ", "ok"},
		{"1\t2\t● work — tab\n1\t3\twork — real", "work — real", "ok"},
	} {
		calls := 0
		got, err := focusSession("work", func(script, arg string) (string, error) {
			calls++
			if calls == 1 {
				if script != literalFocusScript || arg != "work" {
					t.Fatal("wrong request")
				}
				if tc.first == "error" {
					return "", errors.New("denied")
				}
				return tc.first, nil
			}
			if calls != 2 || tc.second == "" || script != exactFocusScript || arg != tc.second {
				t.Fatalf("unexpected replay or fallback %q", arg)
			}
			return "ok", nil
		})
		if got != tc.want || (err != nil) != (tc.first == "error") || (calls == 2) != (tc.second != "") {
			t.Fatalf("result %q %v after %d calls", got, err, calls)
		}
	}
}

func TestFocusLiteralScriptParity(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("AppleScript requires macOS")
	}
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
