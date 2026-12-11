package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/advice"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/mine"
	"github.com/chenchaoyi/gtmux/internal/server"
)

func captureOutput(t *testing.T, fn func()) (stdout, stderr string) {
	t.Helper()
	origOut, origErr := os.Stdout, os.Stderr
	rOut, wOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	rErr, wErr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout, os.Stderr = wOut, wErr
	defer func() {
		os.Stdout, os.Stderr = origOut, origErr
	}()
	fn()
	_ = wOut.Close()
	_ = wErr.Close()
	var bufOut, bufErr bytes.Buffer
	_, _ = io.Copy(&bufOut, rOut)
	_, _ = io.Copy(&bufErr, rErr)
	_ = rOut.Close()
	_ = rErr.Close()
	return bufOut.String(), bufErr.String()
}

func TestSCV001ReconcileExpiredProposalAdvicePreservesTakenAndWrapsBadRequest(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	now := int64(1_800_000_000)

	// Create an already-taken advice linked to an expired proposal: reconcile must NOT overwrite Taken with Moot.
	takenID, err := advice.Give("Fix flake", "CI red", "momentum", now-7200)
	if err != nil {
		t.Fatalf("Give: %v", err)
	}
	if err := advice.Mark(takenID, advice.Taken, "approved", now-3600); err != nil {
		t.Fatalf("Mark taken: %v", err)
	}
	openID, err := advice.Give("Clean worktree", "merged", "hygiene", now-7200)
	if err != nil {
		t.Fatalf("Give open: %v", err)
	}
	st := workspaceStore()
	if _, err := st.CreateProposal(hqworkspace.ProposalInput{
		Category:       hqworkspace.ProposalCategoryMomentum,
		Summary:        "Fix flake",
		WhyNow:         "CI red",
		ProposedAction: "fix",
		AutonomyLevel:  "L1",
		Reversibility:  hqworkspace.ProposalReversible,
		ExpiresAt:      now - 3600,
		AdviceID:       takenID,
	}, now-7200); err != nil {
		t.Fatalf("CreateProposal 1: %v", err)
	}
	if _, err := st.CreateProposal(hqworkspace.ProposalInput{
		Category:       hqworkspace.ProposalCategoryHygiene,
		Summary:        "Clean worktree",
		WhyNow:         "merged",
		ProposedAction: "reap",
		AutonomyLevel:  "L1",
		Reversibility:  hqworkspace.ProposalReversible,
		ExpiresAt:      now - 3600,
		AdviceID:       openID,
	}, now-7200); err != nil {
		t.Fatalf("CreateProposal 2: %v", err)
	}

	reconcileExpiredProposalAdvice(now)
	live, err := advice.List()
	if err != nil {
		t.Fatalf("advice.List: %v", err)
	}
	byID := map[string]advice.Advice{}
	for _, a := range live {
		byID[a.ID] = a
	}
	if byID[takenID].Outcome != advice.Taken {
		t.Fatalf("taken advice was overwritten to %q", byID[takenID].Outcome)
	}
	if byID[openID].Outcome != advice.Moot {
		t.Fatalf("open advice on expired proposal = %q, want moot", byID[openID].Outcome)
	}

	// Validation errors from hqCalibrationOverrideJSON / hqCalibrationOmissionJSON wrap server.ErrBadRequest.
	if _, err := hqCalibrationOverrideJSON(server.HQCalibrationOverrideRequest{About: "hygiene", Mode: "bogus"}); !errors.Is(err, server.ErrBadRequest) {
		t.Fatalf("expected server.ErrBadRequest on invalid mode, got %v", err)
	}
	if _, err := hqCalibrationOmissionJSON(server.HQCalibrationOmissionRequest{What: "Missed", Harm: "extreme"}); !errors.Is(err, server.ErrBadRequest) {
		t.Fatalf("expected server.ErrBadRequest on invalid harm, got %v", err)
	}
}

func TestSCV004CLIHelpAdviceGateAndCalibrationArgParsing(t *testing.T) {
	defer i18n.SetLang("en")
	i18n.SetLang("en")
	home := t.TempDir()
	t.Setenv("HOME", home)
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	// helpdata includes --expire-stale and --days on advice.
	var hasExpireStale, hasDays bool
	for _, c := range helpCommands {
		if c.Name == "advice" {
			for _, f := range c.Flags {
				if f.Name == "--expire-stale" {
					hasExpireStale = true
				}
				if f.Name == "--days N" {
					hasDays = true
				}
			}
		}
	}
	if !hasExpireStale || !hasDays {
		t.Fatalf("commandCatalog[advice] missing --expire-stale (%v) or --days N (%v)", hasExpireStale, hasDays)
	}

	// advice --expire-stale outside HQ home fails the HQ-home gate.
	outside := t.TempDir()
	if err := os.Chdir(outside); err != nil {
		t.Fatal(err)
	}
	_, stderrOut := captureOutput(t, func() {
		if rc := CmdAdvice([]string{"--expire-stale", "--days=3"}); rc == 0 {
			t.Fatalf("expected CmdAdvice --expire-stale outside HQ home to fail gate")
		}
	})
	if strings.TrimSpace(stderrOut) == "" {
		t.Fatalf("expected HQ gate message on stderr")
	}

	// Inside HQ home, --expire-stale --days=3 --json succeeds and parses equals syntax.
	hqDir := filepath.Dir(advice.Path())
	if err := os.MkdirAll(hqDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(hqDir); err != nil {
		t.Fatal(err)
	}
	outJSON, _ := captureOutput(t, func() {
		if rc := CmdAdvice([]string{"--expire-stale", "--days=3", "--json"}); rc != 0 {
			t.Fatalf("expected CmdAdvice --expire-stale --days=3 --json inside HQ home to succeed, rc=%d", rc)
		}
	})
	var exp struct {
		Expired int `json:"expired"`
		Days    int `json:"days"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(outJSON)), &exp); err != nil || exp.Days != 3 {
		t.Fatalf("unexpected --expire-stale --days=3 JSON output: %q err=%v", outJSON, err)
	}

	// hq calibration rejects extra positional args cleanly without raw Go flag dump.
	for _, args := range [][]string{
		{"status", "extra-arg"},
		{"override", "--about", "hygiene", "--mode", "quiet", "extra-arg"},
		{"omission", "--what", "missed", "extra-arg"},
		{"status", "--bogus"},
	} {
		_, errText := captureOutput(t, func() {
			if rc := cmdHQCalibration(args); rc == 0 {
				t.Fatalf("expected cmdHQCalibration(%v) to fail", args)
			}
		})
		if strings.Contains(errText, "Usage of hq calibration") {
			t.Fatalf("cmdHQCalibration(%v) leaked raw Go flag usage: %q", args, errText)
		}
	}

	// override prints normalized canonical about -> mode.
	outMute, _ := captureOutput(t, func() {
		if rc := cmdHQCalibration([]string{"override", "--about", "Hygiene", "--mode", "mute"}); rc != 0 {
			t.Fatalf("override mute failed rc=%d", rc)
		}
	})
	if !strings.Contains(outMute, "hygiene -> quiet") {
		t.Fatalf("expected normalized 'hygiene -> quiet', got %q", outMute)
	}
	outAuto, _ := captureOutput(t, func() {
		if rc := cmdHQCalibration([]string{"override", "--about", "Hygiene", "--mode", ""}); rc != 0 {
			t.Fatalf("override empty mode failed rc=%d", rc)
		}
	})
	if !strings.Contains(outAuto, "hygiene -> auto") {
		t.Fatalf("expected normalized 'hygiene -> auto', got %q", outAuto)
	}
}

func TestR3H001_InsightsMachineHeadsExcludesHumanActors(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	records := []events.Record{
		{Event: events.AuditEventSend, Pane: "%1", Actor: "hq", Summary: "landed: hq automated dispatch"},
		{Event: events.AuditEventSend, Pane: "%2", Actor: "agent:%9", Summary: "landed: peer agent relay dispatch"},
		{Event: events.AuditEventSend, Pane: "%3", Actor: "user", Summary: "landed: screenshot editor human prompt"},
		{Event: events.AuditEventSend, Pane: "%4", Actor: "terminal:ttys001", Summary: "landed: cli manual human prompt"},
		{Event: events.AuditEventSend, Pane: "%5", Actor: "phone:ios-1", Summary: "landed: phone app human prompt"},
		{Event: events.AuditEventSend, Pane: "%6", Actor: "browser:web-1", Summary: "landed: web browser human prompt"},
	}
	for _, r := range records {
		events.Append(r)
	}

	heads := insightsMachineHeads()
	for _, wantMachine := range []string{"hq automated dispatch", "peer agent relay dispatch"} {
		if !heads[mine.HeadKey(wantMachine)] {
			t.Errorf("expected non-human dispatch %q in insightsMachineHeads, got %+v", wantMachine, heads)
		}
	}
	for _, wantHuman := range []string{
		"screenshot editor human prompt",
		"cli manual human prompt",
		"phone app human prompt",
		"web browser human prompt",
	} {
		if heads[mine.HeadKey(wantHuman)] {
			t.Errorf("human send %q must NOT be in insightsMachineHeads", wantHuman)
		}
	}
}
