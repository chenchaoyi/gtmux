package codexterminal

import "testing"

func TestClaudeVersionAliasRequiresLinuxForegroundGroupLeader(t *testing.T) {
	for _, tc := range []struct {
		name, platform, reported, stdin, want string
		pid, parent, group                    int
	}{
		{"Linux launcher alias", "linux", "claude", "/dev/pts/7", "", 200, 100, 200},
		{"Darwin exact version", "darwin", "2.1.123", "/dev/pts/7", "", 200, 100, 200},
		{"Darwin alias rejected", "darwin", "claude", "/dev/pts/7", "client-unverified", 200, 100, 200},
		{"non-leader in foreground group", "linux", "claude", "/dev/pts/7", "client-unverified", 201, 100, 200},
		{"background group leader", "linux", "claude", "/dev/pts/7", "client-unverified", 201, 100, 201},
		{"unrelated process", "linux", "claude", "/dev/pts/7", "client-unverified", 200, 1, 200},
		{"different stdin", "linux", "claude", "/dev/pts/8", "terminal-mismatch", 200, 100, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pane := Pane{ID: "%7", PID: 100, Command: tc.reported, TTY: "/dev/pts/7"}
			tree := map[int]process{
				100:    {pid: 100, parent: 1, group: 100, foreground: 200, tty: "pts/7", start: "root-birth", command: "bash"},
				tc.pid: {pid: tc.pid, parent: tc.parent, group: tc.group, foreground: 200, tty: "pts/7", start: "client-birth", command: "2.1.123"},
			}
			i := inspector{
				snapshot: func() map[int]process { return tree },
				stdin:    func(int) string { return tc.stdin },
				pane:     func(Pane) bool { return true },
			}
			o := i.observeWith([]Pane{pane}, func(p Pane, procs map[int]process) (process, []int, string) {
				return inspectClaude(p, procs, tc.platform)
			})[pane.ID]
			if o.Code != tc.want {
				t.Fatalf("observation=%+v, want diagnostic %q", o, tc.want)
			}
			if tc.want == "" && o.Client != (Client{PID: tc.pid, Start: "client-birth", RootStart: "root-birth", TTY: "pts/7"}) {
				t.Fatalf("verified alias lost its terminal or process proof: %+v", o)
			}
			if tc.want != "" && o.PID != 0 {
				t.Fatalf("refused alias returned a live client: %+v", o)
			}
		})
	}
}

func TestAHR001_InspectAgyVerifiesForegroundShellChild(t *testing.T) {
	for _, tc := range []struct {
		name, reported, procCmd, stdin, want string
		pid, parent, group                   int
	}{
		{"foreground agy shell child", "agy", "agy", "/dev/pts/7", "", 200, 100, 200},
		{"other foreground command", "claude", "agy", "/dev/pts/7", "other-agent", 200, 100, 200},
		{"non-agy child executable", "agy", "python3", "/dev/pts/7", "client-unverified", 200, 100, 200},
		{"background group", "agy", "agy", "/dev/pts/7", "client-unverified", 200, 100, 201},
		{"outside shell ancestry", "agy", "agy", "/dev/pts/7", "client-unverified", 200, 1, 200},
		{"mismatched stdin tty", "agy", "agy", "/dev/pts/8", "terminal-mismatch", 200, 100, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pane := Pane{ID: "%7", PID: 100, Command: tc.reported, TTY: "/dev/pts/7"}
			tree := map[int]process{
				100:    {pid: 100, parent: 1, group: 100, foreground: 200, tty: "pts/7", start: "root-birth", command: "bash"},
				tc.pid: {pid: tc.pid, parent: tc.parent, group: tc.group, foreground: 200, tty: "pts/7", start: "agy-birth", command: tc.procCmd},
			}
			i := inspector{
				snapshot: func() map[int]process { return tree },
				stdin:    func(int) string { return tc.stdin },
				pane:     func(Pane) bool { return true },
			}
			o := i.observeWith([]Pane{pane}, inspectAgy)[pane.ID]
			if o.Code != tc.want {
				t.Fatalf("observation=%+v, want diagnostic %q", o, tc.want)
			}
			if tc.want == "" && o.Client != (Client{PID: tc.pid, Start: "agy-birth", RootStart: "root-birth", TTY: "pts/7"}) {
				t.Fatalf("verified agy client lost terminal or process proof: %+v", o)
			}
			if tc.want != "" && o.PID != 0 {
				t.Fatalf("refused agy observation returned a live client: %+v", o)
			}
		})
	}
}
