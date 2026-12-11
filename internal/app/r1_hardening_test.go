package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/advice"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/server"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestR1H005_WriteRemoteClientsUsesAtomicPrivateFileMode(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	writeRemoteClients([]server.ClientInfo{{Name: "iPhone", Platform: "iOS 26"}})
	info, err := os.Stat(state.RemoteClientsPath())
	if err != nil {
		t.Fatalf("stat remote-clients.json: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("remote-clients.json mode = %04o, want 0600", info.Mode().Perm())
	}
}

func TestR1H008_ProposalPreValidationAndExpiredAdviceMoot(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := int64(1_800_000_000)

	// Invalid proposal must fail before creating any orphaned advice record.
	if _, err := hqProposalCreateWithAdvice(hqworkspace.ProposalInput{
		Category:       "not-a-category",
		Summary:        "Bad proposal",
		WhyNow:         "now",
		ProposedAction: "noop",
	}, now); err == nil {
		t.Fatal("hqProposalCreateWithAdvice accepted invalid category")
	}
	if list, err := advice.List(); err != nil || len(list) != 0 {
		t.Fatalf("invalid proposal leaked advice records: len=%d err=%v", len(list), err)
	}

	// Valid proposal creates linked open advice; acting after expiry persists expired status and marks advice Moot.
	prop, err := hqProposalCreateWithAdvice(hqworkspace.ProposalInput{
		Category:       hqworkspace.ProposalCategoryMomentum,
		Summary:        "Follow up PR #42",
		WhyNow:         "CI green for 2h",
		ProposedAction: "notify reviewer",
		ExpiresAt:      now + 30,
	}, now)
	if err != nil {
		t.Fatalf("hqProposalCreateWithAdvice: %v", err)
	}
	if prop.AdviceID == "" {
		t.Fatal("expected AdviceID linked to created proposal")
	}

	_, err = hqProposalActWithFeedback(server.HQProposalActRequest{
		ID:     prop.ID,
		Action: hqworkspace.ProposalActionApprove,
	}, now+100)
	if !errors.Is(err, hqworkspace.ErrProposalExpired) {
		t.Fatalf("hqProposalActWithFeedback err = %v, want ErrProposalExpired", err)
	}

	list, err := advice.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("advice.List len=%d err=%v", len(list), err)
	}
	if list[0].Outcome != advice.Moot {
		t.Fatalf("linked advice outcome = %q, want %q", list[0].Outcome, advice.Moot)
	}
}

func TestR1H009_DoctorStorageClassifiesAllOfficialRuntimeStores(t *testing.T) {
	root := t.TempDir()
	officialRuntimeFiles := []string{
		"relay/msg.json",
		"insights/index.json",
		"participant-profiles/p1.json",
		"usage-daily.json",
		"terminal-input/q1",
		"tasks/t1.json",
		"session-follow/s1.json",
		"restore-attempts/r1.json",
		"terminal-clients/c1.json",
		"conversation-messages/m1.json",
		"goal/%1",
		"status/health.json",
		"limits.json",
		"hq-notify-ledger.json",
		"notify-icon.png",
		"presence.json",
		"action-leases/action-1.json",
		"hq/wake/delivery-queue/item.txt",
		"layout-v3/hq/wake/shared-coordination/rotate-pending.json",
	}
	for _, rel := range officialRuntimeFiles {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(p, []byte("data"), 0o600); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	f := measureStateStorage(root)
	if f.unclassified != 0 {
		t.Fatalf("expected 0 unclassified bytes for official runtime stores, got %d (working=%d)", f.unclassified, f.working)
	}
	if f.working != int64(len(officialRuntimeFiles)*4) {
		t.Fatalf("working bytes = %d, want %d", f.working, len(officialRuntimeFiles)*4)
	}
}
