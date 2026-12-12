package app

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/advice"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
)

func captureAppStdout(t *testing.T, fn func() int) (int, string) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	code := fn()
	_ = w.Close()
	os.Stdout = old
	b, _ := io.ReadAll(r)
	return code, string(b)
}

// C2HQ-001: cmdHQWorkspace supports `overview` as a backward-compatible alias for
// `list --overview` (including `--stored` and `--json`) so already-running HQ sessions
// never crash with exit code 2.
func TestC2HQ001_WorkspaceOverviewAliasMatchesListOverview(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	now := int64(1_800_000_000)
	if _, err := workspaceStore().Create("m-ov-1", "Check overview alias", now); err != nil {
		t.Fatalf("Create: %v", err)
	}

	for _, args := range [][]string{
		{"overview", "--stored", "--json"},
		{"overview", "--json"},
	} {
		code, out := captureAppStdout(t, func() int {
			return cmdHQWorkspace(args)
		})
		if code != 0 {
			t.Fatalf("cmdHQWorkspace(%v) exited %d, want 0 (out=%q)", args, code, out)
		}
		var payload struct {
			Overview *hqworkspace.Overview `json:"overview"`
		}
		if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &payload); err != nil {
			t.Fatalf("unmarshal cmdHQWorkspace(%v) output %q: %v", args, out, err)
		}
		if payload.Overview == nil || len(payload.Overview.Following) != 1 || payload.Overview.Following[0].MatterID != "m-ov-1" {
			t.Fatalf("unexpected overview payload for %v: %+v", args, payload.Overview)
		}
	}
}

// C2HQ-003: workspaceHelp() documents the exact observation.kind assess matrix so HQ
// does not receive live act.hq-workspace assess refusals from stale help prose.
func TestC2HQ003_WorkspaceHelpDocumentsObservationKindMatrix(t *testing.T) {
	code, out := captureAppStdout(t, func() int {
		return workspaceHelp()
	})
	if code != 0 {
		t.Fatalf("workspaceHelp exited %d", code)
	}
	for _, want := range []string{
		"observation.kind",
		"triage-unassigned:*",
		"triage-ambiguous:*",
		"must omit matter and revision",
		"relay-inbox / relay-fetched",
		"must NOT pass review_ref or handoff",
		"ordinary assigned relay-report/messages/events",
		"goal-followup",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("workspaceHelp() missing %q:\n%s", want, out)
		}
	}
}

// C2HQ-008: hqProposalCreateWithAdvice marks auto-created advice as Moot if
// CreateProposal fails (for example on a duplicate ID) so no orphaned open advice
// leaks into advice.List().
func TestC2HQ008_ProposalCreateFailureMarksAutoAdviceMoot(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := int64(1_800_000_000)

	in := hqworkspace.ProposalInput{
		ID:             "prop-dup-rollback",
		Category:       hqworkspace.ProposalCategoryHygiene,
		Summary:        "Clean stale worktree",
		WhyNow:         "Merged yesterday",
		ProposedAction: "gtmux reap wt-9",
	}
	first, err := hqProposalCreateWithAdvice(in, now)
	if err != nil {
		t.Fatalf("first hqProposalCreateWithAdvice: %v", err)
	}
	if first.AdviceID == "" {
		t.Fatal("expected first proposal to link auto-created advice")
	}

	// Second call with the same ID must fail with ErrConflict and leave ZERO new open advice.
	if _, err := hqProposalCreateWithAdvice(in, now+10); !errors.Is(err, hqworkspace.ErrConflict) {
		t.Fatalf("second hqProposalCreateWithAdvice err = %v, want ErrConflict", err)
	}
	allAdvice, err := advice.List()
	if err != nil {
		t.Fatalf("advice.List: %v", err)
	}
	openCount := 0
	mootCount := 0
	for _, a := range allAdvice {
		if a.Open() {
			openCount++
		} else if a.Outcome == advice.Moot {
			mootCount++
		}
	}
	if openCount != 1 || mootCount != 1 {
		t.Fatalf("expected 1 open (first) and 1 moot (rolled back) advice, got open=%d moot=%d all=%+v", openCount, mootCount, allAdvice)
	}
}
