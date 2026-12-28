package hq

import (
	"path/filepath"

	"os"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/routing"
)

func TestMER003_HQCruiseGearAndRelaunchRotation(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte(`#!/bin/sh
if [ "$1" = exec ]; then echo '  --effort <LEVEL>'; else echo '  --profile <CONFIG_PROFILE_V2>'; fi
`), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GTMUX_HQ_BRIEF", "off")
	t.Setenv("GTMUX_HQ_AGENT", "")

	// Zero-config HQ launch defaults to cruise gear (primary model + medium effort).
	cmd, prof, preset, err := resolveHQLaunchCommand("codex", "", "", "")
	if err != nil {
		t.Fatalf("resolveHQLaunchCommand failed: %v", err)
	}
	if preset != "cruise" || prof.Agent != "codex" || prof.Effort != "medium" {
		t.Fatalf("unexpected default HQ cruise gear: preset=%q prof=%+v", preset, prof)
	}
	if !strings.Contains(cmd, `--profile gtmux-effort-medium`) || !strings.Contains(cmd, "--approve-for-me") {
		t.Fatalf("HQ launch cmd missing cruise effort or codex options: %q", cmd)
	}

	// Save default cruise gear, then queue a --temporary gear-shift rotation to effort=high.
	now := time.Now()
	origStamp := rotationTargetStamp
	origPaneCmd := rotationPaneCommand
	origLaunch := rotationLaunchAgent
	defer func() {
		rotationTargetStamp = origStamp
		rotationPaneCommand = origPaneCmd
		rotationLaunchAgent = origLaunch
	}()
	const stamp = "100:200:300"
	rotationTargetStamp = func(string) string { return stamp }
	paneFg := "codex"
	rotationPaneCommand = func(string) string { return paneFg }
	var launched []string
	rotationLaunchAgent = func(pane, rawCmd string) error {
		launched = append(launched, pane+"|"+rawCmd)
		paneFg = "codex"
		return nil
	}

	r, ok, held := requestHQRotationForSession("%6", "codex", "old-sess", stamp, RotationOptions{
		Effort:    "high",
		Temporary: true,
		Reason:    "architecture arbitration",
	}, now.Unix())
	if !ok || held != "" {
		t.Fatalf("queue temporary gear-shift failed: ok=%v held=%q", ok, held)
	}
	if r.Mode != rotationModeRelaunch || r.Input != "/exit" || !r.Temporary || r.TargetEffort != "high" {
		t.Fatalf("unexpected queued gear-shift request: %+v", r)
	}

	// Draft in composer MUST hold without sending /exit or relaunching.
	draftPane := &spyPane{screen: box("user is typing")}
	advanceHQRotationWithClock(r, "%6", "codex", "old-sess", draftPane.io(), func(string) (string, time.Time) {
		return "task_complete", now.Add(-10 * time.Second)
	}, func() time.Time { return now })
	if len(draftPane.pasted) != 0 || len(launched) != 0 {
		t.Fatalf("gear-shift typed or launched over user draft: pasted=%v launched=%v", draftPane.pasted, launched)
	}

	// Empty composer sends /exit once.
	cleanPane := &spyPane{screen: box("")}
	advanceHQRotationWithClock(r, "%6", "codex", "old-sess", cleanPane.io(), func(string) (string, time.Time) {
		return "task_complete", now.Add(-10 * time.Second)
	}, func() time.Time { return now })
	if len(cleanPane.pasted) != 1 || cleanPane.pasted[0] != "/exit" || cleanPane.enters != 1 {
		t.Fatalf("expected single /exit paste, got pasted=%v enters=%d", cleanPane.pasted, cleanPane.enters)
	}
	if len(launched) != 0 {
		t.Fatalf("must not relaunch before pane returns to shell: %v", launched)
	}

	// Once pane foreground returns to zsh, serve relaunches ONCE with effort=high.
	paneFg = "zsh"
	saved, exists, err := readRotationRequest()
	if err != nil || !exists {
		t.Fatalf("expected pending rotation file: exists=%v err=%v", exists, err)
	}
	t1 := now.Add(4 * time.Second)
	advanceHQRotationWithClock(saved, "%6", "codex", "old-sess", cleanPane.io(), func(string) (string, time.Time) {
		return "task_complete", now.Add(-10 * time.Second)
	}, func() time.Time { return t1 })
	if len(launched) != 1 || !strings.Contains(launched[0], `--profile gtmux-effort-high`) {
		t.Fatalf("expected single relaunch with effort=high, got %v", launched)
	}

	// Confirm successor via claude-style commit and verify temporary gear state.
	saved, exists, err = readRotationRequest()
	if err != nil || !exists || saved.RelaunchedAt == 0 {
		t.Fatalf("expected RelaunchedAt persisted, got %+v", saved)
	}
	commitHQGearAfterRotation(saved, t1.Unix())
	_ = os.Remove(rotationPendingPath())
	st, ok := readHQGearState()
	if !ok || !st.Temporary || st.Active.Effort != "high" || st.Default.Effort != "medium" {
		t.Fatalf("expected temporary=true active=high default=medium, got %+v", st)
	}

	// Next plain `gtmux hq --rotate` auto-reverts back to default cruise gear (effort=medium).
	rev, ok, held := requestHQRotationForSession("%6", "codex", "new-sess", stamp, RotationOptions{}, t1.Unix())
	if !ok || held != "" {
		t.Fatalf("expected auto-revert queue to succeed, ok=%v held=%q", ok, held)
	}
	if rev.Mode != rotationModeRelaunch || rev.Temporary || rev.TargetEffort != "medium" || !strings.Contains(rev.TargetCmd, `--profile gtmux-effort-medium`) {
		t.Fatalf("expected auto-revert relaunch to cruise medium, got %+v", rev)
	}

	// Flag guard: --temporary without --rotate returns exit 2.
	if rc := CmdHQ([]string{"--temporary"}); rc != 2 {
		t.Fatalf("CmdHQ(--temporary) rc=%d, want 2", rc)
	}
	// Invalid effort on non-effort agent refuses cleanly.
	if _, ok, held := requestHQRotationForSession("%6", "kimi", "s1", stamp, RotationOptions{Effort: "high"}, t1.Unix()); ok || !strings.Contains(held, "does not support CLI --effort") {
		t.Fatalf("expected kimi effort refusal, ok=%v held=%q", ok, held)
	}
	_ = routing.Profile{}
}
