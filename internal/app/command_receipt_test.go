package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/restorejob"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/server"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

func TestCHQ002ExtractCommandOutputStripsFooterAndGuardsEmptyBefore(t *testing.T) {
	// Persistent status bar / footer identical in before and after must be stripped.
	before := "prev line 1\nprev line 2\nclaude-opus-4-6 · 42% ctx · main\n"
	after := "prev line 1\nprev line 2\n❯ /cost\nTotal cost: $0.14\nclaude-opus-4-6 · 42% ctx · main\n"
	if got := extractCommandOutput(before, after, "/cost"); got != "Total cost: $0.14" {
		t.Fatalf("extractCommandOutput with footer = %q, want %q", got, "Total cost: $0.14")
	}

	// Empty before capture with no command echo must NOT dump ancient scrollback.
	scrollback := "ancient log line A\nancient log line B\nready\n"
	if got := extractCommandOutput("", scrollback, "/compact"); got != "" {
		t.Fatalf("extractCommandOutput with empty before and no echo = %q, want empty", got)
	}

	// Empty before capture WITH an explicit command echo still extracts lines after the echo.
	echoed := "ancient log line A\n❯ /cost\nSession cost: $0.08\n"
	if got := extractCommandOutput("", echoed, "/cost"); got != "Session cost: $0.08" {
		t.Fatalf("extractCommandOutput with empty before + echo = %q, want %q", got, "Session cost: $0.08")
	}
}

func TestSAC006CommandOutputChromeAndRemoteRestoreNonHookCompletion(t *testing.T) {
	t.Run("boxed_prompts_faint_placeholders_and_agy_mode_lines_stripped", func(t *testing.T) {
		before := strings.Join([]string{
			"• Finished step 1",
			"╭──────────────────────────────╮",
			"│ ❯                            │",
			"╰──────────────────────────────╯",
		}, "\n")
		after := strings.Join([]string{
			"• Finished step 1",
			"╭──────────────────────────────╮",
			"│ ❯ /cost                      │",
			"╰──────────────────────────────╯",
			"  ⎿  Total cost: $0.42",
			"╭──────────────────────────────╮",
			"│ ❯ \x1b[2mImplement {feature}\x1b[0m │",
			"╰──────────────────────────────╯",
			"┃ > \x1b[2mtry \"fix lint errors\"\x1b[22m ┃",
			"> Auto mode: edits & safe commands auto-approved",
			"> Plan mode: research & plan only",
			"> Safe mode: ask before edits",
		}, "\n")
		if got := extractCommandOutput(before, after, "/cost"); got != "Total cost: $0.42" {
			t.Fatalf("extractCommandOutput = %q, want %q", got, "Total cost: $0.42")
		}
	})

	t.Run("auto_clear_resolves_locator_and_bumps_sse_revision", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		stub := filepath.Join(t.TempDir(), "fake-tmux")
		if err := os.WriteFile(stub, []byte("#!/bin/sh\nprintf '%%19\\n'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		origBin := tmux.Bin
		tmux.Bin = stub
		srv := server.New(server.Config{Token: "tok"}, server.Deps{})
		prevSrv := activeServeServer.Swap(srv)
		t.Cleanup(func() {
			tmux.Bin = origBin
			activeServeServer.Store(prevSrv)
		})

		if err := radar.MarkReviewFlag("%19", radar.ReviewSourceAuto, time.Unix(1700000900, 0)); err != nil {
			t.Fatal(err)
		}
		revBefore := srv.AgentsRevision()
		if !autoClearPaneReviewFlag("work:0.1") {
			t.Fatal("expected autoClearPaneReviewFlag(work:0.1) to resolve %19 and clear auto flag")
		}
		if _, ok := radar.ReadReviewFlag("%19"); ok {
			t.Fatal("expected %19 auto review flag cleared")
		}
		if srv.AgentsRevision() <= revBefore {
			t.Fatalf("expected SSE agents revision bump (%d -> %d)", revBefore, srv.AgentsRevision())
		}
	})

	t.Run("remote_restore_completion_honors_non_hook_running_and_type_prefilled", func(t *testing.T) {
		cases := []struct {
			name       string
			resumeMode string
			agent      string
			state      string
			wantPhase  string
		}{
			{"non-hook agent process-running completes", "auto", "kimi", "process-running", "completed"},
			{"hook-equipped agent process-running stays partial", "auto", "claude", "process-running", "partial"},
			{"type mode prefilled completes", "type", "codex", "prefilled", "completed"},
			{"auto mode prefilled stays partial", "auto", "codex", "prefilled", "partial"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				s, id, rev := remoteFixture(t)
				p := restorejob.Plan{
					Revision:   rev,
					ResumeMode: tc.resumeMode,
					Sessions:   []restorejob.Session{{Name: "missing", Agents: 1}},
				}
				reserveRemote(t, s, id, rev, p)
				rc := runRemoteRestore(id, s, remoteRestoreRunner{
					Preview: func() (restorejob.Plan, error) { return p, nil },
					Prepare: func() bool { return true },
					Live:    func() map[string]bool { return map[string]bool{"missing": true} },
					Resume: func() {
						reportRemoteRestore("agents", []resumeAttempt{{
							Loc:    "missing:0.0",
							Pane:   "%7",
							Record: resume.Record{Agent: tc.agent, SessionID: "sess-1"},
							State:  tc.state,
						}})
					},
				})
				if rc != 0 {
					t.Fatalf("runRemoteRestore rc = %d, want 0", rc)
				}
				job, err := s.Get(id)
				if err != nil {
					t.Fatal(err)
				}
				if job.Phase != tc.wantPhase {
					t.Fatalf("job.Phase = %q (code=%q), want %q", job.Phase, job.Code, tc.wantPhase)
				}
			})
		}
	})
}
