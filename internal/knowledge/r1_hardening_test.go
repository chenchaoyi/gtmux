package knowledge

import (
	"errors"
	"os"
	"strings"
	"testing"

	"filippo.io/age"
)

func TestR1H007_SecretVaultHardening(t *testing.T) {
	t.Run("import_vault_key_refuses_pub_or_ledger_mismatch_without_overwriting_keystore", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		t.Setenv("GTMUX_KB_KEY", "")
		t.Setenv("GTMUX_KB_VAULT_BACKEND", "auto")

		idA, err := age.GenerateX25519Identity()
		if err != nil {
			t.Fatal(err)
		}
		idB, err := age.GenerateX25519Identity()
		if err != nil {
			t.Fatal(err)
		}

		stored := map[string]string{}
		prevLoad, prevStore := osKeystoreLoadFn, osKeystoreStoreFn
		t.Cleanup(func() { osKeystoreLoadFn, osKeystoreStoreFn = prevLoad, prevStore })
		osKeystoreLoadFn = func(acct string) (string, string, bool, error) {
			v, ok := stored[acct]
			return v, "mock-keychain", ok, nil
		}
		osKeystoreStoreFn = func(acct, secret string) (string, bool, error) {
			stored[acct] = secret
			return "mock-keychain", true, nil
		}

		// Seed vault with idA + stale .vault.key.
		if err := os.MkdirAll(Dir(), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(vaultKeyPath(), []byte("stale-key\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := storeVaultIdentity(idA); err != nil {
			t.Fatalf("storeVaultIdentity(idA): %v", err)
		}
		// Stale .vault.key must have been removed once OS keystore store succeeded.
		if _, err := os.Stat(vaultKeyPath()); !os.IsNotExist(err) {
			t.Fatalf("expected stale .vault.key removed after OS keystore store, stat err=%v", err)
		}

		// Attempt to import mismatched idB while .vault.pub holds idA -> must fail and preserve idA.
		if _, err := ImportVaultKey(idB.String()); err == nil {
			t.Fatal("ImportVaultKey accepted mismatched key against .vault.pub")
		}
		if got := stored[vaultKeystoreAccount()]; got != idA.String() {
			t.Fatalf("keychain was overwritten on mismatched ImportVaultKey")
		}

		// Remove .vault.pub, write an encrypted ledger record encrypted to idA, and verify idB is still refused.
		_ = os.Remove(vaultPubPath())
		encBody, err := encryptWithRecipient("top-secret-token", idA.Recipient())
		if err != nil {
			t.Fatal(err)
		}
		if err := rewriteLedgerAtomic([]knowledgeOp{{
			V: 3, Op: "add", ID: "accounts/a", Topic: "accounts", Title: "A",
			BodyEnc: encBody, Sensitive: true, At: 1_800_000_000,
		}}); err != nil {
			t.Fatal(err)
		}
		if _, err := ImportVaultKey(idB.String()); err == nil {
			t.Fatal("ImportVaultKey accepted key that cannot decrypt existing BodyEnc ledger record")
		}
		if got := stored[vaultKeystoreAccount()]; got != idA.String() {
			t.Fatalf("keychain was overwritten on undecryptable ImportVaultKey")
		}

		// Importing matching idA succeeds cleanly.
		if _, err := ImportVaultKey(idA.String()); err != nil {
			t.Fatalf("ImportVaultKey(matching idA) failed: %v", err)
		}
	})

	t.Run("ensure_vault_recipient_fails_closed_on_corrupt_pub_locked_keychain_or_encrypted_ledger", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		t.Setenv("GTMUX_KB_KEY", "")
		t.Setenv("GTMUX_KB_VAULT_BACKEND", "auto")
		if err := os.MkdirAll(Dir(), 0o700); err != nil {
			t.Fatal(err)
		}

		// 1. Corrupt .vault.pub fails closed.
		if err := os.WriteFile(vaultPubPath(), []byte("not-an-age-recipient\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := ensureVaultRecipient(); err == nil {
			t.Fatal("ensureVaultRecipient succeeded despite corrupt .vault.pub")
		}
		_ = os.Remove(vaultPubPath())

		// 2. Locked OS keystore error fails closed (must not generate replacement key).
		prevLoad, prevStore := osKeystoreLoadFn, osKeystoreStoreFn
		t.Cleanup(func() { osKeystoreLoadFn, osKeystoreStoreFn = prevLoad, prevStore })
		storeCalled := false
		osKeystoreLoadFn = func(string) (string, string, bool, error) {
			return "", "mock-keychain", false, errors.New("keychain is locked")
		}
		osKeystoreStoreFn = func(string, string) (string, bool, error) {
			storeCalled = true
			return "mock-keychain", true, nil
		}
		if _, _, _, err := ensureVaultRecipient(); err == nil {
			t.Fatal("ensureVaultRecipient succeeded despite locked OS keystore error")
		}
		if storeCalled {
			t.Fatal("ensureVaultRecipient generated and stored a replacement key on locked keychain error")
		}

		// 3. Existing encrypted entries in .ledger.jsonl fail closed when key is absent.
		osKeystoreLoadFn = func(string) (string, string, bool, error) {
			return "", "mock-keychain", false, nil
		}
		idA, _ := age.GenerateX25519Identity()
		encBody, _ := encryptWithRecipient("existing-secret", idA.Recipient())
		if err := rewriteLedgerAtomic([]knowledgeOp{{
			V: 3, Op: "add", ID: "accounts/enc", Topic: "accounts", Title: "Enc",
			BodyEnc: encBody, Sensitive: true, At: 1_800_000_000,
		}}); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := ensureVaultRecipient(); err == nil {
			t.Fatal("ensureVaultRecipient generated a new key even though .ledger.jsonl already has BodyEnc entries")
		}
		if storeCalled {
			t.Fatal("ensureVaultRecipient overwrote keystore when encrypted ledger already existed")
		}
	})

	t.Run("encrypt_sensitive_ledger_scrubs_retired_sensitive_records", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		t.Setenv("GTMUX_KB_KEY", "")
		t.Setenv("GTMUX_KB_VAULT_BACKEND", "file")
		if err := os.MkdirAll(Dir(), 0o700); err != nil {
			t.Fatal(err)
		}

		retiredSecret := "RETIRED_PLAIN_SECRET_987654321"
		ops := []knowledgeOp{
			{
				V: 3, Op: knowledgeOpAdd, ID: "accounts/old-cred", Topic: "accounts",
				Title: "Old Cred", Body: "password=" + retiredSecret, Sensitive: true,
				Memory:  &MemoryRule{Summary: "mem " + retiredSecret},
				Sources: []Candidate{{Lesson: "src " + retiredSecret}},
				At:      1_800_000_000,
			},
			{
				V: 3, Op: knowledgeOpRetire, ID: "accounts/old-cred", At: 1_800_000_100,
			},
		}
		if err := rewriteLedgerAtomic(ops); err != nil {
			t.Fatal(err)
		}

		_, scrubbed, err := EncryptSensitiveLedger()
		if err != nil {
			t.Fatalf("EncryptSensitiveLedger: %v", err)
		}
		if scrubbed == 0 {
			t.Fatal("expected retired sensitive op to be scrubbed, got scrubbed=0")
		}
		rawLedger, err := os.ReadFile(knowledgeLedgerPath())
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(rawLedger), retiredSecret) {
			t.Fatalf("retired sensitive plaintext leaked in .ledger.jsonl: %s", string(rawLedger))
		}
	})
}
