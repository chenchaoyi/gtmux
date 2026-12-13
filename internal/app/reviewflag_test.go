package app

import (
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/radar"
)

func TestCLIAgentsReviewFlagCommandsAndTable(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	// Mark manual via CLI flag.
	if rc := cmdAgents([]string{"--mark-unread", "%31"}); rc != 0 {
		t.Fatalf("--mark-unread exited %d", rc)
	}
	f, ok := radar.ReadReviewFlag("%31")
	if !ok || f.Source != radar.ReviewSourceManual {
		t.Fatalf("expected manual flag on %%31, got %+v ok=%v", f, ok)
	}

	// Invalid pane ID fails cleanly.
	if rc := cmdAgents([]string{"--mark-unread", "not-a-pane"}); rc == 0 {
		t.Fatalf("expected non-zero exit for invalid pane ID")
	}

	// Filter unread and render table markers.
	panes := []radar.Pane{
		{PaneID: "%31", Agent: "Claude Code", Status: "idle", Loc: "dev:0.0", Task: "finish api", NeedsReview: true, ReviewSource: radar.ReviewSourceManual},
		{PaneID: "%32", Agent: "Codex", Status: "idle", Loc: "dev:0.1", Task: "tests", NeedsReview: true, ReviewSource: radar.ReviewSourceAuto},
		{PaneID: "%33", Agent: "Gemini", Status: "idle", Loc: "dev:0.2", Task: "read"},
	}
	unread := filterUnreadPanes(panes)
	if len(unread) != 2 || unread[0].PaneID != "%31" || unread[1].PaneID != "%32" {
		t.Fatalf("unexpected unread filter result: %+v", unread)
	}
	out := agentsTable(panes)
	if !strings.Contains(out, "★") || !strings.Contains(out, "●") {
		t.Fatalf("expected unread indicators in agentsTable output:\n%s", out)
	}

	// Clear one via --mark-read and clear remaining via --clear-all-unread.
	if rc := cmdAgents([]string{"--mark-read", "%31"}); rc != 0 {
		t.Fatalf("--mark-read exited %d", rc)
	}
	if _, ok := radar.ReadReviewFlag("%31"); ok {
		t.Fatalf("expected %%31 cleared by --mark-read")
	}
	if rc := cmdAgents([]string{"--mark-unread", "%32"}); rc != 0 {
		t.Fatalf("--mark-unread %%32 exited %d", rc)
	}
	if rc := cmdAgents([]string{"--clear-all-unread"}); rc != 0 {
		t.Fatalf("--clear-all-unread exited %d", rc)
	}
	if flags := radar.ReadReviewFlags(nil); len(flags) != 0 {
		t.Fatalf("expected all flags cleared, got %+v", flags)
	}
}

func TestServeReviewFlagSamplerLifecycle(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	now := time.Unix(1700003000, 0)
	attended := map[string]bool{}
	sampler := newReviewFlagSampler()
	sampler.now = func() time.Time { return now }
	sampler.attended = func(p string) bool { return attended[p] }

	// Tick 1: %40 is working.
	panes := []radar.Pane{{PaneID: "%40", Agent: "Codex", Status: "working", Since: now.Unix()}}
	sampler.observe(panes)

	// Tick 2: 5s later, %40 becomes idle while unattended -> auto-marked.
	now = now.Add(5 * time.Second)
	panes = []radar.Pane{{PaneID: "%40", Agent: "Codex", Status: "idle"}}
	sampler.observe(panes)
	if !panes[0].NeedsReview || panes[0].ReviewSource != radar.ReviewSourceAuto {
		t.Fatalf("expected sampler to auto-mark %%40 on working->idle, got %+v", panes[0])
	}

	// Tick 3: user focuses %40 locally -> auto-cleared.
	attended["%40"] = true
	now = now.Add(2 * time.Second)
	sampler.observe(panes)
	if panes[0].NeedsReview {
		t.Fatalf("expected local tmux focus to auto-clear %%40, got %+v", panes[0])
	}

	// Manual flag survives local focus and returning to working.
	if err := radar.MarkReviewFlag("%40", radar.ReviewSourceManual, now); err != nil {
		t.Fatal(err)
	}
	panes = []radar.Pane{{PaneID: "%40", Agent: "Codex", Status: "working", NeedsReview: true, ReviewSource: radar.ReviewSourceManual, ReviewAt: now.Unix()}}
	sampler.observe(panes)
	if f, ok := radar.ReadReviewFlag("%40"); !ok || f.Source != radar.ReviewSourceManual {
		t.Fatalf("expected manual flag to survive local focus and working transition, got %+v ok=%v", f, ok)
	}
}
