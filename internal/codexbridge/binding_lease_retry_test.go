package codexbridge

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestCBH001LifetimeRenewsAcrossSharedLeaseCollisions(t *testing.T) {
	for _, mode := range []string{"short", "disabled", "alternating-overlap", "starved-overlap"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			synctest.Test(t, func(t *testing.T) {
				type producer struct {
					ticks           chan time.Time
					regular, writes int
					last            time.Time
					gap             time.Duration
					delay           time.Duration
					held            []time.Duration
				}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				start := time.Now()
				overlap := mode == "alternating-overlap" || mode == "starved-overlap"
				var producers [2]*producer
				for i := range producers {
					current := &producer{ticks: make(chan time.Time, 1), last: start}
					attachment := resume.CodexFrontend{Instance: fmt.Sprintf("fixture-%d", i), SessionID: fmt.Sprintf("root-%d", i), UpdatedAt: start.UnixMilli()}
					binding := newFrontendBinding(attachment, func() bool { return true }, nil)
					binding.end = func(resume.CodexFrontend) {}
					binding.retryDisabled = mode == "disabled"
					binding.retryDelay = func() time.Duration { return current.delay }
					refresh := func(f resume.CodexFrontend, deadline time.Time) (resume.CodexFrontend, error) {
						if deadline.IsZero() {
							current.regular++
						}
						lease, err := state.TryLease("codex-frontend-binding")
						if err != nil {
							return f, err
						}
						acquired := time.Now()
						defer func() {
							if err := lease.Close(); err != nil {
								t.Error(err)
							}
							if !deadline.IsZero() {
								current.held = append(current.held, time.Since(acquired))
							}
						}()
						if overlap && !deadline.IsZero() {
							time.Sleep(120 * time.Millisecond)
						}
						now := time.Now()
						if !deadline.IsZero() && !now.Before(deadline) {
							return f, context.DeadlineExceeded
						}
						if f.Instance != attachment.Instance || f.SessionID != attachment.SessionID {
							t.Error("renewal changed the producer identity")
						}
						current.gap = max(current.gap, now.Sub(current.last))
						current.last, current.writes = now, current.writes+1
						f.UpdatedAt = now.UnixMilli()
						return f, nil
					}
					binding.refresh = func(f resume.CodexFrontend) (resume.CodexFrontend, error) { return refresh(f, time.Time{}) }
					binding.retryRefresh = refresh
					ended := make(chan error, 2)
					closer := bindingLifetimeCloser(func() error { ended <- nil; return nil })
					go runFrontendLifetime(ctx, current.ticks, closer, closer, ended, binding)
					producers[i] = current
				}
				for i := range 19 {
					time.Sleep(time.Until(start.Add(time.Duration(i+1) * time.Second)))
					lease, err := state.TryLease("codex-frontend-binding")
					if err != nil {
						t.Fatal(err)
					}
					first := 0
					if mode == "alternating-overlap" {
						first = i % 2
					}
					producers[first].delay, producers[1-first].delay = 75*time.Millisecond, 175*time.Millisecond
					for _, p := range producers {
						p.ticks <- time.Now()
					}
					synctest.Wait()
					if producers[0].regular != i+1 || producers[1].regular != i+1 {
						t.Fatal("both regular ticks must meet the occupied lease")
					}
					time.Sleep(20 * time.Millisecond)
					if err := lease.Close(); err != nil {
						t.Fatal(err)
					}
					third, err := state.TryLease("codex-frontend-binding")
					if err != nil {
						t.Fatal("retry retained the lease while waiting:", err)
					}
					_ = third.Close()
					if overlap {
						time.Sleep(100 * time.Millisecond)
						third, err = state.TryLease("codex-frontend-binding")
						if !errors.Is(err, state.ErrLeaseHeld) {
							_ = third.Close()
							t.Fatal("the third publisher entered an overlapping retry:", err)
						}
					}
					time.Sleep(200 * time.Millisecond)
					synctest.Wait()
					third, err = state.TryLease("codex-frontend-binding")
					if err != nil {
						t.Fatal("retry left the lease locked:", err)
					}
					_ = third.Close()
					for producerID, p := range producers {
						fresh := time.Since(p.last) < resume.CodexFrontendProofTTL
						if mode == "short" || mode == "alternating-overlap" {
							if !fresh {
								t.Fatalf("producer %d lost proof at tick %d", producerID, i)
							}
						}
						if i == 18 && (mode == "disabled" || mode == "starved-overlap" && producerID == 1) && fresh {
							t.Fatalf("producer %d remained fresh without a write", producerID)
						}
					}
				}
				wantWrites := map[string]int{"short": 38, "disabled": 0, "alternating-overlap": 19, "starved-overlap": 19}[mode]
				if producers[0].writes+producers[1].writes != wantWrites {
					t.Fatalf("writes %d + %d, want %d", producers[0].writes, producers[1].writes, wantWrites)
				}
				for _, p := range producers {
					for _, duration := range p.held {
						if overlap && duration != 120*time.Millisecond {
							t.Fatalf("lease held for %v during the controlled overlap", duration)
						}
					}
				}
				if mode == "alternating-overlap" {
					for _, p := range producers {
						if p.gap >= resume.CodexFrontendProofTTL {
							t.Fatalf("renewal gap %v crossed freshness", p.gap)
						}
					}
				}
				for range 20 {
					time.Sleep(time.Second)
					for _, p := range producers {
						p.ticks <- time.Now()
						synctest.Wait()
						if time.Since(p.last) != 0 {
							t.Fatal("ordinary renewal did not recover")
						}
					}
				}
				cancel()
			})
		})
	}
}

func TestCBH002ForwardEOFAbortsPendingRenewal(t *testing.T) {
	for _, side := range []string{"frontend", "backend"} {
		t.Run(side, func(t *testing.T) {
			downClient, down := trustUnixPair(t)
			up, backend := trustUnixPair(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			ended := make(chan error, 2)
			go forwardFrontend(cancel, ended, down, up, func([]byte) {})
			go forwardFrontend(cancel, ended, up, down, func([]byte) {})
			t.Cleanup(func() {
				_ = down.Close()
				_ = up.Close()
				for range 2 {
					select {
					case <-ended:
					case <-time.After(2 * time.Second):
						t.Error("forwarder did not drain")
					}
				}
			})
			b := makeFrontendBinding(ctx, resume.CodexFrontend{SessionID: "root", UpdatedAt: time.Now().UnixMilli()}, func() bool { return true }, nil)
			b.refresh = func(f resume.CodexFrontend) (resume.CodexFrontend, error) { return f, state.ErrLeaseHeld }
			b.retryDelay = func() time.Duration { return 75 * time.Millisecond }
			started, done := make(chan struct{}), make(chan error, 1)
			b.retryRefresh = func(f resume.CodexFrontend, _ time.Time) (resume.CodexFrontend, error) {
				close(started)
				<-b.ctx.Done()
				done <- b.ctx.Err()
				return f, b.ctx.Err()
			}
			if delay := b.tick(); delay != 75*time.Millisecond {
				t.Fatalf("retry was not armed: %v", delay)
			}
			go b.retryHeartbeat()
			select {
			case <-started:
			case <-time.After(2 * time.Second):
				t.Fatal("retry probe did not start")
			}
			if side == "frontend" {
				_ = downClient.Close()
			} else {
				_ = backend.Close()
			}
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("transport EOF ended the probe with %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("transport EOF left the publishing context active")
			}
		})
	}
}
