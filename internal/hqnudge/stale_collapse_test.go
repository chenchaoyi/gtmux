package hqnudge

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// TestCollapseStaleOnStartAuditsAndPreservesProtected verifies HCA-004:
// expired ordinary transient wakes (>2h) are removed, audited with
// DropExpiredOffline, and collapsed into one compact summary wake, while
// expired urgent wakes, fresh transient wakes, and all protected/in-flight
// queue entries (.hqrelay, .hqwait, .sending) remain untouched.
func TestCollapseStaleOnStartAuditsAndPreservesProtected(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := state.MkdirAll(queueDir(), 0o700); err != nil {
		t.Fatal(err)
	}

	nowSec := int64(1_800_000_000)
	nowNano := nowSec * int64(time.Second)
	expiredNano := nowNano - int64(3*time.Hour)
	freshNano := nowNano - int64(30*time.Minute)

	writeEntry := func(dueNano int64, seq int, line, suffix string) string {
		name := fmt.Sprintf("%019d-100-op%d.p%d%s", dueNano, seq, hqwake.PriorityOf(line), suffix)
		path := filepath.Join(queueDir(), name)
		if err := state.WritePrivateFile(path, []byte(line)); err != nil {
			t.Fatal(err)
		}
		return name
	}

	// 5 expired ordinary transient wakes -> MUST be collapsed & audited.
	expiredTransient := []string{
		writeEntry(expiredNano+1, 1, hqwake.Line(hqwake.ClassDone, "%10 api:0.0", "finished"), ".txt"),
		writeEntry(expiredNano+2, 2, hqwake.Line(hqwake.ClassGoalChanged, "%11 api:0.1", "new goal"), ".txt"),
		writeEntry(expiredNano+3, 3, hqwake.Line(hqwake.ClassNewSession, "%12 api:0.2"), ".txt"),
		writeEntry(expiredNano+4, 4, hqwake.Line(hqwake.ClassTick, "seq 1-20", "3 done"), ".txt"),
		writeEntry(expiredNano+5, 5, hqwake.Line(hqwake.ClassResourceWarn, "disk amber", "free 18GB"), ".txt"),
	}

	// 3 expired urgent wakes -> MUST be preserved.
	expiredUrgent := []string{
		writeEntry(expiredNano+6, 6, hqwake.Line(hqwake.ClassWaiting+"·permission", "%13 api:0.3", "approve"), ".txt"),
		writeEntry(expiredNano+7, 7, hqwake.Line(hqwake.ClassCrash, "%14 api:0.4", "StopFailure"), ".txt"),
		writeEntry(expiredNano+8, 8, hqwake.Line(hqwake.ClassAsks, "%15 api:0.5", "need answer"), ".txt"),
	}

	// 1 fresh (<2h) transient wake -> MUST be preserved.
	freshTransient := writeEntry(freshNano, 9, hqwake.Line(hqwake.ClassDone, "%16 api:0.6", "recent"), ".txt")

	// 3 expired protected / in-flight entries -> MUST be preserved.
	protectedRelay := writeEntry(expiredNano+10, 10, hqwake.Line(hqwake.ClassAgentRelay, "%17 relay", "ask"), relayAttentionSuffix)
	protectedWait := writeEntry(expiredNano+11, 11, hqwake.Line(hqwake.ClassWaiting, "%18 wait", "blocked"), waitingWakeSuffix)
	inFlightSending := writeEntry(expiredNano+12, 12, hqwake.Line(hqwake.ClassDone, "%19 sending", "in-flight"), ".txt"+sendingSuffix)

	got := CollapseStaleOnStart(nowNano, 2*time.Hour)
	if got != len(expiredTransient) {
		t.Fatalf("CollapseStaleOnStart collapsed %d entries, want %d", got, len(expiredTransient))
	}

	// Verify expired transient files were removed.
	for _, name := range expiredTransient {
		if _, err := os.Stat(filepath.Join(queueDir(), name)); !os.IsNotExist(err) {
			t.Errorf("expired transient wake %s should have been removed", name)
		}
	}

	// Verify urgent, fresh, and protected/in-flight entries remain untouched.
	mustKeep := append(append([]string{}, expiredUrgent...), freshTransient, protectedRelay, protectedWait, inFlightSending)
	for _, name := range mustKeep {
		if _, err := os.Stat(filepath.Join(queueDir(), name)); err != nil {
			t.Errorf("protected/urgent/fresh entry %s must remain intact: %v", name, err)
		}
	}

	// Verify exactly one compact summary wake was enqueued.
	entries, err := os.ReadDir(queueDir())
	if err != nil {
		t.Fatal(err)
	}
	keptSet := map[string]bool{}
	for _, name := range mustKeep {
		keptSet[name] = true
	}
	var summaryFiles []string
	for _, e := range entries {
		if keptSet[e.Name()] {
			continue
		}
		summaryFiles = append(summaryFiles, e.Name())
	}
	if len(summaryFiles) != 1 {
		t.Fatalf("expected exactly 1 collapsed summary file, got %d: %v", len(summaryFiles), summaryFiles)
	}
	body, err := os.ReadFile(filepath.Join(queueDir(), summaryFiles[0]))
	if err != nil {
		t.Fatal(err)
	}
	summary := string(body)
	if !strings.Contains(summary, "collapsed 5 stale offline wakes") || !strings.Contains(summary, "gtmux digest --json") {
		t.Errorf("unexpected summary wake content: %q", summary)
	}

	// Verify every collapsed wake was audited with reason expired-offline.
	recs, _ := events.ReadSince(0)
	audited := 0
	for _, r := range recs {
		if r.Event == events.AuditEventWakeDropped && strings.HasPrefix(r.Summary, events.DropExpiredOffline+": ") {
			audited++
		}
	}
	if audited != len(expiredTransient) {
		t.Errorf("audited DropExpiredOffline records = %d, want %d", audited, len(expiredTransient))
	}
}
