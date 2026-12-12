package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestC2GC008AppSharedStateFilesPublishAtomicallyWithPrivateMode(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	writeTunnelAddresses([]string{"https://a.example", "https://b.example"}, &tunnelServer{ID: "sg", EN: "Singapore"})
	if fi, err := os.Stat(state.TunnelAddressesPath()); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("tunnel-addresses stat err=%v mode=%v", err, fi)
	}

	if err := writeSelfTunnelConf("https://direct.example", "synthetic-secret", 45123, "sg"); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(selfTunnelConfPath()); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("selftunnel.conf stat err=%v mode=%v", err, fi)
	}

	serverID := resolveServerID()
	if serverID == "" {
		t.Fatal("resolveServerID returned empty")
	}
	if fi, err := os.Stat(filepath.Join(state.ConfigDir(), "server-id")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("server-id stat err=%v mode=%v", err, fi)
	}

	tok := resolveServeToken("")
	if tok == "" {
		t.Fatal("resolveServeToken returned empty")
	}
	if fi, err := os.Stat(filepath.Join(state.ConfigDir(), "serve-token")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("serve-token stat err=%v mode=%v", err, fi)
	}
}
