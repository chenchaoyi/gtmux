package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindStorageServiceProfileRemoteLinkAndLegacySelfTunnel(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	agentsDir := filepath.Join(home, "Library", "LaunchAgents")
	if err := os.MkdirAll(agentsDir, 0o700); err != nil {
		t.Fatal(err)
	}

	for _, label := range []string{"com.gtmux.remotelink", "com.gtmux.selftunnel"} {
		t.Run(label, func(t *testing.T) {
			plistPath := filepath.Join(agentsDir, label+".plist")
			if err := os.WriteFile(plistPath, []byte("<plist/>"), 0o600); err != nil {
				t.Fatal(err)
			}
			path, parked, id, err := FindStorageServiceProfile(label)
			if err != nil || path != plistPath || parked || id.Inode == 0 {
				t.Fatalf("FindStorageServiceProfile(%q) = (%q, %v, %+v, %v)", label, path, parked, id, err)
			}
		})
	}

	if _, _, _, err := FindStorageServiceProfile("com.gtmux.unknown"); err == nil {
		t.Fatal("expected unknown service label to fail")
	}
}
