package hq

import (
	"os"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/hqinput"
)

func TestHRW007RegistrationSharesTheInputClaimLease(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	release, acquired, err := hqinput.Acquire()
	if err != nil || !acquired {
		t.Fatal(acquired, err)
	}
	defer func() { release() }()
	r := rotationRequest{Pane: "%6", Agent: "codex", Retiring: "old-session", Input: "/new", CreatedAt: time.Now().Unix()}
	if _, ok, _ := queueHQRotation(r); ok {
		t.Fatal("registration crossed an already held input claim lease")
	}
	if _, err := os.Stat(rotationPendingPath()); !os.IsNotExist(err) {
		t.Fatal("contended registration wrote pending state", err)
	}
	release()
	release = func() {}
	first, ok, why := queueHQRotation(r)
	if !ok {
		t.Fatal(why)
	}
	before, err := os.ReadFile(rotationPendingPath())
	if err != nil {
		t.Fatal(err)
	}
	r.CreatedAt += 60
	next, ok, why := queueHQRotation(r)
	if !ok || next.CreatedAt != first.CreatedAt {
		t.Fatal("retry changed request deadline", next, ok, why)
	}
	r.Retiring = "foreign-session"
	if _, ok, _ := queueHQRotation(r); ok {
		t.Fatal("foreign request replaced reservation")
	}
	after, err := os.ReadFile(rotationPendingPath())
	if err != nil || string(before) != string(after) {
		t.Fatal("original reservation changed", err)
	}
}

func TestHRR001RotationRetriesTransientInputLockAcrossAgents(t *testing.T) {
	oldBudget, oldInterval, oldSleep := rotationLockBudget, rotationLockInterval, rotationLockSleep
	t.Cleanup(func() {
		rotationLockBudget, rotationLockInterval, rotationLockSleep = oldBudget, oldInterval, oldSleep
	})
	rotationLockBudget = 200 * time.Millisecond
	rotationLockInterval = 50 * time.Millisecond

	cases := []struct {
		agent string
		input string
	}{
		{agent: "agy", input: "/clear"},
		{agent: "codex", input: "/new"},
		{agent: "claude", input: "/clear"},
		{agent: "dsh", input: "/new"},
	}
	for _, tc := range cases {
		t.Run(tc.agent, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			release, acquired, err := hqinput.Acquire()
			if err != nil || !acquired {
				t.Fatalf("acquire initial lease: acquired=%v err=%v", acquired, err)
			}
			released := false
			t.Cleanup(func() {
				if !released {
					release()
				}
			})
			sleeps := 0
			rotationLockSleep = func(time.Duration) {
				sleeps++
				if sleeps == 2 && !released {
					release()
					released = true
				}
			}
			req, ok, why := requestHQRotationForSession("%2", tc.agent, "retiring-"+tc.agent, "100:200:300", RotationOptions{}, 1700000000)
			if !ok || why != "" {
				t.Fatalf("expected transient lock contention to succeed for %s, got ok=%v why=%q", tc.agent, ok, why)
			}
			if sleeps != 2 {
				t.Fatalf("expected 2 lock retry sleeps for %s, got %d", tc.agent, sleeps)
			}
			if req.Input != tc.input || req.Agent != tc.agent || req.Retiring != "retiring-"+tc.agent {
				t.Fatalf("unexpected queued rotation request for %s: %+v", tc.agent, req)
			}
		})
	}

	t.Run("permanent_contention_fails_closed", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		release, acquired, err := hqinput.Acquire()
		if err != nil || !acquired {
			t.Fatalf("acquire initial lease: acquired=%v err=%v", acquired, err)
		}
		defer release()
		sleeps := 0
		rotationLockSleep = func(time.Duration) { sleeps++ }
		_, ok, why := requestHQRotationForSession("%2", "agy", "retiring-agy", "100:200:300", RotationOptions{}, 1700000000)
		if ok || why != rotationInputBusyMsg {
			t.Fatalf("expected busy refusal when lock stays held, got ok=%v why=%q", ok, why)
		}
		if sleeps != 4 {
			t.Fatalf("expected 4 bounded retry sleeps, got %d", sleeps)
		}
		if _, err := os.Stat(rotationPendingPath()); !os.IsNotExist(err) {
			t.Fatalf("contended registration must not write pending state: %v", err)
		}
	})
}
