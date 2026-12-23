package hq

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agentclient"
	"github.com/chenchaoyi/gtmux/internal/codexterminal"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/dsh"
	"github.com/chenchaoyi/gtmux/internal/hqinput"
	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

func TestHQAD002AgyAndDSHSelfRotationAndUnsupportedKnockSuppression(t *testing.T) {
	// 1. rotateInput covers codex, dsh, claude, and agy; unknown agents stay empty.
	for agent, want := range map[string]string{
		"codex":  "/new",
		"dsh":    "/new",
		"claude": "/clear",
		"agy":    "/clear",
		"gemini": "",
	} {
		if got := rotateInput(agent); got != want {
			t.Fatalf("rotateInput(%q) = %q, want %q", agent, got, want)
		}
	}

	// 2. Unsupported agent (gemini) updates rotateState without emitting a futile self-rotate knock.
	t.Run("unsupported agent suppresses self-rotate knock", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		now := int64(1_800_000_000)
		// 20 hours old -> breaches default 12h age threshold.
		selfRotateSensorForAgent("%9", "gemini", "gem-sess-1", 0.2, now-20*3600, now)
		if hqnudge.Pending() {
			t.Fatal("unsupported agent must not enqueue a futile self-rotate wake")
		}
		st := readRotateState()
		if st.Session != "gem-sess-1" || st.Agent != "gemini" || st.CheckedAt != now {
			t.Fatalf("rotate state not updated for unsupported agent: %+v", st)
		}
	})

	// 3. Antigravity (/clear) submits handoff brief once after settle and confirms on new session ID.
	t.Run("agy rotation sends /clear then handoff brief and confirms on new session ID", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		t.Setenv("GTMUX_HQ_BRIEF", "")
		origStamp := rotationTargetStamp
		t.Cleanup(func() { rotationTargetStamp = origStamp })
		rotationTargetStamp = func(string) string { return "100:200:300" }

		if err := state.Touch(state.FinishedPath("%18")); err != nil {
			t.Fatal(err)
		}
		now := time.Unix(1_800_000_100, 0)
		req := rotationRequest{
			Pane: "%18", Agent: "agy", Retiring: "agy-old", Input: "/clear",
			CreatedAt: now.Unix(), TargetStamp: "100:200:300",
		}
		if err := writeRotationFile(req, true); err != nil {
			t.Fatal(err)
		}
		var pasted []string
		var draft string
		enters := 0
		io := dispatch.IO{
			Capture:      func() string { return "❯ " + draft },
			CaptureColor: func() string { return "❯ " + draft },
			Paste:        func(s string) error { draft = s; pasted = append(pasted, s); return nil },
			Enter:        func() error { enters++; draft = ""; return nil },
			Sleep:        func() {},
		}
		// Tick 1: sends /clear + Enter.
		advanceHQRotationWithClock(req, "%18", "agy", "agy-old", io, nil, func() time.Time { return now })
		if len(pasted) != 1 || pasted[0] != "/clear" || enters != 1 {
			t.Fatalf("tick 1 pasted=%v enters=%d, want [/clear] / 1", pasted, enters)
		}
		// Tick 2 (+4s): still old session ID -> sends startup handoff briefing once.
		afterSettle := now.Add(4 * time.Second)
		saved, exists, err := readRotationRequest()
		if err != nil || !exists {
			t.Fatalf("readRotationRequest after /clear: exists=%v err=%v", exists, err)
		}
		advanceHQRotationWithClock(saved, "%18", "agy", "agy-old", io, nil, func() time.Time { return afterSettle })
		if len(pasted) != 2 || !strings.Contains(pasted[1], "gtmux") || enters != 2 {
			t.Fatalf("tick 2 did not submit handoff brief: pasted=%v enters=%d", pasted, enters)
		}
		// Tick 3 (+5s): still old session ID -> must NOT submit a second briefing.
		saved, _, _ = readRotationRequest()
		advanceHQRotationWithClock(saved, "%18", "agy", "agy-old", io, nil, func() time.Time { return afterSettle.Add(time.Second) })
		if len(pasted) != 2 {
			t.Fatalf("tick 3 re-submitted briefing: pasted=%v", pasted)
		}
		// Tick 4 (+6s): new conversationId appears -> confirms rotation and removes pending file.
		saved, _, _ = readRotationRequest()
		advanceHQRotationWithClock(saved, "%18", "agy", "agy-new", io, nil, func() time.Time { return afterSettle.Add(2 * time.Second) })
		if _, err := os.Stat(rotationPendingPath()); !os.IsNotExist(err) {
			t.Fatalf("pending rotation file still exists after agy confirmation: err=%v", err)
		}
	})

	// 4. DeepSeek Harness (/new) sends raw /new, queues bound RotationBrief on switch, and confirms on first turn.
	t.Run("dsh rotation sends /new, emits bound RotationBrief, and confirms on successor lifecycle", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("DSH_HOME", home+"/.dsh")
		t.Setenv("GTMUX_HQ_BRIEF", "")
		origStamp := rotationTargetStamp
		origBoot := rotationBootstrap
		origAttach := rotationDSHAttachment
		origLife := rotationDSHLifecycle
		origReady := rotationDSHSessionReady
		t.Cleanup(func() {
			rotationTargetStamp = origStamp
			rotationBootstrap = origBoot
			rotationDSHAttachment = origAttach
			rotationDSHLifecycle = origLife
			rotationDSHSessionReady = origReady
		})
		rotationTargetStamp = func(string) string { return "100:200:300" }
		rotationDSHSessionReady = func(string, int64) bool { return false }

		now := time.Unix(1_800_000_200, 0)
		dshHome := dsh.HomeID()
		curAttach := agentclient.Attachment{
			Version: agentclient.ProtocolVersion, Agent: "dsh", Client: "dst",
			Pane: "%20", PID: 4242, Instance: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			HomeID: dshHome, SessionID: "dsh-old", InputReady: true, NativeSession: true,
		}
		curLifecycle := agentclient.Lifecycle{
			Version: agentclient.ProtocolVersion, Attachment: curAttach,
			Event: "Stop", ObservedAt: now.UnixMilli(), Since: now.UnixMilli(),
		}
		rotationDSHAttachment = func(string) (agentclient.Attachment, bool) { return curAttach, true }
		rotationDSHLifecycle = func(agentclient.Attachment, time.Time) (agentclient.Lifecycle, bool) { return curLifecycle, true }

		var gotBrief *hqinput.RotationBrief
		rotationBootstrap = func(b hqinput.RotationBrief) {
			cp := b
			gotBrief = &cp
		}

		req := rotationRequest{
			Pane: "%20", Agent: "dsh", Retiring: "dsh-old", Input: "/new",
			CreatedAt: now.Unix(), TargetStamp: "100:200:300",
		}
		if err := writeRotationFile(req, true); err != nil {
			t.Fatal(err)
		}
		var pasted []string
		var draft string
		io := dispatch.IO{
			Capture:      func() string { return "❯ " + draft },
			CaptureColor: func() string { return "❯ " + draft },
			Paste:        func(s string) error { draft = s; pasted = append(pasted, s); return nil },
			Enter:        func() error { draft = ""; return nil },
			Sleep:        func() {},
		}
		// Tick 1: sends /new.
		advanceHQRotationWithClock(req, "%20", "dsh", "dsh-old", io, nil, func() time.Time { return now })
		if len(pasted) != 1 || pasted[0] != "/new" {
			t.Fatalf("dsh tick 1 pasted=%v, want [/new]", pasted)
		}
		// Tick 2 (+2s): dst switches to dsh-new -> emits bound RotationBrief.
		curAttach.SessionID = "dsh-new"
		curLifecycle = agentclient.Lifecycle{}
		t2 := now.Add(2 * time.Second)
		saved, _, _ := readRotationRequest()
		advanceHQRotationWithClock(saved, "%20", "dsh", "dsh-new", io, nil, func() time.Time { return t2 })
		if gotBrief == nil || !gotBrief.Valid() || gotBrief.Agent != "dsh" || gotBrief.Session != "dsh-new" || gotBrief.Home != dshHome {
			t.Fatalf("expected valid dsh RotationBrief, got %+v", gotBrief)
		}
		if !hqinput.MatchesRotationBrief(*gotBrief) {
			t.Fatalf("MatchesRotationBrief returned false for dsh brief %+v", *gotBrief)
		}
		// Tick 3 (+5s): successor records UserPromptSubmit -> confirms rotation.
		t3 := now.Add(5 * time.Second)
		curLifecycle = agentclient.Lifecycle{
			Version: agentclient.ProtocolVersion, Attachment: curAttach,
			Event: "UserPromptSubmit", ObservedAt: t3.UnixMilli(), Since: t3.UnixMilli(),
		}
		saved, _, _ = readRotationRequest()
		advanceHQRotationWithClock(saved, "%20", "dsh", "dsh-new", io, nil, func() time.Time { return t3 })
		if _, err := os.Stat(rotationPendingPath()); !os.IsNotExist(err) {
			t.Fatalf("pending rotation file still exists after dsh confirmation: err=%v", err)
		}
	})

	// 5. Playbook v74 mentions both agy and dsh.
	if hqPlaybookVersion < 74 {
		t.Fatalf("hqPlaybookVersion = %d, want >= 74", hqPlaybookVersion)
	}
	if got := transcript.AgentForSession(""); got != "" {
		t.Fatalf("AgentForSession(empty) = %q", got)
	}
}

func TestAHR002_AgyHQSessionEvidenceRejectsMissingProofAndAcceptsVerifiedWitness(t *testing.T) {
	if os.Getenv("GTMUX_TEST_HQ_AGY_EVIDENCE") == "client" {
		_, _ = os.Stdin.Read(make([]byte, 1))
		return
	}
	if tmux.Bin == "" {
		t.Skip("tmux unavailable")
	}
	dir, err := os.MkdirTemp("/tmp", "gtmux-hq-agy-rot-")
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
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	agyBin := dir + "/agy"
	if err := os.Link(exe, agyBin); err != nil {
		t.Fatal(err)
	}
	pane, err := tmux.Run("-f", "/dev/null", "new-session", "-d", "-P", "-F", "#{pane_id}",
		"-s", "hq-agy-rot", "-c", state.HQHome(), "/bin/bash", "--noprofile", "--norc", "-i")
	if err != nil || pane == "" {
		t.Fatalf("start tmux shell: pane=%q err=%v", pane, err)
	}
	t.Cleanup(func() { _ = tmux.OK("kill-server") })

	deadline := time.Now().Add(8 * time.Second)
	for tmux.Display(pane, "#{pane_current_command}") != "bash" {
		if !time.Now().Before(deadline) {
			t.Fatal("shell did not become ready")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := tmux.SendText(pane, "GTMUX_TEST_HQ_AGY_EVIDENCE=client "+agyBin+" -test.run '^TestAHR002_AgyHQSessionEvidenceRejectsMissingProofAndAcceptsVerifiedWitness$'", true); err != nil {
		t.Fatal(err)
	}
	var client codexterminal.Client
	var ok bool
	deadline = time.Now().Add(8 * time.Second)
	for {
		client, ok = codexterminal.ForegroundAgy(pane, 0)
		if ok {
			break
		}
		if !time.Now().Before(deadline) {
			t.Fatal("foreground agy did not appear")
		}
		time.Sleep(50 * time.Millisecond)
	}

	loc := strings.TrimSpace(tmux.Display(pane, "#{session_name}:#{window_index}.#{pane_index}"))
	gen := tmux.PaneGeneration(pane)
	now := time.Now()
	rot := rotationRequest{
		Pane: pane, Agent: "agy", Retiring: "agy-old", Input: "/clear",
		CreatedAt: now.Add(-5 * time.Second).Unix(), SentAt: now.Add(-4 * time.Second).Unix(),
		SubmittedAtNS: now.Add(-4 * time.Second).UnixNano(), TargetStamp: gen,
	}

	// Without HQObservation, hqSessionEvidence fails closed with legacy-pane-proof-unavailable.
	if err := resume.SaveObserved(loc, resume.Record{
		Agent: "agy", SessionID: "agy-new", Cwd: state.HQHome(), UpdatedAt: now.Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	if agent, sid, reason := hqSessionEvidence(pane, &rot); sid != "" || reason != "legacy-pane-proof-unavailable" {
		t.Fatalf("unwitnessed agy successor accepted: agent=%q sid=%q reason=%q", agent, sid, reason)
	}

	// With verified ForegroundAgy HQObservation, hqSessionEvidence confirms agy-new cleanly.
	if err := resume.SaveObserved(loc, resume.Record{
		HQObservation: resume.HQObservation{
			Generation: gen, ObservedAtNS: now.Add(-2 * time.Second).UnixNano(),
			ClientPID: client.PID, ClientBirth: client.Start, ClientTTY: client.TTY,
		},
		Agent: "agy", SessionID: "agy-new", Cwd: state.HQHome(), UpdatedAt: now.Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	if agent, sid, reason := hqSessionEvidence(pane, &rot); agent != "agy" || sid != "agy-new" || reason != "" {
		t.Fatalf("verified agy successor rejected: agent=%q sid=%q reason=%q", agent, sid, reason)
	}
}
