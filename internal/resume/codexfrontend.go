package resume

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/codexterminal"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/launchhost"
	"github.com/chenchaoyi/gtmux/internal/native"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

// CodexFrontend is private evidence from one live, kernel-verified frontend
// connection. A backend PID, inherited environment or saved locator is not this
// evidence. The resume record remains history when this attachment expires.
type CodexFrontend struct {
	Retired      bool   `json:"retired,omitempty"`
	ThreadCwd    string `json:"thread_cwd,omitempty"`
	Instance     string `json:"instance"`
	HomeID       string `json:"home_id"`
	SessionID    string `json:"session_id"`
	BridgePID    int    `json:"bridge_pid"`
	BridgeStart  string `json:"bridge_start"`
	StartedAt    int64  `json:"started_at"`
	UpdatedAt    int64  `json:"updated_at"`
	Sequence     uint64 `json:"sequence"`
	BackendPID   int    `json:"backend_pid"`
	BackendStart string `json:"backend_start"`
	CodexBindingTarget
}

func frontendPath(instance string) string {
	if len(instance) != 32 || strings.Trim(instance, "0123456789abcdef") != "" {
		return ""
	}
	return filepath.Join(Dir(), "codex-frontends", instance+".json")
}

var frontendClients = codexterminal.Resolve
var frontendProcess = launchhost.ReadAgent
var frontendPaneView = tmux.Display
var frontendBindingWrite = writeBindingJSON

// frontendTarget always applies the strict foreground, TTY and birth checks,
// including when tmux reports an outer shell or gtmux as its current command.
func frontendTarget(pane string) (CodexBindingTarget, bool) {
	var panes []codexterminal.Pane
	for _, p := range codexProcessPanes() {
		if p.ID == pane {
			panes = append(panes, p)
		}
	}
	if len(panes) != 1 {
		return CodexBindingTarget{}, false
	}
	p := panes[0]
	c, ok := frontendClients(panes)[pane]
	if !ok {
		return CodexBindingTarget{}, false
	}
	return CodexBindingTarget{Pane: pane, Loc: p.Loc, Cwd: p.Cwd, PID: c.PID, PanePID: p.PID,
		ClientStart: c.Start, RootStart: c.RootStart, TTY: c.TTY}, true
}

// BeginCodexFrontend must be called only after the transport verified that its
// peer PID is this real Codex child. It performs no thread discovery or input.
func BeginCodexFrontend(pane, instance string, peerPID, backendPID int, sequence uint64) (CodexFrontend, error) {
	t, ok := frontendTarget(pane)
	b, exists := frontendProcess(os.Getpid())
	backend, backendExists := frontendProcess(backendPID)
	if frontendPath(instance) == "" || !ok || t.PID != peerPID || !exists || b.Start == "" || sequence == 0 || !backendExists || backend.Comm != "codex" || backend.Start == "" {
		return CodexFrontend{}, errors.New("frontend terminal identity unavailable")
	}
	now := time.Now().UnixMilli()
	return CodexFrontend{Instance: instance, HomeID: transcript.CodexHomeID(), BridgePID: b.PID,
		BridgeStart: b.Start, StartedAt: now, UpdatedAt: now, Sequence: sequence, BackendPID: backendPID, BackendStart: backend.Start, CodexBindingTarget: t}, nil
}

func validFrontend(f CodexFrontend) bool {
	return !f.Retired && f.HomeID == transcript.CodexHomeID() && validStoredFrontend(f)
}

// Structural validation allows cross-home competition and exit checks only.
// A receipt acquires live authority through the separate scoped reader.
func validStoredFrontend(f CodexFrontend) bool {
	return frontendPath(f.Instance) != "" && len(f.HomeID) == 32 && strings.Trim(f.HomeID, "0123456789abcdef") == "" &&
		f.SessionID != "" &&
		len(f.SessionID) <= 256 && !strings.ContainsAny(f.SessionID, "\r\n\x00") &&
		f.Pane != "" && f.Loc != "" && f.PID > 1 && f.PanePID > 1 && f.BridgePID > 1 &&
		f.BridgeStart != "" && f.ClientStart != "" && f.RootStart != "" && f.TTY != "" &&
		f.StartedAt > 0 && f.UpdatedAt >= f.StartedAt && f.Sequence > 0 && f.BackendPID > 1 && f.BackendStart != ""
}

// BindCodexFrontend commits only a successful root-thread operation observed on
// that frontend's own connection. The caller excludes ephemeral/subagent work.
func BindCodexFrontend(f CodexFrontend, sid string, cwd ...string) (CodexFrontend, error) {
	return BindCodexFrontendContext(context.Background(), f, sid, cwd...)
}

// BindCodexFrontendContext checks the connection lifetime again at publication,
// after the potentially slow strict observations. The bridge holds its epoch
// permission across this function and the in-memory attachment commit.
func BindCodexFrontendContext(ctx context.Context, f CodexFrontend, sid string, cwd ...string) (CodexFrontend, error) {
	if err := ctx.Err(); err != nil {
		return f, err
	}
	previousAttachment := f
	if f.SessionID != sid {
		f.ThreadCwd = f.Cwd
	}
	f.SessionID, f.UpdatedAt = sid, time.Now().UnixMilli()
	if len(cwd) > 0 && filepath.IsAbs(cwd[0]) && !strings.ContainsAny(cwd[0], "\r\n\x00") {
		f.ThreadCwd = cwd[0]
	}
	if f.ThreadCwd == "" {
		f.ThreadCwd = f.Cwd
	}
	if !validFrontend(f) {
		return f, &FrontendBindingError{Code: "invalid-attachment"}
	}
	var err error
	f, err = producerFrontendLocation(f)
	if err != nil {
		return f, err
	}
	if err := state.MkdirAll(filepath.Dir(frontendPath(f.Instance)), 0700); err != nil {
		return f, err
	}
	lease, err := state.TryLease("codex-frontend-binding")
	if err != nil {
		return f, err
	}
	defer lease.Close()
	moved := f.Loc != previousAttachment.Loc
	if moved {
		if err := validateFrontendRelocation(previousAttachment, f); err != nil {
			return f, err
		}
	}
	wroteReceipt := false
	canceled := func() error {
		err := ctx.Err()
		if err == nil {
			return nil
		}
		if wroteReceipt {
			// Preserve committed history, but retire only this exact publication's
			// live proof. Never remove a replaced owner or roll its index back.
			if saved, ok := readFrontend(f.Instance); ok && saved == f {
				if retireErr := retireFrontendLocked(f, previousAttachment.Loc); retireErr != nil {
					return errors.Join(err, retireErr)
				}
			}
		}
		return err
	}
	previous, _ := Load(f.Loc)
	if !moved && previous.Frontend != "" && previous.Frontend != f.Instance {
		old, ok := readStoredFrontend(previous.Frontend)
		if ok && (old.StartedAt > f.StartedAt || old.BridgePID == f.BridgePID && old.BridgeStart == f.BridgeStart && old.Sequence > f.Sequence) {
			return f, errors.New("a newer frontend owns this location")
		}
	}
	if err := producerFrontendProof(f); err != nil {
		return f, err
	}
	if err := canceled(); err != nil {
		return f, err
	}
	if moved {
		if err := preserveFrontendLocationHistory(previousAttachment, f); err != nil {
			return f, frontendLocationWriteError(err, moved)
		}
		if err := canceled(); err != nil {
			return f, err
		}
	}
	if err := frontendBindingWrite(frontendPath(f.Instance), f); err != nil {
		return f, frontendLocationWriteError(err, moved)
	}
	wroteReceipt = true
	if err := canceled(); err != nil {
		return f, err
	}
	r := Record{Agent: "codex", HomeID: f.HomeID, SessionID: sid, Cwd: f.ThreadCwd,
		UpdatedAt: f.UpdatedAt / 1000, Frontend: f.Instance}
	if moved {
		history := frontendLocationHistory(previousAttachment)
		if history.SessionID == "" && previous.Frontend == previousAttachment.Instance && previous.HomeID == previousAttachment.HomeID && previous.SessionID == previousAttachment.SessionID {
			history = previous
		}
		previous = history // never inherit another moved frontend's checkpoint
	}
	r = withRecoveryCheckpoint(r, previous)
	if err := canceled(); err != nil {
		return f, err
	}
	if err := frontendBindingWrite(fileFor(f.Loc), r); err != nil {
		return f, frontendLocationWriteError(err, moved)
	}
	if err := canceled(); err != nil {
		return f, err
	}
	receiptErr := confirmFrontendStartup(f, moved)
	if err := canceled(); err != nil {
		return f, err
	}
	if err := receiptErr; err != nil {
		return f, &CodexBindingReceiptError{Err: err}
	}
	return f, nil
}

func confirmFrontendStartup(f CodexFrontend, moved bool) error {
	observation, exists := native.Load(f.SessionID, f.HomeID)
	if !exists {
		if !moved {
			return nil
		}
		// A committed move can occur after the original startup observation
		// was retired. Relocate only an existing receipt for this incarnation.
		bound, ok := native.BindingFor(f.SessionID, f.HomeID)
		if !ok || bound.Kind != "frontend" || bound.ID != f.Instance || bound.Pane != f.Pane ||
			bound.PID != f.PID || bound.PanePID != f.PanePID || bound.BackendPID != f.BackendPID ||
			bound.BackendStart != f.BackendStart || bound.Loc == f.Loc {
			return nil
		}
		observation = bound.Observation
	}
	return native.ConfirmBinding(native.Binding{Kind: "frontend", BackendPID: f.BackendPID, BackendStart: f.BackendStart,
		HomeID: f.HomeID, ID: f.Instance, SessionID: f.SessionID, Pane: f.Pane, Loc: f.Loc, Cwd: f.ThreadCwd,
		PID: f.PID, PanePID: f.PanePID, PreparedAt: f.StartedAt / 1000, BoundAt: f.UpdatedAt / 1000}, observation)
}

// RefreshCodexFrontend is a bounded liveness heartbeat from the bridge process.
// It never promotes a different thread or displaces a competing publisher.
func RefreshCodexFrontend(f CodexFrontend) (CodexFrontend, error) {
	return RefreshCodexFrontendContext(context.Background(), f)
}

// The bridge carries its connection context through heartbeat recovery too;
// the legacy public wrapper remains available to non-connection callers.
func RefreshCodexFrontendContext(ctx context.Context, f CodexFrontend) (CodexFrontend, error) {
	if err := ctx.Err(); err != nil {
		return f, err
	}
	previous := f
	previousTick := f.UpdatedAt
	f.UpdatedAt = time.Now().UnixMilli()
	if !validFrontend(f) || f.BridgePID != os.Getpid() {
		return f, errors.New("invalid frontend heartbeat")
	}
	// Normal ticks retain the existing bounded fast path. A layout change must
	// instead reobserve the entire strict terminal incarnation before publishing.
	if frontendPaneView(f.Pane, "#{pane_id}\t#{pane_pid}\t#{session_name}:#{window_index}.#{pane_index}") !=
		f.Pane+"\t"+strconv.Itoa(f.PanePID)+"\t"+f.Loc {
		var err error
		f, err = producerFrontendLocation(f)
		if err != nil {
			return f, err
		}
	}
	lease, err := state.TryLease("codex-frontend-binding")
	if err != nil {
		return f, err
	}
	defer lease.Close()
	publishIndex, wroteReceipt := false, false
	var expectedIndex []byte
	recoveredConflict := false
	canceled := func() error {
		err := ctx.Err()
		if err == nil {
			return nil
		}
		if wroteReceipt {
			if saved, ok := readFrontend(f.Instance); ok && saved == f {
				if retireErr := retireFrontendLocked(f, previous.Loc); retireErr != nil {
					return errors.Join(err, retireErr)
				}
			}
		}
		return err
	}
	if err := canceled(); err != nil {
		return f, err
	}
	r, ok := Load(f.Loc)
	if f.Loc != previous.Loc {
		if err := validateFrontendRelocation(previous, f); err != nil {
			return f, err
		}
		old := frontendLocationHistory(previous)
		r = withRecoveryCheckpoint(frontendRecord(f), old)
		if old.Frontend == previous.Instance && old.HomeID == previous.HomeID && old.SessionID == previous.SessionID {
			r.TerminalClient, r.Launcher = old.TerminalClient, old.Launcher
		}
		publishIndex, ok = true, true
		if err := producerFrontendProof(f); err != nil {
			return f, err
		}
	}
	if !ok {
		// Only the authenticated current bridge can republish its own index. A
		// standalone history read never writes or gains terminal-input authority.
		saved, exists := readFrontend(f.Instance)
		unique, verified := conversationFrontend(f.Loc)
		eligible := exists && saved == previous && verified && unique == saved && freshFrontend(saved, true)
		if !eligible && exists {
			eligible = producerCanRenewMissingIndex(previous, f, saved)
		}
		if err := canceled(); err != nil {
			return f, err
		}
		if !eligible {
			return f, errors.New("frontend recovery evidence unavailable")
		}
		r = frontendRecord(f)
		publishIndex = true
	}
	if r.FrontendRetired {
		return f, &FrontendBindingError{Code: "frontend-index-retired"}
	}
	if r.Agent != "codex" || r.SessionID != f.SessionID || r.HomeID != f.HomeID || r.Frontend != "" && r.Frontend != f.Instance {
		expectedIndex, err = preserveCrossPaneIndex(ctx, previous, f, r)
		if err != nil {
			return f, err
		}
		r = frontendRecord(f)
		publishIndex, recoveredConflict = true, true
	}
	if r.Frontend == "" {
		// An older same-thread write can omit the frontend reference. Keep the
		// lease from validation through repair so it cannot become a rebind
		// over an intervening publisher.
		if !producerHasCommittedIndexOwner(previous, f) {
			return f, &FrontendBindingError{Code: "frontend-owner-changed"}
		}
		expectedIndex, err = snapshotResumeIndex(f.Loc, r)
		if err != nil {
			return f, err
		}
		r.Frontend, r.Cwd = f.Instance, f.ThreadCwd
		publishIndex = true
	}
	// New threads may acquire history after thread/start. Once promoted, normal
	// heartbeats never enumerate history; empty threads are checked at most /10s.
	if r.RecoverySessionID != r.SessionID && previousTick/10000 != f.UpdatedAt/10000 {
		checked := withRecoveryCheckpoint(r, r)
		if checked != r {
			r, publishIndex = checked, true
		}
	}
	if err := canceled(); err != nil {
		return f, err
	}
	// Publish the exact receipt before any recovered index. If cancellation
	// races an already-started atomic write, only this publication's live proof
	// is retired; already committed history and replaced owners are preserved.
	if f.Loc != previous.Loc {
		if err := preserveFrontendLocationHistory(previous, f); err != nil {
			return f, err
		}
		if err := canceled(); err != nil {
			return f, err
		}
	}
	if err := frontendBindingWrite(frontendPath(f.Instance), f); err != nil {
		return f, err
	}
	wroteReceipt = true
	if err := canceled(); err != nil {
		return f, err
	}
	if publishIndex {
		if expectedIndex != nil {
			if err := verifyResumeIndexBytes(f.Loc, expectedIndex); err != nil {
				return f, err
			}
		}
		if err := frontendBindingWrite(fileFor(f.Loc), r); err != nil {
			return f, err
		}
		if err := canceled(); err != nil {
			return f, err
		}
	}
	receiptErr := confirmFrontendStartup(f, f.Loc != previous.Loc)
	if err := canceled(); err != nil {
		return f, err
	}
	if recoveredConflict && receiptErr == nil {
		diag.For("resume").Info("codex.binding.index.recovered", "managed Codex index restored after a verified cross-pane conflict", "pane", f.Pane)
	}
	return f, receiptErr
}

var frontendRetryWrite = writeBindingJSONChecked
var frontendRetryWallMillis = func() int64 { return time.Now().UnixMilli() }

// RetryCodexFrontendHeartbeat refreshes only an exact, still-live receipt.
// The bridge holds the original connection epoch through the write and its
// in-memory commit. Expiring the probe budget is not a transport disconnect.
func RetryCodexFrontendHeartbeat(ctx context.Context, f CodexFrontend, deadline time.Time) (CodexFrontend, error) {
	probe, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	next := f
	next.UpdatedAt = frontendRetryWallMillis()
	if err := frontendRetryWindow(probe, deadline, f, next); err != nil {
		return f, err
	}
	if !validFrontend(f) || f.BridgePID != os.Getpid() {
		return f, &FrontendBindingError{Code: "invalid-attachment"}
	}
	lease, err := state.TryLease("codex-frontend-binding")
	if err != nil {
		return f, err
	}
	defer lease.Close()
	if err := probe.Err(); err != nil {
		return f, err
	}

	index, err := readCrossPaneIndex(fileFor(f.Loc))
	var record Record
	saved, ok := readFrontend(f.Instance)
	if err != nil || json.Unmarshal(index, &record) != nil || record.FrontendRetired ||
		record.Agent != "codex" || record.Frontend != f.Instance || record.HomeID != f.HomeID ||
		record.SessionID != f.SessionID || !ok || saved != f {
		return f, &FrontendBindingError{Code: "frontend-owner-changed"}
	}
	err = frontendRetryWrite(frontendPath(f.Instance), next, func() error {
		// The temporary file is closed and synced. Check the active incarnation
		// here, under the publication lease, before its bytes can become visible.
		if err := frontendRetryWindow(probe, deadline, f, next); err != nil {
			return err
		}
		if err := frontendRetryProof(probe, f); err != nil {
			return err
		}
		if err := verifyResumeIndexBytes(f.Loc, index); err != nil {
			return err
		}
		if saved, ok := readFrontend(f.Instance); !ok || saved != f {
			return &FrontendBindingError{Code: "frontend-owner-changed"}
		}
		return frontendRetryWindow(probe, deadline, f, next)
	})
	if err != nil {
		return f, err
	}
	// If a real disconnect raced rename, retire just the receipt we published.
	// A probe-budget expiry alone never retires the existing owner.
	if err := ctx.Err(); err != nil {
		if saved, ok := readFrontend(f.Instance); ok && saved == next {
			if retireErr := retireFrontendLocked(next, f.Loc); retireErr != nil {
				return f, errors.Join(err, retireErr)
			}
		}
		return f, err
	}
	return next, nil
}

func frontendRetryWindow(ctx context.Context, deadline time.Time, previous, next CodexFrontend) error {
	now := frontendRetryWallMillis()
	if err := ctx.Err(); err != nil {
		return err
	}
	if !time.Now().Before(deadline) {
		return context.DeadlineExceeded
	}
	if next.UpdatedAt <= previous.UpdatedAt || now < next.UpdatedAt {
		return &FrontendBindingError{Code: "proof-clock-unavailable"}
	}
	if now-previous.UpdatedAt >= CodexFrontendProofTTL.Milliseconds() {
		return &FrontendBindingError{Code: "proof-expired"}
	}
	return nil
}

func EndCodexFrontend(f CodexFrontend) {
	if f.BridgePID != os.Getpid() {
		return
	}
	lease, err := tryResumePublication()
	if err != nil {
		return
	}
	defer lease.Close()
	saved, ok := readFrontend(f.Instance)
	if ok && saved.BridgePID == f.BridgePID && saved.BridgeStart == f.BridgeStart &&
		saved.StartedAt == f.StartedAt && saved.Sequence == f.Sequence {
		if err := retireFrontendLocked(saved, f.Loc); err != nil {
			diag.For("resume").Warn("codex.binding.retirement.failed", "could not record Codex frontend retirement", "pane", f.Pane)
		}
	}
}

var frontendRetirementWrite = writeBindingJSON

// Retire known addresses and exact historical aliases. If a write fails,
// retain a closed receipt as positive release evidence for the old index.
func retireFrontendLocked(f CodexFrontend, previousLoc string) error {
	locations := map[string]bool{f.Loc: true}
	if previousLoc != "" {
		locations[previousLoc] = true
	}
	for _, saved := range AllLocated() {
		if saved.Agent == "codex" && saved.HomeID == f.HomeID && saved.Frontend == f.Instance {
			locations[saved.Loc] = true
		}
	}
	var retirementErr error
	for loc := range locations {
		r, ok := Load(loc)
		if !ok || r.Agent != "codex" || r.HomeID != f.HomeID || r.FrontendRetired {
			continue
		}
		if r.Frontend == f.Instance || r.Frontend == "" && r.SessionID == f.SessionID {
			r.Frontend, r.FrontendRetired = f.Instance, true
			retirementErr = errors.Join(retirementErr, frontendRetirementWrite(fileFor(loc), r))
		}
	}
	path := frontendPath(f.Instance)
	if retirementErr == nil {
		if err := os.Remove(path); err == nil || errors.Is(err, os.ErrNotExist) {
			return nil
		}
	}
	f.Retired = true
	// Never unlink the sole bridge witness after a partial retirement. If
	// both writes fail, the untouched receipt can still prove process exit.
	_ = frontendRetirementWrite(path, f)
	return errors.New("frontend retirement failed")
}

func readFrontend(instance string) (CodexFrontend, bool) {
	f, ok := readStoredFrontend(instance)
	return f, ok && !f.Retired && f.HomeID == transcript.CodexHomeID()
}

func readStoredFrontend(instance string) (CodexFrontend, bool) {
	var f CodexFrontend
	path := frontendPath(instance)
	if path == "" {
		return f, false
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8192 || info.Mode().Perm()&0077 != 0 {
		return f, false
	}
	if owner, ok := info.Sys().(*syscall.Stat_t); !ok || owner.Uid != uint32(os.Geteuid()) {
		return f, false
	}
	file, err := state.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return f, false
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return f, false
	}
	b, err := io.ReadAll(io.LimitReader(file, 8193))
	if err != nil || len(b) > 8192 || json.Unmarshal(b, &f) != nil {
		return f, false
	}
	return f, f.Instance == instance && validStoredFrontend(f)
}

func freshFrontend(f CodexFrontend, strict bool) bool { return frontendProof(f, strict) == nil }

// LoadLive preserves legacy records while requiring live evidence for records
// produced by the frontend bridge. Restore continues to use Load/AllLocated.
func LoadLive(loc string) (Record, bool) {
	r, ok, _ := LoadLiveDiagnostic(loc)
	return r, ok
}

// CodexFrontendForThread grants an exact current attachment only after a fresh
// terminal recheck. The runtime thread ID never becomes a pane ID by itself.
func CodexFrontendForThread(home, sid string) (CodexFrontend, bool) {
	var found CodexFrontend
	for _, r := range AllLocated() {
		if r.Agent != "codex" || r.HomeID != home || r.SessionID != sid || r.Frontend == "" || r.FrontendRetired {
			continue
		}
		f, ok := readFrontend(r.Frontend)
		if !ok || f.Loc != r.Loc || f.SessionID != sid || f.HomeID != home || !freshFrontend(f, true) {
			continue
		}
		if found.Instance != "" {
			return CodexFrontend{}, false
		}
		found = f
	}
	return found, found.Instance != ""
}

func CodexFrontendForPane(pane string) (CodexFrontend, bool) {
	f, err := CodexFrontendForPaneReadiness(pane)
	return f, err == nil
}

// CodexFrontendForPaneReadiness also returns the observed identifiers on
// failure. Only a nil error grants a live attachment. A caller may compare
// partial identifiers with an existing binding before waiting for proof.
func CodexFrontendForPaneReadiness(pane string) (CodexFrontend, error) {
	loc := frontendPaneView(pane, "#{session_name}:#{window_index}.#{pane_index}")
	r, ok := Load(loc)
	if !ok {
		return CodexFrontend{}, &FrontendBindingError{Code: "resume-record-unavailable", Retryable: true}
	}
	observed := CodexFrontend{Instance: r.Frontend, HomeID: r.HomeID, SessionID: r.SessionID}
	if r.FrontendRetired || r.Agent != "codex" || r.Frontend == "" {
		return observed, &FrontendBindingError{Code: "frontend-index-mismatch"}
	}
	f, ok := readStoredFrontend(r.Frontend)
	if !ok {
		return observed, &FrontendBindingError{Code: "frontend-record-unavailable", Retryable: true}
	}
	if f.Pane != pane || f.Loc != loc || f.HomeID != r.HomeID || f.HomeID != transcript.CodexHomeID() || f.SessionID != r.SessionID {
		return f, &FrontendBindingError{Code: "frontend-index-mismatch"}
	}
	if err := frontendProof(f, false); err != nil {
		return f, err
	}
	return f, frontendProof(f, true)
}

// VerifyDirectCodexCaller preserves the legacy independent-client route. A
// shared daemon's process can never satisfy the foreground frontend PID check.
func VerifyDirectCodexCaller(pane, home, sid string, pid int, birth string) bool {
	t, ok := frontendTarget(pane)
	if !ok || t.PID != pid || birth == "" {
		return false
	}
	p, ok := frontendProcess(pid)
	if !ok || p.PID != pid || p.Start != birth {
		return false
	}
	r, ok := LoadLive(t.Loc)
	return ok && r.Agent == "codex" && r.SessionID == sid && (r.HomeID == home || r.HomeID == "" && transcript.DefaultCodexHome())
}

// CodexCwdMatches keeps legacy cwd checks, but a bridged TUI can resume a
// different workspace while its supervising shell's physical cwd stays put.
func CodexCwdMatches(pane string, r Record, cwd string) bool {
	if r.Frontend == "" {
		return sameCanonicalCwd(r.Cwd, cwd)
	}
	f, ok := CodexFrontendForPane(pane)
	return ok && f.Instance == r.Frontend && f.SessionID == r.SessionID && sameCanonicalCwd(f.Cwd, cwd)
}

// PruneCodexFrontends removes retired or long-dead Codex frontend receipts once
// any matching locator indices carry FrontendRetired, preventing historical
// receipts from accumulating without bound.
func PruneCodexFrontends(now time.Time) {
	lease, err := tryResumePublication()
	if err != nil {
		return
	}
	defer lease.Close()

	dir := filepath.Join(Dir(), "codex-frontends")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	located := AllLocated()
	nowMilli := now.UnixMilli()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		instance := strings.TrimSuffix(entry.Name(), ".json")
		f, ok := readStoredFrontend(instance)
		if !ok {
			continue
		}
		deadBridge := f.BridgePID > 1 && errors.Is(syscall.Kill(f.BridgePID, 0), syscall.ESRCH)
		aged := nowMilli-f.UpdatedAt > 60_000
		if !f.Retired && (!deadBridge || !aged) {
			continue
		}
		if !aged && !deadBridge {
			continue
		}
		indexErr := false
		for _, saved := range located {
			if saved.Agent != "codex" || saved.HomeID != f.HomeID || saved.Frontend != f.Instance || saved.FrontendRetired {
				continue
			}
			r, loaded := Load(saved.Loc)
			if !loaded || r.Agent != "codex" || r.HomeID != f.HomeID || r.Frontend != f.Instance || r.FrontendRetired {
				continue
			}
			r.FrontendRetired = true
			if frontendRetirementWrite(fileFor(saved.Loc), r) != nil {
				indexErr = true
			}
		}
		if !indexErr {
			_ = os.Remove(frontendPath(f.Instance))
		}
	}
}

func sameCanonicalCwd(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	aa, ea := filepath.EvalSymlinks(a)
	bb, eb := filepath.EvalSymlinks(b)
	if ea == nil && eb == nil {
		return aa == bb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
