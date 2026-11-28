package resume

import (
	"context"
	"slices"
	"strconv"
	"time"
)

// CodexFrontendProofTTL is the reader's maximum age for a frontend receipt.
const CodexFrontendProofTTL = 5 * time.Second

// FrontendBindingError is value-free diagnostic evidence, never authority.
// Missing observations may be checked again; an observed different owner cannot.
type FrontendBindingError struct {
	Code      string
	Retryable bool
}

func (e *FrontendBindingError) Error() string { return "frontend binding: " + e.Code }
func frontendProof(f CodexFrontend, strict bool) error {
	fail := func(code string, retry bool) error { return &FrontendBindingError{code, retry} }
	if f.Retired {
		return fail("frontend-retired", false)
	}
	age := time.Now().UnixMilli() - f.UpdatedAt
	if age < -1000 || age > CodexFrontendProofTTL.Milliseconds() {
		return fail("proof-expired", true)
	}
	p, ok := frontendProcess(f.BridgePID)
	if !ok {
		return fail("bridge-proof-unavailable", true)
	}
	if p.PID != f.BridgePID || p.Start != f.BridgeStart {
		return fail("bridge-changed", false)
	}
	if strict {
		backend, ok := frontendProcess(f.BackendPID)
		if !ok {
			return fail("backend-proof-unavailable", true)
		}
		if backend.PID != f.BackendPID || backend.Start != f.BackendStart {
			return fail("backend-changed", false)
		}
		target, ok := frontendTarget(f.Pane)
		if !ok {
			return fail("terminal-proof-unavailable", true)
		}
		if target != f.CodexBindingTarget {
			return fail("terminal-changed", false)
		}
		return nil
	}
	pane := frontendPaneView(f.Pane, "#{pane_id}\t#{pane_pid}\t#{session_name}:#{window_index}.#{pane_index}")
	if pane == "" {
		return fail("pane-proof-unavailable", true)
	}
	if pane != f.Pane+"\t"+strconv.Itoa(f.PanePID)+"\t"+f.Loc {
		return fail("pane-changed", false)
	}
	return nil
}

// The retry shares one cancellable deadline across pane, foreground and birth
// probes. It uses the single-pane launch verifier, never a new process budget
// per operation or the legacy unbounded pane enumeration.
func frontendRetryProof(ctx context.Context, f CodexFrontend) error {
	pane, ok := frontendLaunchPane(ctx, f.Pane)
	if err := ctx.Err(); err != nil {
		return err
	}
	if !ok {
		return &FrontendBindingError{Code: "terminal-proof-unavailable"}
	}
	observation := frontendLaunchObserve(ctx, pane, f.PID, f.BridgePID, f.PID)
	if err := ctx.Err(); err != nil {
		return err
	}
	if observation.Code != "" {
		return &FrontendBindingError{Code: "terminal-proof-unavailable"}
	}
	target := CodexBindingTarget{Pane: pane.ID, Loc: pane.Loc, Cwd: pane.Cwd, PID: observation.PID, PanePID: pane.PID,
		ClientStart: observation.Start, RootStart: observation.RootStart, TTY: observation.TTY}
	if target != f.CodexBindingTarget || !slices.Contains(observation.Ancestors, f.BridgePID) {
		return &FrontendBindingError{Code: "terminal-changed"}
	}
	bridge, bridgeOK := frontendLaunchProcess(ctx, f.BridgePID)
	backend, backendOK := frontendLaunchProcess(ctx, f.BackendPID)
	if err := ctx.Err(); err != nil {
		return err
	}
	if !bridgeOK {
		return &FrontendBindingError{Code: "bridge-proof-unavailable"}
	}
	if bridge.PID != f.BridgePID || bridge.Start != f.BridgeStart {
		return &FrontendBindingError{Code: "bridge-changed"}
	}
	if !backendOK {
		return &FrontendBindingError{Code: "backend-proof-unavailable"}
	}
	if backend.PID != f.BackendPID || backend.Start != f.BackendStart || backend.Comm != "codex" {
		return &FrontendBindingError{Code: "backend-changed"}
	}
	return nil
}
