package app

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/chenchaoyi/gtmux/internal/userservice"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestInstalledAppCandidatesIncludeSystemInstall(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	system := filepath.Join(dir, "Applications", "Gtmux.app")
	makeBundle := func(path string) {
		t.Helper()
		contents := filepath.Join(path, "Contents")
		if err := os.MkdirAll(contents, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte("plist"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	makeBundle(system)
	if got := installedAppCandidates(home, system); !reflect.DeepEqual(got, []string{system}) {
		t.Fatalf("system-level app went undetected: %v", got)
	}
	userApp := filepath.Join(home, "Applications", "Gtmux.app")
	makeBundle(userApp)
	if got := installedAppCandidates(home, system); !reflect.DeepEqual(got, []string{userApp, system}) {
		t.Fatalf("unexpected install precedence: %v", got)
	}
	if err := os.Remove(filepath.Join(userApp, "Contents", "Info.plist")); err != nil {
		t.Fatal(err)
	}
	if got := installedAppCandidates(home, system); !reflect.DeepEqual(got, []string{system}) {
		t.Fatalf("incomplete home bundle hid valid system app: %v", got)
	}
}

// parseTagName pulls the tag out of GitHub's releases/latest JSON; parseJsdelivrLatest
// out of jsdelivr's newest-first versions list (the CN-reachable fallback). Both
// normalize to a "vX.Y.Z" tag (jsdelivr adds the missing "v").
func TestParseTagName(t *testing.T) {
	if got := parseTagName(`{"url":"x","tag_name":"v0.12.40","draft":false}`); got != "v0.12.40" {
		t.Errorf("parseTagName = %q, want v0.12.40", got)
	}
	if got := parseTagName(`{"message":"Not Found"}`); got != "" {
		t.Errorf("parseTagName(no tag) = %q, want empty", got)
	}
}

func TestParseJsdelivrLatest(t *testing.T) {
	body := `{"type":"github","name":"gtmux","versions":[{"version":"0.12.40"},{"version":"0.12.39"}]}`
	if got := parseJsdelivrLatest(body); got != "v0.12.40" {
		t.Errorf("parseJsdelivrLatest = %q, want v0.12.40 (v prepended)", got)
	}
	// Already tag-shaped → unchanged; empty list → "".
	if got := parseJsdelivrLatest(`{"versions":[{"version":"v1.2.3"}]}`); got != "v1.2.3" {
		t.Errorf("parseJsdelivrLatest(v-prefixed) = %q, want v1.2.3", got)
	}
	if got := parseJsdelivrLatest(`{"versions":[]}`); got != "" {
		t.Errorf("parseJsdelivrLatest(empty) = %q, want empty", got)
	}
	if got := parseJsdelivrLatest(`not json`); got != "" {
		t.Errorf("parseJsdelivrLatest(garbage) = %q, want empty", got)
	}
}

// updateCheckPayload feeds the menu-bar app's "check for updates": `update` is
// true when a real newer tag exists than EITHER the CLI or the installed app; an
// unreachable API reports an error and never claims an update (so the app can't
// prompt on a failed check).
func TestUpdateCheckPayload(t *testing.T) {
	cases := []struct {
		cur, app, latest string
		wantUpdate       bool
		wantErr          bool
	}{
		{"1.0.143", "1.0.143", "1.0.135", false, false}, // stale index must not downgrade either component
		{"1.0.143", "1.0.144", "1.0.143", false, false}, // app ahead of stable must stay ahead
		{"0.12.1", "0.12.1", "0.12.2", true, false},     // both behind → update
		{"0.12.1", "0.12.1", "0.12.1", false, false},    // both current → no update
		{"0.12.1", "0.12.1", "", false, true},           // API unreachable → no update, error set
		{"0.12.2", "0.12.1", "0.12.2", true, false},     // CLI current, APP behind → update (the fix)
		{"0.12.3", "0.12.1", "0.12.2", true, false},     // CLI ahead, app still behind
		{"0.12.1", "0.12.3", "0.12.2", true, false},     // app ahead, CLI still behind
		{"0.12.2", "", "0.12.2", false, false},          // CLI current, no app installed → no update
	}
	for _, c := range cases {
		got := updateCheckPayload(c.cur, c.app, c.latest)
		if got.Current != c.cur || got.Latest != c.latest {
			t.Errorf("payload(%q,%q,%q) echoed wrong versions: %+v", c.cur, c.app, c.latest, got)
		}
		if got.Update != c.wantUpdate {
			t.Errorf("payload(%q,%q,%q).Update = %v, want %v", c.cur, c.app, c.latest, got.Update, c.wantUpdate)
		}
		if (got.Error != "") != c.wantErr {
			t.Errorf("payload(%q,%q,%q).Error = %q, wantErr %v", c.cur, c.app, c.latest, got.Error, c.wantErr)
		}
		// must round-trip to the {current,latest,update} contract the app parses
		b, err := json.Marshal(got)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		for _, k := range []string{`"current"`, `"latest"`, `"update"`} {
			if !strings.Contains(string(b), k) {
				t.Errorf("json %s missing key %s", b, k)
			}
		}
	}
}

// The menu-bar app self-update wedged forever on "Updating…" because install.sh
// relaunched the swapped app with a bare `open`, which re-activates a not-yet-exited
// old instance instead of launching the new binary. The relaunch MUST use `open -n`
// (force a new instance); the app's single-instance guard terminates the old one.
// This pins that so a future edit can't regress to the stuck-spinner behavior.
func TestInstallScriptRelaunchesAppWithOpenN(t *testing.T) {
	b, err := os.ReadFile("../../install.sh")
	if err != nil {
		t.Fatalf("read install.sh: %v", err)
	}
	s := string(b)
	if !strings.Contains(s, `open -n "${APP_DIR}/Gtmux.app"`) {
		t.Errorf("install.sh must relaunch the menu-bar app with `open -n` (force a new instance), " +
			"else a lingering old instance is re-activated and the app hangs on \"Updating…\"")
	}
	// And it must NOT relaunch with a bare `open "${APP_DIR}/Gtmux.app"` (the bug).
	if strings.Contains(s, `open "${APP_DIR}/Gtmux.app"`) {
		t.Errorf("install.sh still relaunches the app with a bare `open` — must be `open -n`")
	}
}

// fetchLatestTag is intentionally NOT unit-tested: it does a live HTTP GET to
// api.github.com and inlines its tag_name parse (no extractable pure helper).
// Exercising it would require network, which is out of scope for these tests.

// TestRunBounded pins that a wedged external command can't hang the caller — the
// timeout kills it (this backstops the `launchctl kickstart -k` that froze a user's
// `gtmux doctor --fix`). A quick command returns cleanly.
func TestRunBounded(t *testing.T) {
	// A command that outruns the deadline is killed → non-nil error, and it returns
	// close to the timeout (not the full sleep).
	start := time.Now()
	if err := runBounded(150*time.Millisecond, "sleep", "10"); err == nil {
		t.Fatal("runBounded should error when the command exceeds the timeout")
	}
	if el := time.Since(start); el > 3*time.Second {
		t.Fatalf("runBounded didn't bound the runtime: took %v", el)
	}
	// A fast command completes cleanly within the timeout.
	if err := runBounded(5*time.Second, "true"); err != nil {
		t.Fatalf("runBounded(true) = %v, want nil", err)
	}
}

// An update restarts every loaded agent that runs the gtmux binary. v1.0.34 restarted
// only serve, so the Direct tunnel client kept the old binary and the tunnel's new status
// file never appeared until the next login.
func TestUpdateRestartsTheDirectTunnelClientToo(t *testing.T) {
	for _, backend := range []string{"launchd", "systemd"} {
		t.Run(backend, func(t *testing.T) {
			loaded := map[string]bool{serveAgentLabel: true, selfTunnelAgentLabel: true}
			var kicked []string
			runner := func(_ context.Context, name string, args ...string) ([]byte, error) {
				label := args[len(args)-1]
				label = label[strings.LastIndex(label, "/")+1:]
				label = strings.TrimSuffix(label, ".service")
				if !loaded[label] {
					return nil, errors.New("not active")
				}
				if args[0] == "kickstart" || name == "systemctl" && args[1] == "restart" {
					kicked = append(kicked, label)
				}
				return nil, nil
			}
			old := serviceManager
			serviceManager = func() userservice.Manager {
				if backend == "launchd" {
					return userservice.Launchd{Home: t.TempDir(), Run: runner}
				}
				return userservice.Systemd{Home: t.TempDir(), Run: runner}
			}
			t.Cleanup(func() { serviceManager = old })
			restartServeAgents()
			if !reflect.DeepEqual(kicked, []string{serveAgentLabel, selfTunnelAgentLabel}) {
				t.Fatalf("restarted %v", kicked)
			}
			delete(loaded, selfTunnelAgentLabel)
			kicked = nil
			restartServeAgents()
			if !reflect.DeepEqual(kicked, []string{serveAgentLabel}) {
				t.Fatalf("restarted inactive service: %v", kicked)
			}
		})
	}
}

func TestUpdateMigratesLegacySelfTunnelToRemoteLink(t *testing.T) {
	for _, backend := range []string{"launchd", "systemd"} {
		t.Run(backend+"/active_preserves_port_and_executable", func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("GTMUX_LANG", "en")

			// Simulate a Developer ID-signed app bundle binary that differs from the
			// currently running test executable.
			appBin := filepath.Join(home, "Applications", "Gtmux.app", "Contents", "MacOS", "gtmux")
			if err := os.MkdirAll(filepath.Dir(appBin), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(appBin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
				t.Fatal(err)
			}

			loaded := map[string]bool{
				serveAgentLabel:            true,
				legacySelfTunnelAgentLabel: true,
			}
			var events []string
			runner := func(_ context.Context, name string, args ...string) ([]byte, error) {
				if backend == "launchd" {
					switch args[0] {
					case "list":
						if len(args) == 1 {
							return nil, nil
						}
						if loaded[args[1]] {
							return nil, nil
						}
						return nil, errors.New("not loaded")
					case "unload":
						label := strings.TrimSuffix(filepath.Base(args[len(args)-1]), ".plist")
						events = append(events, "stop:"+label)
						delete(loaded, label)
						return nil, nil
					case "load":
						label := strings.TrimSuffix(filepath.Base(args[len(args)-1]), ".plist")
						events = append(events, "start:"+label)
						loaded[label] = true
						return nil, nil
					case "kickstart":
						label := args[len(args)-1]
						label = label[strings.LastIndex(label, "/")+1:]
						events = append(events, "restart:"+label)
						return nil, nil
					}
				} else {
					// systemctl --user <verb> ...
					verb := args[1]
					switch verb {
					case "daemon-reload":
						return nil, nil
					case "is-active":
						label := strings.TrimSuffix(args[len(args)-1], ".service")
						if loaded[label] {
							return nil, nil
						}
						return nil, errors.New("inactive")
					case "disable":
						label := strings.TrimSuffix(args[len(args)-1], ".service")
						events = append(events, "stop:"+label)
						delete(loaded, label)
						return nil, nil
					case "enable":
						label := strings.TrimSuffix(args[len(args)-1], ".service")
						events = append(events, "start:"+label)
						loaded[label] = true
						return nil, nil
					case "restart":
						label := strings.TrimSuffix(args[len(args)-1], ".service")
						events = append(events, "restart:"+label)
						return nil, nil
					}
				}
				return nil, nil
			}
			var mgr userservice.Manager
			if backend == "launchd" {
				mgr = userservice.Launchd{Home: home, Run: runner}
			} else {
				mgr = userservice.Systemd{Home: home, Run: runner}
			}
			old := serviceManager
			serviceManager = func() userservice.Manager { return mgr }
			t.Cleanup(func() { serviceManager = old })

			// Seed legacy com.gtmux.selftunnel with custom port 9443 and appBin.
			if err := writeUserService(legacySelfTunnelAgentPath(), legacySelfTunnelAgentLabel,
				[]string{appBin, "tunnel-client", "--port", "9443"}, filepath.Join(home, "tunnel.log")); err != nil {
				t.Fatal(err)
			}

			out := captureStdout(t, func() {
				restartServeAgents()
			})

			if !strings.Contains(out, "Migrated "+legacySelfTunnelAgentLabel+" → "+selfTunnelAgentLabel+" (remote-link).") {
				t.Fatalf("missing migration output: %q", out)
			}
			if fileExists(legacySelfTunnelAgentPath()) {
				t.Fatal("legacy com.gtmux.selftunnel file was left behind")
			}
			data, err := os.ReadFile(selfTunnelAgentPath())
			if err != nil {
				t.Fatalf("expected migrated com.gtmux.remotelink service file: %v", err)
			}
			gotExec, gotSubcmd, gotPort := parseDirectServiceArgs(data)
			if gotExec != appBin || gotSubcmd != "remote-link" || gotPort != 9443 {
				t.Fatalf("migrated args = (%q, %q, %d), want (%q, remote-link, 9443)\n%s", gotExec, gotSubcmd, gotPort, appBin, data)
			}
			wantEvents := []string{
				"restart:" + serveAgentLabel,
				"stop:" + legacySelfTunnelAgentLabel,
				"start:" + selfTunnelAgentLabel,
			}
			if !reflect.DeepEqual(events, wantEvents) {
				t.Fatalf("service lifecycle order = %v, want %v", events, wantEvents)
			}
		})

		t.Run(backend+"/inactive_legacy_migrates_without_starting", func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("GTMUX_LANG", "en")

			var started []string
			runner := func(_ context.Context, _ string, args ...string) ([]byte, error) {
				if backend == "launchd" {
					switch args[0] {
					case "list":
						if len(args) == 1 {
							return nil, nil
						}
						return nil, errors.New("not loaded")
					case "load":
						started = append(started, args[len(args)-1])
					}
				} else {
					switch args[1] {
					case "is-active":
						return nil, errors.New("inactive")
					case "enable":
						started = append(started, args[len(args)-1])
					}
				}
				return nil, nil
			}
			var mgr userservice.Manager
			if backend == "launchd" {
				mgr = userservice.Launchd{Home: home, Run: runner}
			} else {
				mgr = userservice.Systemd{Home: home, Run: runner}
			}
			old := serviceManager
			serviceManager = func() userservice.Manager { return mgr }
			t.Cleanup(func() { serviceManager = old })

			// Legacy file with invalid port and non-existent binary must fall back cleanly
			// to defaultServePort (8765) and selfPath(), without starting the service.
			if err := writeUserService(legacySelfTunnelAgentPath(), legacySelfTunnelAgentLabel,
				[]string{"/nonexistent/old/gtmux", "tunnel-client", "--port", "99999"}, filepath.Join(home, "tunnel.log")); err != nil {
				t.Fatal(err)
			}

			restartServeAgents()

			if len(started) != 0 {
				t.Fatalf("inactive legacy service was started during migration: %v", started)
			}
			if fileExists(legacySelfTunnelAgentPath()) {
				t.Fatal("legacy com.gtmux.selftunnel file was left behind")
			}
			data, err := os.ReadFile(selfTunnelAgentPath())
			if err != nil {
				t.Fatalf("expected migrated com.gtmux.remotelink service file: %v", err)
			}
			gotExec, gotSubcmd, gotPort := parseDirectServiceArgs(data)
			if gotExec != selfPath() || gotSubcmd != "remote-link" || gotPort != defaultServePort {
				t.Fatalf("migrated fallback args = (%q, %q, %d), want (%q, remote-link, %d)", gotExec, gotSubcmd, gotPort, selfPath(), defaultServePort)
			}
		})

		t.Run(backend+"/remotelink_with_legacy_subcmd_refreshes_in_place", func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("GTMUX_LANG", "en")

			loaded := map[string]bool{selfTunnelAgentLabel: true}
			var events []string
			runner := func(_ context.Context, _ string, args ...string) ([]byte, error) {
				if backend == "launchd" {
					switch args[0] {
					case "list":
						if len(args) == 1 || loaded[args[1]] {
							return nil, nil
						}
						return nil, errors.New("not loaded")
					case "unload":
						events = append(events, "stop")
						delete(loaded, selfTunnelAgentLabel)
					case "load":
						events = append(events, "start")
						loaded[selfTunnelAgentLabel] = true
					}
				} else {
					switch args[1] {
					case "daemon-reload":
						return nil, nil
					case "is-active":
						if loaded[strings.TrimSuffix(args[len(args)-1], ".service")] {
							return nil, nil
						}
						return nil, errors.New("inactive")
					case "disable":
						events = append(events, "stop")
						delete(loaded, selfTunnelAgentLabel)
					case "enable":
						events = append(events, "start")
						loaded[selfTunnelAgentLabel] = true
					}
				}
				return nil, nil
			}
			var mgr userservice.Manager
			if backend == "launchd" {
				mgr = userservice.Launchd{Home: home, Run: runner}
			} else {
				mgr = userservice.Systemd{Home: home, Run: runner}
			}
			old := serviceManager
			serviceManager = func() userservice.Manager { return mgr }
			t.Cleanup(func() { serviceManager = old })

			if err := writeUserService(selfTunnelAgentPath(), selfTunnelAgentLabel,
				[]string{"/nonexistent/old/gtmux", "tunnel-client", "--port", "8877"}, filepath.Join(home, "tunnel.log")); err != nil {
				t.Fatal(err)
			}

			restartServeAgents()

			data, err := os.ReadFile(selfTunnelAgentPath())
			if err != nil {
				t.Fatal(err)
			}
			_, gotSubcmd, gotPort := parseDirectServiceArgs(data)
			if gotSubcmd != "remote-link" || gotPort != 8877 {
				t.Fatalf("refreshed args = (%q, %d), want (remote-link, 8877)", gotSubcmd, gotPort)
			}
			if !reflect.DeepEqual(events, []string{"stop", "start"}) {
				t.Fatalf("refresh lifecycle = %v, want [stop start]", events)
			}
		})
	}
}

func TestUpdateMigrationRollbackOnStartFailure(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GTMUX_LANG", "en")

	loaded := map[string]bool{legacySelfTunnelAgentLabel: true}
	runner := func(_ context.Context, _ string, args ...string) ([]byte, error) {
		switch args[0] {
		case "list":
			if len(args) == 1 || loaded[args[1]] {
				return nil, nil
			}
			return nil, errors.New("not loaded")
		case "unload":
			label := strings.TrimSuffix(filepath.Base(args[len(args)-1]), ".plist")
			delete(loaded, label)
			return nil, nil
		case "load":
			label := strings.TrimSuffix(filepath.Base(args[len(args)-1]), ".plist")
			if label == selfTunnelAgentLabel {
				return nil, errors.New("simulated launchd load failure")
			}
			loaded[label] = true
			return nil, nil
		}
		return nil, nil
	}
	old := serviceManager
	serviceManager = func() userservice.Manager { return userservice.Launchd{Home: home, Run: runner} }
	t.Cleanup(func() { serviceManager = old })

	if err := writeUserService(legacySelfTunnelAgentPath(), legacySelfTunnelAgentLabel,
		[]string{"/usr/local/bin/gtmux", "tunnel-client", "--port", "8765"}, filepath.Join(home, "tunnel.log")); err != nil {
		t.Fatal(err)
	}

	restartServeAgents()

	if fileExists(selfTunnelAgentPath()) {
		t.Fatal("failed migration should roll back new com.gtmux.remotelink plist")
	}
	if !fileExists(legacySelfTunnelAgentPath()) {
		t.Fatal("failed migration should restore legacy com.gtmux.selftunnel plist")
	}
	if !loaded[legacySelfTunnelAgentLabel] {
		t.Fatal("failed migration should reload previously active legacy service")
	}
}

func TestAutomaticReleaseOrdering(t *testing.T) {
	for _, tc := range []struct {
		target, current string
		want            bool
	}{
		{"1.0.135", "1.0.143", false}, {"1.0.143", "1.0.143", false},
		{"v1.0.144", "v1.0.143", true}, {"1.1.0", "1.0.999", true},
		{"1.0.143", "1.0.143-rc.1", false}, {"1.0.144", "1.0.143-2-gabc", true},
		{"1.0.144-rc.1", "1.0.143", false}, {"1.0.144+build", "1.0.143", true},
		{"1.0.144", "dev", false}, {"1.0.144", "unknown", false},
		{"1.0.144", "", false}, {"garbage", "1.0.143", false},
		{"1.0.144", "1.0", false},
	} {
		if got := newerRelease(tc.target, tc.current); got != tc.want {
			t.Errorf("newerRelease(%q,%q)=%v, want %v", tc.target, tc.current, got, tc.want)
		}
	}
}

func TestUpdateComponentDecisionsAndOutput(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GTMUX_VERSION", "")
	t.Setenv("GTMUX_NO_APP", "")
	t.Setenv("GTMUX_ACTOR", "")
	for _, tc := range []struct {
		name, cli, app, tag, source                          string
		cliOnly, check, json                                 bool
		installRC, wantRC                                    int
		wantCLI, wantApp, wantInstall, wantNotes, wantDoctor bool
	}{
		{name: "stale check", cli: "1.0.143", app: "1.0.143", tag: "v1.0.135", source: "jsdelivr", check: true, json: true},
		{name: "stale install", cli: "1.0.143", app: "1.0.143", tag: "v1.0.135", source: "jsdelivr"},
		{name: "equal", cli: "1.0.143", app: "1.0.143", tag: "v1.0.143"},
		{name: "CLI ahead app behind", cli: "1.0.144", app: "1.0.140", tag: "v1.0.143", wantApp: true, wantInstall: true, wantNotes: true},
		{name: "app ahead CLI behind", cli: "1.0.140", app: "1.0.144", tag: "v1.0.143", wantCLI: true, wantInstall: true, wantNotes: true, wantDoctor: true},
		{name: "CLI only ignores app", cli: "1.0.143", app: "1.0.140", tag: "v1.0.143", cliOnly: true, check: true, json: true},
		{name: "both behind", cli: "1.0.140", app: "1.0.140", tag: "v1.0.143", wantCLI: true, wantApp: true, wantInstall: true, wantNotes: true, wantDoctor: true},
		{name: "CLI installed app failed", cli: "1.0.140", app: "1.0.140", tag: "v1.0.143", installRC: 3, wantRC: 3, wantCLI: true, wantApp: true, wantInstall: true, wantNotes: true, wantDoctor: true},
		{name: "app-only failed", cli: "1.0.144", app: "1.0.140", tag: "v1.0.143", installRC: 3, wantRC: 3, wantApp: true, wantInstall: true},
		{name: "CLI failed", cli: "1.0.140", app: "1.0.140", tag: "v1.0.143", installRC: 1, wantRC: 1, wantCLI: true, wantApp: true, wantInstall: true},
		{name: "unknown CLI known app", cli: "dev", app: "1.0.140", tag: "v1.0.143", wantApp: true, wantInstall: true, wantNotes: true},
		{name: "unknown both", cli: "dev", app: "unknown", tag: "v1.0.143"},
		{name: "unresolved", cli: "1.0.140", wantRC: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installed, notes, doctor := false, false, false
			ops := updateOperations{current: tc.cli, appVersion: func() string { return tc.app },
				latest: func() latestRelease { return latestRelease{tc.tag, tc.source} },
				install: func(cliOnly bool, tag string) (releaseInstallResult, int) {
					installed = true
					if cliOnly != tc.cliOnly || tag != tc.tag {
						t.Fatalf("install args %v %s", cliOnly, tag)
					}
					return releaseInstallResult{CLIInstalled: tc.wantCLI && tc.installRC != 1, AppInstalled: tc.wantApp && tc.installRC == 0}, tc.installRC
				},
				changes: func(from, to string) { notes = true }, doctor: func() { doctor = true }}
			var rc int
			var stderr string
			stdout := captureStdout(t, func() { stderr = captureStderr(t, func() { rc = performUpdate(tc.check, tc.cliOnly, tc.json, ops) }) })
			if rc != tc.wantRC || installed != tc.wantInstall || notes != tc.wantNotes || doctor != tc.wantDoctor {
				t.Fatalf("rc=%d install=%v notes=%v doctor=%v; stdout=%s stderr=%s", rc, installed, notes, doctor, stdout, stderr)
			}
			if tc.json {
				var got updateCheckJSON
				if err := json.Unmarshal([]byte(stdout), &got); err != nil {
					t.Fatal(err)
				}
				if got.Update != (tc.wantCLI || tc.wantApp) || got.CLIUpdate != tc.wantCLI || got.AppUpdate != tc.wantApp {
					t.Fatalf("JSON component decision: %+v", got)
				}
				if tc.source == "jsdelivr" && (got.Source != "jsdelivr" || got.Warning == "" || got.Error == "") {
					t.Fatalf("stale index claimed current: %+v", got)
				}
			} else if !tc.wantInstall && strings.Contains(stdout, "Updating") {
				t.Fatalf("false install claim: %s", stdout)
			}
			if tc.source == "jsdelivr" && !tc.json && !strings.Contains(stderr, "may be behind") {
				t.Fatalf("no stale-index warning: %s", stderr)
			}
		})
	}
}

func TestResolveLatestReleaseMarksFallbackAndSortsStableVersions(t *testing.T) {
	calls := 0
	got := resolveLatestRelease(func(url string, _ time.Duration) []byte {
		calls++
		if strings.Contains(url, "api.github.com") {
			return []byte(`{"message":"rate limited"}`)
		}
		return []byte(`{"versions":[{"version":"1.0.130"},{"version":"1.0.144-rc.1"},{"version":"1.0.135"},{"version":"bad"}]}`)
	}, func() string { return "" })
	if calls != 2 || got.Tag != "v1.0.135" || got.Source != "jsdelivr" {
		t.Fatalf("fallback=%+v calls=%d", got, calls)
	}
}

func TestExplicitUpdatePinSurvivesUnresolvedLatest(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GTMUX_VERSION", "v1.0.130")
	t.Setenv("GTMUX_NO_APP", "1")
	installed, notes := false, false
	ops := updateOperations{current: "1.0.143", appVersion: func() string { t.Fatal("NO_APP read app version"); return "" },
		latest: func() latestRelease { return latestRelease{} },
		install: func(bool, string) (releaseInstallResult, int) {
			installed = true
			return releaseInstallResult{CLIInstalled: true}, 0
		},
		changes: func(_, to string) {
			notes = true
			if to != "1.0.130" {
				t.Fatalf("pin target lost: %q", to)
			}
		}, doctor: func() {}}
	if rc := performUpdate(false, true, false, ops); rc != 0 || !installed || !notes {
		t.Fatalf("pin rc=%d installed=%v notes=%v", rc, installed, notes)
	}
}

func TestUpdateAppVersionUsesReplacementTarget(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("PlistBuddy is macOS-only")
	}
	dir := t.TempDir()
	makeBundle := func(name, body string) string {
		t.Helper()
		app := filepath.Join(dir, name)
		contents := filepath.Join(app, "Contents")
		if err := os.MkdirAll(contents, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return app
	}
	unknown := makeBundle("preferred", "not a plist")
	known := makeBundle("other", `<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleShortVersionString</key><string>v1.0.140</string></dict></plist>`)
	if got := appVersionForUpdate([]string{unknown, known}); got != "unknown" {
		t.Fatalf("used another bundle's version: %q", got)
	}
	if got := appVersionForUpdate([]string{known, unknown}); got != "1.0.140" {
		t.Fatalf("preferred bundle version: %q", got)
	}
	if got := appVersionForUpdate(nil); got != "" {
		t.Fatalf("absent bundle: %q", got)
	}
}

func TestLatestOfficialLinkBeforeCachedIndex(t *testing.T) {
	for _, apiWorks := range []bool{true, false} {
		linkCalls := 0
		got := resolveLatestRelease(func(endpoint string, _ time.Duration) []byte {
			if !strings.Contains(endpoint, "api.github.com") {
				t.Fatal("cached index should not be reached")
			}
			if apiWorks {
				return []byte(`{"tag_name":"v1.2.3"}`)
			}
			return nil // Includes an exhausted unauthenticated API quota.
		}, func() string { linkCalls++; return "v1.2.4" })
		wantTag, wantSource, wantCalls := "v1.2.4", "github-latest", 1
		if apiWorks {
			wantTag, wantSource, wantCalls = "v1.2.3", "github", 0
		}
		if got.Tag != wantTag || got.Source != wantSource || linkCalls != wantCalls {
			t.Fatalf("lookup: %+v calls=%d", got, linkCalls)
		}
	}
}

func TestReleaseRedirectTrustBoundary(t *testing.T) {
	for _, tc := range []struct{ location, want string }{
		{"https://github.com/chenchaoyi/gtmux/releases/tag/v1.2.3", "v1.2.3"},
		{"/chenchaoyi/gtmux/releases/tag/v1.2.4", "v1.2.4"},
		{"https://evil.example/chenchaoyi/gtmux/releases/tag/v1.2.3", ""},
		{"https://github.com.evil.example/chenchaoyi/gtmux/releases/tag/v1.2.3", ""},
		{"http://github.com/chenchaoyi/gtmux/releases/tag/v1.2.3", ""},
		{"https://user@github.com/chenchaoyi/gtmux/releases/tag/v1.2.3", ""},
		{"https://github.com:443/chenchaoyi/gtmux/releases/tag/v1.2.3", ""},
		{"/other/project/releases/tag/v1.2.3", ""},
		{"/chenchaoyi/gtmux/releases/tag/v1.2.3?next=evil", ""},
		{"/chenchaoyi/gtmux/releases/tag/v1.2.3?", ""},
		{"/chenchaoyi/gtmux/releases/tag/v1.2.3#fragment", ""},
		{"/chenchaoyi/gtmux/releases/tag/v1.2.3-rc.1", ""},
		{"/chenchaoyi/gtmux/releases/tag/v1.2.3/extra", ""},
		{"/chenchaoyi/gtmux/releases/tag/v1.2.%33", ""},
		{"/chenchaoyi/gtmux/releases/latest", ""}, {"", ""},
	} {
		t.Run(tc.location, func(t *testing.T) {
			resp := &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{tc.location}}}
			if got := releaseTagFromRedirect(resp); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
			resp.StatusCode = http.StatusOK
			if got := releaseTagFromRedirect(resp); got != "" {
				t.Fatalf("200 accepted: %q", got)
			}
		})
	}
}

func TestInvalidSignedReleaseNeverInstallsEvenWithExplicitPin(t *testing.T) {
	t.Setenv("GTMUX_VERSION", "v1.2.3")
	called := false
	ops := updateOperations{current: "1.2.2", appVersion: func() string { return "" }, latest: func() latestRelease { return latestRelease{Source: "invalid-signature"} }, install: func(bool, string) (releaseInstallResult, int) { called = true; return releaseInstallResult{}, 0 }}
	if rc := performUpdate(false, true, false, ops); rc != 1 || called {
		t.Fatalf("verification did not stop install: rc=%d called=%t", rc, called)
	}
	output := captureStdout(t, func() { performUpdate(true, true, true, ops) })
	if !strings.Contains(output, "official release signature verification failed") || called {
		t.Fatalf("lost failure receipt: %s", output)
	}
}
