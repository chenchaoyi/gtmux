package radar

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

func TestPerfGuardGatherCachesResumeAndFrontendPerPane(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)

	hqDir := filepath.Join(home, ".config", "gtmux", "hq")
	if err := os.MkdirAll(hqDir, 0o755); err != nil {
		t.Fatal(err)
	}

	origLoadLive := loadLiveResume
	origFrontend := foreignCodexFrontend
	origCapture := paneCapture
	t.Cleanup(func() {
		loadLiveResume = origLoadLive
		foreignCodexFrontend = origFrontend
		paneCapture = origCapture
	})

	loadLiveCalls := map[string]int{}
	frontendCalls := map[string]int{}

	codexHomeID := transcript.CodexHomeID()
	loadLiveResume = func(loc string) (resume.Record, bool) {
		loadLiveCalls[loc]++
		return resume.Record{
			Agent:     "codex",
			HomeID:    codexHomeID,
			SessionID: "sess-hq-perf",
			Cwd:       hqDir,
			Frontend:  strings.Repeat("a", 32),
		}, true
	}
	foreignCodexFrontend = func(pane string) (resume.CodexFrontend, bool) {
		frontendCalls[pane]++
		return resume.CodexFrontend{
			Instance:  strings.Repeat("a", 32),
			HomeID:    codexHomeID,
			SessionID: "sess-hq-perf",
			CodexBindingTarget: resume.CodexBindingTarget{
				Pane: pane,
				Loc:  "hq:0.0",
				Cwd:  hqDir,
			},
		}, true
	}
	paneCapture = func(string) string { return "› \n" }

	// Seed an idle Codex HQ pane so idleSince, errored-idle, paneCompletion,
	// CodexCwdMatches, and applyHQThreadTitles all run in one gather pass.
	now := time.Now().Unix()
	if err := state.Touch(state.FinishedPath("%42")); err != nil {
		t.Fatal(err)
	}
	line := strings.Join([]string{
		"%42", "hq", "0", "0", "codex", "codex", "0",
		strconv.FormatInt(now-30, 10), "900042", hqDir, "0", hqDir, "1",
	}, "\t")

	withFixture(t, []string{line}, func() {
		panes, _ := gatherAgentsScoped(transcript.NewCodexPathScope(), "")
		if len(panes) != 1 || panes[0].PaneID != "%42" {
			t.Fatalf("unexpected panes: %+v", panes)
		}
	})

	if got := loadLiveCalls["hq:0.0"]; got != 1 {
		t.Fatalf("loadLiveResume called %d times for hq:0.0 in one gather, want 1", got)
	}
	if got := frontendCalls["%42"]; got != 1 {
		t.Fatalf("CodexFrontendForPane called %d times for %%42 in one gather, want 1", got)
	}
}
