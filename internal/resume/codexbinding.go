package resume

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/codexterminal"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/native"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

const codexBindingTTL = 10 * time.Minute

// CodexBindingReceiptError means pane identity was durably committed but its
// retirement receipt failed. Hooks may still route to the verified pane; the
// unconsumed intent permits receipt retry without creating a native turn record.
type CodexBindingReceiptError struct{ Err error }

func (e *CodexBindingReceiptError) Error() string { return "Codex binding receipt: " + e.Err.Error() }
func (e *CodexBindingReceiptError) Unwrap() error { return e.Err }

// CodexBindingTarget identifies the live pane incarnation, not just its cwd.
type CodexBindingTarget struct {
	Pane        string `json:"pane"`
	Loc         string `json:"loc"`
	Cwd         string `json:"cwd"`
	PID         int    `json:"pid"`     // actual Codex client, not the shell
	PanePID     int    `json:"panePid"` // tmux's root process
	Launcher    string `json:"launcher,omitempty"`
	ClientStart string `json:"clientStart,omitempty"`
	RootStart   string `json:"rootStart,omitempty"`
	TTY         string `json:"tty,omitempty"`
}

// CodexBindingIntent is a one-use witness of a specific task sent to a pane.
// No prompt text or credentials are stored here.
type CodexBindingIntent struct {
	CodexBindingTarget
	HomeID    string `json:"home_id,omitempty"`
	Token     string `json:"token"`
	SHA       string `json:"sha"`
	CreatedAt int64  `json:"createdAt"`
	Incumbent Record `json:"incumbent"`
}

func codexBindingDir() string { return filepath.Join(Dir(), "codex-binding") }

func codexBindingPath(token string) string { return filepath.Join(codexBindingDir(), token+".json") }

var resolveWrappedCodexTarget = codexterminal.Resolve

// Keep checkpoint I/O controllable independently of the publication protocol.
var codexBindingCheckpoint = withRecoveryCheckpoint

// LiveCodexBindingTarget reads identity and foreground command together. Callers
// must not populate a live target from a stale radar snapshot or inherited env.
func LiveCodexBindingTarget(pane string) (CodexBindingTarget, bool) {
	f := strings.Split(tmux.Display(pane, "#{pane_id}\t#{session_name}:#{window_index}.#{pane_index}\t#{pane_current_path}\t#{pane_pid}\t#{pane_current_command}\t#{pane_tty}"), "\t")
	if (len(f) != 5 && len(f) != 6) || f[0] != pane {
		return CodexBindingTarget{}, false
	}
	pid, _ := strconv.Atoi(f[3])
	if f[4] != "codex" {
		if len(f) != 6 || f[1] == "" || f[2] == "" {
			return CodexBindingTarget{}, false
		}
		clients := resolveWrappedCodexTarget([]codexterminal.Pane{{ID: pane, Command: f[4], PID: pid, TTY: f[5], Cwd: f[2], Loc: f[1]}})
		c, ok := clients[pane]
		if !ok {
			return CodexBindingTarget{}, false
		}
		return CodexBindingTarget{Pane: f[0], Loc: f[1], Cwd: f[2], PID: c.PID, PanePID: pid, ClientStart: c.Start, RootStart: c.RootStart, TTY: c.TTY, Launcher: agents.LauncherFromCommand(f[4], "codex")}, true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	processes, err := exec.CommandContext(ctx, "ps", "-axo", "pid=,ppid=,comm=").Output()
	if err != nil {
		return CodexBindingTarget{}, false
	}
	clientPID := codexClientPID(pid, string(processes))
	return CodexBindingTarget{Pane: f[0], Loc: f[1], Cwd: f[2], PID: clientPID, PanePID: pid}, clientPID > 0 && pid > 0 && f[1] != "" && f[2] != ""
}

// pane_pid names the shell when an agent was typed into it. Stop each subtree
// at its first Codex process: nested tools/helpers cannot become the client.
// Multiple independent Codex branches are ambiguous, never resolved by recency.
func codexClientPID(root int, snapshot string) int {
	children := make(map[int][]int)
	commands := make(map[int]string)
	for _, line := range strings.Split(snapshot, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		pid, _ := strconv.Atoi(f[0])
		parent, _ := strconv.Atoi(f[1])
		if pid <= 0 || parent < 0 {
			continue
		}
		commands[pid] = filepath.Base(strings.Join(f[2:], " "))
		children[parent] = append(children[parent], pid)
	}
	queue, seen, found := []int{root}, map[int]bool{}, 0
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if seen[pid] {
			continue
		}
		seen[pid] = true
		if commands[pid] == "codex" {
			if found != 0 {
				return 0
			}
			found = pid
			continue
		}
		queue = append(queue, children[pid]...)
	}
	return found
}

func bindingSHA(prompt string) string {
	sum := sha256.Sum256([]byte(prompt))
	return hex.EncodeToString(sum[:])
}

// PrepareCodexBinding adds an unguessable witness to an unbound pane's delivery.
func PrepareCodexBinding(target CodexBindingTarget, prompt string, now int64) (string, error) {
	if target.Pane == "" || target.Loc == "" || target.Cwd == "" || target.PID <= 0 || target.PanePID <= 0 {
		return "", errors.New("incomplete Codex binding target")
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(nonce[:])
	wire := prompt + "\n\n" + transcript.SessionBindingPrefix + token
	previous, _ := Load(target.Loc)
	intent := CodexBindingIntent{target, transcript.CodexHomeID(), token, bindingSHA(wire), now, previous}
	if err := state.MkdirAll(codexBindingDir(), 0o700); err != nil {
		return "", err
	}
	if err := writeBindingJSON(codexBindingPath(token), intent); err != nil {
		return "", err
	}
	return wire, nil
}

// Both intent and resume writes are atomic: a failed write must not truncate
// an incumbent or leave partial retry evidence.
func writeBindingJSON(path string, value any) error {
	return writeBindingJSONChecked(path, value, nil)
}

// beforeRename runs after the staged bytes are durable and just before they
// can replace the visible file. Rejection leaves the previous file untouched.
func writeBindingJSONChecked(path string, value any, beforeRename func() error) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	tmp, err := state.CreateTemp(filepath.Dir(path), ".binding-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if beforeRename != nil {
		if err := beforeRename(); err != nil {
			return err
		}
	}
	return os.Rename(tmp.Name(), path)
}

// CodexBindingForPrompt accepts only the complete prepared wire payload.
func CodexBindingForPrompt(prompt string, now int64) (CodexBindingIntent, bool) {
	token := transcript.SessionBindingToken(prompt)
	if token == "" {
		return CodexBindingIntent{}, false
	}
	b, err := os.ReadFile(codexBindingPath(token))
	var intent CodexBindingIntent
	if err != nil || json.Unmarshal(b, &intent) != nil || intent.Token != token ||
		intent.HomeID != "" && intent.HomeID != transcript.CodexHomeID() || now < intent.CreatedAt || now-intent.CreatedAt > int64(codexBindingTTL/time.Second) || intent.SHA != bindingSHA(prompt) {
		return CodexBindingIntent{}, false
	}
	return intent, true
}

// CodexBindingForSession recovers the same witness when a hook omitted its ID.
func CodexBindingForSession(sid string, now int64) (CodexBindingIntent, bool) {
	return codexBindingForSession(nil, sid, now)
}

// CodexBindingForSessionScoped shares the caller's gather-owned Codex path scope.
func CodexBindingForSessionScoped(scope *transcript.CodexPathScope, sid string, now int64) (CodexBindingIntent, bool) {
	return codexBindingForSession(scope, sid, now)
}

func codexBindingForSession(scope *transcript.CodexPathScope, sid string, now int64) (CodexBindingIntent, bool) {
	entries, _ := os.ReadDir(codexBindingDir())
	pending := false
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(codexBindingDir(), entry.Name()))
		var intent CodexBindingIntent
		if err == nil && json.Unmarshal(b, &intent) == nil {
			if now-intent.CreatedAt > int64(codexBindingTTL/time.Second) {
				_ = os.Remove(filepath.Join(codexBindingDir(), entry.Name()))
			} else if now >= intent.CreatedAt {
				pending = true
			}
		}
	}
	if !pending {
		return CodexBindingIntent{}, false
	}
	var client string
	if scope != nil {
		client = scope.CodexClient(sid)
	} else {
		client = transcript.CodexClient(sid)
	}
	if client != "terminal" {
		return CodexBindingIntent{}, false
	}
	var prompts []string
	if scope != nil {
		prompts = scope.CodexBindingPrompts(sid)
	} else {
		prompts = transcript.CodexBindingPrompts(sid)
	}
	for _, prompt := range prompts {
		if intent, ok := CodexBindingForPrompt(prompt, now); ok {
			return intent, true
		}
	}
	return CodexBindingIntent{}, false
}

// CompleteCodexBinding refuses stale targets and never overwrites a newer owner.
// Consumption follows the atomic write, so failures can be retried by the next poll.
func CompleteCodexBinding(intent CodexBindingIntent, live CodexBindingTarget, sid string, now int64) error {
	return completeCodexBinding(nil, intent, live, sid, now)
}

// CompleteCodexBindingScoped shares the caller's gather-owned Codex path scope.
func CompleteCodexBindingScoped(scope *transcript.CodexPathScope, intent CodexBindingIntent, live CodexBindingTarget, sid string, now int64) error {
	return completeCodexBinding(scope, intent, live, sid, now)
}

func completeCodexBinding(scope *transcript.CodexPathScope, intent CodexBindingIntent, live CodexBindingTarget, sid string, now int64) error {
	client := ""
	if sid != "" {
		if scope != nil {
			client = scope.CodexClient(sid)
		} else {
			client = transcript.CodexClient(sid)
		}
	}
	if sid == "" || client != "terminal" || live.Pane != intent.Pane ||
		live.Loc != intent.Loc || live.PID != intent.PID || live.PanePID != intent.PanePID ||
		live.ClientStart != intent.ClientStart || live.RootStart != intent.RootStart || live.TTY != intent.TTY || live.Launcher != intent.Launcher || live.PID <= 0 || !hqpane.SameDir(live.Cwd, intent.Cwd) ||
		intent.HomeID != "" && intent.HomeID != transcript.CodexHomeID() || now < intent.CreatedAt || now-intent.CreatedAt > int64(codexBindingTTL/time.Second) {
		return errors.New("codex binding witness does not identify this live target")
	}
	// Serialize bootstrap consumers at this location. A crash leaves only a
	// short-lived lock; no conversation or existing resume record is removed.
	lockPath := fileFor(live.Loc) + ".binding-lock"
	if info, err := os.Stat(lockPath); err == nil && time.Since(info.ModTime()) > time.Minute {
		_ = os.Remove(lockPath)
	}
	lock, err := state.OpenFile(lockPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	lock.Close()
	defer os.Remove(lockPath)
	b, err := os.ReadFile(codexBindingPath(intent.Token))
	var saved CodexBindingIntent
	if err != nil || json.Unmarshal(b, &saved) != nil || saved != intent {
		return errors.New("codex binding intent is missing or changed")
	}
	current, _ := Load(live.Loc)
	if !sameResumeOwner(current, intent.Incumbent) && (current.Agent != "codex" || current.SessionID != sid) {
		return errors.New("codex binding target acquired another owner")
	}
	observation, found := native.Load(sid, transcript.CodexHomeID())
	if !found && transcript.DefaultCodexHome() {
		observation, _ = native.Load(sid, "")
	}
	receiptHome := transcript.CodexHomeID()
	if observation.SessionID != "" {
		receiptHome = observation.HomeID
	}
	frontend, retired := "", false
	if current.Agent == "codex" && current.HomeID == transcript.CodexHomeID() && current.SessionID == sid {
		frontend, retired = current.Frontend, current.FrontendRetired
	}
	record := codexBindingCheckpoint(Record{Agent: "codex", HomeID: transcript.CodexHomeID(), SessionID: sid, Cwd: live.Cwd, UpdatedAt: now, Launcher: live.Launcher, Frontend: frontend, FrontendRetired: retired}, current)
	lease, err := lockCodexPublication(live.Loc, current, record)
	if err != nil {
		return err
	}
	defer lease.Close()
	if err := writeBindingJSON(fileFor(live.Loc), record); err != nil {
		return err
	}
	if err := native.ConfirmBinding(native.Binding{HomeID: receiptHome, ID: bindingSHA(intent.Token), SessionID: sid, Pane: live.Pane, Loc: live.Loc,
		Cwd: live.Cwd, PID: live.PID, PanePID: live.PanePID, PreparedAt: intent.CreatedAt, BoundAt: now}, observation); err != nil {
		return &CodexBindingReceiptError{Err: err}
	}
	if transcript.DefaultCodexHome() && receiptHome != "" {
		if legacy, ok := native.Load(sid, ""); ok {
			if err := native.ConfirmBinding(native.Binding{ID: bindingSHA(intent.Token), SessionID: sid, Pane: live.Pane, Loc: live.Loc, Cwd: live.Cwd, PID: live.PID, PanePID: live.PanePID, PreparedAt: intent.CreatedAt, BoundAt: now}, legacy); err != nil {
				return &CodexBindingReceiptError{Err: err}
			}
		}
	}
	return os.Remove(codexBindingPath(intent.Token))
}
