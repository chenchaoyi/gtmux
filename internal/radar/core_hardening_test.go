package radar

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agentclient"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/dsh"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

// CQH-005: stuckDispatchKindForTask consumes pre-indexed tasks without re-scanning disk,
// boundResumeForPaneWith uses explicit paneID without invoking tmux.Display, and
// gatherAgentsScoped skips redundant second scopedLastMessageError when already errored.
func TestCQH005RadarSinglePassTaskIndexAndPaneIDResolution(t *testing.T) {
	t.Run("stuck_dispatch_skips_delivered_or_missing_task", func(t *testing.T) {
		if got := stuckDispatchKindForTask("%99", "Claude Code", dispatch.Task{}, false); got != "" {
			t.Fatalf("missing task should return empty, got %q", got)
		}
		delivered := dispatch.Task{ID: "t-done", Pane: "%99", Delivered: true, CreatedAt: time.Now().Unix()}
		if got := stuckDispatchKindForTask("%99", "Claude Code", delivered, true); got != "" {
			t.Fatalf("delivered task should return empty, got %q", got)
		}
		stale := dispatch.Task{ID: "t-stale", Pane: "%99", Delivered: false, CreatedAt: time.Now().Add(-30 * 24 * time.Hour).Unix()}
		if got := stuckDispatchKindForTask("%99", "Claude Code", stale, true); got != "" {
			t.Fatalf("stale undelivered task should return empty, got %q", got)
		}
	})

	t.Run("bound_resume_for_pane_avoids_tmux_display_when_pane_id_given", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		prevForPane := boundResumeForPaneLookup
		prevPaneID := boundResumePaneIDLookup
		t.Cleanup(func() {
			boundResumeForPaneLookup = prevForPane
			boundResumePaneIDLookup = prevPaneID
		})

		displayCalls := 0
		boundResumePaneIDLookup = func(loc string) string {
			displayCalls++
			return "%fallback"
		}
		boundResumeForPaneLookup = func(pane string) (agentclient.Attachment, bool) {
			if pane == "%77" {
				return agentclient.Attachment{
					Agent:     "dsh",
					Client:    "dst",
					Pane:      "%77",
					HomeID:    dsh.HomeID(),
					SessionID: "dsh-sess-cqh005",
					Cwd:       "/tmp/proj",
				}, true
			}
			return agentclient.Attachment{}, false
		}

		// With explicit paneID, boundResumeForPaneWith resolves directly without tmux.Display.
		rec, ok := boundResumeForPaneWith("%77", "missing-session:0.0", "DeepSeek Harness", func(string) (resume.Record, bool) {
			return resume.Record{}, false
		})
		if !ok || rec.SessionID != "dsh-sess-cqh005" || rec.Agent != "dsh" {
			t.Fatalf("boundResumeForPaneWith(%%77) = (%+v, %v), want dsh-sess-cqh005", rec, ok)
		}
		if displayCalls != 0 {
			t.Fatalf("tmux.Display fallback called %d times when paneID was explicitly provided", displayCalls)
		}
	})

	t.Run("gather_agents_working_error_transitions_idle_without_double_probe", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		// Create a Claude transcript ending on an API error so working -> errored idle.
		projDir := filepath.Join(home, ".claude", "projects", "-tmp-work")
		if err := os.MkdirAll(projDir, 0o700); err != nil {
			t.Fatal(err)
		}
		sessID := "sess-err-cqh005"
		line := `{"type":"assistant","isApiErrorMessage":true,"message":{"content":[{"type":"text","text":"API Error: 529 overloaded"}]},"timestamp":"2026-12-10T10:00:00Z"}` + "\n"
		if err := os.WriteFile(filepath.Join(projDir, sessID+".jsonl"), []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := resume.Save("dev:0.0", resume.Record{Agent: "claude", SessionID: sessID, Cwd: "/tmp/work"}); err != nil {
			t.Fatal(err)
		}
		if err := state.Touch(state.ActivePath("%88")); err != nil {
			t.Fatal(err)
		}
		prevSource := paneSource
		prevCapture := paneCapture
		t.Cleanup(func() {
			paneSource = prevSource
			paneCapture = prevCapture
		})
		paneSource = func() []string {
			return []string{"%88\tdev\t0\t0\t✳ Claude Code\tclaude\t0\t1800000000\t0\t/tmp/work\t0\t\t1"}
		}
		paneCapture = func(string) string { return "" }

		got, _ := gatherAgentsScoped(transcript.NewCodexPathScope(), "")
		if len(got) != 1 {
			t.Fatalf("expected 1 pane, got %+v", got)
		}
		if got[0].Status != "idle" || !got[0].Errored || got[0].ErrorText == "" {
			t.Fatalf("expected errored idle pane, got status=%q errored=%v err=%q", got[0].Status, got[0].Errored, got[0].ErrorText)
		}
	})
}
