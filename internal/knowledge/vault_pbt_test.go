package knowledge

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"pgregory.net/rapid"
)

func TestPBT021_SensitiveVaultZeroLeakageRoundTripAndConsultIsolation(t *testing.T) {
	t.Run("age X25519 encrypt/decrypt round-trip and fail-closed on wrong key", func(t *testing.T) {
		id1, err := age.GenerateX25519Identity()
		if err != nil {
			t.Fatal(err)
		}
		id2, err := age.GenerateX25519Identity()
		if err != nil {
			t.Fatal(err)
		}
		rapid.Check(t, func(rt *rapid.T) {
			plain := rapid.String().Draw(rt, "plain")
			enc, err := encryptWithRecipient(plain, id1.Recipient())
			if err != nil {
				rt.Fatalf("encrypt failed: %v", err)
			}
			if len(plain) >= 12 && strings.Contains(enc, plain) {
				rt.Fatalf("ciphertext leaked plaintext %q", plain)
			}
			got, err := decryptWithIdentity(enc, id1)
			if err != nil || got != plain {
				rt.Fatalf("round-trip mismatch: got %q (err=%v), want %q", got, err, plain)
			}
			if plain != "" {
				if _, err := decryptWithIdentity(enc, id2); err == nil {
					rt.Fatal("wrong identity unexpectedly decrypted ciphertext")
				}
			} else if enc != "" {
				rt.Fatalf("empty plaintext encoded to %q, want empty", enc)
			}
		})
	})

	t.Run("EncryptSensitiveLedger scrubs Body, Alt, Memory, and Sources and Consult excludes sensitive entries", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("GTMUX_KB_KEY", "")
		t.Setenv("GTMUX_KB_VAULT_BACKEND", "file")
		if err := os.MkdirAll(Dir(), 0o700); err != nil {
			t.Fatal(err)
		}
		rapid.Check(t, func(rt *rapid.T) {
			secret := "SECRET_" + rapid.StringMatching(`[A-Za-z0-9]{12,24}`).Draw(rt, "secret")
			memSecret := "MEMSEC_" + rapid.StringMatching(`[A-Za-z0-9]{12,24}`).Draw(rt, "memSecret")
			srcSecret := "SRCSEC_" + rapid.StringMatching(`[A-Za-z0-9]{12,24}`).Draw(rt, "srcSecret")

			op := knowledgeOp{
				V:         3,
				Op:        "add",
				ID:        "accounts/pbt-secret",
				Topic:     "accounts",
				Title:     "Prod Credential",
				Body:      "token=" + secret,
				At:        1700000000,
				Sensitive: true,
				Confirmed: "yes store it",
				Memory:    &MemoryRule{Summary: "summary " + memSecret, Exceptions: []string{"ex " + memSecret}},
				Sources:   []Candidate{{Lesson: "raw " + srcSecret}},
			}
			if err := rewriteLedgerAtomic([]knowledgeOp{op}); err != nil {
				rt.Fatal(err)
			}

			if _, _, err := EncryptSensitiveLedger(); err != nil {
				rt.Fatalf("EncryptSensitiveLedger failed: %v", err)
			}

			// Verify zero plaintext leakage on disk in .ledger.jsonl and rendered accounts.md.
			rawLedger, err := os.ReadFile(knowledgeLedgerPath())
			if err != nil {
				rt.Fatal(err)
			}
			for _, tok := range []string{secret, memSecret, srcSecret} {
				if strings.Contains(string(rawLedger), tok) {
					rt.Fatalf("plaintext secret %q leaked into encrypted ledger", tok)
				}
			}
			rendered, err := os.ReadFile(filepath.Join(Dir(), "accounts.md"))
			if err == nil {
				for _, tok := range []string{secret, memSecret, srcSecret} {
					if strings.Contains(string(rendered), tok) {
						rt.Fatalf("plaintext secret %q leaked into rendered accounts.md", tok)
					}
				}
			}

			// Verify Consult never surfaces sensitive or accounts entries under any role.
			ops, err := readKnowledgeOps()
			if err != nil {
				rt.Fatal(err)
			}
			live := foldKnowledge(ops)
			for _, role := range []string{"hq", "worker"} {
				res, err := consultEntries(live, ConsultRequest{
					Role:        role,
					Action:      "communicate",
					Query:       "Prod Credential token",
					TokenBudget: 1000,
				}, 1700000100)
				if err != nil {
					rt.Fatalf("consultEntries(%s) error: %v", role, err)
				}
				if res.EstimatedTokens > 1000 || len(res.Items) > 6 {
					rt.Fatalf("consult bounds exceeded: tokens=%d items=%d", res.EstimatedTokens, len(res.Items))
				}
				for _, it := range res.Items {
					if it.ID == "accounts/pbt-secret" || strings.Contains(it.Card, secret) {
						rt.Fatalf("Consult leaked sensitive entry for role=%s: %+v", role, it)
					}
				}
			}

			// Verify reveal recovers exact body.
			var entry knowledgeOp
			found := false
			for _, e := range live {
				if e.ID == "accounts/pbt-secret" {
					entry = e
					found = true
					break
				}
			}
			if !found {
				rt.Fatal("accounts/pbt-secret missing from folded live entries")
			}
			revealed, err := revealEntry(entry)
			if err != nil || revealed.Body != "token="+secret {
				rt.Fatalf("revealEntry = %q (err=%v), want %q", revealed.Body, err, "token="+secret)
			}
		})

		// Verify missing key fails closed with ErrVaultKeyUnavailable.
		ops, err := readKnowledgeOps()
		if err != nil {
			t.Fatal(err)
		}
		live := foldKnowledge(ops)
		if len(live) == 0 {
			t.Fatal("expected encrypted entry in ledger")
		}
		if err := os.Remove(vaultKeyPath()); err != nil {
			t.Fatal(err)
		}
		if _, err := revealEntry(live[0]); !errors.Is(err, ErrVaultKeyUnavailable) {
			t.Fatalf("missing key returned %v, want ErrVaultKeyUnavailable", err)
		}
	})

	t.Run("renderVaultEntry and parseVaultNote round-trip cleanly even with newline titles", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			titlePart1 := rapid.StringMatching(`[A-Za-z0-9][A-Za-z0-9 _-]{1,24}`).Draw(rt, "t1")
			titlePart2 := rapid.StringMatching(`[A-Za-z0-9][A-Za-z0-9 _-]{1,24}`).Draw(rt, "t2")
			hasNL := rapid.Bool().Draw(rt, "hasNL")
			title := titlePart1
			wantTitle := strings.TrimSpace(titlePart1)
			if hasNL {
				title = titlePart1 + "\n" + titlePart2
				wantTitle = strings.TrimSpace(titlePart1 + " " + titlePart2)
			}
			body := rapid.StringMatching(`[A-Za-z0-9][A-Za-z0-9 .,\n-]{2,80}`).Draw(rt, "body")
			body = strings.TrimSpace(body)
			in := vaultEntry{
				ID:       "pitfalls/pbt-note",
				Revision: "rev-123",
				Topic:    "pitfalls",
				Title:    title,
				Body:     body,
			}
			rendered := renderVaultEntry(in)
			got, err := parseVaultNote([]byte(rendered))
			if err != nil {
				rt.Fatalf("parseVaultNote failed: %v\nrendered:\n%s", err, rendered)
			}
			if got.ID != in.ID || got.Revision != in.Revision || got.Topic != in.Topic {
				rt.Fatalf("metadata mismatch: got %+v, want %+v", got, in)
			}
			if got.Title != wantTitle || strings.TrimSpace(got.Body) != body {
				rt.Fatalf("content mismatch: got title=%q body=%q, want title=%q body=%q", got.Title, got.Body, wantTitle, body)
			}
		})
	})
}
