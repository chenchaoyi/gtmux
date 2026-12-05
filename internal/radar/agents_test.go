package radar

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestClassifyAgent(t *testing.T) {
	p := builtinProfiles
	cases := []struct {
		name       string
		title, cmd string
		wantAgent  bool
		wantStatus string
		wantName   string
		wantTask   string
	}{
		{
			name:  "braille spinner is working regardless of command",
			title: "⠋ refactoring auth", cmd: "node",
			wantAgent: true, wantStatus: "working", wantName: "agent", wantTask: "refactoring auth",
		},
		{
			name:  "claude version command, running at prompt",
			title: "Claude Code", cmd: "2.1.177",
			wantAgent: true, wantStatus: "running", wantName: "Claude Code", wantTask: "",
		},
		{
			name:  "claude idle marker with a task",
			title: "✳ Build the thing", cmd: "claude",
			wantAgent: true, wantStatus: "idle", wantName: "Claude Code", wantTask: "Build the thing",
		},
		{
			name:  "stale agent title over a plain shell does NOT count",
			title: "✳ Claude Code", cmd: "bash",
			wantAgent: false,
		},
		{
			name:  "plain shell, no agent",
			title: "", cmd: "zsh",
			wantAgent: false,
		},
		{
			name:  "named agent by command, running",
			title: "codex session", cmd: "codex",
			wantAgent: true, wantStatus: "running", wantName: "Codex", wantTask: "codex session",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			isAgent, agent, status, task := classifyAgent(c.title, c.cmd, p)
			if isAgent != c.wantAgent {
				t.Fatalf("isAgent = %v, want %v", isAgent, c.wantAgent)
			}
			if !c.wantAgent {
				return
			}
			if status != c.wantStatus {
				t.Errorf("status = %q, want %q", status, c.wantStatus)
			}
			if agent != c.wantName {
				t.Errorf("agent = %q, want %q", agent, c.wantName)
			}
			if task != c.wantTask {
				t.Errorf("task = %q, want %q", task, c.wantTask)
			}
		})
	}
}

func TestCmdIsLiveAgent(t *testing.T) {
	p := builtinProfiles
	cases := []struct {
		cmd      string
		wantName string
		wantLive bool
	}{
		{"claude", "Claude Code", true},
		{"codex", "Codex", true},
		{"cursor-agent", "Cursor", true},
		{"2.1.177", "Claude Code", true}, // version string ⇒ Claude
		{"bash", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		name, live := cmdIsLiveAgent(c.cmd, p)
		if live != c.wantLive || name != c.wantName {
			t.Errorf("cmdIsLiveAgent(%q) = (%q, %v), want (%q, %v)", c.cmd, name, live, c.wantName, c.wantLive)
		}
	}
}

func TestStatusRank(t *testing.T) {
	if !(statusRank("waiting") < statusRank("working")) {
		t.Error("waiting must sort before working")
	}
	if !(statusRank("working") < statusRank("idle")) {
		t.Error("working must sort before idle")
	}
	// A pane with no agent turn to speak of sorts below one that finished a turn:
	// every surface groups them apart, and the terminal could not until this did.
	if !(statusRank("idle") < statusRank("running")) {
		t.Error("idle must sort before running")
	}
}

// sortPanes: status groups first, then the finished (idle) group most-recently-
// finished first (by `since` desc), other groups by location.
func TestSortPanes(t *testing.T) {
	panes := []Pane{
		{Loc: "z-idle", Status: "idle", Since: 100},
		{Loc: "a-idle", Status: "idle", Since: 300}, // finished most recently
		{Loc: "m-idle", Status: "idle", Since: 200},
		{Loc: "b-working", Status: "working", Since: 50},
		{Loc: "a-waiting", Status: "waiting", Since: 10},
	}
	sortPanes(panes)
	got := make([]string, len(panes))
	for i, p := range panes {
		got[i] = p.Loc
	}
	// waiting, then working, then the three idle by since desc (a=300, m=200, z=100).
	want := []string{"a-waiting", "b-working", "a-idle", "m-idle", "z-idle"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

// waitMarkStale: a waiting mark is obsolete when the pane's activity postdates it by
// more than the grace (agent resumed, or a reused pane id inherited an orphan mark).
func TestWaitMarkStale(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := os.MkdirAll(state.WaitingDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	pane := "%13"
	path := state.WaitingPath(pane)
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	mark := time.Now().Add(-9 * 24 * time.Hour) // 9 days ago
	if err := os.Chtimes(path, mark, mark); err != nil {
		t.Fatal(err)
	}
	markUnix := mark.Unix()

	// activity long after the mark → stale (the "waiting 9d" orphan case).
	if !waitMarkStale(pane, time.Now().Unix()) {
		t.Error("activity 9d after the mark should be stale")
	}
	// activity at/near the mark → a real, live wait, not stale.
	if waitMarkStale(pane, markUnix) {
		t.Error("activity == mark should not be stale")
	}
	if waitMarkStale(pane, markUnix+waitStaleGrace-1) {
		t.Error("activity within the grace should not be stale")
	}
	// unknown activity, or no mark → never stale.
	if waitMarkStale(pane, 0) {
		t.Error("unknown activity should not be stale")
	}
	if waitMarkStale("%999", time.Now().Unix()) {
		t.Error("a pane with no mark should not be stale")
	}
}

func TestResolveWaiting(t *testing.T) {
	// live is a thunk that records whether it was consulted (the frame/CPU sample
	// must be taken ONLY when a working title sits over a fresh mark).
	live := func(working bool, consulted *bool) func() bool {
		return func() bool { *consulted = true; return working }
	}
	cases := []struct {
		name       string
		status     string
		hasMark    bool
		stale      bool
		liveWork   bool
		ask        bool // the agent's numbered question is still on screen
		wantStatus string
		wantClear  bool
		wantConsul bool // whether liveWorking should have been called
	}{
		// The bug: a real permission prompt whose pane TITLE still shows a (frozen)
		// spinner. Fresh mark + NOT live-working → waiting, mark kept (card shows).
		{"frozen-spinner prompt", "working", true, false, false, false, "waiting", false, true},
		// Answered → the question is GONE from the screen and the approved tool is
		// running. Show working; the mark is left for PostToolUse→Resumed / staleness.
		{"answered, tool running", "working", true, false, true, false, "working", false, true},
		// The one this table used to get wrong. Still ASKING, and the pane is live because
		// a blocked agent keeps repainting its footer — so the frame diff says working
		// while the question is right there on screen. The hook's mark is the harder fact.
		// Measured 2026-09-02 23:50: the app said working for two minutes over a live
		// "Allow reads outside the working directories? 1/2/3".
		{"still asking, screen alive", "working", true, false, true, true, "waiting", false, true},
		// A Claude idle/ready pane with a fresh mark → waiting without sampling frames.
		{"idle with fresh mark", "idle", true, false, false, false, "waiting", false, false},
		{"running with fresh mark", "running", true, false, false, false, "waiting", false, false},
		// Stale orphan mark → keep the raw status, clear the mark. Never sample frames.
		{"stale orphan, working", "working", true, true, false, false, "working", true, false},
		{"stale orphan, idle", "idle", true, true, false, false, "idle", true, false},
		// No mark → status untouched, nothing cleared, frames never sampled.
		{"no mark, working", "working", false, false, false, false, "working", false, false},
		{"no mark, idle", "idle", false, false, false, false, "idle", false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			consulted := false
			got, clear := resolveWaiting(c.status, c.hasMark, c.stale, live(c.liveWork, &consulted), func() bool { return c.ask })
			if got != c.wantStatus {
				t.Errorf("status = %q, want %q", got, c.wantStatus)
			}
			if clear != c.wantClear {
				t.Errorf("clearMark = %v, want %v", clear, c.wantClear)
			}
			if consulted != c.wantConsul {
				t.Errorf("liveWorking consulted = %v, want %v", consulted, c.wantConsul)
			}
		})
	}
}

func TestFirstNonEmpty(t *testing.T) {
	if got := firstNonEmpty("", "", "third"); got != "third" {
		t.Errorf("firstNonEmpty = %q, want %q", got, "third")
	}
	if got := firstNonEmpty("", ""); got != "" {
		t.Errorf("firstNonEmpty(all empty) = %q, want empty", got)
	}
}

// LoadProfiles must prepend user-defined profiles (from
// $HOME/.config/gtmux/agents.json) ahead of the built-ins.
func TestLoadProfilesUserOverride(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".config", "gtmux")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := `[{"name":"MyAgent","commands":["myagent"],"idleGlyph":"★"}]`
	if err := os.WriteFile(filepath.Join(dir, "agents.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	got := LoadProfiles()
	if len(got) != len(builtinProfiles)+1 {
		t.Fatalf("got %d profiles, want %d", len(got), len(builtinProfiles)+1)
	}
	if got[0].Name != "MyAgent" {
		t.Errorf("first profile = %q, want user entry %q", got[0].Name, "MyAgent")
	}
	// And the user command is recognized as a live agent.
	if name, live := cmdIsLiveAgent("myagent", got); !live || name != "MyAgent" {
		t.Errorf("cmdIsLiveAgent(myagent) = (%q, %v), want (MyAgent, true)", name, live)
	}
}

func TestParseCPUTime(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"0:00.00", 0},
		{"12.50", 12.5},
		{"1:30.00", 90},
		{"168:49.35", 168*60 + 49.35},
		{"1:02:03.00", 3723},
		{"garbage", 0},
	}
	for _, c := range cases {
		if got := parseCPUTime(c.in); got != c.want {
			t.Errorf("parseCPUTime(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

// boundedOutput must ABANDON a command that overruns its timeout and return promptly,
// instead of blocking on it — the guard that stops a wedged `ps` (a process stuck in
// uninterruptible kernel sleep) from freezing the menu bar / serve.
func TestBoundedOutputAbandonsAHang(t *testing.T) {
	start := time.Now()
	_, err := boundedOutput(200*time.Millisecond, "sleep", "10")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("a sleep 10 bounded to 200ms should error, not succeed")
	}
	// It must return far sooner than the command's own 10s — allow generous slack for
	// the kill + WaitDelay, but nowhere near 10s.
	if elapsed > 3*time.Second {
		t.Errorf("boundedOutput blocked %v — the timeout did not abandon the hang", elapsed)
	}
}

// A well-behaved command still returns its output within the timeout.
func TestBoundedOutputPassesThroughAFastCommand(t *testing.T) {
	out, err := boundedOutput(4*time.Second, "echo", "ok")
	if err != nil {
		t.Fatalf("fast command errored: %v", err)
	}
	if strings.TrimSpace(string(out)) != "ok" {
		t.Errorf("output = %q, want \"ok\"", out)
	}
}

func TestCodexReadyComposerContradictsMisroutedWait(t *testing.T) {
	ready := "• 对，已核对线上首页。\n\n› Ask Codex to do anything\n  GPT-6-Sol high · /work/site\n  ← for agents · ? for shortcuts\n"
	approval := "Would you like to run this command?\n› 1. Yes, proceed\n  2. No, tell Codex what to do\nPress enter to confirm\n"
	for _, tc := range []struct {
		name, agent, status, observed, frame string
		want                                 bool
	}{
		{"idle Codex with stale wait", "Codex", "waiting", "idle", ready, true},
		{"real approval", "Codex", "waiting", "idle", approval, false},
		{"working Codex", "Codex", "waiting", "working", ready, false},
		{"other agent", "Claude Code", "waiting", "idle", ready, false},
		{"no wait", "Codex", "idle", "idle", ready, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := codexReadyContradictsWait(tc.agent, tc.status, tc.observed,
				func(string) string { return tc.frame }, "%16"); got != tc.want {
				t.Fatalf("contradiction = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCodexScreenWaitRequiresLiveApprovalMenu(t *testing.T) {
	approval := "Would you like to run this command?\n› 1. Yes, proceed\n  2. No, tell Codex what to do\nPress enter to confirm\n"
	ready := approval + "\n› Ask Codex to do anything\n  GPT-6-Sol high\n"
	if got := screenWaitKind("Codex", approval); got != "permission" {
		t.Fatalf("live approval = %q, want permission", got)
	}
	if got := screenWaitKind("Codex", ready); got != "" {
		t.Fatalf("answered approval above composer = %q, want no wait", got)
	}
	if got := screenWaitKind("Claude Code", approval); got != "" {
		t.Fatalf("non-Codex pane = %q, want no wait", got)
	}
}

func TestAFS002_AntigravityFeedbackSurveyNotPromotedToScreenWait(t *testing.T) {
	survey := strings.Join([]string{
		"  Done.",
		"",
		" How's the CLI experience so far? Help us impr",
		"ove:",
		"   [1] Good   [2] Fine   [3] Bad   [0] Skip",
		"",
		"? for shortcuts",
		"                    auto · Gemini 4 Neon ·",
		"high",
	}, "\n")
	if got := screenWaitKind("Antigravity", survey); got != "" {
		t.Fatalf("screenWaitKind(Antigravity, survey) = %q, want empty (idle)", got)
	}

	approval := strings.Join([]string{
		"Allow shell command?",
		"  ❯ 1. Allow once",
		"    2. Allow for session",
		"    3. Deny",
		"Enter to select · Esc to cancel",
	}, "\n")
	if got := screenWaitKind("Antigravity", approval); got != "permission" {
		t.Fatalf("screenWaitKind(Antigravity, approval) = %q, want permission", got)
	}
}
