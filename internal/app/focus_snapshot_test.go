package app

import (
	"errors"
	"strings"
	"testing"
)

func TestFocusPaneSnapshot(t *testing.T) {
	const first = "%3\t@2\t$4\t1\tcase ζ "
	for _, tc := range []struct {
		name, before, after string
		ok, live            bool
	}{
		{"attached", first, first, true, true},
		{"detached", first, "%3\t@2\t$4\t0\tcase ζ ", true, false},
		{"short", "%3", first, false, false},
		{"wrong pane", "%33\t@2\t$4\t1\tcase ζ ", first, false, false},
		{"select failed", first, "error", false, false},
		{"changed window", first, "%3\t@5\t$4\t1\tcase ζ ", false, false},
		{"new session", first, "%3\t@2\t$5\t1\tcase ζ ", false, false},
		{"renamed", first, "%3\t@2\t$4\t1\tcase ζ", false, false},
		{"inactive", first, "%4\t@2\t$4\t1\tcase ζ ", false, false},
		{"invalid attachment", first, "%3\t@2\t$4\t?\tcase ζ ", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			name, live, ok := selectFocusPane("%3", func(args ...string) (string, error) {
				calls++
				cmd := strings.Join(args[:len(args)-1], " ")
				if calls == 1 && cmd == "display-message -p -t %3" {
					return tc.before, nil
				}
				if calls != 2 || tc.before != first || cmd != "select-window -t $4:@2 ; select-pane -t %3 ; display-message -p -t $4:" {
					t.Fatalf("unexpected command %q", cmd)
				}
				if tc.after == "error" {
					return first, errors.New("selection failed")
				}
				return tc.after, nil
			})
			if ok != tc.ok || live != tc.live || ok && (name != "case ζ " || calls != 2) || !ok && name != "" {
				t.Fatalf("session=%q live=%t ok=%t calls=%d", name, live, ok, calls)
			}
		})
	}
}
