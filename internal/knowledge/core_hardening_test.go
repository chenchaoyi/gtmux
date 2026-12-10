package knowledge

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unicode/utf8"

	"filippo.io/age"
)

// CQH-001: sensitive commits and vault migration scrub candidate Lesson/Context and Memory prose.
func TestCQH001SensitiveCommitAndMigrationScrubPlaintext(t *testing.T) {
	t.Run("commit_scrubs_sources_and_memory", func(t *testing.T) {
		asHQ(t)
		secretLesson := "RAW-CANDIDATE-LESSON-SECRET-TOKEN-111"
		secretContext := "RAW-CANDIDATE-CONTEXT-SECRET-PASSWORD-222"
		secretSummary := "RAW-MEMORY-SUMMARY-SECRET-333"
		secretException := "RAW-MEMORY-EXCEPTION-SECRET-444"

		cand := Candidate{
			At:      100,
			Topic:   "accounts",
			Key:     "accounts/vault-capture",
			Lesson:  secretLesson,
			Context: secretContext,
			Source:  "transcript",
		}
		if err := AppendCandidate(cand); err != nil {
			t.Fatalf("AppendCandidate: %v", err)
		}

		bodyFile := filepath.Join(t.TempDir(), "body.txt")
		if err := os.WriteFile(bodyFile, []byte("BODY-SECRET-555"), 0o600); err != nil {
			t.Fatal(err)
		}

		op := knowledgeOp{
			Op:        knowledgeOpAdd,
			ID:        "accounts/vault-scrubbed",
			Topic:     "accounts",
			Title:     "Vault scrubbed entry",
			Body:      "BODY-SECRET-555",
			At:        200,
			Kind:      KindFacts,
			Sensitive: true,
			Confirmed: "explicit yes",
			Lang:      "en",
			Memory: &MemoryRule{
				Actions:         []string{"login"},
				Summary:         secretSummary,
				Exceptions:      []string{secretException},
				ProtectedReason: "keep-protected-reason",
			},
		}
		if err := encryptSensitiveOp(&op); err != nil {
			t.Fatalf("encryptSensitiveOp: %v", err)
		}
		if err := commitKnowledgeWithSources(op, []string{"accounts/vault-capture"}, "add sensitive"); err != nil {
			t.Fatalf("commitKnowledgeWithSources: %v", err)
		}

		raw, err := os.ReadFile(knowledgeLedgerPath())
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for _, leak := range []string{secretLesson, secretContext, secretSummary, secretException, "BODY-SECRET-555"} {
			if strings.Contains(text, leak) {
				t.Fatalf("ledger leaked plaintext %q:\n%s", leak, text)
			}
		}

		live, err := liveKnowledge()
		if err != nil {
			t.Fatal(err)
		}
		got, ok := findLive(live, op.ID)
		if !ok {
			t.Fatalf("committed entry %q not found", op.ID)
		}
		if got.Memory == nil || got.Memory.ProtectedReason != "keep-protected-reason" || got.Memory.Summary != "" || len(got.Memory.Exceptions) != 0 {
			t.Fatalf("unexpected memory state after scrub: %+v", got.Memory)
		}
		if len(got.Sources) != 1 || got.Sources[0].ID == "" || got.Sources[0].Lesson != "" || got.Sources[0].Context != "" {
			t.Fatalf("unexpected sources after scrub: %+v", got.Sources)
		}
		pending, err := readCandidates()
		if err != nil {
			t.Fatal(err)
		}
		if len(pending) != 0 {
			t.Fatalf("accepted candidate should be settled, pending=%+v", pending)
		}
	})

	t.Run("encrypt_sensitive_ledger_scrubs_context_and_memory", func(t *testing.T) {
		asHQ(t)
		legacy := knowledgeOp{
			Op:        knowledgeOpAdd,
			ID:        "accounts/legacy-context",
			Topic:     "accounts",
			Title:     "Legacy sensitive context",
			Body:      "LEGACY-BODY-SECRET-999",
			At:        10,
			Kind:      KindFacts,
			Sensitive: true,
			Confirmed: "legacy ok",
			Lang:      "en",
			Memory: &MemoryRule{
				Summary:    "LEGACY-MEMORY-SUMMARY-888",
				Exceptions: []string{"LEGACY-MEMORY-EXC-777"},
			},
			Sources: []Candidate{{
				ID:      "cand-legacy-1",
				Key:     "accounts/legacy-context",
				Lesson:  "LEGACY-LESSON-666",
				Context: "LEGACY-CONTEXT-555",
			}},
		}
		if err := appendKnowledgeOp(legacy); err != nil {
			t.Fatal(err)
		}
		if _, _, err := EncryptSensitiveLedger(); err != nil {
			t.Fatalf("EncryptSensitiveLedger: %v", err)
		}
		raw, err := os.ReadFile(knowledgeLedgerPath())
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for _, leak := range []string{
			"LEGACY-BODY-SECRET-999",
			"LEGACY-MEMORY-SUMMARY-888",
			"LEGACY-MEMORY-EXC-777",
			"LEGACY-LESSON-666",
			"LEGACY-CONTEXT-555",
		} {
			if strings.Contains(text, leak) {
				t.Fatalf("EncryptSensitiveLedger leaked %q:\n%s", leak, text)
			}
		}
	})
}

// CQH-002: vault key and public recipient files publish atomically with 0600 permissions
// under both managed paths and custom GTMUX_HQ_HOME directories.
func TestCQH002VaultKeyAndPubAtomicPrivateWrites(t *testing.T) {
	prevUmask := syscall.Umask(0)
	defer syscall.Umask(prevUmask)

	for _, customHome := range []bool{false, true} {
		name := "managed"
		if customHome {
			name = "custom_hq_home"
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			if customHome {
				t.Setenv("GTMUX_HQ_HOME", t.TempDir())
			} else {
				t.Setenv("GTMUX_HQ_HOME", "")
			}
			id1, err := age.GenerateX25519Identity()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := storeVaultIdentity(id1); err != nil {
				t.Fatalf("storeVaultIdentity first: %v", err)
			}
			// Widen permissions and record inodes before rewriting.
			for _, p := range []string{vaultKeyPath(), vaultPubPath()} {
				if err := os.Chmod(p, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			keyBefore, err := os.Stat(vaultKeyPath())
			if err != nil {
				t.Fatal(err)
			}
			pubBefore, err := os.Stat(vaultPubPath())
			if err != nil {
				t.Fatal(err)
			}

			id2, err := age.GenerateX25519Identity()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := storeVaultIdentity(id2); err != nil {
				t.Fatalf("storeVaultIdentity second: %v", err)
			}

			for _, check := range []struct {
				path   string
				before os.FileInfo
				want   string
			}{
				{vaultKeyPath(), keyBefore, id2.String()},
				{vaultPubPath(), pubBefore, id2.Recipient().String()},
			} {
				after, err := os.Stat(check.path)
				if err != nil {
					t.Fatal(err)
				}
				if after.Mode().Perm() != 0o600 {
					t.Errorf("%s mode = %o, want 0600", check.path, after.Mode().Perm())
				}
				if os.SameFile(check.before, after) {
					t.Errorf("%s was overwritten in place instead of atomic rename", check.path)
				}
				b, err := os.ReadFile(check.path)
				if err != nil || strings.TrimSpace(string(b)) != check.want {
					t.Errorf("%s content mismatch: got %q err=%v", check.path, strings.TrimSpace(string(b)), err)
				}
			}
		})
	}
}

// CQH-007: IssueURL truncates multi-byte UTF-8 bodies cleanly on rune boundaries.
func TestCQH007IssueURLRuneSafeTruncation(t *testing.T) {
	// Construct a CJK-heavy promotion body well over 6000 bytes so byte index 6000
	// lands inside a 3-byte UTF-8 rune.
	op := knowledgeOp{
		ID:    "workflows/cjk-promotion",
		Title: "CJK promotion body",
		Lang:  "en",
		Body:  "a" + strings.Repeat("中", 2500),
	}
	u := IssueURL(op)
	parsed, err := url.Parse(u)
	if err != nil {
		t.Fatalf("url.Parse: %v", err)
	}
	body := parsed.Query().Get("body")
	if body == "" {
		t.Fatal("empty issue body")
	}
	if !utf8.ValidString(body) {
		t.Fatalf("truncated IssueURL body is not valid UTF-8")
	}
	if !strings.HasSuffix(body, "\n…") {
		t.Fatalf("expected ellipsis suffix on truncated body")
	}
	trimmed := strings.TrimSuffix(body, "\n…")
	if len(trimmed) > 6000 {
		t.Fatalf("truncated prefix len=%d exceeds 6000 bytes", len(trimmed))
	}
}
