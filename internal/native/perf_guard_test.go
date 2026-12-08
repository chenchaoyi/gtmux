package native

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/launchhost"
)

func TestPerfGuardNativeLiveBatchesExactProcessReads(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	origBatch := readAgentProcesses
	t.Cleanup(func() { readAgentProcesses = origBatch })

	batchCalls := 0
	var lastPIDs []int
	readAgentProcesses = func(pids []int) map[int]launchhost.AgentProcess {
		batchCalls++
		lastPIDs = append([]int(nil), pids...)
		out := make(map[int]launchhost.AgentProcess, len(pids))
		for _, pid := range pids {
			out[pid] = launchhost.AgentProcess{PID: pid, Comm: "codex", Start: "Tue Dec 8 01:00:00 2026"}
		}
		return out
	}

	now := time.Now().Unix()
	if got := Live(now); len(got) != 0 {
		t.Fatalf("empty store returned %+v", got)
	}
	if batchCalls != 0 {
		t.Fatalf("empty store triggered %d batch process queries, want 0", batchCalls)
	}

	// Save 5 exact-snapshot records sharing the live test process PID (4 matching, 1 mismatched start).
	pid := os.Getpid()
	for i := 0; i < 4; i++ {
		r := Record{
			SessionID:    fmt.Sprintf("live-%d", i),
			Agent:        "codex",
			PID:          pid,
			Comm:         "codex",
			ProcessStart: "Tue Dec 8 01:00:00 2026",
			State:        "idle",
			UpdatedAt:    now - int64(i),
		}
		if err := Save(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := Save(Record{
		SessionID:    "reused-pid",
		Agent:        "codex",
		PID:          pid,
		Comm:         "codex",
		ProcessStart: "Mon Dec 7 00:00:00 2026",
		State:        "idle",
		UpdatedAt:    now,
	}); err != nil {
		t.Fatal(err)
	}

	got := Live(now)
	if batchCalls != 1 {
		t.Fatalf("5 exact-snapshot records triggered %d batch process queries, want 1", batchCalls)
	}
	if len(lastPIDs) != 5 {
		t.Fatalf("batched pid count = %d, want 5", len(lastPIDs))
	}
	if len(got) != 4 {
		t.Fatalf("live rows = %d, want 4 (mismatched birth pruned)", len(got))
	}
}
