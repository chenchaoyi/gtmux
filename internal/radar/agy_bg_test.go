package radar

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

// AGY-BG-001: Antigravity idle panes surface live background tasks from narrow-wrapped
// TUI footers/banners, prefer clean hook labels when present, and clear stale markers
// once the idle TUI reports zero running tasks.
func TestAGYBG001_AntigravityLiveBackgroundReconcileAndClear(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AGY_HOME", t.TempDir())

	now := time.Now().Unix()
	_ = state.Touch(state.FinishedPath("%20"))

	// Exact narrow-wrapped mobile screen geometry (`1 task(s) · /\ntasks` + wrapped `ru\nnning`).
	runningFrame := strings.Join([]string{
		"1 artifact · /artifact to r",
		"eview",
		"────────────────────────────",
		"> █",
		"────────────────────────────",
		" ● [07:44:00] python3 /Users/ccy/.gemini/anti",
		"ravity-cli/brain/eb857b74/scratch/watch_ci.py",
		"--workflow ci.yml --head-sha main... ru",
		"nning",
		"────────────────────────────",
		"? for shortcuts",
		"                          a",
		"uto · Gemini 4 Carbon · medium · 1 task(s) · /",
		"tasks",
	}, "\n")

	settledFrame := strings.Join([]string{
		"────────────────────────────",
		"> █",
		"────────────────────────────",
		"? for shortcuts",
		"auto · Gemini 4 Carbon · medium",
	}, "\n")

	currentFrame := runningFrame
	origCapture := paneCapture
	paneCapture = func(id string) string {
		if id == "%20" {
			return currentFrame
		}
		return ""
	}
	defer func() { paneCapture = origCapture }()

	line := strings.Join([]string{
		"%20", "gtmux antigravity", "0", "0",
		"agy", "agy", "0", strconv.FormatInt(now-30, 10), "4242", t.TempDir(), "0", "", "1",
	}, "\t")

	withFixture(t, []string{line}, func() {
		// 1. Without a hook marker on disk, live TUI still surfaces bg=true, bg_count=1, and banner text.
		panes := GatherAgents()
		if len(panes) != 1 {
			t.Fatalf("GatherAgents len = %d, want 1", len(panes))
		}
		if !panes[0].Bg || panes[0].BgCount != 1 || !strings.Contains(panes[0].BgText, "python3") || strings.Contains(panes[0].BgText, "running") {
			t.Fatalf("live screen bg = (bg=%v count=%d text=%q), want (true, 1, python3... without trailing 'running')",
				panes[0].Bg, panes[0].BgCount, panes[0].BgText)
		}

		// 2. When Stop hook wrote an unwrapped command label, reconcile keeps the clean hook label and live count.
		if err := state.WriteBackground("%20", 1, "python3 watch_ci.py --workflow ci.yml --head-sha abcdef"); err != nil {
			t.Fatal(err)
		}
		panes = GatherAgents()
		if !panes[0].Bg || panes[0].BgCount != 1 || panes[0].BgText != "python3 watch_ci.py --workflow ci.yml --head-sha abcdef" {
			t.Fatalf("hook+screen bg = (%v, %d, %q), want unwrapped hook label", panes[0].Bg, panes[0].BgCount, panes[0].BgText)
		}

		// 3. Once the background task finishes while idle (`1 task(s) · /tasks` gone), radar clears the marker.
		currentFrame = settledFrame
		panes = GatherAgents()
		if panes[0].Bg || panes[0].BgCount != 0 || panes[0].BgText != "" {
			t.Fatalf("settled idle agy pane kept bg = (%v, %d, %q), want cleared", panes[0].Bg, panes[0].BgCount, panes[0].BgText)
		}
		if n, _ := state.ReadBackground("%20"); n != 0 {
			t.Fatalf("on-disk bg marker after settle = %d, want 0", n)
		}
	})
}

// CBT-001: Antigravity panes that are actively working or waiting still surface
// live background tasks from their TUI footer/banner without altering primary status
// or prematurely clearing background state.
func TestCBT001_AntigravityWorkingPaneSurfacesLiveBackgroundTask(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AGY_HOME", t.TempDir())

	now := time.Now().Unix()
	_ = state.Touch(state.ActivePath("%21"))

	workingWithTaskFrame := strings.Join([]string{
		"Generating...",
		"──────────────────────────────────────────────",
		">",
		"──────────────────────────────────────────────",
		"  ● [10:25:42] cd /Users/ccy/meituan/chenchaoyi/gtmux/.worktrees/mac-menubar-main-po",
		"lish && FULL_SHA=$(git rev-parse HEAD) && for i in 1 2 3 4 5 6; do RID=$(gh run list",
		" --branch feat/mac-menubar-main-polish --com... running",
		"──────────────────────────────────────────────",
		"esc to cancel",
		"",
		"     auto · Gemini 4 Neon · high · 1 task(s) · /tasks",
	}, "\n")

	workingNoTaskFrame := strings.Join([]string{
		"Generating...",
		"──────────────────────────────────────────────",
		">",
		"──────────────────────────────────────────────",
		"esc to cancel",
		"",
		"     auto · Gemini 4 Neon · high",
	}, "\n")

	waitingWithTwoTasksFrame := strings.Join([]string{
		"Approve tool call?",
		"❯ 1. Yes",
		"  2. No",
		"  ● [10:26:10] make check running",
		"──────────────────────────────────────────────",
		"     auto · Gemini 4 Neon · high · 2 task(s) · /tasks",
	}, "\n")

	currentFrame := workingWithTaskFrame
	origCapture := paneCapture
	paneCapture = func(id string) string {
		if id == "%21" {
			return currentFrame
		}
		return ""
	}
	defer func() { paneCapture = origCapture }()

	line := strings.Join([]string{
		"%21", "gtmux antigravity", "0", "0",
		"agy", "agy", "0", strconv.FormatInt(now-2, 10), "4243", t.TempDir(), "0", "", "1",
	}, "\t")

	withFixture(t, []string{line}, func() {
		panes := GatherAgents()
		if len(panes) != 1 {
			t.Fatalf("GatherAgents len = %d, want 1", len(panes))
		}
		if panes[0].Status != "working" {
			t.Fatalf("Status = %q, want working", panes[0].Status)
		}
		if !panes[0].Bg || panes[0].BgCount != 1 || !strings.Contains(panes[0].BgText, "mac-menubar-main-polish") || strings.Contains(panes[0].BgText, "running") {
			t.Fatalf("working bg = (bg=%v count=%d text=%q), want (true, 1, command without trailing 'running')",
				panes[0].Bg, panes[0].BgCount, panes[0].BgText)
		}

		currentFrame = workingNoTaskFrame
		panes = GatherAgents()
		if panes[0].Status != "working" {
			t.Fatalf("Status without task = %q, want working", panes[0].Status)
		}
		if panes[0].Bg || panes[0].BgCount != 0 || panes[0].BgText != "" {
			t.Fatalf("working without task bg = (%v, %d, %q), want cleared", panes[0].Bg, panes[0].BgCount, panes[0].BgText)
		}

		state.Remove(state.ActivePath("%21"))
		_ = state.WriteMarker(state.WaitingPath("%21"), "approval")
		currentFrame = waitingWithTwoTasksFrame
		panes = GatherAgents()
		if panes[0].Status != "waiting" {
			t.Fatalf("Status while waiting = %q, want waiting", panes[0].Status)
		}
		if !panes[0].Bg || panes[0].BgCount != 2 || !strings.Contains(panes[0].BgText, "make check") {
			t.Fatalf("waiting bg = (%v, %d, %q), want (true, 2, make check)", panes[0].Bg, panes[0].BgCount, panes[0].BgText)
		}
	})
}

// BG-SUB-003: Antigravity radar reconciler preserves N subagent(s) (including narrow
// soft wraps) and live Agent(...) rows without clearing disk bg markers, and sums
// tasks + subagents when both are present.
func TestBGSUB003_AgyIdleSubagentsPreservedAndParsed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	now := time.Now().Unix()
	_ = state.WriteMarker(state.FinishedPath("%22"), strconv.FormatInt(now-5, 10))
	_ = state.WriteBackgroundItems("%22", 3, "Mobile Settings UX Auditor", []state.BackgroundItem{
		{Kind: "subagent", Label: "Web and CLI Settings Auditor"},
		{Kind: "subagent", Label: "macOS Preferences UX Auditor"},
		{Kind: "subagent", Label: "Mobile Settings UX Auditor"},
	})

	subagentsWrappedFrame := strings.Join([]string{
		"──────────────────────────────────────────────",
		">",
		"──────────────────────────────────────────────",
		"  ● Agent(research: Web and CLI Settings Audit",
		"or) · Gemini 4 Neon Reading file · 1m50s",
		"  ● Agent(research: macOS Preferences UX Audit",
		"or) · Gemini 4 Neon Reading file · 1m51s",
		"  ● Agent(research: Mobile Settings UX Auditor",
		") · Gemini 4 Neon Reading file · 1m51s",
		"──────────────────────────────────────────────",
		"? for shortcuts",
		"",
		"     auto · Gemini 4 Neon · high · 3 subage",
		"nt(s)",
	}, "\n")

	combinedFrame := strings.Join([]string{
		"  ● [10:26:10] npm run dev running",
		"  ● Agent(research: Mobile Settings UX Auditor) · Gemini 4 Neon Thinking · 42s",
		"──────────────────────────────────────────────",
		"? for shortcuts",
		"     auto · Gemini 4 Neon · high · 1 task(s) · /tasks · 1 subagent(s)",
	}, "\n")

	settledZeroFrame := strings.Join([]string{
		"──────────────────────────────────────────────",
		">",
		"──────────────────────────────────────────────",
		"? for shortcuts",
		"     auto · Gemini 4 Neon · high",
	}, "\n")

	currentFrame := subagentsWrappedFrame
	origCapture := paneCapture
	paneCapture = func(id string) string {
		if id == "%22" {
			return currentFrame
		}
		return ""
	}
	defer func() { paneCapture = origCapture }()

	line := strings.Join([]string{
		"%22", "gtmux antigravity", "0", "0",
		"agy", "agy", "0", strconv.FormatInt(now-5, 10), "4244", t.TempDir(), "0", "", "1",
	}, "\t")

	withFixture(t, []string{line}, func() {
		panes := GatherAgents()
		if len(panes) != 1 {
			t.Fatalf("GatherAgents len = %d, want 1", len(panes))
		}
		p := panes[0]
		if !p.Bg || p.BgCount != 3 || len(p.BgItems) != 3 {
			t.Fatalf("subagents bg = (bg=%v count=%d items=%+v), want 3 subagents", p.Bg, p.BgCount, p.BgItems)
		}
		if p.BgItems[0].Kind != "subagent" || p.BgItems[0].Label != "Web and CLI Settings Auditor" || !strings.Contains(p.BgItems[0].Detail, "1m50s") {
			t.Fatalf("BgItems[0] = %+v", p.BgItems[0])
		}
		if p.BgItems[2].Label != "Mobile Settings UX Auditor" {
			t.Fatalf("BgItems[2] = %+v", p.BgItems[2])
		}
		// Must NOT have wiped the on-disk bg marker.
		if n, _ := state.ReadBackground("%22"); n != 3 {
			t.Fatalf("disk bg marker after subagent poll = %d, want 3", n)
		}

		// Combined task + subagent frame sums counts and captures both kinds.
		currentFrame = combinedFrame
		panes = GatherAgents()
		if !panes[0].Bg || panes[0].BgCount != 2 || len(panes[0].BgItems) != 2 {
			t.Fatalf("combined bg = (bg=%v count=%d items=%+v), want 2 items", panes[0].Bg, panes[0].BgCount, panes[0].BgItems)
		}
		if panes[0].BgItems[0].Kind != "task" || panes[0].BgItems[1].Kind != "subagent" {
			t.Fatalf("combined kinds = %+v", panes[0].BgItems)
		}

		// Settled idle frame with zero tasks and zero subagents clears stale disk marker.
		currentFrame = settledZeroFrame
		panes = GatherAgents()
		if panes[0].Bg || panes[0].BgCount != 0 || len(panes[0].BgItems) != 0 {
			t.Fatalf("settled bg = (%v, %d, %+v), want cleared", panes[0].Bg, panes[0].BgCount, panes[0].BgItems)
		}
		if n, _ := state.ReadBackground("%22"); n != 0 {
			t.Fatalf("stale disk marker not cleared: %d", n)
		}
	})
}

// PBI-003: Radar ignores leftover Claude idle/spinner titles for non-Claude agents
// and resolves version-named native Claude binaries in driverKeyFromCommand.
func TestPBI003_StaleTitleDefenseAndVersionedClaudeDriverKey(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	profiles := LoadProfiles()

	// 1. Leftover Claude `✳` title over live `agy` must not classify agy as idle or copy Claude's task.
	isAgent, agent, status, task := classifyAgent("✳ Fix old Claude bug", "agy", profiles)
	if !isAgent || agent != "Antigravity" || status != "running" || task != "" {
		t.Fatalf("classifyAgent(✳ over agy) = (%v, %q, %q, %q), want (true, Antigravity, running, \"\")", isAgent, agent, status, task)
	}
	// Genuine Claude with `✳` still classifies as idle with its task.
	isAgent, agent, status, task = classifyAgent("✳ Fix Claude bug", "2.1.220", profiles)
	if !isAgent || agent != "Claude Code" || status != "idle" || task != "Fix Claude bug" {
		t.Fatalf("classifyAgent(✳ over versioned claude) = (%v, %q, %q, %q)", isAgent, agent, status, task)
	}

	// 2. Leftover `⠋ Claude Code` spinner over `node` hosting `codex` resolves to Codex via subtree.
	procs := map[int]procInfo{
		100: {ppid: 1, command: "-zsh"},
		200: {ppid: 100, command: "node /opt/bin/codex"},
	}
	children := processChildren(procs)
	fields := []string{"%50", "work", "0", "0", "⠋ Claude Code", "node", "0", "100", "100"}
	ident := identifyPane(fields, procs, children, profiles)
	if !ident.isAgent || ident.agent != "Codex" || ident.task != "" {
		t.Fatalf("identifyPane(stale Claude spinner over node codex) = %+v, want Codex with cleared stale task", ident)
	}

	// 3. driverKeyFromCommand recognizes version-named Claude Code and agy directly.
	if got := driverKeyFromCommand("2.1.220", profiles); got != "claude" {
		t.Fatalf("driverKeyFromCommand(2.1.220) = %q, want claude", got)
	}
	if got := driverKeyFromCommand("agy", profiles); got != "agy" {
		t.Fatalf("driverKeyFromCommand(agy) = %q, want agy", got)
	}
}
