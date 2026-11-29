package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/userservice"
)

// STM-003: doctor --fix outside tmux routes directly to purpose migration without
// requiring an OS reboot, refreshes owned DSH bridges automatically, quits and
// relaunches Gtmux.app after confirmation, and coordinates active server-mode.
func TestSTM003_ZeroRebootPurposeMigrationAndMenuBarServerModeOrchestration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))
	t.Setenv("TMUX", "")
	origLang := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(origLang) })

	// Create a valid Gtmux.app bundle (GtmuxStorageLayout = 4) in ~/Applications.
	appBundle := filepath.Join(home, "Applications", "Gtmux.app")
	if err := os.MkdirAll(filepath.Join(appBundle, "Contents"), 0755); err != nil {
		t.Fatal(err)
	}
	plistBody := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>com.gtmux.menubar</string>
<key>CFBundleShortVersionString</key><string>1.0.212</string>
<key>GtmuxStorageLayout</key><integer>4</integer>
</dict></plist>`
	if err := os.WriteFile(filepath.Join(appBundle, "Contents", "Info.plist"), []byte(plistBody), 0644); err != nil {
		t.Fatal(err)
	}

	// Install an owned DSH bridge and make bridge.mjs stale (owned marker, older body)
	// so refreshOwnedDSHIfNeeded() must auto-refresh it during doctorPurposeFix.
	inst := agentInstallers["dsh"]
	if err := updateDSHPlugin(inst, "/opt/gtmux", true); err != nil {
		t.Fatal(err)
	}
	bridgePath := filepath.Join(filepath.Dir(inst.configPath()), "terminal-dst", "bridge.mjs")
	if err := os.WriteFile(bridgePath, []byte(dshTerminalMarker+" older owned revision\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// Seed workflow-grouped storage with real data so purpose migration is eligible.
	if err := state.WritePrivateFile(filepath.Join(state.Dir(), "events.jsonl"), []byte("line-1\n")); err != nil {
		t.Fatal(err)
	}
	stopped := func() error { return nil }
	if err := state.ChangeStorageLayout(true, stopped); err != nil {
		t.Fatal(err)
	}
	if err := state.ChangeWorkflowLayout(true, stopped); err != nil {
		t.Fatal(err)
	}

	// Verify purposeAdvice no longer tells the user to reboot the computer in EN or ZH.
	stBefore, err := state.ReadStorageLayout()
	if err != nil {
		t.Fatal(err)
	}
	// Once DSH is refreshed, advice gives the zero-reboot instructions.
	if status, err := refreshDSHBridge(inst); err != nil || status != "updated" {
		t.Fatalf("refreshDSHBridge = %q, %v", status, err)
	}
	// Make it stale again so doctorPurposeFix itself proves auto-refresh!
	if err := os.WriteFile(bridgePath, []byte(dshTerminalMarker+" older owned revision\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// Stub ps + launchctl + lsof so checkStorageProcesses sees GtmuxBar running BEFORE
	// quit, and sees it gone AFTER purposeQuitMenuBar runs.
	bin := t.TempDir()
	menuMarker := filepath.Join(bin, "menubar-running")
	if err := os.WriteFile(menuMarker, []byte("1"), 0600); err != nil {
		t.Fatal(err)
	}
	psScript := fmt.Sprintf("#!/bin/sh\nif [ -f %q ]; then printf '%%s\\n' '%d 4242 /Applications/Gtmux.app/Contents/MacOS/GtmuxBar'; fi\n", menuMarker, os.Getuid())
	launchctlScript := "#!/bin/sh\ncase \"$1\" in\nprint) printf 'Could not find service \"%s\" in domain fixture\\n' \"${2##*/}\" >&2; exit 113 ;;\n*) exit 0 ;;\nesac\n"
	systemctlScript := "#!/bin/sh\ncase \"$2\" in\nshow) printf 'LoadState=not-found\\nActiveState=inactive\\nSubState=dead\\nUnitFileState=\\nJob=0\\n' ;;\n*) exit 0 ;;\nesac\n"
	lsofScript := "#!/bin/sh\nexit 1\n"
	for name, body := range map[string]string{"ps": psScript, "launchctl": launchctlScript, "systemctl": systemctlScript, "lsof": lsofScript} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)

	// Verify zero-reboot copy in purposeAdvice after refreshing DSH in a quick check:
	i18n.SetLang("zh")
	if err := os.WriteFile(bridgePath, []byte(dshTerminalPluginTemplate), 0600); err != nil {
		t.Fatal(err)
	}
	zhAdvice, err := purposeAdvice(stBefore)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(zhAdvice, "重启后") || !strings.Contains(zhAdvice, "无需重启") {
		t.Fatalf("unexpected zh purposeAdvice: %q", zhAdvice)
	}
	i18n.SetLang("en")
	enAdvice, err := purposeAdvice(stBefore)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(enAdvice), "after reboot") || !strings.Contains(enAdvice, "no reboot needed") {
		t.Fatalf("unexpected en purposeAdvice: %q", enAdvice)
	}
	// Restore stale DSH bridge before running doctorPurposeFix to test auto-refresh.
	if err := os.WriteFile(bridgePath, []byte(dshTerminalMarker+" older owned revision\n"), 0600); err != nil {
		t.Fatal(err)
	}

	var eventsOrder []string
	origConfirm, origReenable := purposeConfirmChange, purposeConfirmReenable
	origPIDs, origQuit, origRelaunch := purposeMenuBarPIDs, purposeQuitMenuBar, purposeRelaunchMenuBar
	origInspectSM, origDisableSM, origEnableSM := purposeInspectServerMode, purposeDisableServerMode, purposeEnableServerMode
	t.Cleanup(func() {
		purposeConfirmChange, purposeConfirmReenable = origConfirm, origReenable
		purposeMenuBarPIDs, purposeQuitMenuBar, purposeRelaunchMenuBar = origPIDs, origQuit, origRelaunch
		purposeInspectServerMode, purposeDisableServerMode, purposeEnableServerMode = origInspectSM, origDisableSM, origEnableSM
	})

	purposeConfirmChange = func(prompt string) bool {
		if strings.Contains(strings.ToLower(prompt), "after reboot") {
			t.Fatalf("prompt still mentions reboot: %q", prompt)
		}
		eventsOrder = append(eventsOrder, "confirm-migration")
		return true
	}
	purposeInspectServerMode = func() purposeServerModeState {
		return purposeServerModeState{wasActive: true, standDown: true}
	}
	purposeDisableServerMode = func() error {
		eventsOrder = append(eventsOrder, "disable-server-mode")
		return nil
	}
	purposeQuitMenuBar = func() error {
		eventsOrder = append(eventsOrder, "quit-menubar")
		_ = os.Remove(menuMarker)
		return nil
	}
	purposeRelaunchMenuBar = func(p string) {
		eventsOrder = append(eventsOrder, "relaunch-menubar:"+filepath.Base(p))
	}
	purposeConfirmReenable = func(string) bool {
		eventsOrder = append(eventsOrder, "confirm-reenable-awake")
		return true
	}
	purposeEnableServerMode = func() error {
		eventsOrder = append(eventsOrder, "enable-server-mode")
		return nil
	}

	mgr := userservice.StorageLaunchd{Home: home, Executable: "/opt/gtmux", Labels: []string{serveAgentLabel}}
	rc := 0
	_ = captureStdout(t, func() {
		rc = doctorPurposeFix(stBefore, mgr)
	})
	if rc != 0 {
		t.Fatalf("doctorPurposeFix returned %d, want 0", rc)
	}

	afterBridge, err := os.ReadFile(bridgePath)
	if err != nil || string(afterBridge) != dshTerminalPluginTemplate {
		t.Fatal("doctorPurposeFix did not auto-refresh stale owned DSH bridge")
	}
	stAfter, err := state.ReadStorageLayout()
	if err != nil || stAfter.Mode != "purpose" || stAfter.Workflow != "categories-active" {
		t.Fatalf("unexpected post-migration layout: %+v (%v)", stAfter, err)
	}

	wantOrder := strings.Join([]string{
		"confirm-migration",
		"disable-server-mode",
		"quit-menubar",
		"relaunch-menubar:Gtmux.app",
		"confirm-reenable-awake",
		"enable-server-mode",
	}, " -> ")
	if got := strings.Join(eventsOrder, " -> "); got != wantOrder {
		t.Fatalf("lifecycle order = %q, want %q", got, wantOrder)
	}
}
