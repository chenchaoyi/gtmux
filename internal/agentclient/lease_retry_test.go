package agentclient

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestC2GC003PublishAndClaimRetryTransientLeaseAndCancelPending(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := time.Now()
	a := Attachment{
		Version: ProtocolVersion, Agent: "codex", Client: "codex", Pane: "%9",
		PID: 101, Instance: strings.Repeat("a", 32), HomeID: "synthetic-home",
		SessionID: "root-a", InputReady: true, NativeSession: true,
	}

	// 1. PublishContext retries transient terminal-input lease contention.
	intent, err := StageInput(a, "synthetic-publish", "lease-retry-1", false, now)
	if err != nil {
		t.Fatal(err)
	}
	lease, err := state.TryLease("terminal-input")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(25 * time.Millisecond)
		_ = lease.Close()
	}()
	req, err := intent.PublishContext(context.Background(), now)
	if err != nil {
		t.Fatalf("PublishContext failed under brief lease contention: %v", err)
	}

	// 2. ClaimNativeContext retries transient terminal-input lease contention.
	lease2, err := state.TryLease("terminal-input")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(25 * time.Millisecond)
		_ = lease2.Close()
	}()
	if err := ClaimNativeContext(context.Background(), req); err != nil {
		t.Fatalf("ClaimNativeContext failed under brief lease contention: %v", err)
	}

	// 3. CancelPendingNative refuses to remove a claimed request.
	if err := CancelPendingNative(req); !errors.Is(err, ErrInputUncertain) {
		t.Fatalf("CancelPendingNative on claimed request = %v, want ErrInputUncertain", err)
	}

	// 4. Context cancellation aborts waiting on a held lease promptly.
	intent2, err := StageInput(a, "synthetic-cancel", "lease-retry-2", false, now)
	if err != nil {
		t.Fatal(err)
	}
	held, err := state.TryLease("terminal-input")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	if _, err := intent2.PublishContext(ctx, now); !errors.Is(err, context.DeadlineExceeded) {
		_ = held.Close()
		t.Fatalf("expected DeadlineExceeded on held lease, got %v", err)
	}
	_ = held.Close()

	// 5. CancelPendingNative cleanly removes an unclaimed pending request and its index.
	published, err := intent2.PublishContext(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	if err := CancelPendingNative(published); err != nil {
		t.Fatalf("CancelPendingNative on unclaimed pending request failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(InputDir(), published.ID+".pending.json")); !os.IsNotExist(err) {
		t.Fatalf("pending file still present after CancelPendingNative: %v", err)
	}
	if published.IndexKey != "" {
		if _, err := os.Stat(filepath.Join(InputDir(), published.IndexKey+".index.json")); !os.IsNotExist(err) {
			t.Fatalf("index file still present after CancelPendingNative: %v", err)
		}
	}
}
