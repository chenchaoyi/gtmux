package ghostty

import (
	"errors"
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
