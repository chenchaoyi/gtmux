package connect

import "testing"

func TestC2GC006ParseTargetExplicitGuestLinkVsBareURLAndCode(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	for _, guestLink := range []string{
		"https://tunnel.ccy.dev/p100#code=4F7K-Q9X2",
		"https://tunnel.ccy.dev/p100/#code=4F7K-Q9X2",
		"https://tunnel.ccy.dev/p100/#g=guest-token",
		"https://tunnel.ccy.dev/p100/#t=legacy-guest-token",
	} {
		tgt, err := ParseTarget(guestLink, "")
		if err != nil {
			t.Fatalf("%s: %v", guestLink, err)
		}
		if !tgt.ExplicitGuestLink || tgt.Scope != ScopeGuest {
			t.Fatalf("%s: expected ExplicitGuestLink=true and ScopeGuest, got %+v", guestLink, tgt)
		}
	}

	pair, err := ParseTarget("https://tunnel.ccy.dev/p100/#c=PAIR1234", "")
	if err != nil {
		t.Fatal(err)
	}
	if pair.ExplicitGuestLink || pair.Scope != ScopeOwner || pair.EnrollCode != "PAIR1234" {
		t.Fatalf("pair link unexpected: %+v", pair)
	}

	// Bare URL + codeArg is not an explicit guest link so remote enrollment can redeem it.
	bare, err := ParseTarget("https://tunnel.ccy.dev/p100", "", "PAIR1234")
	if err != nil {
		t.Fatal(err)
	}
	if bare.ExplicitGuestLink || bare.EnrollCode != "PAIR1234" || bare.URL != "https://tunnel.ccy.dev/p100" {
		t.Fatalf("bare URL + codeArg unexpected: %+v", bare)
	}

	// Even when a remote token is already saved, an explicit codeArg takes precedence.
	if err := SaveRemoteToken("https://tunnel.ccy.dev/p100", "old-token"); err != nil {
		t.Fatal(err)
	}
	rePair, err := ParseTarget("https://tunnel.ccy.dev/p100", "", "NEWCODE9")
	if err != nil {
		t.Fatal(err)
	}
	if rePair.ExplicitGuestLink || rePair.EnrollCode != "NEWCODE9" || rePair.Token != "" {
		t.Fatalf("explicit codeArg should override saved remote token: %+v", rePair)
	}
}
