package codexbridge

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/state"
)

const bindingRecoveryBudget = 30 * time.Second
const bindingRecoveryAttempts = 8
const heartbeatRetryBudget = 350 * time.Millisecond

type pendingRootBinding struct {
	id, cwd  string
	deadline time.Time
	next     time.Time
	attempts int
}

type heartbeatRetry struct {
	attachment resume.CodexFrontend
	deadline   time.Time
}

// The connection serializes observer and heartbeat access here. No method emits
// a protocol frame, searches for a thread, or trusts inherited pane metadata.
type frontendBinding struct {
	mu                   sync.Mutex
	attachment           resume.CodexFrontend
	current              func() bool
	bind                 func(resume.CodexFrontend, string, string) (resume.CodexFrontend, error)
	refresh              func(resume.CodexFrontend) (resume.CodexFrontend, error)
	retryRefresh         func(resume.CodexFrontend, time.Time) (resume.CodexFrontend, error)
	retryDelay           func() time.Duration
	end                  func(resume.CodexFrontend)
	report               func(string, error, int)
	now                  func() time.Time
	pending              *pendingRootBinding
	retry                heartbeatRetry
	retryDisabled        bool
	selectingRoot        bool
	suspended            bool
	closed               bool
	ctx                  context.Context
	cancel               context.CancelFunc
	publish              func(func()) error
	publishRetry         func(time.Time, func()) error
	heartbeatReason      string
	heartbeatWindow      time.Time
	heartbeatReports     int
	heartbeatReported    bool
	lastHeartbeatReport  time.Time
	lastHeartbeatSuccess time.Time
}

func newFrontendBinding(f resume.CodexFrontend, current func() bool, report func(string, error, int)) *frontendBinding {
	return makeFrontendBinding(context.Background(), f, current, report)
}

func makeFrontendBinding(parent context.Context, f resume.CodexFrontend, current func() bool, report func(string, error, int)) *frontendBinding {
	ctx, cancel := context.WithCancel(parent)
	b := &frontendBinding{attachment: f, current: current, ctx: ctx, cancel: cancel, end: resume.EndCodexFrontend, report: report, now: time.Now}
	b.refresh = func(f resume.CodexFrontend) (resume.CodexFrontend, error) {
		return resume.RefreshCodexFrontendContext(ctx, f)
	}
	b.retryRefresh = func(f resume.CodexFrontend, deadline time.Time) (resume.CodexFrontend, error) {
		return resume.RetryCodexFrontendHeartbeat(ctx, f, deadline)
	}
	b.retryDelay = func() time.Duration {
		return time.Duration(75+rand.IntN(101)) * time.Millisecond
	}
	b.bind = func(f resume.CodexFrontend, id, cwd string) (resume.CodexFrontend, error) {
		return resume.BindCodexFrontendContext(ctx, f, id, cwd)
	}
	b.publish = func(commit func()) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !current() {
			return errors.New("frontend connection retired")
		}
		commit()
		return nil
	}
	b.publishRetry = func(_ time.Time, commit func()) error { return b.publish(commit) }
	return b
}

func newConnectionBinding(ctx context.Context, f resume.CodexFrontend, epoch *connectionEpoch, report func(string, error, int)) *frontendBinding {
	b := makeFrontendBinding(ctx, f, func() bool { return epoch.current(f.Sequence) }, report)
	b.publish = func(commit func()) error { return epoch.publish(b.ctx, f.Sequence, commit) }
	b.publishRetry = func(deadline time.Time, commit func()) error {
		// Bound the wait for the epoch without converting a retry-budget expiry
		// into a connection cancellation during the durable write.
		permit, cancel := context.WithDeadline(b.ctx, deadline)
		defer cancel()
		return epoch.publish(permit, f.Sequence, commit)
	}
	return b
}

// A new selection retires an unresolved older root even before its response.
func (b *frontendBinding) selectRoot() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pending = nil
	b.retry = heartbeatRetry{}
	b.selectingRoot = true
}

func (b *frontendBinding) rejectRoot() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.selectingRoot = false
}

func (b *frontendBinding) disableExtraRetry() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.retry = heartbeatRetry{}
	b.retryDisabled = true
}

func (b *frontendBinding) resetHome() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pending = nil
	b.retry = heartbeatRetry{}
	b.selectingRoot = true
	b.suspended = true
}

func (b *frontendBinding) stage(id, cwd string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || b.ctx.Err() != nil || !b.current() {
		return
	}
	now := b.now()
	b.pending = &pendingRootBinding{id: id, cwd: cwd, deadline: now.Add(bindingRecoveryBudget), next: now}
	b.retry = heartbeatRetry{}
	b.selectingRoot = false
	// Do not keep the old root apparently current after an observed switch.
	b.suspended = true
	b.attempt()
}

// attempt is called with mu held. It retries publication of the same observed
// root, never an RPC or task input. Every attempt repeats Bind's strict checks.
func (b *frontendBinding) attempt() {
	p := b.pending
	if p == nil || b.closed || b.ctx.Err() != nil || !b.current() {
		b.pending = nil
		return
	}
	now := b.now()
	if !now.Before(p.deadline) || p.attempts >= bindingRecoveryAttempts {
		b.pending = nil
		b.log("expired", errors.New("frontend binding recovery budget exhausted"), p.attempts)
		return
	}
	if now.Before(p.next) {
		return
	}
	var err error
	committed, expired := false, false
	permitErr := b.publish(func() {
		if !b.now().Before(p.deadline) || p.attempts >= bindingRecoveryAttempts {
			expired = true
			return
		}
		if b.ctx.Err() != nil {
			err = b.ctx.Err()
			return
		}
		p.attempts++
		var f resume.CodexFrontend
		f, err = b.bind(b.attachment, p.id, p.cwd)
		var receipt *resume.CodexBindingReceiptError
		if err == nil || errors.As(err, &receipt) {
			// Keep the attachment commit inside the same epoch permission as IO.
			b.attachment, b.pending, b.suspended = f, nil, false
			committed = true
		}
	})
	if permitErr != nil {
		b.pending = nil
		b.log("retired", permitErr, p.attempts)
		return
	}
	if expired {
		b.pending = nil
		b.log("expired", errors.New("frontend binding recovery budget exhausted"), p.attempts)
		return
	}
	if committed {
		if err != nil {
			b.log("receipt", err, p.attempts)
		} else if p.attempts > 1 {
			b.log("ready", nil, p.attempts)
		}
		return
	}
	var proof *resume.FrontendBindingError
	retry := errors.Is(err, state.ErrLeaseHeld) || errors.As(err, &proof) && proof.Retryable
	if !retry {
		b.pending = nil
		b.log("failed", err, p.attempts)
		return
	}
	b.log("failed", err, p.attempts)
	// Start pacing after the completed check, not before potentially slow IO.
	delay := time.Second << min(p.attempts-1, 3)
	p.next = b.now().Add(delay)
}

func (b *frontendBinding) log(kind string, err error, attempts int) {
	if b.report != nil {
		b.report(kind, err, attempts)
	}
}

// Only a busy regular heartbeat can schedule one extra attempt. The lifetime
// loop waits without holding the binding mutex, epoch or publication lease.
func (b *frontendBinding) tick() time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.retry = heartbeatRetry{}
	if b.closed || b.ctx.Err() != nil || !b.current() {
		b.pending = nil
		return 0
	}
	if b.pending != nil {
		b.attempt()
		return 0
	}
	started := b.now()
	if b.suspended || b.attachment.SessionID == "" || !b.heartbeat(b.publish, b.refresh, "regular") {
		return 0
	}
	if b.selectingRoot || b.retryDisabled {
		return 0
	}
	expires := time.UnixMilli(b.attachment.UpdatedAt).Add(resume.CodexFrontendProofTTL)
	deadline := started.Add(min(heartbeatRetryBudget, expires.Sub(started)))
	delay := b.retryDelay()
	if !b.now().Add(delay).Before(deadline) {
		return 0
	}
	b.retry = heartbeatRetry{attachment: b.attachment, deadline: deadline}
	return delay
}

func (b *frontendBinding) retryHeartbeat() {
	b.mu.Lock()
	defer b.mu.Unlock()
	retry := b.retry
	b.retry = heartbeatRetry{}
	if b.closed || b.ctx.Err() != nil || !b.current() || b.suspended || b.selectingRoot || b.retryDisabled || b.pending != nil ||
		b.attachment != retry.attachment || !b.now().Before(retry.deadline) {
		return
	}
	publish := func(commit func()) error { return b.publishRetry(retry.deadline, commit) }
	b.heartbeat(publish, func(f resume.CodexFrontend) (resume.CodexFrontend, error) {
		// The epoch permit may have been contended too.
		if !b.now().Before(retry.deadline) {
			return f, context.DeadlineExceeded
		}
		return b.retryRefresh(f, retry.deadline)
	}, "retry")
}

// heartbeat is called with the binding mutex held. Even the extra attempt uses
// the same epoch permission for the durable write and the in-memory commit.
func (b *frontendBinding) heartbeat(publish func(func()) error, refresh func(resume.CodexFrontend) (resume.CodexFrontend, error), attempt string) bool {
	busy := false
	_ = publish(func() {
		if b.ctx.Err() != nil {
			return
		}
		started := b.now()
		previousLocation := b.attachment.Loc
		f, err := refresh(b.attachment)
		if err != nil {
			busy = errors.Is(err, state.ErrLeaseHeld)
			b.heartbeatFailed(err, started, attempt)
			return
		}
		b.attachment = f
		b.lastHeartbeatSuccess = b.now()
		if b.heartbeatReported {
			b.log("ready", nil, 0)
		} else if previousLocation != f.Loc {
			b.log("relocated", nil, 0)
		}
		b.heartbeatReason, b.heartbeatReported = "", false
	})
	return busy
}

// Heartbeat errors used to disappear. Log bounded, value-free diagnostics rather
// than arbitrary IO errors (which may contain paths or content). At most two
// failure reports per 30-second window; repeated equal reasons are coalesced.
func (b *frontendBinding) heartbeatFailed(err error, started time.Time, attempt string) {
	reason := "publication-unavailable"
	var proof *resume.FrontendBindingError
	if errors.As(err, &proof) && safeHeartbeatCode(proof.Code) {
		reason = proof.Code
	} else if errors.Is(err, state.ErrLeaseHeld) {
		reason = "publication-busy"
	} else if errors.Is(err, context.Canceled) {
		reason = "connection-canceled"
	} else if errors.Is(err, context.DeadlineExceeded) {
		reason = "heartbeat-deadline"
	}
	now := b.now()
	if b.heartbeatWindow.IsZero() || now.Sub(b.heartbeatWindow) >= 30*time.Second {
		b.heartbeatWindow, b.heartbeatReports = now, 0
	}
	changed := b.heartbeatReason != reason
	b.heartbeatReason = reason
	if b.heartbeatReports >= 2 || !changed && now.Sub(b.lastHeartbeatReport) < 30*time.Second {
		return
	}
	b.heartbeatReports++
	b.heartbeatReported = true
	b.lastHeartbeatReport = now
	last := int64(0)
	if !b.lastHeartbeatSuccess.IsZero() {
		last = b.lastHeartbeatSuccess.UnixMilli()
	}
	elapsed := max(int64(0), now.Sub(started).Milliseconds())
	age := max(int64(0), now.UnixMilli()-b.attachment.UpdatedAt)
	remaining := max(int64(0), resume.CodexFrontendProofTTL.Milliseconds()-age)
	b.log("heartbeat", fmt.Errorf("frontend heartbeat: %s; attempt=%s; elapsed_ms=%d; last_success_ms=%d; proof_remaining_ms=%d", reason, attempt, elapsed, last, remaining), 0)
}

func safeHeartbeatCode(code string) bool {
	switch code {
	case "backend-changed", "backend-proof-unavailable", "bridge-changed", "bridge-proof-unavailable",
		"frontend-destination-owned", "frontend-destination-unavailable", "frontend-index-changed",
		"frontend-index-conflict", "frontend-index-preservation-unavailable", "frontend-index-retired",
		"frontend-owner-changed", "frontend-publication-unavailable", "frontend-record-unavailable",
		"frontend-retired", "pane-changed", "pane-proof-unavailable", "proof-clock-unavailable", "proof-expired",
		"terminal-changed", "terminal-location-changed", "terminal-proof-unavailable":
		return true
	}
	return false
}

func (b *frontendBinding) close() {
	// Signal cancellation before waiting for an in-flight publication's mutex.
	b.cancel()
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.closed, b.suspended, b.pending = true, true, nil
	b.retry = heartbeatRetry{}
	b.end(b.attachment)
}
