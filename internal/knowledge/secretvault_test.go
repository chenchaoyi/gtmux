package knowledge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
)

func TestSensitiveEntryEncryptedAtRestAndRevealedExplicitly(t *testing.T) {
	asHQ(t)
	secretBody := "ssh -i ~/.ssh/prod_ed25519 deploy@10.20.30.40"
	altBody := "生产环境 SSH 登录命令：ssh -i ~/.ssh/prod_ed25519 deploy@10.20.30.40"

	bodyFile := filepath.Join(t.TempDir(), "body.txt")
	altFile := filepath.Join(t.TempDir(), "alt.txt")
	if err := os.WriteFile(bodyFile, []byte(secretBody), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(altFile, []byte(altBody), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := knowledgeAdd([]string{
		"--topic", "accounts",
		"--title", "prod-ssh-access",
		"--lang", "en",
		"--body-file", bodyFile,
		"--alt-lang", "zh",
		"--alt-title", "生产 SSH 入口",
		"--alt-body-file", altFile,
		"--sensitive",
		"--confirmed", "yes keep it encrypted",
	}); err != nil {
		t.Fatalf("sensitive add failed: %v", err)
	}

	// Raw ledger must contain ciphertext, never plaintext.
	rawLedger, err := os.ReadFile(knowledgeLedgerPath())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawLedger), secretBody) || strings.Contains(string(rawLedger), "10.20.30.40") {
		t.Fatalf("ledger leaked sensitive plaintext:\n%s", string(rawLedger))
	}
	if !strings.Contains(string(rawLedger), encryptedBodyPrefix) {
		t.Fatalf("ledger missing encrypted body_enc:\n%s", string(rawLedger))
	}

	// Rendered accounts.md must be 0600 and carry lock placeholder, never plaintext.
	mdPath := topicPath("accounts")
	st, err := os.Stat(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("accounts.md perm = %o, want 0600", st.Mode().Perm())
	}
	mdBytes, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(mdBytes), secretBody) || strings.Contains(string(mdBytes), "10.20.30.40") {
		t.Fatalf("accounts.md leaked sensitive plaintext:\n%s", string(mdBytes))
	}
	if !strings.Contains(string(mdBytes), "--reveal") {
		t.Fatalf("accounts.md missing reveal placeholder:\n%s", string(mdBytes))
	}

	id := "accounts/" + Slug("prod-ssh-access")

	// Default `show` hides plaintext.
	hidden := captureStdout(t, func() {
		if rc := CmdKnowledge([]string{"show", id}); rc != 0 {
			t.Fatalf("show failed: rc=%d", rc)
		}
	})
	if strings.Contains(hidden, "10.20.30.40") || !strings.Contains(hidden, "--reveal") {
		t.Fatalf("default show should hide plaintext and show reveal hint, got:\n%s", hidden)
	}

	// Explicit `show --reveal` decrypts both primary and alt halves.
	revealedEN := captureStdout(t, func() {
		if rc := CmdKnowledge([]string{"show", id, "--lang", "en", "--reveal"}); rc != 0 {
			t.Fatalf("show --reveal en failed: rc=%d", rc)
		}
	})
	if !strings.Contains(revealedEN, secretBody) {
		t.Fatalf("show --reveal en missing plaintext:\n%s", revealedEN)
	}
	revealedZH := captureStdout(t, func() {
		if rc := CmdKnowledge([]string{"show", id, "--lang", "zh", "--reveal"}); rc != 0 {
			t.Fatalf("show --reveal zh failed: rc=%d", rc)
		}
	})
	if !strings.Contains(revealedZH, altBody) {
		t.Fatalf("show --reveal zh missing alt plaintext:\n%s", revealedZH)
	}

	// `show --json --reveal` keeps the stored ledger revision while returning decrypted prose.
	rawJSON := captureStdout(t, func() {
		if rc := CmdKnowledge([]string{"show", id, "--json"}); rc != 0 {
			t.Fatalf("show --json failed")
		}
	})
	revJSON := captureStdout(t, func() {
		if rc := CmdKnowledge([]string{"show", id, "--json", "--reveal"}); rc != 0 {
			t.Fatalf("show --json --reveal failed")
		}
	})
	var rawObj, revObj entryRead
	if err := json.Unmarshal([]byte(rawJSON), &rawObj); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(revJSON), &revObj); err != nil {
		t.Fatal(err)
	}
	if rawObj.Body != "" || rawObj.BodyEnc == "" {
		t.Fatalf("default show --json should keep body encrypted: %+v", rawObj)
	}
	if revObj.Body != secretBody || revObj.Revision != rawObj.Revision {
		t.Fatalf("show --json --reveal mismatch: body=%q rev=%q wantRev=%q", revObj.Body, revObj.Revision, rawObj.Revision)
	}

	// Owner-authenticated KnowledgeEntry decrypts on demand; index row stays body-free and marks Encrypted.
	full, ok := KnowledgeEntry(id)
	if !ok || full.Body != secretBody || full.AltBody != altBody || !full.Encrypted {
		t.Fatalf("KnowledgeEntry mismatch: ok=%v body=%q alt=%q enc=%v", ok, full.Body, full.AltBody, full.Encrypted)
	}

	// Superseding a sensitive entry inherits sensitivity and encrypts the new body.
	newBody := "ssh -i ~/.ssh/prod_v2 deploy@10.20.30.99"
	newFile := filepath.Join(t.TempDir(), "new.txt")
	if err := os.WriteFile(newFile, []byte(newBody), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := knowledgeSupersede([]string{id, "--title", "prod-ssh-access-v2", "--body-file", newFile}); err != nil {
		t.Fatalf("supersede sensitive failed: %v", err)
	}
	newID := "accounts/" + Slug("prod-ssh-access-v2")
	ledgerAfter, _ := os.ReadFile(knowledgeLedgerPath())
	if strings.Contains(string(ledgerAfter), "10.20.30.99") {
		t.Fatalf("superseded sensitive body leaked in ledger")
	}

	// Unmarking sensitive with `--off` decrypts body back to plaintext.
	if err := knowledgeSensitive([]string{newID, "--off", "--confirmed", "moved to public docs"}); err != nil {
		t.Fatalf("sensitive --off failed: %v", err)
	}
	live, _ := liveKnowledge()
	cur, ok := findLive(live, newID)
	if !ok || cur.Sensitive || cur.BodyEnc != "" || cur.Body != newBody {
		t.Fatalf("sensitive --off did not restore plaintext: %+v", cur)
	}
}

func TestVaultLifecycleInitExportImportAndEncryptLegacy(t *testing.T) {
	asHQ(t)
	// Seed a legacy plaintext sensitive entry directly in the ledger (pre-K1 state).
	legacySecret := "legacy-api-key=secret-value-98765"
	if err := commitKnowledgeOp(knowledgeOp{
		Op: knowledgeOpAdd, ID: "accounts/legacy-secret", Topic: "accounts",
		Title: "legacy secret", Body: legacySecret, At: 10, Seq: 1,
		Kind: KindFacts, Sensitive: true, Confirmed: "legacy ok", Lang: "en",
	}, "legacy fixture"); err != nil {
		t.Fatal(err)
	}

	st := VaultStatus()
	if st.SensitiveTotal != 1 || st.SensitivePlaintext != 1 || st.SensitiveEncrypted != 0 {
		t.Fatalf("before encrypt status = %+v", st)
	}

	if rc := CmdKnowledge([]string{"vault", "init"}); rc != 0 {
		t.Fatalf("vault init rc=%d", rc)
	}
	if rc := CmdKnowledge([]string{"vault", "encrypt"}); rc != 0 {
		t.Fatalf("vault encrypt rc=%d", rc)
	}

	st = VaultStatus()
	if !st.Initialized || !st.KeyReachable || st.SensitivePlaintext != 0 || st.SensitiveEncrypted != 1 {
		t.Fatalf("after encrypt status = %+v", st)
	}
	rawLedger, _ := os.ReadFile(knowledgeLedgerPath())
	if strings.Contains(string(rawLedger), legacySecret) {
		t.Fatalf("vault encrypt failed to scrub legacy plaintext from ledger:\n%s", string(rawLedger))
	}

	// Export recovery key and verify import on a fresh host can decrypt the copied ledger.
	exported := strings.TrimSpace(captureStdout(t, func() {
		if rc := CmdKnowledge([]string{"vault", "export-key"}); rc != 0 {
			t.Fatalf("export-key rc=%d", rc)
		}
	}))
	if !strings.HasPrefix(exported, "AGE-SECRET-KEY-1") {
		t.Fatalf("unexpected exported key prefix: %q", exported)
	}

	// Simulate another host with only the encrypted ledger copied over.
	host2 := t.TempDir()
	t.Setenv("HOME", host2)
	t.Setenv("GTMUX_KB_VAULT_BACKEND", "file")
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(knowledgeLedgerPath(), rawLedger, 0o600); err != nil {
		t.Fatal(err)
	}
	// Before importing the key, reveal must fail and KnowledgeEntry falls back safely.
	if rc := CmdKnowledge([]string{"show", "accounts/legacy-secret", "--reveal"}); rc == 0 {
		t.Fatalf("show --reveal must fail when vault key is absent")
	}
	lockedFull, ok := KnowledgeEntry("accounts/legacy-secret")
	if !ok || strings.Contains(lockedFull.Body, legacySecret) || !strings.Contains(lockedFull.Body, "vault") {
		t.Fatalf("KnowledgeEntry without key should return locked notice, got: %+v", lockedFull)
	}

	// Import recovery key via --key-file and decrypt.
	keyFile := filepath.Join(t.TempDir(), "recovery.key")
	if err := os.WriteFile(keyFile, []byte(exported+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if rc := CmdKnowledge([]string{"vault", "import-key", "--key-file", keyFile}); rc != 0 {
		t.Fatalf("import-key rc=%d", rc)
	}
	unlocked, ok := KnowledgeEntry("accounts/legacy-secret")
	if !ok || unlocked.Body != legacySecret {
		t.Fatalf("after import-key KnowledgeEntry = %q, want %q", unlocked.Body, legacySecret)
	}
}

func TestVaultEnvKeyOverrideAndZeroLeakage(t *testing.T) {
	asHQ(t)
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GTMUX_KB_KEY", id.String())

	bodyFile := filepath.Join(t.TempDir(), "env-secret.txt")
	if err := os.WriteFile(bodyFile, []byte("top-secret-token=xyz999888"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := knowledgeAdd([]string{
		"--topic", "accounts", "--title", "env-key-entry", "--body-file", bodyFile,
		"--sensitive", "--confirmed", "yes",
	}); err != nil {
		t.Fatalf("add with GTMUX_KB_KEY failed: %v", err)
	}
	st := VaultStatus()
	if st.Backend != "env" || !st.KeyReachable {
		t.Fatalf("VaultStatus with GTMUX_KB_KEY = %+v", st)
	}
	// Consult and MatchKnowledge must never surface sensitive entries.
	res, err := Consult(ConsultRequest{Query: "env key entry top secret", Role: "hq", IncludeLegacy: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 0 || res.Excluded["private"] != 1 {
		t.Fatalf("Consult leaked or failed to exclude private entry: %+v", res)
	}
	if echo := MatchKnowledge("/tmp/repo", "env key entry"); echo != "" {
		t.Fatalf("MatchKnowledge leaked sensitive entry: %q", echo)
	}
}
