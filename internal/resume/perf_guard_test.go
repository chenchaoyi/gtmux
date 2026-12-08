package resume

import (
	"testing"

	"github.com/chenchaoyi/gtmux/internal/launchhost"
)

func TestPerfGuardCodexFrontendReadinessVerifiesBridgePIDOnce(t *testing.T) {
	f, _ := frontendFixture(t)
	f, err := BindCodexFrontend(f, "root-perf")
	if err != nil {
		t.Fatal(err)
	}

	origView := frontendPaneView
	t.Cleanup(func() { frontendPaneView = origView })
	frontendPaneView = func(pane, format string) string {
		if format == "#{session_name}:#{window_index}.#{pane_index}" {
			return f.Loc
		}
		return origView(pane, format)
	}

	origProc := frontendProcess
	t.Cleanup(func() { frontendProcess = origProc })

	bridgeCalls := 0
	backendCalls := 0
	frontendProcess = func(pid int) (launchhost.AgentProcess, bool) {
		switch pid {
		case f.BridgePID:
			bridgeCalls++
		case f.BackendPID:
			backendCalls++
		}
		return origProc(pid)
	}

	got, err := CodexFrontendForPaneReadiness(f.Pane)
	if err != nil || got.Instance != f.Instance {
		t.Fatalf("CodexFrontendForPaneReadiness = (%+v, %v), want live %q", got, err, f.Instance)
	}
	if bridgeCalls != 1 {
		t.Fatalf("BridgePID inspected %d times in one readiness check, want 1", bridgeCalls)
	}
	if backendCalls != 1 {
		t.Fatalf("BackendPID inspected %d times in one readiness check, want 1", backendCalls)
	}
}
