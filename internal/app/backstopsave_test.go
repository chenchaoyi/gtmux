package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

// The backstop exists so a stopped autosave can't quietly cost you your working set.
// It used to ask the wrong question — "is the autosave trigger written into
// status-right?" — and that question said YES on a machine where nothing had saved for
// six hours, because the trigger only runs while a terminal is attached and redrawing.
// The tests below pin the corrected question (has the FILE gone stale?) and the race
// lesson that survives it (a save that IS being written stands the backstop down).

// The save script must be invoked with "quiet". Without it resurrect forks a spinner that
// writes "Saving..." into tmux's message line on every client — the unexplained flicker —
// and displays a completion message on top.
func TestBackstopSaveRunsTheScriptQuietly(t *testing.T) {
	args := resurrectSaveArgs("/path/to/save.sh")
	if len(args) < 2 || args[len(args)-1] != "quiet" {
		t.Fatalf("save invocation = %v; want it to end with \"quiet\" (else it paints \"Saving...\" on every client)", args)
	}
	if !strings.HasSuffix(args[len(args)-2], "save.sh") {
		t.Errorf("save invocation = %v; want the script then \"quiet\"", args)
	}
}

const armedStatusRight = "#[fg=blue]%H:%M #(/Users/x/.tmux/plugins/tmux-continuum/scripts/continuum_save.sh)"

// THE BUG, in its own terms. The trigger is present — status-right says an autosave is
// armed — and yet nothing has written the save for hours, because the Mac was asleep and
// a status-bar trigger cannot fire without a status bar to draw. Under the old rule this
// read as "continuum is handling it" and the backstop never fired; 3.5 days of the
// commander's machine produced 76 such gaps, the longest just under six hours.
func TestBackstopFiresWhenAnArmedAutosaveIsNotActuallySaving(t *testing.T) {
	now := time.Now()
	dead := writeSaveWithAge(t, 6*time.Hour) // the measured worst case

	if !shouldBackstopSave(armedStatusRight, dead, now) {
		t.Error("a 6h-old save must trigger the backstop even with the trigger in status-right — " +
			"written into the status bar is not the same as running")
	}
	// A doubled trigger is the same story: still only a claim.
	if !shouldBackstopSave(armedStatusRight+" "+armedStatusRight, dead, now) {
		t.Error("two triggers that saved nothing for 6h are still saving nothing")
	}
}

// The other half: an autosave that IS working keeps the file fresh, and freshness is what
// stands the backstop down. This is the race guard — two concurrent save_all runs over the
// same files produced paired saves and a truncated pane_contents.tar.gz — now expressed as
// evidence rather than configuration.
func TestBackstopStandsDownWhileSavesKeepLanding(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		name        string
		statusRight string
		age         time.Duration
	}{
		{"armed and saving every few minutes", armedStatusRight, 4 * time.Minute},
		{"armed, inside the wider armed grace", armedStatusRight, 15 * time.Minute},
		{"no trigger at all, but something saved recently", "#[fg=blue]%H:%M", 3 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if shouldBackstopSave(tc.statusRight, writeSaveWithAge(t, tc.age), now) {
				t.Errorf("a %v-old save must not trigger a second saver", tc.age)
			}
		})
	}
}

// With no trigger at all, nothing else can be saving, so the backstop steps in sooner.
// The gap between the two thresholds is the whole benefit of the doubt an armed autosaver
// gets — and the reason it is finite is the test above it.
func TestAnArmedAutosaverGetsMoreRopeThanAMissingOne(t *testing.T) {
	if backstopStaleAfter(armedStatusRight) <= backstopStaleAfter("#[fg=blue]%H:%M") {
		t.Fatal("an armed autosaver must get a WIDER grace than one that isn't there at all")
	}
	now := time.Now()
	between := writeSaveWithAge(t, 12*time.Minute) // past the disarmed line, inside the armed one
	if !shouldBackstopSave("#[fg=blue]%H:%M", between, now) {
		t.Error("no trigger + 12m of silence: nothing else is saving, so gtmux must")
	}
	if shouldBackstopSave(armedStatusRight, between, now) {
		t.Error("trigger present + 12m of silence: still inside the armed grace, leave it alone")
	}
}

// A save that isn't there at all is the most stale thing possible — never a reason to
// skip saving.
func TestBackstopFiresWhenThereIsNoSaveAtAll(t *testing.T) {
	if !shouldBackstopSave(armedStatusRight, "", time.Now()) {
		t.Error("no save file → the backstop must fire, armed or not")
	}
}

// tmux-resurrect removes an identical new layout instead of updating `last`.
// A successful check of unchanged content must not run save.sh on every tick.
func TestBackstopSuccessfulUnchangedSaveWaitsForNextInterval(t *testing.T) {
	now := time.Now()
	old := writeSaveWithAge(t, time.Hour)
	if shouldAttemptBackstop(armedStatusRight, old, now.Add(-time.Minute).Unix(), true, now) {
		t.Fatal("a successful unchanged save one minute ago must suppress another attempt")
	}
	if !shouldAttemptBackstop(armedStatusRight, old, now.Add(-21*time.Minute).Unix(), true, now) {
		t.Fatal("an old unchanged save must be checked again after the armed interval")
	}
	if !shouldAttemptBackstop(armedStatusRight, old, 0, false, now) {
		t.Fatal("a stale save with no recorded attempt must be checked immediately")
	}
}

func TestBackstopFailedSaveRetriesWithoutTickStorm(t *testing.T) {
	now := time.Now()
	old := writeSaveWithAge(t, time.Hour)
	if shouldAttemptBackstop(armedStatusRight, old, now.Add(-time.Minute).Unix(), false, now) {
		t.Fatal("a failed save must not retry on the next 20-second tick")
	}
	if !shouldAttemptBackstop(armedStatusRight, old, now.Add(-3*time.Minute).Unix(), false, now) {
		t.Fatal("a failed save should retry after the short failure interval")
	}
}

func TestBackstopAttemptMarkerSurvivesRestart(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	writeBackstopAttempt(1234, true)
	if at, ok := readBackstopAttempt(); at != 1234 || !ok {
		t.Fatalf("successful attempt read as (%d,%v)", at, ok)
	}
	writeBackstopAttempt(2345, false)
	if at, ok := readBackstopAttempt(); at != 2345 || ok {
		t.Fatalf("failed attempt read as (%d,%v)", at, ok)
	}
}

func TestRBR001BackstopDefersDuringRestoreLeaseAndSettleGrace(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	resurrectDir := filepath.Join(home, ".tmux", "resurrect")
	if err := os.MkdirAll(resurrectDir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_797_000_000, 0)
	oldSave := filepath.Join(resurrectDir, "tmux_resurrect_20261212T222802.txt")
	if err := os.WriteFile(oldSave, []byte("pane\twork\t0\t1\t:*\t0\tagy\t:/tmp\t1\tagy\t:agy\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	staleTime := now.Add(-2 * time.Hour)
	if err := os.Chtimes(oldSave, staleTime, staleTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(oldSave, filepath.Join(resurrectDir, "last")); err != nil {
		t.Fatal(err)
	}

	origServerUp := backstopServerUp
	origTmuxOpt := backstopTmuxOpt
	origRestoreActive := backstopRestoreActive
	origSleep := backstopSleep
	origRunSave := backstopRunSave
	origNow := backstopNow
	origTmuxBin := tmux.Bin
	t.Cleanup(func() {
		backstopServerUp = origServerUp
		backstopTmuxOpt = origTmuxOpt
		backstopRestoreActive = origRestoreActive
		backstopSleep = origSleep
		backstopRunSave = origRunSave
		backstopNow = origNow
		tmux.Bin = origTmuxBin
		backstopSaving.Store(false)
	})

	waitIdle := func() {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for backstopSaving.Load() {
			if time.Now().After(deadline) {
				t.Fatal("timed out waiting for backstop goroutine to settle")
			}
			time.Sleep(5 * time.Millisecond)
		}
	}

	var saves atomic.Int32
	var restoreCompletedOpt string
	backstopServerUp = func() bool { return true }
	backstopTmuxOpt = func(name string) string {
		if name == restoreCompletedAtOpt {
			return restoreCompletedOpt
		}
		if name == "status-right" {
			return armedStatusRight
		}
		return ""
	}
	backstopRestoreActive = restoreExecutionActive
	backstopNow = func() time.Time { return now }
	backstopSleep = func(time.Duration) {}
	backstopRunSave = func(string) bool {
		saves.Add(1)
		return true
	}

	// 1) Active restore-execution kernel lease suppresses maybeBackstopSave before launch.
	lease, err := restoreExecutionLease()
	if err != nil {
		t.Fatalf("acquire restore lease: %v", err)
	}
	if !restoreExecutionActive() {
		lease.Close()
		t.Fatal("restoreExecutionActive must report true while restore-execution lease is held")
	}
	maybeBackstopSave()
	waitIdle()
	if got := saves.Load(); got != 0 {
		lease.Close()
		t.Fatalf("backstop saved %d times while restore-execution lease was held", got)
	}
	lease.Close()
	if restoreExecutionActive() {
		t.Fatal("restoreExecutionActive must report false once restore-execution lease is released")
	}

	// 2) Restore starting during backstopArmedYield stands down before save.sh runs.
	var yieldLease *state.Lease
	var yieldErr error
	backstopSleep = func(time.Duration) {
		yieldLease, yieldErr = restoreExecutionLease()
	}
	maybeBackstopSave()
	waitIdle()
	if yieldErr != nil {
		t.Fatalf("acquire restore lease during yield: %v", yieldErr)
	}
	if yieldLease != nil {
		yieldLease.Close()
	}
	if got := saves.Load(); got != 0 {
		t.Fatalf("backstop saved %d times after restore acquired lease during yield", got)
	}

	// 3) Post-restore settle grace suppresses backstop until backstopRestoreGrace elapses.
	backstopSleep = func(time.Duration) {}
	if withinRestoreSaveGrace("", now) || withinRestoreSaveGrace("not-a-number", now) {
		t.Fatal("unset or invalid restore completion timestamp must not suppress saves")
	}
	if withinRestoreSaveGrace(strconv.FormatInt(now.Add(time.Minute).Unix(), 10), now) {
		t.Fatal("future timestamp must not suppress saves indefinitely")
	}
	if !withinRestoreSaveGrace(strconv.FormatInt(now.Add(-time.Minute).Unix(), 10), now) {
		t.Fatal("timestamp within 3m grace must suppress saves")
	}
	if withinRestoreSaveGrace(strconv.FormatInt(now.Add(-backstopRestoreGrace).Unix(), 10), now) {
		t.Fatal("timestamp at/past 3m grace boundary must permit saves")
	}
	restoreCompletedOpt = strconv.FormatInt(now.Add(-time.Minute).Unix(), 10)
	maybeBackstopSave()
	waitIdle()
	if got := saves.Load(); got != 0 {
		t.Fatalf("backstop saved %d times during post-restore settle grace", got)
	}

	// Once grace expires and no restore lease is held, backstop saves normally.
	restoreCompletedOpt = strconv.FormatInt(now.Add(-backstopRestoreGrace-time.Second).Unix(), 10)
	maybeBackstopSave()
	waitIdle()
	if got := saves.Load(); got != 1 {
		t.Fatalf("backstop saves after grace expired = %d, want 1", got)
	}

	// 4) deferAutosaveForRestore stamps both @continuum-save-last-timestamp and @gtmux_restore_completed_at.
	logPath := filepath.Join(t.TempDir(), "tmux-args.log")
	stub := filepath.Join(t.TempDir(), "tmux")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"" + logPath + "\"\n"
	if err := os.WriteFile(stub, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	tmux.Bin = stub
	deferAutosaveForRestore(now)
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read stub tmux log: %v", err)
	}
	stamp := strconv.FormatInt(now.Unix(), 10)
	lines := string(raw)
	if !strings.Contains(lines, "set-option -gq "+continuumLastSaveOpt+" "+stamp) {
		t.Fatalf("missing continuum timestamp bump in tmux calls:\n%s", lines)
	}
	if !strings.Contains(lines, "set-option -gq "+restoreCompletedAtOpt+" "+stamp) {
		t.Fatalf("missing restore completion grace marker in tmux calls:\n%s", lines)
	}
}
