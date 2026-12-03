package app

import (
	"slices"
	"testing"
)

func TestESN001_ResolveServerDisplayNameAndServeArgs(t *testing.T) {
	for _, tc := range []struct {
		name, explicit, computer, host, want string
	}{
		{"explicit --name wins", "bwh", "Alex's MacBook Pro", "root-hats-1.localdomain", "bwh"},
		{"trimmed explicit --name", "  bwh-prod  ", "Alex's MacBook Pro", "host", "bwh-prod"},
		{"macOS ComputerName fallback", "", "Alex's MacBook Pro", "MacBook-Pro.local", "Alex's MacBook Pro"},
		{"Linux .localdomain stripped", "", "", "root-hats-1.localdomain", "root-hats-1"},
		{"mDNS .local stripped", "", "", "devbox.local", "devbox"},
		{"plain hostname preserved", "", "", "gpu-node-01", "gpu-node-01"},
		{"empty fallback", "   ", "", "  ", "Server"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveServerDisplayName(tc.explicit, tc.computer, tc.host); got != tc.want {
				t.Fatalf("resolveServerDisplayName(%q, %q, %q) = %q, want %q",
					tc.explicit, tc.computer, tc.host, got, tc.want)
			}
		})
	}

	withoutName := serveServiceArgs("127.0.0.1", 8765)
	if slices.Contains(withoutName, "--name") {
		t.Fatalf("unexpected --name in default service args: %v", withoutName)
	}
	withName := serveServiceArgs("127.0.0.1", 8765, "bwh")
	wantTail := []string{"serve", "--bind", "127.0.0.1", "--port", "8765", "--name", "bwh"}
	if len(withName) < len(wantTail) || !slices.Equal(withName[len(withName)-len(wantTail):], wantTail) {
		t.Fatalf("serveServiceArgs with explicit name = %v, want suffix %v", withName, wantTail)
	}
	if rc := cmdServe([]string{"--name"}); rc != 2 {
		t.Fatalf("cmdServe([--name]) = %d, want 2", rc)
	}
}
