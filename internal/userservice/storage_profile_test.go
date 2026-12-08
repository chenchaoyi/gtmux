package userservice

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStorageProfileArgumentsRemoteLinkAndLegacySelfTunnel(t *testing.T) {
	home := t.TempDir()
	mgr := Launchd{Home: home}
	program := filepath.Join(home, ".local", "bin", "gtmux")
	logPath := filepath.Join(home, "tunnel.log")

	validCases := []struct {
		name   string
		label  string
		subcmd string
		port   string
	}{
		{"remotelink with remote-link", "com.gtmux.remotelink", "remote-link", "8765"},
		{"remotelink with legacy tunnel-client", "com.gtmux.remotelink", "tunnel-client", "9443"},
		{"legacy selftunnel with tunnel-client", "com.gtmux.selftunnel", "tunnel-client", "8765"},
		{"legacy selftunnel with remote-link", "com.gtmux.selftunnel", "remote-link", "8765"},
	}
	for _, tc := range validCases {
		t.Run(tc.name, func(t *testing.T) {
			path := mgr.Path(tc.label)
			args := []string{program, tc.subcmd, "--port", tc.port}
			if err := mgr.Write(path, tc.label, args, logPath); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			got := storageProfileArguments(tc.label, data)
			if len(got) != 4 || got[0] != program || got[1] != tc.subcmd || got[2] != "--port" || got[3] != tc.port {
				t.Fatalf("storageProfileArguments(%q) = %v, want %v", tc.label, got, args)
			}
		})
	}

	invalidCases := []struct {
		name  string
		label string
		args  []string
	}{
		{"unknown subcommand", "com.gtmux.remotelink", []string{program, "serve", "--port", "8765"}},
		{"zero port", "com.gtmux.remotelink", []string{program, "remote-link", "--port", "0"}},
		{"out of range port", "com.gtmux.selftunnel", []string{program, "tunnel-client", "--port", "70000"}},
		{"wrong binary name", "com.gtmux.remotelink", []string{"/usr/bin/true", "remote-link", "--port", "8765"}},
		{"extra arg", "com.gtmux.remotelink", []string{program, "remote-link", "--port", "8765", "--extra"}},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			path := mgr.Path(tc.label)
			if err := mgr.Write(path, tc.label, tc.args, logPath); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := storageProfileArguments(tc.label, data); got != nil {
				t.Fatalf("storageProfileArguments(%q, %v) = %v, want nil", tc.label, tc.args, got)
			}
		})
	}
}
