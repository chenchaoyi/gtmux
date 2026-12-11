package hq

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

// ErrActionLeaseHeld reports that another active process already holds the
// single-flight lease for the same (repo_root, branch) tuple.
var ErrActionLeaseHeld = errors.New("action lease already held")

// ActionLease is a kernel-flock-backed single-flight lock scoped to a canonical
// (repo_root, branch) tuple so distinct L2 actions (such as send and reap) targeting
// the same repo and branch are mutually exclusive. The OS releases it automatically
// on crash; ActionKind is recorded in the JSON lease metadata.
type ActionLease struct {
	Key        string
	RepoRoot   string
	Branch     string
	ActionKind string
	AcquiredAt int64
	ExpiresAt  int64
	lease      *state.Lease
}

type actionLeaseMeta struct {
	Key        string `json:"key"`
	RepoRoot   string `json:"repo_root"`
	Branch     string `json:"branch"`
	ActionKind string `json:"action_kind"`
	AcquiredAt int64  `json:"acquired_at"`
	ExpiresAt  int64  `json:"expires_at,omitempty"`
}

func actionLeaseDir() string {
	return state.StorePath("action-leases")
}

// CanonicalActionLeaseKey derives a deterministic, filesystem-safe lease key from
// (repoRoot, branch). ActionKind is intentionally excluded from the lock filename
// hash so conflicting L2 actions (such as send vs reap) on the same repo and branch
// contend on the same flock; actionKind is preserved inside the JSON lease metadata.
// Symlinked repo paths resolve to the same key.
func CanonicalActionLeaseKey(repoRoot, branch, _ string) string {
	root := strings.TrimSpace(repoRoot)
	if root != "" {
		if resolved, err := filepath.EvalSymlinks(root); err == nil {
			root = resolved
		}
		root = filepath.Clean(root)
	}
	br := strings.TrimSpace(branch)
	sum := sha256.Sum256([]byte(root + "\x00" + br))
	return "action-" + hex.EncodeToString(sum[:8])
}

// AcquireActionLease attempts a non-blocking single-flight lock for (repoRoot, branch, actionKind).
// Returns ErrActionLeaseHeld when another live process currently owns the lease.
func AcquireActionLease(repoRoot, branch, actionKind string, ttlSec int64) (*ActionLease, error) {
	if strings.TrimSpace(repoRoot) == "" || strings.TrimSpace(actionKind) == "" {
		return nil, fmt.Errorf("action lease requires non-empty repoRoot and actionKind")
	}
	key := CanonicalActionLeaseKey(repoRoot, branch, actionKind)
	l, err := state.TryLeaseIn(actionLeaseDir(), key)
	if err != nil {
		if errors.Is(err, state.ErrLeaseHeld) {
			return nil, ErrActionLeaseHeld
		}
		return nil, err
	}
	now := time.Now().Unix()
	var exp int64
	if ttlSec > 0 {
		exp = now + ttlSec
	}
	al := &ActionLease{
		Key:        key,
		RepoRoot:   filepath.Clean(strings.TrimSpace(repoRoot)),
		Branch:     strings.TrimSpace(branch),
		ActionKind: strings.ToLower(strings.TrimSpace(actionKind)),
		AcquiredAt: now,
		ExpiresAt:  exp,
		lease:      l,
	}
	meta, _ := json.Marshal(actionLeaseMeta{
		Key:        al.Key,
		RepoRoot:   al.RepoRoot,
		Branch:     al.Branch,
		ActionKind: al.ActionKind,
		AcquiredAt: al.AcquiredAt,
		ExpiresAt:  al.ExpiresAt,
	})
	_ = state.WriteFile(filepath.Join(actionLeaseDir(), key+".json"), meta, 0o600)
	return al, nil
}

// Release releases the kernel flock held by this ActionLease.
func (a *ActionLease) Release() error {
	if a == nil || a.lease == nil {
		return nil
	}
	err := a.lease.Close()
	a.lease = nil
	return err
}

// IsActionLeaseHeld probes whether another active process currently holds the
// single-flight lease for (repoRoot, branch, actionKind).
func IsActionLeaseHeld(repoRoot, branch, actionKind string) bool {
	if strings.TrimSpace(repoRoot) == "" || strings.TrimSpace(actionKind) == "" {
		return false
	}
	key := CanonicalActionLeaseKey(repoRoot, branch, actionKind)
	l, err := state.TryLeaseIn(actionLeaseDir(), key)
	if err != nil {
		return errors.Is(err, state.ErrLeaseHeld)
	}
	_ = l.Close()
	return false
}
