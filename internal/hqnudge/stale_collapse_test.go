package hqnudge

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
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

// C2HQ-008: Proactive standing wake classes (matter·neglect, horizon·brief, git·hygiene,
// pr·watch, stuck·working) collapse when offline-expired, and neither CollapseStaleOnStart
// nor retireObsoleteRetries emits duplicate diag.Refused wake logs.
func TestC2HQ008_OfflineCollapseProactiveClassesAndCleanDiagOutcomes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := state.MkdirAll(queueDir(), 0o700); err != nil {
		t.Fatal(err)
	}

	nowSec := int64(1_800_000_000)
	nowNano := nowSec * int64(time.Second)
	expiredNano := nowNano - int64(3*time.Hour)

	proactive := []string{
		hqwake.Line(hqwake.ClassMatterNeglect, "2 matter(s)", "m1(stale)"),
		hqwake.Line(hqwake.ClassHorizonBrief, "morning", "stale-matters:2"),
		hqwake.Line(hqwake.ClassGitHygiene, "1 finding(s)", "dirty worktree"),
		hqwake.Line(hqwake.ClassPRWatch, "1 PR finding(s)", "CI red"),
		hqwake.Line(hqwake.ClassStuckWorking, "dev:0.0 (%9)", "working 25m"),
	}
	for i, line := range proactive {
		name := fmt.Sprintf("%019d-100-p%d.p%d.txt", expiredNano+int64(i+1), i, hqwake.PriorityOf(line))
		if err := state.WritePrivateFile(filepath.Join(queueDir(), name), []byte(line)); err != nil {
			t.Fatal(err)
		}
	}

	got := CollapseStaleOnStart(nowNano, 2*time.Hour)
	if got != len(proactive) {
		t.Fatalf("CollapseStaleOnStart collapsed %d proactive wakes, want %d", got, len(proactive))
	}

	// Also exercise retireObsoleteRetries for superseded retries.
	baseRetry := fmt.Sprintf("%019d-100-op99.p1.k-done-_9.txt", nowNano)
	retryFile := retryName(baseRetry, retryState{Number: 1, At: nowNano, Target: strings.Repeat("a", 32)})
	if err := state.WritePrivateFile(filepath.Join(queueDir(), retryFile), []byte(hqwake.Line(hqwake.ClassDone, "%9", "old retry"))); err != nil {
		t.Fatal(err)
	}
	retireObsoleteRetries(".k-done-_9", nowNano)

	b, err := os.ReadFile(filepath.Join(state.LogsDir(), time.Now().Format("2006-01-02")+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	expiredOK := 0
	supersededOK := 0
	for _, raw := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if raw == "" {
			continue
		}
		var rec diag.Entry
		if err := json.Unmarshal([]byte(raw), &rec); err != nil {
			t.Fatalf("unmarshal log line %q: %v", raw, err)
		}
		reason, _ := rec.Attrs["reason"].(string)
		if reason == events.DropExpiredOffline {
			if rec.Outcome != diag.OK {
				t.Errorf("expired-offline emitted non-OK diag record: %s", raw)
			}
			expiredOK++
		}
		if reason == events.DropSuperseded {
			if rec.Outcome != diag.OK {
				t.Errorf("superseded emitted non-OK diag record: %s", raw)
			}
			supersededOK++
		}
	}
	if expiredOK != len(proactive) {
		t.Errorf("expected exactly %d clean expired-offline diag records (no duplicates), got %d", len(proactive), expiredOK)
	}
	if supersededOK != 1 {
		t.Errorf("expected exactly 1 clean superseded diag record (no duplicates), got %d", supersededOK)
	}
}
