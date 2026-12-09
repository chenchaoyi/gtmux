package resource

import "testing"

func TestBaseCommPreservesSpaceBearingAppPaths(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "Google Chrome"},
		{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome --type=renderer", "Google Chrome"},
		{"/usr/local/bin/node /tmp/app.js", "node /tmp/app.js"},
		{"/opt/homebrew/bin/codex", "codex"},
		{"python3 server.py", "python3 server.py"},
		{"  ", ""},
	}
	for _, tc := range cases {
		if got := baseComm(tc.in); got != tc.want {
			t.Errorf("baseComm(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
