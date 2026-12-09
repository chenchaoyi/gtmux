package app

import (
	"context"
	"errors"
	"github.com/chenchaoyi/gtmux/internal/userservice"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirectServiceStatusAndDefaultBackend(t *testing.T) {
	useLaunchdFixture(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(userServicesDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{serveAgentPath(), selfTunnelAgentPath()} {
		if err := os.WriteFile(path, []byte("<plist/>"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !serviceInstalled() || serviceBackend("") != "self" || serviceBackend("cloudflare") != "cloudflare" {
		t.Fatal("the installed Direct service must be visible and preserved unless Standard is explicit")
	}
	// A fake launchctl reports the two Direct agents loaded. No real user service
	// is touched by this test.
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "launchctl"), []byte("#!/bin/sh\n[ \"$1\" = list ] && [ \"$2\" != com.gtmux.tunnel ]\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	writeTunnelURL("https://direct.example/p12345")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()
	if code := tunnelServiceStatus(); code != 0 {
		t.Fatalf("status exit = %d", code)
	}
	_ = w.Close()
	got, _ := io.ReadAll(r)
	_ = r.Close()
	if !strings.Contains(string(got), "Direct") || !strings.Contains(string(got), "https://direct.example/p12345") || strings.Contains(string(got), "off") {
		t.Fatalf("Direct status is wrong: %s", got)
	}
	if !alreadyServingTunnel() {
		t.Fatal("a loaded Direct service must prevent a second foreground tunnel")
	}
	if err := os.Remove(selfTunnelAgentPath()); err != nil {
		t.Fatal(err)
	}
	if serviceInstalled() || serviceBackend("") != "" {
		t.Fatal("a fresh install must still default to Standard")
	}
}

// serviceRemoveAll (the menu-bar "Off" / `serve --unservice`) must remove ALL
// remote-access agents — including the SELF-HOSTED (Direct) tunnel. When it skipped
// com.gtmux.selftunnel, turning Off while on the Direct backend left that agent
// running, so groundTruth still read .anywhere and the picker snapped back.
func TestServiceRemoveAllDropsSelfTunnel(t *testing.T) {
	useLaunchdFixture(t)
	old := serviceManager
	serviceManager = func() userservice.Manager {
		return userservice.Launchd{Home: homeDir(), Run: func(context.Context, string, ...string) ([]byte, error) { return nil, nil }}
	}
	t.Cleanup(func() { serviceManager = old })
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, "Library", "LaunchAgents"), 0o755); err != nil {
		t.Fatal(err)
	}
	paths := []string{serveAgentPath(), tunnelAgentPath(), selfTunnelAgentPath(), legacySelfTunnelAgentPath()}
	for _, p := range paths {
		if err := os.WriteFile(p, []byte("<plist/>"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	serviceRemoveAll()

	for _, p := range paths {
		if fileExists(p) {
			t.Errorf("serviceRemoveAll left %s — all Direct/self-tunnel agents must be removed too", filepath.Base(p))
		}
	}
}

func TestLegacySelfTunnelReadSideAndTeardownCompatibility(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	old := serviceManager
	loaded := map[string]bool{
		serveAgentLabel:            true,
		legacySelfTunnelAgentLabel: true,
	}
	serviceManager = func() userservice.Manager {
		return userservice.Launchd{
			Home: home,
			Run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
				if len(args) >= 2 && args[0] == "list" {
					if loaded[args[1]] {
						return nil, nil
					}
					return nil, errors.New("not loaded")
				}
				return nil, nil
			},
		}
	}
	t.Cleanup(func() { serviceManager = old })

	if err := os.MkdirAll(userServicesDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{serveAgentPath(), legacySelfTunnelAgentPath()} {
		if err := os.WriteFile(path, []byte("<plist/>"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if got := tunnelBackend(); got != "direct" {
		t.Fatalf("tunnelBackend() = %q, want direct for legacy selftunnel plist", got)
	}
	if !serviceInstalled() || serviceBackend("") != "self" {
		t.Fatal("legacy selftunnel must be treated as installed Direct backend")
	}
	if !alreadyServingTunnel() {
		t.Fatal("loaded legacy selftunnel must count as alreadyServingTunnel")
	}
	if !selfTunnelRunning() {
		t.Fatal("legacy selftunnel must count as selfTunnelRunning")
	}

	writeTunnelURL("https://legacy-direct.example/p23456")
	out := captureStdout(t, func() {
		if rc := tunnelServiceStatus(); rc != 0 {
			t.Fatalf("tunnelServiceStatus() = %d, want 0", rc)
		}
	})
	if !strings.Contains(out, "Direct") || strings.Contains(out, "not running") {
		t.Fatalf("unexpected Direct status output for legacy service: %s", out)
	}

	// Switching to LAN mode must remove BOTH com.gtmux.remotelink and legacy com.gtmux.selftunnel.
	if err := os.WriteFile(selfTunnelAgentPath(), []byte("<plist/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if rc := serveServiceInstall(8765); rc != 0 {
		t.Fatalf("serveServiceInstall() = %d, want 0", rc)
	}
	if fileExists(selfTunnelAgentPath()) || fileExists(legacySelfTunnelAgentPath()) {
		t.Fatal("serveServiceInstall left Direct service file behind")
	}
}

func useLaunchdFixture(t *testing.T) {
	t.Helper()
	old := serviceManager
	serviceManager = func() userservice.Manager { return userservice.Launchd{Home: homeDir(), Run: userservice.Command} }
	t.Cleanup(func() { serviceManager = old })
}

func TestUnavailableUserManagerDoesNotProvisionOrWriteCredentials(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	old := serviceManager
	serviceManager = func() userservice.Manager {
		return userservice.Systemd{Home: home, Run: func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("unavailable") }}
	}
	t.Cleanup(func() { serviceManager = old })
	if rc := serveServiceInstall(8765); rc == 0 {
		t.Fatal("unavailable manager reported success")
	}
	if fileExists(serveAgentPath()) || fileExists(filepath.Join(home, ".config", "gtmux", "serve-token")) {
		t.Fatal("failed preflight changed remote state")
	}
}

func TestFailedServiceStopRetainsArtifactsAndURL(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	old := serviceManager
	serviceManager = func() userservice.Manager {
		return userservice.Systemd{Home: home, Run: func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("refused") }}
	}
	t.Cleanup(func() { serviceManager = old })
	if err := os.MkdirAll(userServicesDir(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(serveAgentPath(), []byte("existing unit"), 0600); err != nil {
		t.Fatal(err)
	}
	writeTunnelURL("https://retained.example")
	if serviceRemoveAll() == 0 {
		t.Fatal("stop failure reported disabled")
	}
	if !fileExists(serveAgentPath()) || readTunnelURL() != "https://retained.example" {
		t.Fatal("lost settings for a still-running service")
	}
}
