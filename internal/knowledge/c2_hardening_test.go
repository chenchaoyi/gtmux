package knowledge

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
)

// C2HQ-005: InitVault() fails closed without overwriting existing keystore/keyfile when
// loadVaultIdentity fails with a non-unavailable error, .vault.pub is corrupt/unreadable,
// or .ledger.jsonl already contains encrypted entries.
func TestC2HQ005_InitVaultFailClosedGuards(t *testing.T) {
	t.Run("non_unavailable_load_error_locked_keychain", func(t *testing.T) {
		asHQ(t)
		t.Setenv("GTMUX_KB_VAULT_BACKEND", "auto")
		origLoad := osKeystoreLoadFn
		origStore := osKeystoreStoreFn
		t.Cleanup(func() {
			osKeystoreLoadFn = origLoad
			osKeystoreStoreFn = origStore
		})
		lockedErr := errors.New("keychain is locked")
		storeCalled := false
		osKeystoreLoadFn = func(string) (string, string, bool, error) {
			return "", "keychain", false, lockedErr
		}
		osKeystoreStoreFn = func(string, string) (string, bool, error) {
			storeCalled = true
			return "keychain", true, nil
		}

		_, created, err := InitVault()
		if err == nil || !errors.Is(err, lockedErr) {
			t.Fatalf("InitVault() err = %v, want locked keychain error", err)
		}
		if created || storeCalled {
			t.Fatalf("InitVault() must not generate/store replacement key on locked keychain: created=%v storeCalled=%v", created, storeCalled)
		}
	})

	t.Run("corrupt_keyfile_refused_without_overwrite", func(t *testing.T) {
		asHQ(t)
		if err := os.MkdirAll(Dir(), 0o700); err != nil {
			t.Fatal(err)
		}
		corruptBytes := []byte("NOT-A-VALID-AGE-KEY\n")
		if err := os.WriteFile(vaultKeyPath(), corruptBytes, 0o600); err != nil {
			t.Fatal(err)
		}

		_, created, err := InitVault()
		if err == nil || created {
			t.Fatalf("InitVault() on corrupt keyfile = (created=%v, err=%v), want error", created, err)
		}
		got, _ := os.ReadFile(vaultKeyPath())
		if string(got) != string(corruptBytes) {
			t.Fatalf("InitVault() overwrote corrupt keyfile: got %q", string(got))
		}
	})

	t.Run("unreadable_or_empty_vault_pub_refused", func(t *testing.T) {
		asHQ(t)
		if err := os.MkdirAll(vaultPubPath(), 0o700); err != nil {
			t.Fatal(err)
		}
		_, created, err := InitVault()
		if err == nil || created {
			t.Fatalf("InitVault() with directory at .vault.pub = (created=%v, err=%v), want read error", created, err)
		}
		if err := os.Remove(vaultPubPath()); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(vaultPubPath(), []byte("   \n"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, created, err = InitVault()
		if err == nil || created {
			t.Fatalf("InitVault() with empty .vault.pub = (created=%v, err=%v), want corrupt error", created, err)
		}
	})

	t.Run("encrypted_ledger_entries_with_missing_key_refused", func(t *testing.T) {
		asHQ(t)
		bodyFile := filepath.Join(t.TempDir(), "secret.txt")
		if err := os.WriteFile(bodyFile, []byte("top-secret-credential"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := knowledgeAdd([]string{
			"--topic", "accounts", "--title", "prod-cred", "--body-file", bodyFile,
			"--sensitive", "--confirmed", "yes",
		}); err != nil {
			t.Fatalf("sensitive add failed: %v", err)
		}
		// Simulate missing private key AND missing .vault.pub while encrypted entries exist.
		if err := os.Remove(vaultKeyPath()); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(vaultPubPath()); err != nil {
			t.Fatal(err)
		}

		_, created, err := InitVault()
		if err == nil || created {
			t.Fatalf("InitVault() must fail closed when encrypted ledger entries exist: created=%v err=%v", created, err)
		}
		if _, statErr := os.Stat(vaultKeyPath()); !os.IsNotExist(statErr) {
			t.Fatalf("InitVault() must not write replacement keyfile when ledger has encrypted entries")
		}
	})

	t.Run("clean_home_initializes_vault_and_existing_key_restores_pub", func(t *testing.T) {
		asHQ(t)
		rep, created, err := InitVault()
		if err != nil || !created || !rep.Initialized || !rep.KeyReachable {
			t.Fatalf("clean InitVault() = (%+v, created=%v, err=%v)", rep, created, err)
		}
		// Removing .vault.pub while private key is still reachable restores .vault.pub cleanly.
		if err := os.Remove(vaultPubPath()); err != nil {
			t.Fatal(err)
		}
		rep2, created2, err := InitVault()
		if err != nil || created2 || rep2.PublicKey != rep.PublicKey {
			t.Fatalf("idempotent InitVault() = (%+v, created=%v, err=%v)", rep2, created2, err)
		}
		if _, err := os.Stat(vaultPubPath()); err != nil {
			t.Fatalf("expected .vault.pub restored from reachable key: %v", err)
		}
	})
}

// C2HQ-008: KnowledgeEntryWithReveal(id, false) masks Sources and Memory on sensitive/
// encrypted entries, while reveal=true returns them; detachedClipboardClearCmd sets Setsid.
func TestC2HQ008_SensitiveMetadataMaskingAndDetachedClipboardSetsid(t *testing.T) {
	asHQ(t)
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := storeVaultIdentity(id); err != nil {
		t.Fatal(err)
	}
	encBody, err := encryptWithRecipient("secret-body-value", id.Recipient())
	if err != nil {
		t.Fatal(err)
	}
	op := knowledgeOp{
		V:         1,
		Op:        "add",
		At:        1_800_000_000,
		ID:        "accounts/sensitive-meta",
		Topic:     "accounts",
		Title:     "Sensitive Meta",
		Sensitive: true,
		BodyEnc:   encBody,
		Sources: []Candidate{
			{Key: "accounts/raw-1", Lesson: "leaked source lesson", Context: "leaked source context"},
		},
		Memory: &MemoryRule{
			Scope:      "hq",
			Summary:    "leaked memory summary",
			Exceptions: []string{"leaked memory exception"},
		},
	}
	if err := appendKnowledgeOp(op); err != nil {
		t.Fatalf("appendKnowledgeOp: %v", err)
	}

	masked, ok := KnowledgeEntryWithReveal(op.ID, false)
	if !ok {
		t.Fatalf("KnowledgeEntryWithReveal(%s, false) not found", op.ID)
	}
	if masked.Body != "" || masked.AltBody != "" {
		t.Errorf("masked entry leaked body: body=%q alt=%q", masked.Body, masked.AltBody)
	}
	if len(masked.Sources) != 0 {
		t.Errorf("masked entry leaked Sources: %+v", masked.Sources)
	}
	if masked.Memory != nil {
		t.Errorf("masked entry leaked Memory: %+v", masked.Memory)
	}

	revealed, ok := KnowledgeEntryWithReveal(op.ID, true)
	if !ok {
		t.Fatalf("KnowledgeEntryWithReveal(%s, true) not found", op.ID)
	}
	if revealed.Body != "secret-body-value" {
		t.Errorf("revealed body = %q, want secret-body-value", revealed.Body)
	}
	if len(revealed.Sources) != 1 || revealed.Sources[0].Lesson != "leaked source lesson" {
		t.Errorf("revealed Sources missing: %+v", revealed.Sources)
	}
	if revealed.Memory == nil || revealed.Memory.Summary != "leaked memory summary" {
		t.Errorf("revealed Memory missing: %+v", revealed.Memory)
	}

	// Detached clipboard clear command must set SysProcAttr.Setsid = true.
	cmd := detachedClipboardClearCmd("/usr/local/bin/gtmux", strings.Repeat("a", 64), 60)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setsid {
		t.Fatalf("detachedClipboardClearCmd missing SysProcAttr.Setsid=true: %+v", cmd.SysProcAttr)
	}
}
