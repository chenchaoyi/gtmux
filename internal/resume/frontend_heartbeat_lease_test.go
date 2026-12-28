package resume

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestC2GC001RefreshRetriesTransientLeaseContentionAndReportsAttempts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, _ := frontendFixture(t)
		var err error
		if f, err = BindCodexFrontend(f, "root"); err != nil {
			t.Fatal(err)
		}
		prevDelay := frontendLeaseDelay
		frontendLeaseDelay = func() time.Duration { return 5 * time.Millisecond }
		t.Cleanup(func() { frontendLeaseDelay = prevDelay })

		// 1. Lease released after brief contention -> heartbeat succeeds on retry.
		lease, err := state.TryLease("codex-frontend-binding")
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			time.Sleep(12 * time.Millisecond)
			_ = lease.Close()
		}()
		if _, err := RefreshCodexFrontendContext(context.Background(), f); err != nil {
			t.Fatalf("transient lease contention should succeed on retry: %v", err)
		}

		// 2. Lease held across all attempts -> unwraps to state.ErrLeaseHeld and reports real attempts.
		held, err := state.TryLease("codex-frontend-binding")
		if err != nil {
			t.Fatal(err)
		}
		defer held.Close()

		_, err = RefreshCodexFrontendContext(context.Background(), f)
		if !errors.Is(err, state.ErrLeaseHeld) {
			t.Fatalf("expected state.ErrLeaseHeld, got %v", err)
		}
		var busy *FrontendLeaseBusyError
		if !errors.As(err, &busy) || busy.RetryAttempts() != frontendLeaseMaxAttempts {
			t.Fatalf("expected FrontendLeaseBusyError with %d attempts, got %#v", frontendLeaseMaxAttempts, err)
		}

		// 3. Context cancellation exits promptly without exhausting all retries.
		frontendLeaseDelay = func() time.Duration { return 200 * time.Millisecond }
		const deadline = 20 * time.Millisecond
		ctx, cancel := context.WithTimeout(context.Background(), deadline)
		defer cancel()
		start := time.Now()
		_, err = RefreshCodexFrontendContext(ctx, f)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected context.DeadlineExceeded, got %v", err)
		}
		if elapsed := time.Since(start); elapsed != deadline {
			t.Fatalf("canceled lease wait took %v, want %v", elapsed, deadline)
		}
	})
}
