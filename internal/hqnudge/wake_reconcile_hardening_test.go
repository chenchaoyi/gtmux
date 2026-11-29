package hqnudge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// HQW-001: Verify reboot st_dev renumbering on unparked .sending claims and active
// reconciliation of event-attested or confirmed-superseded .native-uncertain wakes.
func TestHQW001_RebootDeviceChangeAndUncertainWakeReconciliation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := time.Unix(1_795_920_000, 0)
	nowNano := now.UnixNano()

	if err := state.MkdirAll(queueDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := state.MkdirAll(nativePinDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := state.MkdirAll(nativeIntentDir(), 0o700); err != nil {
		t.Fatal(err)
	}

	makeClaim := func(baseName, payload, id string, submittedAt int64) (string, nativeIntent) {
		t.Helper()
		claimPath := filepath.Join(queueDir(), baseName+sendingSuffix)
		if err := state.WritePrivateFile(claimPath, []byte(payload)); err != nil {
			t.Fatal(err)
		}
		intent, err := prepareNativeIntent("%14", id, payload, []string{claimPath})
		if err != nil {
			t.Fatal(err)
		}
		intent.Outcome = "uncertain"
		intent.Reason = issueUnknownInput
		intent.SubmittedAt = submittedAt
		if err := writeNativeIntent(intent); err != nil {
			t.Fatal(err)
		}
		return claimPath, intent
	}

	// 1. Pre-reboot .sending claim whose saved FileID carries an older st_dev while
	//    retaining the exact live inode, ctime, and SHA-256 on its .pin hardlink.
	claim1, intent1 := makeClaim(
		"1795900000000000000-1-aaaa1111aaaa1111aaaa1111aaaa1111.p1.txt",
		"» · gtmux·tick  seq 10-20 │ 1 done · #111aaa",
		"#111aaa",
		now.Add(-10*time.Minute).UnixNano(),
	)
	oldPath1 := nativeIntentPath(intent1)
	_ = os.Remove(oldPath1)
	_, ino, _ := strings.Cut(intent1.Entries[0].FileID, ":")
	intent1.Entries[0].FileID = "99999999:" + ino
	if err := writeNativeIntent(intent1); err != nil {
		t.Fatal(err)
	}

	// 2. Uncertain batch attested in events.jsonl via UserPromptSubmit carrying #222bbb.
	_, intent2 := makeClaim(
		"1795919900000000000-2-bbbb2222bbbb2222bbbb2222bbbb2222.p0.txt",
		"» ◆ gtmux·waiting  demo:0.0 (%9) │ permission · #222bbb",
		"#222bbb",
		now.Add(-20*time.Second).UnixNano(),
	)
	_ = intent2
	events.Append(events.Record{
		Ts:      now.Add(-15 * time.Second).Unix(),
		Event:   "UserPromptSubmit",
		Pane:    "%14",
		Summary: "#222bbb",
	})

	recordIssue(issueClaimConflict, now.Add(-10*time.Minute).UnixNano())
	recordIssue(issueUnknownInput, now.Add(-20*time.Second).UnixNano())

	protected, err := recoverNativeIntentsWithProtectionAt(nowNano)
	if err != nil || len(protected) != 0 {
		t.Fatalf("recoverNativeIntents failed on reboot st_dev change: protected=%v err=%v", protected, err)
	}
	if _, statErr := os.Lstat(claim1); !os.IsNotExist(statErr) {
		t.Fatalf("expected .sending claim1 to be parked into .native-uncertain, statErr=%v", statErr)
	}
	noteCleanRecovery(nowNano)

	// Record a subsequent confirmed wake delivery after both uncertain submissions.
	noteConfirmedDelivery(now.Unix())
	pruneTerminalWakeEvidence(now)

	health := ReadHealth(now.Unix())
	if health.Uncertain != 0 || len(health.Issues) != 0 {
		t.Fatalf("expected all uncertain wakes and issues to reconcile cleanly, got %+v", health)
	}

	archiveBytes, err := os.ReadFile(terminalArchivePath())
	if err != nil {
		t.Fatalf("expected terminal-archive.jsonl to exist: %v", err)
	}
	archiveText := string(archiveBytes)
	if !strings.Contains(archiveText, "confirmed-by-event-receipt") || !strings.Contains(archiveText, "superseded-after-confirmed-wake") {
		t.Fatalf("expected both reconciliation reasons in terminal archive:\n%s", archiveText)
	}
}

// HQW-002: Verify fresh active HQ turn marker extends queue stall threshold to 45m while
// idle HQ retains the 10m stall detection.
func TestHQW002_BusyHQTurnExtendsQueueStallThreshold(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	prevTarget := nativeWakeTarget
	t.Cleanup(func() { nativeWakeTarget = prevTarget })
	nativeWakeTarget = func() string { return "%14" }

	now := time.Unix(1_795_920_000, 0)
	if err := state.MkdirAll(queueDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	queued := filepath.Join(queueDir(), "1795918800000000000-1-cccc3333cccc3333cccc3333cccc3333.p1.txt")
	if err := state.WritePrivateFile(queued, []byte("» · gtmux·tick  seq 1-2")); err != nil {
		t.Fatal(err)
	}
	twentyMinAgo := now.Add(-20 * time.Minute)
	if err := os.Chtimes(queued, twentyMinAgo, twentyMinAgo); err != nil {
		t.Fatal(err)
	}

	// Idle HQ (no active/%14 marker): 20m queued wake IS stalled (>10m).
	idleHealth := ReadHealth(now.Unix())
	if len(idleHealth.Issues) != 1 || idleHealth.Issues[0].Reason != "stalled" || !Degraded(now.Unix()) {
		t.Fatalf("idle HQ at 20m should report stalled: health=%+v degraded=%v", idleHealth, Degraded(now.Unix()))
	}

	// Busy HQ (fresh active/%14 marker modified 5m ago): 20m queued wake is NOT stalled.
	activePath := state.ActivePath("%14")
	if err := state.MkdirAll(filepath.Dir(activePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteFile(activePath, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	fiveMinAgo := now.Add(-5 * time.Minute)
	if err := os.Chtimes(activePath, fiveMinAgo, fiveMinAgo); err != nil {
		t.Fatal(err)
	}

	busyHealth := ReadHealth(now.Unix())
	for _, iss := range busyHealth.Issues {
		if iss.Reason == "stalled" {
			t.Fatalf("busy HQ at 20m must not report stalled: %+v", busyHealth)
		}
	}
	if Degraded(now.Unix()) {
		t.Fatal("busy HQ at 20m must not report Degraded")
	}

	// Stale active marker (>45m old, e.g. 50m ago): stall detection resumes.
	fiftyMinAgo := now.Add(-50 * time.Minute)
	if err := os.Chtimes(activePath, fiftyMinAgo, fiftyMinAgo); err != nil {
		t.Fatal(err)
	}
	wedgedHealth := ReadHealth(now.Unix())
	var raw []byte
	raw, _ = json.Marshal(wedgedHealth)
	if len(wedgedHealth.Issues) != 1 || wedgedHealth.Issues[0].Reason != "stalled" {
		t.Fatalf("wedged >45m active marker must report stalled: %s", raw)
	}
}
