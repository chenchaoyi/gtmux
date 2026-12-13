package state

import "testing"

func TestR1H009_StorageStoreNameRecognizesWorkflowStores(t *testing.T) {
	cases := []struct {
		rel  string
		want string
	}{
		{"hq-nudges/item.txt", "hq-nudges"},
		{"layout-v3/hq/wake/delivery-queue/item.txt", "hq-nudges"},
		{"hq/wake/delivery-queue/item.txt", "hq-nudges"},
		{"hq/wake/shared-coordination/rotate-pending.json", "hqwake"},
		{"hq/wake/custom/other.json", "hq/wake"},
		{"action-leases/a1.json", "action-leases"},
		{"hq-notify-ledger.json", "hq-notify-ledger.json"},
		{"presence.json", "presence.json"},
		{"notify-icon.png", "notify-icon.png"},
	}
	for _, tc := range cases {
		if got := StorageStoreName(tc.rel); got != tc.want {
			t.Errorf("StorageStoreName(%q) = %q, want %q", tc.rel, got, tc.want)
		}
		if !IsKnownRuntimeStore(tc.want) {
			t.Errorf("IsKnownRuntimeStore(%q) = false, want true", tc.want)
		}
	}
	if IsKnownRuntimeStore("unknown") {
		t.Fatal("IsKnownRuntimeStore(unknown) = true, want false")
	}
	if IsKnownRuntimeStore("hq-snapshots") {
		t.Fatal("IsKnownRuntimeStore(hq-snapshots) = true, want false (backups)")
	}
}

func TestRLH003_StorageStoreNameClassifiesRelayArchive(t *testing.T) {
	for _, rel := range []string{
		"relay/archive/2026-10.jsonl",
		"layout-v2/inbox/relay/archive/2026-10.jsonl",
		"hq/inbox/relay/archive/2026-10.jsonl",
	} {
		got := StorageStoreName(rel)
		if got != "relay" {
			t.Errorf("StorageStoreName(%q) = %q, want %q", rel, got, "relay")
		}
		if !IsKnownRuntimeStore(got) {
			t.Errorf("IsKnownRuntimeStore(%q) = false, want true", got)
		}
	}
}
