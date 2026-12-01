package hook

import (
	"bytes"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/launchhost"
	"github.com/chenchaoyi/gtmux/internal/notify"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// TER-001: StopFailure hook persists turn-error summary, clears it on subsequent
// prompt/stop/interrupt, and emits a burst-gated desktop attention notification
// for worker panes.
func TestTER001_StopFailurePersistsTurnErrorAndBurstGatesDesktopAttention(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	t.Setenv("TMUX_PANE", "%7")

	origStdout := agyHookStdout
	origStart := startHookWorker
	origSend := sendDesktopNotification
	defer func() {
		agyHookStdout = origStdout
		startHookWorker = origStart
		sendDesktopNotification = origSend
	}()

	startHookWorker = func([]string, []byte, launchhost.Evidence, launchhost.AgentProcess) bool { return false }
	var buf bytes.Buffer
	agyHookStdout = &buf

	var sent []notify.Options
	sendDesktopNotification = func(o notify.Options) {
		sent = append(sent, o)
	}

	// Start a normal turn first so the pane has an active marker.
	prePayload := `{"conversationId":"agy-err-1","cwd":"/tmp/site","invocationNum":1,"hookEventName":"PreInvocation","lastUserInput":"Build landing page"}`
	if rc := Run(strings.NewReader(prePayload), []string{"--agent", "agy", "PreInvocation"}); rc != 0 {
		t.Fatalf("PreInvocation rc = %d, want 0", rc)
	}

	// First StopFailure persists turn-outcome=error + turn-error summary and fires one attention alert.
	errPayload := `{"conversationId":"agy-err-1","cwd":"/tmp/site","terminationReason":"ERROR","error":"NOT_FOUND (code 404): Requested entity was not found."}`
	buf.Reset()
	if rc := Run(strings.NewReader(errPayload), []string{"--agent", "agy", "Stop"}); rc != 0 {
		t.Fatalf("first StopFailure rc = %d, want 0", rc)
	}

	if got := state.ReadMarker(state.TurnOutcomePath("%7")); got != "error" {
		t.Fatalf("turn-outcome = %q, want error", got)
	}
	errSummary := state.ReadMarker(state.TurnErrorPath("%7"))
	if !strings.Contains(errSummary, "NOT_FOUND (code 404)") {
		t.Fatalf("turn-error = %q, want 404 summary", errSummary)
	}
	if len(sent) != 1 {
		t.Fatalf("desktop notifications after first StopFailure = %d, want 1 (%+v)", len(sent), sent)
	}
	if sent[0].Kind != "attention" || sent[0].Pane != "%7" || !strings.Contains(sent[0].Message, "NOT_FOUND (code 404)") {
		t.Fatalf("unexpected attention notification = %+v", sent[0])
	}

	// Duplicate StopFailure inside the burst window must NOT enqueue a second desktop notification.
	buf.Reset()
	if rc := Run(strings.NewReader(errPayload), []string{"--agent", "agy", "Stop"}); rc != 0 {
		t.Fatalf("second StopFailure rc = %d, want 0", rc)
	}
	if len(sent) != 1 {
		t.Fatalf("desktop notifications after duplicate StopFailure = %d, want 1 (burst-gated)", len(sent))
	}

	// A new user prompt clears both turn-outcome and turn-error markers.
	buf.Reset()
	nextPrompt := `{"conversationId":"agy-err-1","cwd":"/tmp/site","invocationNum":1,"hookEventName":"PreInvocation","lastUserInput":"continue"}`
	if rc := Run(strings.NewReader(nextPrompt), []string{"--agent", "agy", "PreInvocation"}); rc != 0 {
		t.Fatalf("next PreInvocation rc = %d, want 0", rc)
	}
	if state.Exists(state.TurnOutcomePath("%7")) {
		t.Fatal("UserPromptSubmit did not clear turn-outcome marker")
	}
	if state.Exists(state.TurnErrorPath("%7")) {
		t.Fatal("UserPromptSubmit did not clear turn-error marker")
	}
}
