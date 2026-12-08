package servermode

import "testing"

// TestPerfGuardCurrentCachesStaticProbesAndDeduplicatesReadback verifies SPR-002:
// repeated Current() calls execute static OS version and pmset capability probes
// at most once per process, and perform only one sleep-disabled readback per call.
func TestPerfGuardCurrentCachesStaticProbesAndDeduplicatesReadback(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	oldOS, oldSet, oldRead, oldGOOS := probeOSVersion, probeSettingAccepted, probeReadSleep, supportGOOS
	staticSupportMu.Lock()
	staticOSVersionDone, staticOSVersionVal = false, ""
	staticSettingDone, staticSettingVal = false, false
	staticSupportMu.Unlock()
	t.Cleanup(func() {
		probeOSVersion, probeSettingAccepted, probeReadSleep, supportGOOS = oldOS, oldSet, oldRead, oldGOOS
		staticSupportMu.Lock()
		staticOSVersionDone, staticOSVersionVal = false, ""
		staticSettingDone, staticSettingVal = false, false
		staticSupportMu.Unlock()
	})

	var osCalls, setCalls, readCalls int
	supportGOOS = func() string { return "darwin" }
	probeOSVersion = func() string { osCalls++; return "26.1" }
	probeSettingAccepted = func() bool { setCalls++; return true }
	probeReadSleep = func() (bool, bool) { readCalls++; return false, true }

	for i := range 5 {
		st := Current()
		if !st.Platform.OK || !st.Platform.Verified {
			t.Fatalf("call %d: unexpected platform verdict: %+v", i, st.Platform)
		}
	}
	if osCalls != 1 {
		t.Fatalf("expected 1 static osVersion probe across 5 Current() calls, got %d", osCalls)
	}
	if setCalls != 1 {
		t.Fatalf("expected 1 static pmset capability probe across 5 Current() calls, got %d", setCalls)
	}
	if readCalls != 5 {
		t.Fatalf("expected 1 sleep-disabled readback per Current() call (5 total), got %d", readCalls)
	}
}
