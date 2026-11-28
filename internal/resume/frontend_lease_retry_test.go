package resume

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"github.com/chenchaoyi/gtmux/internal/codexterminal"
	"github.com/chenchaoyi/gtmux/internal/launchhost"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func boundRetryFixture(t *testing.T) CodexFrontend {
	t.Helper()
	f, _ := frontendFixture(t)
	f, err := BindCodexFrontend(f, "fixture-root")
	if err != nil {
		t.Fatal(err)
	}
	pane, observe, process := frontendLaunchPane, frontendLaunchObserve, frontendLaunchProcess
	write, clock := frontendRetryWrite, frontendRetryWallMillis
	t.Cleanup(func() {
		frontendLaunchPane, frontendLaunchObserve, frontendLaunchProcess = pane, observe, process
		frontendRetryWrite, frontendRetryWallMillis = write, clock
	})
	frontendLaunchPane = func(context.Context, string) (codexterminal.Pane, bool) {
		return codexterminal.Pane{ID: f.Pane, Loc: f.Loc, Cwd: f.Cwd, PID: f.PanePID, TTY: f.TTY}, true
	}
	frontendLaunchObserve = func(context.Context, codexterminal.Pane, int, int, int) codexterminal.Observation {
		return codexterminal.Observation{
			Client:    codexterminal.Client{PID: f.PID, Start: f.ClientStart, RootStart: f.RootStart, TTY: f.TTY},
			Ancestors: []int{f.PID, f.BridgePID, f.PanePID},
		}
	}
	frontendLaunchProcess = func(_ context.Context, pid int) (launchhost.AgentProcess, bool) {
		return frontendProcess(pid)
	}
	return f
}

func retryFixtureBytes(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCBH002RetryRechecksBeforeAtomicReplacement(t *testing.T) {
	for _, mode := range []string{"fresh", "slow-valid-probe", "expires-at-rename", "expired", "wall-backwards", "deadline", "cancel", "index", "receipt", "birth", "tty", "location", "backend", "cancel-after-rename", "owner-replaced-after-rename"} {
		t.Run(mode, func(t *testing.T) {
			f := boundRetryFixture(t)
			receiptPath, indexPath := frontendPath(f.Instance), fileFor(f.Loc)
			index := retryFixtureBytes(t, indexPath)
			receipt := retryFixtureBytes(t, receiptPath)
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				var age int64 = 1
				frontendRetryWallMillis = func() int64 { return f.UpdatedAt + age }
				originalPane, originalObserve, originalProcess := frontendLaunchPane, frontendLaunchObserve, frontendLaunchProcess
				if mode == "slow-valid-probe" {
					frontendLaunchPane = func(ctx context.Context, id string) (codexterminal.Pane, bool) {
						time.Sleep(120 * time.Millisecond)
						return originalPane(ctx, id)
					}
				}
				frontendRetryWrite = func(path string, next any, check func() error) error {
					err := writeBindingJSONChecked(path, next, func() error {
						switch mode {
						case "fresh":
							age = 4999
						case "expires-at-rename":
							age = 5000
						case "expired":
							age = 5001
						case "wall-backwards":
							age = -1
						case "deadline":
							time.Sleep(350 * time.Millisecond)
						case "cancel":
							cancel()
						case "index":
							record := frontendRecord(f)
							record.HomeID = "other-home"
							if err := writeBindingJSON(indexPath, record); err != nil {
								t.Fatal(err)
							}
						case "receipt":
							replacement := f
							replacement.UpdatedAt += 2
							if err := writeBindingJSON(receiptPath, replacement); err != nil {
								t.Fatal(err)
							}
						case "birth", "tty":
							frontendLaunchObserve = func(ctx context.Context, p codexterminal.Pane, child, bridge, peer int) codexterminal.Observation {
								o := originalObserve(ctx, p, child, bridge, peer)
								if mode == "birth" {
									o.Start = "changed"
								} else {
									o.TTY = "different-tty"
								}
								return o
							}
						case "location":
							frontendLaunchPane = func(ctx context.Context, id string) (codexterminal.Pane, bool) {
								pane, ok := originalPane(ctx, id)
								pane.Loc = "other:0.0"
								return pane, ok
							}
						case "backend":
							frontendLaunchProcess = func(ctx context.Context, pid int) (launchhost.AgentProcess, bool) {
								p, ok := originalProcess(ctx, pid)
								if pid == f.BackendPID {
									p.Start = "reused-backend"
								}
								return p, ok
							}
						}
						return check()
					})
					if mode == "owner-replaced-after-rename" {
						replacement := f
						replacement.Sequence++
						replacement.UpdatedAt += 2
						if err := writeBindingJSON(receiptPath, replacement); err != nil {
							t.Fatal(err)
						}
					}
					if mode == "cancel-after-rename" || mode == "owner-replaced-after-rename" {
						cancel()
					}
					return err
				}
				next, err := RetryCodexFrontendHeartbeat(ctx, f, time.Now().Add(350*time.Millisecond))
				switch mode {
				case "fresh", "slow-valid-probe":
					want := f
					want.UpdatedAt++
					if next != want || err != nil {
						t.Fatalf("fresh exact retry did not renew: %v", err)
					}
				case "cancel-after-rename":
					_, statErr := os.Stat(receiptPath)
					rec, indexed := Load(f.Loc)
					if !errors.Is(err, context.Canceled) || !errors.Is(statErr, os.ErrNotExist) || !indexed || !rec.FrontendRetired || rec.SessionID != f.SessionID {
						t.Fatal("a committed publication raced with disconnect without exact retirement")
					}
				case "owner-replaced-after-rename":
					saved, ok := readStoredFrontend(f.Instance)
					if !errors.Is(err, context.Canceled) || !ok || saved.Retired || saved.Sequence != f.Sequence+1 {
						t.Fatal("disconnect retired a replaced connection owner")
					}
				default:
					if err == nil || next != f {
						t.Fatal("retry published after its proof changed")
					}
					if mode != "receipt" && !bytes.Equal(receipt, retryFixtureBytes(t, receiptPath)) {
						t.Fatal("refused retry changed the original receipt")
					}
				}
				if mode == "receipt" {
					if saved, ok := readFrontend(f.Instance); !ok || saved.UpdatedAt != f.UpdatedAt+2 {
						t.Fatal("retry overwrote the intervening receipt")
					}
				}
				if mode != "index" && mode != "cancel-after-rename" && !bytes.Equal(index, retryFixtureBytes(t, indexPath)) {
					t.Fatal("retry changed the association index")
				}
				lease, err := state.TryLease("codex-frontend-binding")
				if err != nil {
					t.Fatal("the retry did not release the shared lease:", err)
				}
				_ = lease.Close()
			})
		})
	}
}

func TestCBH002RetryProbeHasOneCancellableBudget(t *testing.T) {
	f := boundRetryFixture(t)
	receipt := retryFixtureBytes(t, frontendPath(f.Instance))
	frontendRetryWallMillis = func() int64 { return f.UpdatedAt + 1 }
	synctest.Test(t, func(t *testing.T) {
		frontendLaunchPane = func(ctx context.Context, _ string) (codexterminal.Pane, bool) {
			<-ctx.Done()
			return codexterminal.Pane{}, false
		}
		start := time.Now()
		next, err := RetryCodexFrontendHeartbeat(context.Background(), f, start.Add(350*time.Millisecond))
		if !errors.Is(err, context.DeadlineExceeded) || next != f || time.Since(start) != 350*time.Millisecond {
			t.Fatalf("probe exceeded the shared deadline: %v after %v", err, time.Since(start))
		}
		if !bytes.Equal(receipt, retryFixtureBytes(t, frontendPath(f.Instance))) {
			t.Fatal("timed-out probe changed the receipt")
		}
	})
}

func TestCBH001CleanupAndRenewalShareThePublicationLease(t *testing.T) {
	f := boundRetryFixture(t)
	retired := f
	retired.Instance, retired.SessionID, retired.Loc = "1123456789abcdef0123456789abcdef", "retired-root", "retired:0.0"
	retired.Retired = true
	retired.StartedAt, retired.UpdatedAt = f.StartedAt-120000, f.UpdatedAt-120000
	if err := writeBindingJSON(frontendPath(retired.Instance), retired); err != nil {
		t.Fatal(err)
	}
	if err := Save(retired.Loc, frontendRecord(retired)); err != nil {
		t.Fatal(err)
	}
	before := retryFixtureBytes(t, frontendPath(f.Instance))
	retiredBefore := retryFixtureBytes(t, frontendPath(retired.Instance))
	retiredIndex := retryFixtureBytes(t, fileFor(retired.Loc))
	held, err := state.TryLease("codex-frontend-binding")
	if err != nil {
		t.Fatal(err)
	}
	PruneCodexFrontends(time.Now())
	_ = held.Close()
	if !bytes.Equal(retiredBefore, retryFixtureBytes(t, frontendPath(retired.Instance))) ||
		!bytes.Equal(retiredIndex, retryFixtureBytes(t, fileFor(retired.Loc))) {
		t.Fatal("cleanup changed state without the lease")
	}

	reached, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	write := frontendRetirementWrite
	frontendRetirementWrite = func(path string, value any) error {
		if path == fileFor(retired.Loc) {
			close(reached)
			<-release
		}
		return write(path, value)
	}
	released := false
	defer func() {
		if !released {
			close(release)
		}
		<-done
		frontendRetirementWrite = write
	}()
	started := time.Now()
	go func() {
		defer close(done)
		PruneCodexFrontends(time.Now())
	}()
	select {
	case <-reached:
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup did not reach its index write")
	}
	writerEntered := time.Now()
	frontendRetryWallMillis = func() int64 { return f.UpdatedAt + 1 }
	if _, err := RefreshCodexFrontend(f); !errors.Is(err, state.ErrLeaseHeld) {
		t.Fatal("normal publisher did not observe the cleanup lease:", err)
	}
	if _, err := RetryCodexFrontendHeartbeat(context.Background(), f, time.Now().Add(350*time.Millisecond)); !errors.Is(err, state.ErrLeaseHeld) {
		t.Fatal("extra publisher did not observe the cleanup lease:", err)
	}
	if !bytes.Equal(before, retryFixtureBytes(t, frontendPath(f.Instance))) {
		t.Fatal("a refused publisher changed the live receipt")
	}
	close(release)
	released = true
	<-done
	t.Logf("cleanup acquisition-to-release bracket: %v to %v", time.Since(writerEntered), time.Since(started))
	rec, ok := Load(retired.Loc)
	if _, err := os.Stat(frontendPath(retired.Instance)); !errors.Is(err, os.ErrNotExist) || !ok || !rec.FrontendRetired {
		t.Fatal("cleanup failed to remove the eligible receipt and retire its exact index")
	}
	next, err := RetryCodexFrontendHeartbeat(context.Background(), f, time.Now().Add(350*time.Millisecond))
	if err != nil || next.SessionID != f.SessionID || next.UpdatedAt <= f.UpdatedAt {
		t.Fatalf("original live producer did not recover after cleanup: %v", err)
	}
}
