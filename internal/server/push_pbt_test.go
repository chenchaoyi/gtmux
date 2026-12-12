package server

import (
	"runtime"
	"sort"
	"sync"
	"testing"

	"pgregory.net/rapid"
)

// TestPBT033_PushManagerMonotonicPersistConvergence verifies that arbitrary
// concurrent Register, Unregister, Forget/UnregisterByDevice,
// RegisterActivityStartFor, and forgetActivityStartToken mutations with
// randomized save scheduling always converge on disk to the exact final
// in-memory token set and never resurrect revoked tokens (PBT-033).
func TestPBT033_PushManagerMonotonicPersistConvergence(t *testing.T) {
	canonical := func(list []DeviceToken) []DeviceToken {
		out := append([]DeviceToken(nil), list...)
		sort.Slice(out, func(i, j int) bool { return out[i].Token < out[j].Token })
		return out
	}

	rapid.Check(t, func(rt *rapid.T) {
		tokenPool := []string{"tok-1", "tok-2", "tok-3", "tok-4"}
		devicePool := []string{"dev-a", "dev-b", "dev-c"}
		startPool := []string{"start-x", "start-y"}

		type op struct {
			kind   int
			tok    string
			dev    string
			start  string
			yields int
		}
		n := rapid.IntRange(4, 24).Draw(rt, "numOps")
		ops := make([]op, n)
		for i := range ops {
			ops[i] = op{
				kind:   rapid.IntRange(0, 4).Draw(rt, "kind"),
				tok:    rapid.SampledFrom(tokenPool).Draw(rt, "tok"),
				dev:    rapid.SampledFrom(devicePool).Draw(rt, "dev"),
				start:  rapid.SampledFrom(startPool).Draw(rt, "start"),
				yields: rapid.IntRange(0, 3).Draw(rt, "yields"),
			}
		}

		var (
			diskMu   sync.Mutex
			diskSnap []DeviceToken
			savedAny bool
		)
		pm := NewPushManager(nil, nil, func(snap []DeviceToken) {
			// Yield to amplify goroutine interleaving between snapshot capture and save.
			runtime.Gosched()
			diskMu.Lock()
			diskSnap = canonical(snap)
			savedAny = true
			diskMu.Unlock()
		}, "Mac", nil)

		var wg sync.WaitGroup
		for _, o := range ops {
			o := o
			wg.Add(1)
			go func() {
				defer wg.Done()
				for k := 0; k < o.yields; k++ {
					runtime.Gosched()
				}
				switch o.kind {
				case 0:
					pm.Register(DeviceToken{Token: o.tok, Platform: "ios", DeviceID: o.dev})
				case 1:
					pm.Unregister(o.tok)
				case 2:
					pm.UnregisterByDevice(o.dev)
				case 3:
					pm.RegisterActivityStartFor(o.start, "production", o.dev)
				case 4:
					pm.forgetActivityStartToken(o.start)
				}
			}()
		}
		wg.Wait()

		want := canonical(pm.Tokens())
		diskMu.Lock()
		got := diskSnap
		hadSave := savedAny
		diskMu.Unlock()

		if !hadSave && len(want) == 0 {
			return
		}
		if len(got) != len(want) {
			rt.Fatalf("disk token count mismatch: disk=%+v mem=%+v", got, want)
		}
		for i := range want {
			if got[i].Token != want[i].Token || got[i].DeviceID != want[i].DeviceID || got[i].ActivityStartToken != want[i].ActivityStartToken {
				rt.Fatalf("disk snapshot diverged from final in-memory state: disk=%+v mem=%+v", got, want)
			}
		}
	})
}
