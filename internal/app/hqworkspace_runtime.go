package app

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
)

// Verified delivery can wait for a receipt. Keep it off the feed's fast tick so
// lifecycle detection, notification routing and HTTP/SSE service keep progressing.
type workspaceRunner struct{ running atomic.Bool }

func (r *workspaceRunner) start(work func()) {
	if !r.running.CompareAndSwap(false, true) {
		return
	}
	go func() { defer r.running.Store(false); work() }()
}

var workspaceBackground workspaceRunner
var workspaceCompactRunner workspaceRunner

const (
	workspaceCompactSoftBytes  = 8 << 20     // Compact promptly once records.json passes 8 MiB.
	workspaceCompactCooldown   = 10 * 60     // Min seconds between size-triggered compactions.
	workspaceCompactPeriodicAt = 6 * 60 * 60 // Periodic compaction interval in seconds.
)

var (
	workspaceCompactMu   sync.Mutex
	workspaceCompactLast int64
)

func scheduleWorkspaceWork() {
	if workspaceBackground.running.Load() {
		return
	}
	s := workspaceStore()
	pending, err := s.HasPendingMessages()
	if err != nil {
		diag.ReportStoreFailure("hq-workspace", err)
		return
	}
	if !pending {
		for _, t := range dispatch.ListTasks() {
			if t.MatterID != "" && !t.MatterLinked && (t.Delivered || t.State == string(dispatch.StateQueued)) {
				pending = true
				break
			}
		}
	}
	if !pending {
		return
	}
	workspaceBackground.start(func() {
		if _, err := pumpWorkspace(s, time.Now().Unix()); err != nil {
			diag.ReportStoreFailure("hq-workspace", err)
		}
		if err := reconcileWorkspaceTasks(s); err != nil {
			diag.ReportStoreFailure("hq-workspace-membership", err)
		}
	})
}

// maybeCompactWorkspace runs archive-before-prune compaction in the background
// on a periodic 6-hour cadence, or promptly (with cooldown) whenever
// workspace/records.json exceeds the 8 MiB soft threshold.
func maybeCompactWorkspace() {
	if workspaceCompactRunner.running.Load() {
		return
	}
	s := workspaceStore()
	sz, err := s.SnapshotBytes()
	if err != nil || sz == 0 {
		return
	}
	now := time.Now().Unix()
	workspaceCompactMu.Lock()
	due := false
	if sz >= workspaceCompactSoftBytes {
		due = workspaceCompactLast == 0 || now-workspaceCompactLast >= workspaceCompactCooldown
	} else {
		due = workspaceCompactLast == 0 || now-workspaceCompactLast >= workspaceCompactPeriodicAt
	}
	if due {
		workspaceCompactLast = now
	}
	workspaceCompactMu.Unlock()
	if !due {
		return
	}
	workspaceCompactRunner.start(func() {
		if _, err := s.Compact(time.Now().Unix(), hqworkspace.DefaultCompactionPolicy()); err != nil {
			diag.ReportStoreFailure("hq-workspace-compact", err)
		}
	})
}

// workspaceServeFastTick is the workspace portion of serve's existing callback.
// Keeping the real entry together permits an isolated pipeline test without
// starting unrelated resource/limits workers or touching an actual HQ input.
func workspaceServeFastTick() {
	scheduleWorkspaceWork()
	scheduleWorkspaceReconciliation()
}
