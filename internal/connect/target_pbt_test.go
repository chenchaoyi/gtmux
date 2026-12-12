package connect

import (
	"fmt"
	"testing"

	"pgregory.net/rapid"
)

// TestPBT033_ParseTargetExplicitGuestVsCodeArg verifies that ParseTarget sets
// ExplicitGuestLink=true iff a #code=, #g=, or #t= fragment is present, and
// never misclassifies a bare URL plus codeArg as an explicit guest link (PBT-033).
func TestPBT033_ParseTargetExplicitGuestVsCodeArg(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	rapid.Check(t, func(rt *rapid.T) {
		host := rapid.StringOfN(rapid.RuneFrom([]rune("abcdefghijklmnopqrstuvwxyz0123456789")), 3, 12, 12).Draw(rt, "host")
		pathSeg := rapid.SampledFrom([]string{"", "/p12345", "/relay/host1"}).Draw(rt, "path")
		baseURL := fmt.Sprintf("https://%s.example%s", host, pathSeg)
		codeVal := rapid.StringOfN(rapid.RuneFrom([]rune("ABCDEFGHJKLMNPQRSTUVWXYZ23456789-")), 4, 16, 16).Draw(rt, "codeVal")
		slash := rapid.SampledFrom([]string{"", "/"}).Draw(rt, "slash")

		// 1. Explicit guest fragments (#code=, #g=, #t=) MUST always set ExplicitGuestLink=true and ScopeGuest.
		guestKey := rapid.SampledFrom([]string{"code", "g", "t"}).Draw(rt, "guestKey")
		guestURL := fmt.Sprintf("%s%s#%s=%s", baseURL, slash, guestKey, codeVal)
		guestTgt, err := ParseTarget(guestURL, "")
		if err != nil {
			rt.Fatalf("ParseTarget(%q) error: %v", guestURL, err)
		}
		if !guestTgt.ExplicitGuestLink || guestTgt.Scope != ScopeGuest || guestTgt.URL != baseURL {
			rt.Fatalf("explicit guest fragment %q misclassified: %+v", guestURL, guestTgt)
		}

		// 2. Pair link (#c=) MUST always set ExplicitGuestLink=false and ScopeOwner.
		pairURL := fmt.Sprintf("%s%s#c=%s", baseURL, slash, codeVal)
		pairTgt, err := ParseTarget(pairURL, "")
		if err != nil {
			rt.Fatalf("ParseTarget(%q) error: %v", pairURL, err)
		}
		if pairTgt.ExplicitGuestLink || pairTgt.Scope != ScopeOwner || pairTgt.EnrollCode != codeVal {
			rt.Fatalf("pair fragment %q misclassified: %+v", pairURL, pairTgt)
		}

		// 3. Bare URL + codeArg MUST NEVER set ExplicitGuestLink=true.
		codeTgt, err := ParseTarget(baseURL, "", codeVal)
		if err != nil {
			rt.Fatalf("ParseTarget(%q, '', %q) error: %v", baseURL, codeVal, err)
		}
		if codeTgt.ExplicitGuestLink || codeTgt.EnrollCode != codeVal || codeTgt.URL != baseURL {
			rt.Fatalf("bare URL + codeArg misclassified: %+v", codeTgt)
		}
	})
}
