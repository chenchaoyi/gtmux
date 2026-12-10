package app

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/advice"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func captureP5Stdout(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = orig }()
	fn()
	_ = w.Close()
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return buf.String()
}

func TestPHP5004_CLIAdviceHarmOmissionTallyAndProposalHarmFlag(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("GTMUX_LANG", "en")
	if err := os.MkdirAll(state.HQHome(), 0o755); err != nil {
		t.Fatal(err)
	}
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(state.HQHome()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	// Seed 5 declined advice items in "ci-watch" then record a verified high-harm omission via CLI.
	now := int64(1_800_000_000)
	origNow := advice.Now
	advice.Now = func() int64 { return now }
	defer func() { advice.Now = origNow }()

	for i := 0; i < 5; i++ {
		if code := CmdAdvice([]string{"Check CI", "--about", "ci-watch", "--harm", "medium"}); code != 0 {
			t.Fatalf("CmdAdvice give #%d exit=%d", i, code)
		}
		live, _ := advice.List()
		id := live[len(live)-1].ID
		if code := CmdAdvice([]string{id, "--declined", "--words", "not now"}); code != 0 {
			t.Fatalf("CmdAdvice mark #%d exit=%d", i, code)
		}
	}
	if code := CmdAdvice([]string{"--omission", "Missed main branch build break", "--about", "ci-watch", "--harm", "high", "--why", "user fixed manually"}); code != 0 {
		t.Fatalf("CmdAdvice --omission exit=%d", code)
	}

	// Verify human tally surfaces omission count and [recovered] status.
	humanOut := captureP5Stdout(t, func() {
		if code := CmdAdvice([]string{"--tally"}); code != 0 {
			t.Fatalf("CmdAdvice --tally exit=%d", code)
		}
	})
	if !strings.Contains(humanOut, "1 omissions") || !strings.Contains(humanOut, "recovered") {
		t.Fatalf("expected omissions and recovered tag in tally output, got:\n%s", humanOut)
	}

	// Verify JSON tally preserves top-level fields and emits Phase 5 AboutStats fields.
	jsonOut := captureP5Stdout(t, func() {
		if code := CmdAdvice([]string{"--tally", "--json"}); code != 0 {
			t.Fatalf("CmdAdvice --tally --json exit=%d", code)
		}
	})
	var parsed struct {
		Omissions int                 `json:"omissions"`
		ByAbout   []advice.AboutStats `json:"byAbout"`
	}
	if err := json.Unmarshal([]byte(jsonOut), &parsed); err != nil {
		t.Fatalf("unmarshal tally json failed: %v\n%s", err, jsonOut)
	}
	if parsed.Omissions != 1 || len(parsed.ByAbout) != 1 || !parsed.ByAbout[0].ThrottleRecovered || parsed.ByAbout[0].HarmMissed != advice.HarmWeightHigh {
		t.Fatalf("unexpected tally json: %+v", parsed)
	}

	// Verify `gtmux hq proposals create --harm high` persists harm_tier and ranks ahead of low.
	if err := cmdHQProposalsCreate([]string{
		"--category", hqworkspace.ProposalCategoryHygiene,
		"--summary", "Clean old logs",
		"--why-now", "Routine tidy",
		"--action", "rm logs",
		"--harm", "low",
	}); err != nil {
		t.Fatalf("cmdHQProposalsCreate low failed: %v", err)
	}
	if err := cmdHQProposalsCreate([]string{
		"--category", hqworkspace.ProposalCategoryNeglect,
		"--summary", "Resolve failing release gate",
		"--why-now", "Blocks shipment",
		"--action", "inspect gate",
		"--harm", "high",
	}); err != nil {
		t.Fatalf("cmdHQProposalsCreate high failed: %v", err)
	}
	listOut := captureP5Stdout(t, func() {
		if err := cmdHQProposalsList(nil); err != nil {
			t.Fatalf("cmdHQProposalsList failed: %v", err)
		}
	})
	highIdx := strings.Index(listOut, "Resolve failing release gate")
	lowIdx := strings.Index(listOut, "Clean old logs")
	if highIdx < 0 || lowIdx < 0 || highIdx > lowIdx || !strings.Contains(listOut, "high-harm") {
		t.Fatalf("expected high-harm proposal ranked first with tag, got:\n%s", listOut)
	}
}
