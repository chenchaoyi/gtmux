package codexbridge

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestC2GC001HeartbeatSuppressesSingleTransientBusyAndLogsRealAttempts(t *testing.T) {
	b, _, clock, _ := recoveryFixture(t)
	b.attachment.SessionID = "root"
	b.attachment.Loc = "main:0.0"

	type entry struct {
		kind     string
		err      string
		attempts int
	}
	var reports []entry
	b.report = func(kind string, err error, attempts int) {
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		reports = append(reports, entry{kind: kind, err: msg, attempts: attempts})
	}

	// Establish a recent successful heartbeat within the 5s freshness window.
	b.refresh = func(f resume.CodexFrontend) (resume.CodexFrontend, error) { return f, nil }
	b.tick()
	if len(reports) != 0 {
		t.Fatalf("unexpected report on healthy tick: %+v", reports)
	}

	// Single transient publication-busy tick 1s later must stay quiet and recover silently.
	*clock = clock.Add(time.Second)
	b.refresh = func(f resume.CodexFrontend) (resume.CodexFrontend, error) {
		return f, &resume.FrontendLeaseBusyError{Attempts: 6}
	}
	b.tick()
	if len(reports) != 0 {
		t.Fatalf("single transient publication-busy within freshness window should be suppressed, got %+v", reports)
	}

	*clock = clock.Add(time.Second)
	b.refresh = func(f resume.CodexFrontend) (resume.CodexFrontend, error) { return f, nil }
	b.tick()
	if len(reports) != 0 {
		t.Fatalf("recovery after suppressed single busy tick should stay quiet, got %+v", reports)
	}

	// Two consecutive publication-busy ticks must emit WARN with real non-zero attempts.
	*clock = clock.Add(time.Second)
	b.refresh = func(f resume.CodexFrontend) (resume.CodexFrontend, error) {
		return f, &resume.FrontendLeaseBusyError{Attempts: 6}
	}
	b.tick()
	if len(reports) != 0 {
		t.Fatalf("first busy tick after recovery should still be quiet, got %+v", reports)
	}
	*clock = clock.Add(time.Second)
	b.tick()
	if len(reports) != 1 {
		t.Fatalf("second consecutive publication-busy tick must warn, got %+v", reports)
	}
	if reports[0].kind != "heartbeat" || reports[0].attempts != 12 || !strings.Contains(reports[0].err, "publication-busy") || !strings.Contains(reports[0].err, "consecutive=2") {
		t.Fatalf("unexpected busy warning report: %+v", reports[0])
	}

	// Recovery after a warned failure emits ready with the real accumulated count.
	*clock = clock.Add(time.Second)
	b.refresh = func(f resume.CodexFrontend) (resume.CodexFrontend, error) { return f, nil }
	b.tick()
	if len(reports) != 2 || reports[1].kind != "ready" || reports[1].attempts != 12 {
		t.Fatalf("expected ready recovery with attempts=12, got %+v", reports)
	}

	// A single publication-busy tick once past the quiet window (near 5s expiry) warns immediately.
	*clock = clock.Add(4 * time.Second)
	b.refresh = func(f resume.CodexFrontend) (resume.CodexFrontend, error) {
		return f, state.ErrLeaseHeld
	}
	b.tick()
	if len(reports) != 3 || reports[2].kind != "heartbeat" || reports[2].attempts < 1 {
		t.Fatalf("stale-window publication-busy must warn immediately with attempts >= 1, got %+v", reports)
	}
}

func TestC2GC001HeartbeatJitterBoundsAndCancellation(t *testing.T) {
	low := jitteredHeartbeatDelay(time.Second, 0)
	mid := jitteredHeartbeatDelay(time.Second, 0.5)
	high := jitteredHeartbeatDelay(time.Second, 1)
	if low != 900*time.Millisecond || mid != time.Second || high != 1100*time.Millisecond {
		t.Fatalf("unexpected jitter delays: low=%v mid=%v high=%v", low, mid, high)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ch := newHeartbeatTicks(ctx, 10*time.Millisecond)
	select {
	case _, ok := <-ch:
		if !ok {
			t.Fatal("heartbeat channel closed before first tick")
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("timed out waiting for jittered heartbeat tick")
	}
	cancel()
	select {
	case _, ok := <-ch:
		if ok {
			// Drain at most one buffered tick then expect close.
			select {
			case _, ok2 := <-ch:
				if ok2 {
					t.Fatal("heartbeat ticker did not stop after cancel")
				}
			case <-time.After(200 * time.Millisecond):
				t.Fatal("heartbeat ticker channel did not close after cancel")
			}
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("heartbeat ticker goroutine did not exit on cancel")
	}
}
