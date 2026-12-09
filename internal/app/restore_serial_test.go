package app

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resume"
)

func serialSourceFixture(ctx context.Context, mode resumeMode, slots int) (*restoreSerialGate, *time.Time) {
	clock := time.Unix(1000, 0)
	g := newRestoreSerialGate(ctx, mode, slots)
	g.now = func() time.Time { return clock }
	g.pause = func(_ context.Context, d time.Duration) bool { clock = clock.Add(d); return true }
	g.observe = func(resumeAttempt) bool { return false }
	g.observeProcess = func(resumeAttempt) bool { return false }
	g.refreshProcs = func() {}
	return g, &clock
}

func TestRestoreSerialWaitsForReadyBeforeNextStart(t *testing.T) {
	g, _ := serialSourceFixture(context.Background(), resumeAuto, 2)
	var events []string
	checks := 0
	g.observe = func(a resumeAttempt) bool {
		if a.State != "pending" {
			t.Fatal("native confirmation lost pending CAS input")
		}
		if a.Pane == "A" {
			if strings.Contains(strings.Join(events, ","), "start-B") {
				t.Fatal("B started while A was not ready")
			}
			checks++
			if checks < 2 {
				return false
			}
			events = append(events, "ready-A")
		}
		return true
	}
	for _, pane := range []string{"A", "B"} {
		a, sent := g.run(func() (resumeAttempt, bool) {
			events = append(events, "start-"+pane)
			return resumeAttempt{Pane: pane, State: "pending"}, true
		})
		if !sent || a.State != "confirmed" {
			t.Fatalf("not confirmed: %+v", a)
		}
	}
	if strings.Join(events, ",") != "start-A,ready-A,start-B" || checks != 2 {
		t.Fatal(events, checks)
	}
}

func TestRestoreSerialTimeoutVisibleBeforeNextStartAndBudgetShared(t *testing.T) {
	// Without a post-launch settle pass, an unconfirmed pacing slot finalizes to startup-timeout immediately.
	g, clock := serialSourceFixture(context.Background(), resumeAuto, 2)
	g.settleBudget = 0
	began := *clock
	var terminal []string
	g.publish = func(a resumeAttempt) {
		if a.State != "pending" {
			terminal = append(terminal, a.Pane+":"+a.State)
		}
	}
	for _, pane := range []string{"A", "B"} {
		a, _ := g.run(func() (resumeAttempt, bool) {
			if pane == "B" && (len(terminal) != 1 || terminal[0] != "A:startup-timeout") {
				t.Fatal("B preceded visible A timeout", terminal)
			}
			return resumeAttempt{Pane: pane, State: "pending"}, true
		})
		if a.State != "startup-timeout" {
			t.Fatal(a)
		}
	}
	if clock.Sub(began) != restoreSerialBudget || g.remaining != 0 {
		t.Fatal("per-pane waits expanded batch budget", clock.Sub(began), g.remaining)
	}
	if strings.Join(terminal, ",") != "A:startup-timeout,B:startup-timeout" {
		t.Fatal(terminal)
	}

	// With post-launch settle enabled, cleanly accepted sends publish calm "launching" before B starts.
	g2, clock2 := serialSourceFixture(context.Background(), resumeAuto, 2)
	began2 := *clock2
	var phase1 []string
	g2.publish = func(a resumeAttempt) {
		if a.State != "pending" {
			phase1 = append(phase1, a.Pane+":"+a.State)
		}
	}
	for _, pane := range []string{"A", "B"} {
		a, _ := g2.run(func() (resumeAttempt, bool) {
			if pane == "B" && (len(phase1) != 1 || phase1[0] != "A:launching") {
				t.Fatal("B preceded visible A launching state", phase1)
			}
			return resumeAttempt{Pane: pane, Record: resume.Record{Agent: "codex"}, State: "pending"}, true
		})
		if a.State != "launching" || a.IssueState != "pending" {
			t.Fatalf("expected launching while awaiting settle: %+v", a)
		}
	}
	if clock2.Sub(began2) != restoreSerialBudget || g2.remaining != 0 {
		t.Fatal("per-pane waits expanded batch budget", clock2.Sub(began2), g2.remaining)
	}
}

func TestRestoreSerialCancelStopsFurtherStarts(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	g, _ := serialSourceFixture(ctx, resumeAuto, 2)
	starts := 0
	g.pause = func(context.Context, time.Duration) bool { cancel(); return false }
	for _, pane := range []string{"A", "B"} {
		a, _ := g.run(func() (resumeAttempt, bool) {
			starts++
			if pane == "B" {
				t.Fatal("cancelled queue started B")
			}
			return resumeAttempt{Pane: pane, State: "pending"}, true
		})
		if pane == "A" && a.State != "cancelled" {
			t.Fatal(a)
		}
	}
	if starts != 1 || !g.stopped {
		t.Fatal("queue ignored cancel")
	}
	pre, stop := context.WithCancel(context.Background())
	stop()
	g, _ = serialSourceFixture(pre, resumeAuto, 1)
	_, _ = g.run(func() (resumeAttempt, bool) { t.Fatal("pre-cancelled start"); return resumeAttempt{}, false })
}

func TestRestoreSerialTypeAndUnavailableDoNotWait(t *testing.T) {
	for _, tc := range []struct {
		mode  resumeMode
		state string
	}{{resumeType, "prefilled"}, {resumeAuto, "missing"}, {resumeAuto, "already-attempted"}} {
		g, _ := serialSourceFixture(context.Background(), tc.mode, 1)
		g.observe = func(resumeAttempt) bool { t.Fatal("unavailable/type observed as startup"); return false }
		g.pause = func(context.Context, time.Duration) bool { t.Fatal("unavailable/type waited"); return false }
		a, _ := g.run(func() (resumeAttempt, bool) {
			return resumeAttempt{Pane: "A", State: tc.state}, tc.state == "prefilled"
		})
		if a.State != tc.state || g.remaining != restoreSerialBudget {
			t.Fatal(a, g.remaining)
		}
	}
}

func TestRestoreSerialStableLocatorThenPaneOrder(t *testing.T) {
	panes := []struct{ loc, pane string }{{"z:0.0", "%1"}, {"a:2.0", "%3"}, {"a:10.0", "%4"}, {"a:2.0", "%2"}}
	sort.SliceStable(panes, func(i, j int) bool {
		return restoreSerialLess(panes[i].loc, panes[i].pane, panes[j].loc, panes[j].pane)
	})
	var got []string
	for _, p := range panes {
		got = append(got, p.loc+"/"+p.pane)
	}
	if strings.Join(got, ",") != "a:10.0/%4,a:2.0/%2,a:2.0/%3,z:0.0/%1" {
		t.Fatal(got)
	}
}

// serialNativeCommandMatches pins the actual executable/argv and keeps cwd/Home
// as data. A directory named gtmux, frontend, or bridge is not a launch target.
func serialNativeCommandMatches(command, cwd, home string, argv []string) bool {
	if len(argv) != 5 || !filepath.IsAbs(argv[0]) || filepath.Base(argv[0]) != "codex" ||
		argv[1] != "--no-alt-screen" || argv[2] != "--no-daemon" || argv[3] != "resume" || argv[4] == "" {
		return false
	}
	quote := func(word string) string { return "'" + strings.ReplaceAll(word, "'", "'\\''") + "'" }
	words := make([]string, len(argv))
	for i, word := range argv {
		words[i] = quote(word)
	}
	want := "cd -- " + quote(cwd) + " && env CODEX_HOME=" + quote(home) + " " + strings.Join(words, " ")
	return command == want
}

func TestRestoreSerialNativeIssueKeepsCommandEnterAndStoreOrder(t *testing.T) {
	// Explicit positive and negative contract cases; do not make test temp paths
	// avoid the words whose presence caused the original false positive.
	cwd, home := "/work/gtmux frontend bridge", "/home/gtmux frontend bridge"
	argv := []string{"/vendor/gtmux/bin/codex", "--no-alt-screen", "--no-daemon", "resume", "cnr-session"}
	command := "cd -- '/work/gtmux frontend bridge' && env CODEX_HOME='/home/gtmux frontend bridge' '/vendor/gtmux/bin/codex' '--no-alt-screen' '--no-daemon' 'resume' 'cnr-session'"
	if !serialNativeCommandMatches(command, cwd, home, argv) {
		t.Fatal("directory names changed native target classification")
	}
	for _, target := range []string{"gtmux", "frontend", "bridge"} {
		bad := strings.Replace(command, "'/vendor/gtmux/bin/codex'", "'/bin/"+target+"'", 1)
		if serialNativeCommandMatches(bad, cwd, home, argv) {
			t.Fatalf("accepted %s execution target", target)
		}
		badArgv := append([]string(nil), argv...)
		badArgv[0] = "/bin/" + target
		if serialNativeCommandMatches(bad, cwd, home, badArgv) {
			t.Fatalf("accepted %s argv target", target)
		}
	}
	for _, flag := range []string{"--frontend", "--bridge"} {
		bad := strings.Replace(command, "'resume'", "'"+flag+"' 'resume'", 1)
		if serialNativeCommandMatches(bad, cwd, home, argv) {
			t.Fatalf("accepted extra bridge routing %s", flag)
		}
	}
	plan, _, _ := cnrAppPlan(t)
	var events []string
	used := map[string]bool{}
	nativeRestoreReserve = func(id resume.NativeRestoreIdentity) (resume.NativeRestoreAttempt, error) {
		events = append(events, "reserve")
		return resume.NativeRestoreAttempt{State: "reserved", Identity: id}, nil
	}
	nativeRestoreSend = func(pane, command string, enter bool) error {
		if strings.Join(events, ",") != "reserve" || !used[plan.Record.SessionID] {
			t.Fatal("send preceded reservation")
		}
		if pane != plan.Pane.Pane || command != plan.Command || !enter {
			t.Fatal("native command/Enter changed")
		}
		argv := []string{plan.Binary.Physical, "--no-alt-screen", "--no-daemon", "resume", plan.Record.SessionID}
		if !serialNativeCommandMatches(command, plan.Record.Cwd, plan.Identity.Home, argv) {
			t.Fatal("default native route changed", command)
		}
		events = append(events, "send")
		return nil
	}
	nativeRestoreUpdate = func(a resume.NativeRestoreAttempt, next string) (resume.NativeRestoreAttempt, error) {
		events = append(events, next)
		a.State = next
		return a, nil
	}
	g, _ := serialSourceFixture(context.Background(), resumeAuto, 2)
	g.observe = func(a resumeAttempt) bool {
		if strings.Join(events, ",") != "reserve,send,pending" || a.Native == nil || a.Native.State != "pending" {
			t.Fatal("observation preceded stored pending", events)
		}
		return true // isolated readiness seam, not a real native confirmation result
	}
	a, _ := g.run(func() (resumeAttempt, bool) { return issueNativeRestoreContext(g.ctx, plan, resumeAuto, used) })
	if a.State != "confirmed" {
		t.Fatal(a)
	}
	_, sent := g.run(func() (resumeAttempt, bool) { return issueNativeRestoreContext(g.ctx, plan, resumeAuto, used) })
	if sent || strings.Join(events, ",") != "reserve,send,pending" {
		t.Fatal("same session replayed", events)
	}
}

func TestRestoreSerialCancelAfterReserveKeepsOccupationWithoutSend(t *testing.T) {
	plan, _, _ := cnrAppPlan(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	used := map[string]bool{}
	nativeRestoreReserve = func(id resume.NativeRestoreIdentity) (resume.NativeRestoreAttempt, error) {
		cancel()
		return resume.NativeRestoreAttempt{State: "reserved", Identity: id}, nil
	}
	nativeRestoreSend = func(string, string, bool) error { t.Fatal("sent after cancellation"); return nil }
	updates := 0
	nativeRestoreUpdate = func(a resume.NativeRestoreAttempt, next string) (resume.NativeRestoreAttempt, error) {
		if next != "not-sent" {
			t.Fatal(next)
		}
		updates++
		a.State = next
		return a, nil
	}
	a, sent := issueNativeRestoreContext(ctx, plan, resumeAuto, used)
	if sent || a.State != "cancelled" || !used[plan.Record.SessionID] || updates != 1 {
		t.Fatal(a, sent, used, updates)
	}
}

func TestRestoreSerialUncertainSendWaitsWithoutClaimingReady(t *testing.T) {
	for _, state := range []string{"unknown", "send-failed"} {
		g, clock := serialSourceFixture(context.Background(), resumeAuto, 2)
		began := *clock
		g.observe = func(resumeAttempt) bool {
			t.Fatal("uncertain delivery cannot be confirmed through pending CAS")
			return true
		}
		a, _ := g.run(func() (resumeAttempt, bool) { return resumeAttempt{Pane: "A", State: state}, false })
		if a.State != "startup-timeout" || a.IssueState != state || clock.Sub(began) != restoreSerialBudget/2 {
			t.Fatal(a, clock.Sub(began))
		}
		_, _ = g.run(func() (resumeAttempt, bool) {
			if a.State != "startup-timeout" {
				t.Fatal("B preceded uncertain A timeout")
			}
			return resumeAttempt{Pane: "B", State: "missing"}, false
		})
	}
}

func TestRestoreSerialSettleConfirmsPendingWithoutPromotingUncertain(t *testing.T) {
	g, clock := serialSourceFixture(context.Background(), resumeAuto, 4)
	began := *clock
	polls := map[string]int{}
	g.observe = func(a resumeAttempt) bool {
		if a.State != "pending" {
			t.Fatalf("settle observe lost pending CAS input: %+v", a)
		}
		if a.Pane == "%4" || a.Pane == "%5" {
			t.Fatalf("uncertain delivery %s must never be observed by settle", a.Pane)
		}
		polls[a.Pane]++
		return a.Pane == "%2" && polls[a.Pane] >= 2
	}
	attempts := []resumeAttempt{
		{Pane: "%1", Loc: "done:0.0", State: "confirmed", IssueState: "pending"},
		{Pane: "%2", Loc: "late:0.0", State: "startup-timeout", IssueState: "pending"},
		{Pane: "%3", Loc: "slow:0.0", State: "startup-timeout", IssueState: "pending"},
		{Pane: "%4", Loc: "unknown:0.0", State: "startup-timeout", IssueState: "unknown"},
		{Pane: "%5", Loc: "failed:0.0", State: "startup-timeout", IssueState: "send-failed"},
	}
	var notified []string
	settled := g.settle(attempts, func(a resumeAttempt) { notified = append(notified, a.Pane) })
	if len(settled) != 1 || settled[0].Pane != "%2" || attempts[1].State != "confirmed" {
		t.Fatalf("expected %%2 confirmed by settle: settled=%+v attempts=%+v", settled, attempts)
	}
	if strings.Join(notified, ",") != "%2" {
		t.Fatalf("unexpected settle notifications: %v", notified)
	}
	if attempts[2].State != "startup-timeout" || attempts[3].State != "startup-timeout" || attempts[4].State != "startup-timeout" {
		t.Fatalf("non-confirming or uncertain attempts mutated: %+v", attempts)
	}
	if clock.Sub(began) > g.settleBudget {
		t.Fatalf("settle exceeded budget: %v > %v", clock.Sub(began), g.settleBudget)
	}

	// Early exit: when every confirmable attempt confirms immediately, zero pause elapses.
	gFast, clockFast := serialSourceFixture(context.Background(), resumeAuto, 1)
	beganFast := *clockFast
	gFast.observe = func(resumeAttempt) bool { return true }
	gFast.pause = func(context.Context, time.Duration) bool {
		t.Fatal("paused after all confirmable attempts confirmed")
		return false
	}
	fastAttempts := []resumeAttempt{{Pane: "%9", Loc: "fast:0.0", State: "startup-timeout", IssueState: "pending"}}
	if got := gFast.settle(fastAttempts, nil); len(got) != 1 || fastAttempts[0].State != "confirmed" || !clockFast.Equal(beganFast) {
		t.Fatalf("early exit failed: got=%+v attempts=%+v", got, fastAttempts)
	}

	// Cancellation stops settle promptly.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	gCancel, _ := serialSourceFixture(ctx, resumeAuto, 1)
	cancelPolls := 0
	gCancel.observe = func(resumeAttempt) bool { cancelPolls++; return false }
	gCancel.pause = func(context.Context, time.Duration) bool { cancel(); return false }
	cancelAttempts := []resumeAttempt{{Pane: "%10", Loc: "cancel:0.0", State: "startup-timeout", IssueState: "pending"}}
	if got := gCancel.settle(cancelAttempts, nil); len(got) != 0 || cancelPolls != 1 || !gCancel.stopped {
		t.Fatalf("cancel failed: got=%+v polls=%d stopped=%v", got, cancelPolls, gCancel.stopped)
	}
}

func TestRestoreSerialSettleSmartProcessVerificationAndEarlyExit(t *testing.T) {
	// Mixed fleet:
	// - %1 (agy, non-hook): process becomes live on poll 2 -> process-running immediately
	// - %2 (claude, hook): hook confirms on poll 3 -> confirmed
	// - %3 (codex, hook): hook never arrives before settle expiry, but process IS live -> process-running at expiry
	// - %4 (codex, hook): stays at shell (no hook, no process) -> startup-timeout at expiry
	// - %5 (codex, uncertain unknown): NEVER observed by observe or observeProcess
	g, clock := serialSourceFixture(context.Background(), resumeAuto, 5)
	began := *clock
	polls := map[string]int{}
	g.observe = func(a resumeAttempt) bool {
		if a.Pane == "%5" {
			t.Fatal("uncertain delivery observed by hook check")
		}
		polls[a.Pane]++
		return a.Pane == "%2" && polls[a.Pane] >= 3
	}
	g.observeProcess = func(a resumeAttempt) bool {
		if a.Pane == "%5" {
			t.Fatal("uncertain delivery observed by process check")
		}
		switch a.Pane {
		case "%1":
			return polls["%1"] >= 2
		case "%3":
			return true // codex process running, awaiting conversation binding
		default:
			return false // %4 still at shell
		}
	}
	attempts := []resumeAttempt{
		{Pane: "%1", Loc: "agy:0.0", Record: resume.Record{Agent: "agy"}, State: "launching", IssueState: "pending"},
		{Pane: "%2", Loc: "claude:0.0", Record: resume.Record{Agent: "claude"}, State: "launching", IssueState: "pending"},
		{Pane: "%3", Loc: "codex-slow:0.0", Record: resume.Record{Agent: "codex"}, State: "launching", IssueState: "pending"},
		{Pane: "%4", Loc: "codex-stuck:0.0", Record: resume.Record{Agent: "codex"}, State: "launching", IssueState: "pending"},
		{Pane: "%5", Loc: "codex-unknown:0.0", Record: resume.Record{Agent: "codex"}, State: "startup-timeout", IssueState: "unknown"},
	}
	settled := g.settle(attempts, nil)
	if len(settled) != 3 {
		t.Fatalf("expected 3 resolved attempts (agy+claude+slow codex), got %d: %+v", len(settled), settled)
	}
	if attempts[0].State != "process-running" {
		t.Fatalf("agy expected process-running, got %+v", attempts[0])
	}
	if attempts[1].State != "confirmed" {
		t.Fatalf("claude expected confirmed, got %+v", attempts[1])
	}
	if attempts[2].State != "process-running" {
		t.Fatalf("slow codex with live process expected process-running, got %+v", attempts[2])
	}
	if attempts[3].State != "startup-timeout" || attempts[3].IssueState != "pending" {
		t.Fatalf("shell-stuck codex expected startup-timeout, got %+v", attempts[3])
	}
	if attempts[4].State != "startup-timeout" || attempts[4].IssueState != "unknown" {
		t.Fatalf("uncertain delivery mutated: %+v", attempts[4])
	}
	if polls["%1"] != 2 {
		t.Fatalf("non-hook agy should stop polling once process-running; polls=%d", polls["%1"])
	}
	if clock.Sub(began) > g.settleBudget {
		t.Fatalf("settle exceeded budget: %v > %v", clock.Sub(began), g.settleBudget)
	}

	// Early exit: when non-hook agy is process-running and hook claude confirms on tick 1, zero pause elapses.
	gFast, clockFast := serialSourceFixture(context.Background(), resumeAuto, 2)
	beganFast := *clockFast
	gFast.observe = func(a resumeAttempt) bool { return a.Pane == "%2" }
	gFast.observeProcess = func(a resumeAttempt) bool { return a.Pane == "%1" }
	gFast.pause = func(context.Context, time.Duration) bool {
		t.Fatal("settle paused even though all hook agents confirmed and non-hook agents are running")
		return false
	}
	fast := []resumeAttempt{
		{Pane: "%1", Loc: "agy:0.0", Record: resume.Record{Agent: "agy"}, State: "launching", IssueState: "pending"},
		{Pane: "%2", Loc: "claude:0.0", Record: resume.Record{Agent: "claude"}, State: "launching", IssueState: "pending"},
	}
	if got := gFast.settle(fast, nil); len(got) != 2 || fast[0].State != "process-running" || fast[1].State != "confirmed" || !clockFast.Equal(beganFast) {
		t.Fatalf("smart early exit failed: got=%+v attempts=%+v", got, fast)
	}
}

func TestResumeAttemptProcessRunningStrictMatching(t *testing.T) {
	snap := map[string]radar.LivePaneAgent{
		"%1": {Pane: "%1", Loc: "Diting:0.0", Command: "agy", DriverKey: "agy"},
		"%2": {Pane: "%2", Loc: "Idle:0.0", Command: "bash", DriverKey: "agy"},
		"%3": {Pane: "%3", Loc: "Wrong:0.0", Command: "2.1.340", DriverKey: "claude"},
		"%4": {Pane: "%4", Loc: "Moved:0.1", Command: "agy", DriverKey: "agy"},
	}
	cases := []struct {
		name    string
		attempt resumeAttempt
		want    bool
	}{
		{"exact agy match", resumeAttempt{Pane: "%1", Loc: "Diting:0.0", Record: resume.Record{Agent: "agy"}}, true},
		{"label agy match", resumeAttempt{Pane: "%1", Loc: "Diting:0.0", Record: resume.Record{Agent: "Antigravity"}}, true},
		{"foreground shell rejected", resumeAttempt{Pane: "%2", Loc: "Idle:0.0", Record: resume.Record{Agent: "agy"}}, false},
		{"wrong agent rejected", resumeAttempt{Pane: "%3", Loc: "Wrong:0.0", Record: resume.Record{Agent: "codex"}}, false},
		{"moved locator rejected", resumeAttempt{Pane: "%4", Loc: "Moved:0.0", Record: resume.Record{Agent: "agy"}}, false},
		{"missing pane rejected", resumeAttempt{Pane: "%99", Loc: "Gone:0.0", Record: resume.Record{Agent: "agy"}}, false},
	}
	for _, tc := range cases {
		if got := resumeAttemptProcessRunning(tc.attempt, snap); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
