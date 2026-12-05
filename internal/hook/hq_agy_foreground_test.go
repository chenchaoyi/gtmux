package hook

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/codexterminal"
	"github.com/chenchaoyi/gtmux/internal/launchhost"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

const agyForegroundFixture = "GTMUX_TEST_HQ_AGY_FOREGROUND"

func TestAHR002_HQAgyDetachedHookWitnessesForegroundClient(t *testing.T) {
	switch os.Getenv(agyForegroundFixture) {
	case "hook":
		oldStart := startHookWorker
		defer func() { startHookWorker = oldStart }()
		startHookWorker = func(args []string, payload []byte, origin launchhost.Evidence, process launchhost.AgentProcess) bool {
			exe, err := os.Executable()
			if err != nil {
				return false
			}
			return spawnDetached(exe,
				[]string{"-test.run", "^TestAHR002_HQAgyDetachedHookWitnessesForegroundClient$"},
				payload,
				launchHostEnv+"="+launchhost.Encode(origin),
				agentProcessEnv+"="+launchhost.EncodeAgent(process),
				agyForegroundFixture+"=worker",
			)
		}
		payload, err := json.Marshal(map[string]string{
			"hook_event_name": "SessionStart",
			"conversationId":  "agy-hq-successor-fixture",
			"cwd":             state.HQHome(),
		})
		if err != nil {
			t.Fatal(err)
		}
		Run(strings.NewReader(string(payload)), []string{"--agent", "agy", "SessionStart"})
		return
	case "worker":
		Run(os.Stdin, []string{"--detached", "--agent", "agy", "SessionStart"})
		return
	case "client":
		input := bufio.NewReader(os.Stdin)
		fmt.Println("fixture-agy-ready")
		if _, err := input.ReadString('\n'); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(os.Args[0], "-test.run", "^TestAHR002_HQAgyDetachedHookWitnessesForegroundClient$")
		cmd.Env = append(os.Environ(), agyForegroundFixture+"=hook")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fixture agy hook: %v\n%s", err, out)
		}
		fmt.Println("fixture-agy-hook-returned")
		_, _ = input.ReadString('\n')
		return
	case "replacement":
		fmt.Println("fixture-agy-ready")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		return
	}

	if tmux.Bin == "" {
		t.Skip("tmux unavailable")
	}
	dir, err := os.MkdirTemp("/tmp", "gtmux-hq-agy-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("HOME", dir)
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")
	t.Setenv("TMUX_TMPDIR", dir)
	t.Setenv("SHELL", "/bin/bash")
	t.Setenv("BASH_ENV", "")
	if err := os.MkdirAll(state.HQHome(), 0o700); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	clientPath := filepath.Join(dir, "agy")
	if err := os.Link(executable, clientPath); err != nil {
		t.Fatal(err)
	}
	pane, err := tmux.Run("-f", "/dev/null", "new-session", "-d", "-P", "-F", "#{pane_id}",
		"-s", "hq-agy-proof", "-c", state.HQHome(), "/bin/bash", "--noprofile", "--norc", "-i")
	if err != nil || pane == "" {
		t.Fatalf("start private tmux shell: pane %q, %v", pane, err)
	}
	t.Cleanup(func() { _ = tmux.OK("kill-server") })
	root := tmux.Display(pane, "#{pane_pid}")
	generation := tmux.PaneGeneration(pane)
	loc := tmux.Display(pane, "#{session_name}:#{window_index}.#{pane_index}")

	wait := func(description string, condition func() bool) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for !condition() {
			if !time.Now().Before(deadline) {
				t.Fatalf("waiting for %s\n%s", description, tmux.CapturePane(pane))
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	launch := func(role string) {
		t.Helper()
		command := agyForegroundFixture + "=" + role + " " + clientPath +
			" -test.run '^TestAHR002_HQAgyDetachedHookWitnessesForegroundClient$'"
		if err := tmux.SendText(pane, command, true); err != nil {
			t.Fatal(err)
		}
	}

	wait("interactive shell", func() bool { return tmux.Display(pane, "#{pane_current_command}") == "bash" })
	launch("client")
	wait("fixture agy client to own the foreground", func() bool {
		return tmux.Display(pane, "#{pane_current_command}") == "agy" &&
			strings.Contains(tmux.CapturePane(pane), "fixture-agy-ready")
	})
	submittedAtNS := time.Now().UnixNano()
	time.Sleep(5 * time.Millisecond)
	if err := tmux.SendText(pane, "fixture-reset", true); err != nil {
		t.Fatal(err)
	}
	wait("detached agy worker to persist successor resume record", func() bool {
		rec, ok := resume.Load(loc)
		return ok && rec.SessionID == "agy-hq-successor-fixture"
	})

	rec, ok := resume.Load(loc)
	if !ok || rec.Agent != "agy" {
		t.Fatalf("hook did not save agy successor: %+v", rec)
	}
	w := rec.HQObservation
	tty := strings.TrimPrefix(tmux.Display(pane, "#{pane_tty}"), "/dev/")
	if generation == "" || w.Generation != generation || w.ClientPID <= 1 || root == fmt.Sprint(w.ClientPID) ||
		w.ClientBirth == "" || w.ClientTTY == "" || w.ClientTTY != tty || w.ObservedAtNS <= submittedAtNS {
		t.Fatalf("detached hook did not witness foreground agy child: root=%s submitted=%d witness=%+v", root, submittedAtNS, w)
	}
	if !resume.MatchesLegacyHQClient(pane, rec) {
		t.Fatal("live foreground agy child did not confirm its saved hook witness")
	}
	if _, ok := codexterminal.ForegroundAgy(pane, os.Getpid()); ok {
		t.Fatal("an unrelated process qualified as the foreground agy client's hook")
	}

	// Unrelated caller attempting to forge a successor session outside agy ancestry must leave HQObservation empty.
	oldStart, oldOut := startHookWorker, agyHookStdout
	startHookWorker = func([]string, []byte, launchhost.Evidence, launchhost.AgentProcess) bool { return false }
	agyHookStdout = io.Discard
	t.Setenv("TMUX_PANE", pane)
	forgedPayload, _ := json.Marshal(map[string]string{
		"hook_event_name": "SessionStart",
		"conversationId":  "agy-forged-session",
		"cwd":             state.HQHome(),
	})
	Run(strings.NewReader(string(forgedPayload)), []string{"--agent", "agy", "SessionStart"})
	startHookWorker, agyHookStdout = oldStart, oldOut
	t.Setenv("TMUX_PANE", "")
	if forged, ok := resume.Load(loc); ok && forged.SessionID == "agy-forged-session" && forged.HQObservation.ObservedAtNS != 0 {
		t.Fatalf("unrelated caller forged an HQObservation witness: %+v", forged)
	}

	if !tmux.OK("send-keys", "-t", pane, "C-z") {
		t.Fatal("could not suspend private foreground agy job")
	}
	wait("shell to regain foreground while original agy still exists", func() bool {
		return tmux.Display(pane, "#{pane_current_command}") == "bash" &&
			strings.Contains(tmux.CapturePane(pane), "Stopped")
	})
	if resume.MatchesLegacyHQClient(pane, rec) {
		t.Fatal("stopped agy client still confirms")
	}
	launch("replacement")
	wait("replacement agy child to take the same pane", func() bool {
		client, ok := codexterminal.ForegroundAgy(pane, 0)
		return ok && client.PID != w.ClientPID
	})
	if tmux.PaneGeneration(pane) != generation || resume.MatchesLegacyHQClient(pane, rec) {
		t.Fatal("same-generation replacement accepted the old agy client witness")
	}
}
