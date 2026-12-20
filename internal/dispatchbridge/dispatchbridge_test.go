package dispatchbridge

import (
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/resume"
)

func TestHookEquipped(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, ok := range []string{"claude", "claude --model opus", "codex", "/usr/bin/gemini"} {
		if !hookEquipped(ok) {
			t.Errorf("%q should be hook-equipped", ok)
		}
	}
	for _, no := range []string{"aider", "vim", "", "some-random-agent"} {
		if hookEquipped(no) {
			t.Errorf("%q should NOT be hook-equipped", no)
		}
	}
}

func TestEventsForPane_MapsAndFilters(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := time.Now().Unix()

	events.Append(events.Record{Ts: now, Event: "UserPromptSubmit", Pane: "%1", Summary: "do the thing"})
	events.Append(events.Record{Ts: now, Event: "Stop", Pane: "%1", Summary: "done"})
	events.Append(events.Record{Ts: now, Event: "PreCompact", Pane: "%1"})
	events.Append(events.Record{Ts: now, Event: "UserPromptSubmit", Pane: "%2", Summary: "other pane"})
	events.Append(events.Record{Ts: now - 100, Event: "UserPromptSubmit", Pane: "%1", Summary: "too old"})

	got := eventsForPane("%1", now)
	// Expect the 3 recent %1 events (submit/stop/compact), not %2's, not the old one.
	kinds := map[string]string{}
	for _, e := range got {
		kinds[e.Kind] = e.Head
	}
	if kinds[dispatch.EvSubmit] != "do the thing" {
		t.Fatalf("submit head = %q (all: %+v)", kinds[dispatch.EvSubmit], got)
	}
	if _, ok := kinds[dispatch.EvStop]; !ok {
		t.Fatalf("stop event missing: %+v", got)
	}
	if _, ok := kinds[dispatch.EvCompact]; !ok {
		t.Fatalf("compact event missing: %+v", got)
	}
	for _, e := range got {
		if e.Head == "other pane" || e.Head == "too old" {
			t.Fatalf("leaked an event that should be filtered: %+v", e)
		}
	}
}

func TestEventsForPaneSession_RejectsOwnerlessCodexReceipts(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := time.Now().Unix()
	for _, r := range []events.Record{
		{Ts: now, Event: "UserPromptSubmit", Pane: "%37", AgentSession: "", Summary: "ownerless"},
		{Ts: now, Event: "UserPromptSubmit", Pane: "%37", AgentSession: "other", Summary: "other session"},
		{Ts: now, Event: "UserPromptSubmit", Pane: "%37", AgentSession: "target", Summary: "target session"},
	} {
		events.Append(r)
	}
	got := eventsForPaneSession("%37", now, "target")
	if len(got) != 1 || got[0].Head != "target session" {
		t.Fatalf("only the bound conversation may confirm a Codex delivery: %+v", got)
	}
}

// readyGate is the settle state machine WaitAgentReady drives: it must not report
// ready until the agent has launched AND two consecutive identical ready captures
// arrive (guarding against a paste into a still-repainting boot screen).
func TestReadyGate(t *testing.T) {
	const ready = "prior output\n\n❯ "
	const banner = "Connecting to MCP servers…\n❯ "

	// A capture sequence fed one per step. cmd stays a shell until `launchAt`.
	type sample struct {
		cmd string
		cap string
	}
	steps := []sample{
		{"bash", banner},   // still a shell → not launched, capture ignored
		{"claude", banner}, // launched, but a boot banner → not ready
		{"claude", ready},  // ready once, but prev != cur → not yet settled
		{"claude", ready},  // ready AND identical to prev → settled
	}
	g := readyGate{agent: "claude"}
	got := -1
	for i, s := range steps {
		if g.step(s.cmd, func() string { return s.cap }) {
			got = i
			break
		}
	}
	if got != 3 {
		t.Fatalf("ready at step %d, want 3 (two identical ready captures)", got)
	}

	// A capture that keeps CHANGING never settles, even while each frame is "ready".
	g2 := readyGate{agent: "claude"}
	for i := 0; i < 5; i++ {
		frame := ready + "\n" + string(rune('a'+i)) // different every step
		if g2.step("claude", func() string { return frame }) {
			t.Fatalf("a changing capture settled at step %d — it must not", i)
		}
	}

	// Not launched → never ready, and the capture func is never called.
	g3 := readyGate{agent: "claude"}
	if g3.step("bash", func() string { t.Fatal("capture called before launch"); return "" }) {
		t.Fatal("a bare shell must not be ready")
	}
}

func TestReadyGateCodexWaitsForItsOwnComposer(t *testing.T) {
	oldClaude := "Claude Code\nprevious reply\n❯ "
	newCodex := "OpenAI Codex\n› Ask Codex to do anything\n\n  GPT-6-Sol high"
	g := readyGate{agent: "codex"}
	for i := 0; i < 3; i++ {
		if g.step("codex", func() string { return oldClaude }) {
			t.Fatalf("old Claude screen opened Codex gate on sample %d", i)
		}
	}
	if g.step("codex", func() string { return newCodex }) {
		t.Fatal("Codex's first painted frame has not settled")
	}
	if !g.step("codex", func() string { return newCodex }) {
		t.Fatal("Codex's settled composer should open the gate")
	}
}

// The driver's session-start signal SHORT-CIRCUITS the settle wait: a boot whose
// screen keeps churning (MCP noise — every frame different) normally never
// settles, but once the event proves the session is up, the FIRST input-ready
// capture is enough. The gate/banner checks still apply to that capture.
func TestReadyGate_SessionStartShortCircuits(t *testing.T) {
	const ready = "prior output\n\n❯ "
	const banner = "Connecting to MCP servers…\n❯ "

	// Event fired, but a banner still on screen → NOT ready (the one-capture
	// check keeps its gate/banner teeth).
	g := readyGate{agent: "claude", sessionUp: func() bool { return true }}
	if g.step("claude", func() string { return banner }) {
		t.Fatal("a boot banner must hold the gate even with the session-start event")
	}
	// First ready capture → ready, no second identical frame needed.
	if !g.step("claude", func() string { return ready + "\nchurn-1" }) {
		t.Fatal("session-start + one ready capture must be READY")
	}

	// Regression (the slow-boot timeout): churning ready frames + NO event →
	// never settles, exactly the pre-driver behavior.
	g2 := readyGate{agent: "claude", sessionUp: func() bool { return false }}
	for i := 0; i < 5; i++ {
		frame := ready + "\nchurn-" + string(rune('a'+i))
		if g2.step("claude", func() string { return frame }) {
			t.Fatalf("no event: a changing capture must not settle (step %d)", i)
		}
	}

	// …and WITH the event the same churn is ready on its first ready frame.
	g3 := readyGate{agent: "claude", sessionUp: func() bool { return true }}
	if !g3.step("claude", func() string { return ready + "\nchurn-x" }) {
		t.Fatal("the same churn with the event must be ready at once")
	}
}

// I2: the signal's absence changes nothing — a nil sessionUp gate behaves
// byte-identically to the pre-driver gate (two identical ready captures), and a
// missing event never fails the spawn (the gate simply keeps polling).
func TestReadyGate_NoEvent_TwoFrameUnchanged(t *testing.T) {
	const ready = "prior output\n\n❯ "
	g := readyGate{agent: "claude"} // nil sessionUp
	if g.step("claude", func() string { return ready }) {
		t.Fatal("first ready capture alone must not settle without the event")
	}
	if !g.step("claude", func() string { return ready }) {
		t.Fatal("two identical ready captures must settle, event or not")
	}
}

// The signal is consulted only on a ready-but-unsettled frame — a banner frame
// (composer not ready) never pays the event-file scan.
func TestReadyGate_NoPollWhileNotComposerReady(t *testing.T) {
	const banner = "Connecting to MCP servers…\n❯ "
	polls := 0
	g := readyGate{agent: "claude", sessionUp: func() bool { polls++; return true }}
	_ = g.step("claude", func() string { return banner })
	_ = g.step("claude", func() string { return banner })
	if polls != 0 {
		t.Fatalf("a not-ready frame must not poll the signal; polled %d times", polls)
	}
}

// A ready-gate failure has to be able to say WHICH line said no. The old report named
// nothing ("agent composer not ready within the ready timeout") and buried itself under
// 200 lines of capture, which is how a pane held by a PERMANENT banner was read as "the
// agent is slow" for months, and how a `✗ NOT delivered` line printed on stderr with
// exit 1 was reported as "spawn didn't error".
func TestReadyBlockerOf(t *testing.T) {
	cases := []struct {
		name    string
		capture string
		want    string
	}{
		{"boot banner", "Connecting to MCP servers…\n❯ ", "Connecting to MCP servers…"},
		{"trust gate", "Do you trust the files in this folder?\n❯ 1. Yes\n  2. No\n", "startup gate"},
		{"no composer", "\n\n\n", "no composer prompt row"},
		// A frame that IS ready means the gate died on the settle requirement — the one
		// condition no single capture can show.
		{"never settled", "earlier output\n\n❯ ", "never settled"},
	}
	for _, c := range cases {
		if got := readyBlockerOf(c.capture, "claude"); !strings.Contains(got, c.want) {
			t.Errorf("%s: readyBlockerOf = %q, want it to contain %q", c.name, got, c.want)
		}
	}
	// The regression this change is about: a STANDING notice is not what blocked the
	// gate, so it must not be reported as the blocker.
	got := readyBlockerOf(" ⚠ 10 MCP servers need authentication · run /mcp\n❯ ", "claude")
	if strings.Contains(got, "need authentication") {
		t.Errorf("a standing notice must not be named as the blocker, got %q", got)
	}
}

// gtmux itself is never the agent the gate is waiting for. `gtmux hq` can run IN the pane
// it is about to hand to the agent; while it runs, that pane's foreground command is
// gtmux and the screen still shows the dead session's leftover composer row, which the
// gate read as ready — so the briefing was pasted into a terminal gtmux was holding, and
// the shell handed it to the agent as stdin (2026-09-20).
func TestReadyGate_GtmuxItselfIsNotTheAgent(t *testing.T) {
	// The leftover screen of a session that just exited: an old composer row, nothing
	// booting, perfectly still — ready by every screen test there is.
	const leftover = "…the previous session\n\n❯ \n"

	g := readyGate{agent: "claude", sessionUp: func() bool { return true }}
	for i := 0; i < 4; i++ {
		if g.step("gtmux", func() string { return leftover }) {
			t.Fatalf("the gate said ready at step %d while gtmux itself held the pane", i)
		}
	}
	// The shell takes over when gtmux exits: still not the agent.
	if g.step("zsh", func() string { return leftover }) {
		t.Fatal("a bare shell must not read as ready either")
	}
	// The agent finally takes the pane over.
	if !g.step("claude", func() string { return leftover }) {
		t.Fatal("once the agent is the foreground command, a ready screen is ready")
	}

	for cmd, want := range map[string]bool{"claude": true, "node": true, "2.1.278": true,
		"gtmux": false, "zsh": false, "bash": false, "tmux": false, "": false} {
		if got := agentTookOver(cmd); got != want {
			t.Errorf("agentTookOver(%q) = %v, want %v", cmd, got, want)
		}
	}
}

func TestHQB002_ReadyGateIgnoresUntouchedPreLaunchFrame(t *testing.T) {
	const preLaunch = "──────────\n> \n──────────\n"
	const bootingBanner = "Antigravity CLI 1.5.25\nLoading..."
	const liveComposer = "Antigravity CLI 1.5.25\n──────────\n> Auto mode: edits & safe commands auto-approved (shift+tab to cycle)\n──────────\n? for shortcuts\n"

	g := readyGate{agent: "agy", staleHash: FrameHash(preLaunch)}

	for i := 0; i < 3; i++ {
		if g.step("agy", func() string { return preLaunch }) {
			t.Fatalf("readyGate falsely fired on untouched pre-launch frame at step %d", i)
		}
	}
	if g.step("agy", func() string { return bootingBanner }) {
		t.Fatal("readyGate fired on booting banner without a composer")
	}
	if g.step("agy", func() string { return liveComposer }) {
		t.Fatal("readyGate must wait for two agreeing live composer frames")
	}
	if !g.step("agy", func() string { return liveComposer }) {
		t.Fatal("readyGate did not accept two consecutive settled live composer frames")
	}
}

func TestSAC001FreshCodexSpawnResolvesBoundSessionReceipt(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	origDisplay := tmuxDisplayFn
	origLoadLive := loadLiveResumeFn
	t.Cleanup(func() {
		tmuxDisplayFn = origDisplay
		loadLiveResumeFn = origLoadLive
	})

	locResolved := ""
	tmuxDisplayFn = func(target, format string) string {
		if target != "%42" {
			return ""
		}
		switch format {
		case "#{pane_current_command}":
			return "codex"
		case "#{session_name}:#{window_index}.#{pane_index}":
			return locResolved
		default:
			return ""
		}
	}

	bound := false
	loadCalls := 0
	loadLiveResumeFn = func(loc string) (resume.Record, bool) {
		loadCalls++
		if !bound || loc != "work:0.0" {
			return resume.Record{}, false
		}
		return resume.Record{Agent: "codex", SessionID: "codex-fresh-spawn-1"}, true
	}

	// Construct DispatchIO before locator/session binding exists (matching fresh gtmux spawn --agent codex).
	dio := DispatchIO("%42", "codex")

	now := time.Now().Unix()
	events.Append(events.Record{Ts: now, Event: "UserPromptSubmit", Pane: "%42", AgentSession: "", Summary: "ownerless"})
	events.Append(events.Record{Ts: now, Event: "UserPromptSubmit", Pane: "%42", AgentSession: "other-codex", Summary: "wrong session"})
	events.Append(events.Record{Ts: now, Event: "UserPromptSubmit", Pane: "%42", AgentSession: "codex-fresh-spawn-1", Summary: "ship track-a"})

	// While still unbound, ownerless or foreign receipts must never confirm delivery.
	if got := dio.Events(now); len(got) != 0 {
		t.Fatalf("unbound Codex Events() = %+v, want empty", got)
	}

	// Once the pasted prompt's session binding confirms, lazy resolution picks up loc + SessionID and caches it.
	locResolved = "work:0.0"
	bound = true
	callsBefore := loadCalls
	got := dio.Events(now)
	if len(got) != 1 || got[0].Kind != dispatch.EvSubmit || got[0].Head != "ship track-a" {
		t.Fatalf("bound Codex Events() = %+v, want single submit receipt for codex-fresh-spawn-1", got)
	}
	if loadCalls != callsBefore+1 {
		t.Fatalf("loadLiveResumeFn calls = %d, want %d", loadCalls, callsBefore+1)
	}

	// Subsequent polls reuse the cached SessionID without re-reading disk.
	got2 := dio.Events(now)
	if len(got2) != 1 || got2[0].Head != "ship track-a" {
		t.Fatalf("cached Codex Events() = %+v, want cached submit receipt", got2)
	}
	if loadCalls != callsBefore+1 {
		t.Fatalf("expected cached SessionID to avoid extra LoadLive calls, got %d (want %d)", loadCalls, callsBefore+1)
	}
}
