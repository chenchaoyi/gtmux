package hqnudge

import (
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/dispatchbridge"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
)

// A native uncertain batch is retained, never reclaimed/coalesced into a new
// delivery identity. The input spool carries the exact acceptance uncertainty.
const nativeUncertainSuffix = ".native-uncertain"

var nativeWakeIO = dispatchbridge.DispatchIO
var nativeWakeTarget = hqpane.Find
var nativeWakeIdentity = liveWakeIdentity

// Preparation performs no input mutation; journal admission happens before submit.
func prepareNativeWake(pane string) func(payload, id string) (dispatch.Result, bool) {
	return prepareNativeWakeFor(pane, dispatch.Opts{}, nil)
}

func prepareNativeWakeFor(pane string, opts dispatch.Opts, hold func() string) func(payload, id string) (dispatch.Result, bool) {
	io := nativeWakeIO(pane, "codex")
	if io.SubmitNative == nil && io.Accepted == nil {
		return nil
	}
	// An addressed briefing has its own exact binding and native admission.
	// The generic fingerprint can switch to legacy during transient proof loss.
	bound := hold != nil && opts.ExpectedHomeID != "" && opts.ExpectedSessionID != "" &&
		opts.ExpectedInstance != "" && opts.ExpectedClientPID > 0
	expected := ""
	if !bound {
		expected = nativeWakeIdentity(pane)
	}
	io.Hold = func() string {
		if nativeWakeTarget() != pane || (expected != "" && nativeWakeIdentity(pane) != expected) {
			return "hq-target-changed"
		}
		if hold != nil {
			return hold()
		}
		return ""
	}
	opts.Pane, opts.HasComposer, opts.IdleWakeInput = pane, true, true
	if io.SubmitNative == nil && io.Accepted != nil {
		// Terminal-bridge agents (such as DeepSeek Harness via dst) verify via
		// WrapIO's durable receipt rather than SubmitNative; configure bounded
		// receipt-backed dispatch options without clobbering user drafts.
		opts.HookEquipped = true
		if opts.DeliverTimeout <= 0 {
			opts.DeliverTimeout = 6
		}
		if opts.PasteRetries <= 0 {
			opts.PasteRetries = 2
		}
		if opts.EnterRetries <= 0 {
			opts.EnterRetries = 1
		}
	}
	return func(payload, id string) (dispatch.Result, bool) {
		delivery := opts
		delivery.DeliveryID = "hq-wake-" + id
		return dispatch.Deliver(io, delivery, payload), true
	}
}

func nativeWakeSubmit(pane, payload, id string) (dispatch.Result, bool) {
	submit := prepareNativeWake(pane)
	if submit == nil {
		return dispatch.Result{}, false
	}
	return submit(payload, id)
}
