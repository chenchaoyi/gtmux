package knowledge

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
)

const (
	// encryptedBodyPrefix marks a field-level age X25519 ciphertext stored in BodyEnc.
	encryptedBodyPrefix = "age-b64:"
	vaultServiceName    = "com.gtmux.kb-vault"
)

var (
	osKeystoreLoadFn  = osKeystoreLoad
	osKeystoreStoreFn = osKeystoreStore
)

// ErrVaultKeyUnavailable is returned when an encrypted sensitive entry cannot be
// decrypted because no matching private key is reachable on this host.
var ErrVaultKeyUnavailable = errors.New("sensitive vault key is not available on this host")

// VaultStatusReport summarizes the sensitive-entry vault state for CLI and doctor.
type VaultStatusReport struct {
	Initialized          bool   `json:"initialized"`
	KeyReachable         bool   `json:"key_reachable"`
	Backend              string `json:"backend"`
	PublicKey            string `json:"public_key,omitempty"`
	PublicKeyFingerprint string `json:"public_key_fingerprint,omitempty"`
	SensitiveTotal       int    `json:"sensitive_total"`
	SensitiveEncrypted   int    `json:"sensitive_encrypted"`
	SensitivePlaintext   int    `json:"sensitive_plaintext"`
	LastBackupAt         int64  `json:"last_backup_at,omitempty"`
	LastBackupMethod     string `json:"last_backup_method,omitempty"`
}

func vaultPubPath() string { return filepath.Join(Dir(), ".vault.pub") }
func vaultKeyPath() string { return filepath.Join(Dir(), ".vault.key") }

// vaultKeystoreAccount derives a deterministic, path-free keystore account identifier
// for the current HQ knowledge directory so separate HQ homes do not collide.
func vaultKeystoreAccount() string {
	dir := Dir()
	if resolved, err := filepath.EvalSymlinks(filepath.Dir(dir)); err == nil {
		dir = filepath.Join(resolved, filepath.Base(dir))
	}
	sum := sha256.Sum256([]byte(filepath.Clean(dir)))
	return "hq-" + hex.EncodeToString(sum[:8])
}

func vaultBackendPreference() string {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("GTMUX_KB_VAULT_BACKEND")))
	if v != "" {
		return v
	}
	if testing.Testing() {
		return "file"
	}
	return "auto"
}

func publicKeyFingerprint(pub string) string {
	pub = strings.TrimSpace(pub)
	if pub == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(pub))
	return hex.EncodeToString(sum[:8])
}

// HasEncryptedContent reports whether an entry carries any encrypted body field.
func HasEncryptedContent(op knowledgeOp) bool {
	return op.BodyEnc != "" || (op.Alt != nil && op.Alt.BodyEnc != "")
}

func loadVaultIdentity() (*age.X25519Identity, string, error) {
	if raw := strings.TrimSpace(os.Getenv("GTMUX_KB_KEY")); raw != "" {
		id, err := age.ParseX25519Identity(raw)
		if err != nil {
			return nil, "env", fmt.Errorf("invalid GTMUX_KB_KEY: %w", err)
		}
		return id, "env", nil
	}
	pref := vaultBackendPreference()
	acct := vaultKeystoreAccount()
	if pref != "file" {
		if raw, backend, ok, err := osKeystoreLoadFn(acct); err == nil && ok {
			id, parseErr := age.ParseX25519Identity(strings.TrimSpace(raw))
			if parseErr != nil {
				return nil, backend, fmt.Errorf("corrupt key in %s: %w", backend, parseErr)
			}
			return id, backend, nil
		} else if err != nil {
			return nil, backend, err
		} else if pref != "auto" {
			return nil, backend, ErrVaultKeyUnavailable
		}
	}
	if b, err := os.ReadFile(vaultKeyPath()); err == nil {
		id, parseErr := age.ParseX25519Identity(strings.TrimSpace(string(b)))
		if parseErr != nil {
			return nil, "keyfile", fmt.Errorf("corrupt %s: %w", vaultKeyPath(), parseErr)
		}
		return id, "keyfile", nil
	} else if !os.IsNotExist(err) {
		return nil, "keyfile", err
	}
	return nil, "none", ErrVaultKeyUnavailable
}

func storeVaultIdentity(id *age.X25519Identity) (string, error) {
	if id == nil {
		return "", fmt.Errorf("nil vault identity")
	}
	if err := state.MkdirAll(Dir(), 0o700); err != nil {
		return "", err
	}
	secret := id.String()
	pub := id.Recipient().String()
	pref := vaultBackendPreference()
	acct := vaultKeystoreAccount()
	backend := "keyfile"
	storedInOS := false
	if pref != "file" {
		b, ok, err := osKeystoreStoreFn(acct, secret)
		if err == nil && ok {
			backend = b
			storedInOS = true
		} else if pref != "auto" {
			if err != nil {
				return "", fmt.Errorf("%s keystore unavailable: %w", b, err)
			}
			return "", fmt.Errorf("%s keystore is not available on this host", pref)
		}
	}
	if !storedInOS {
		if err := writeVaultFile(vaultKeyPath(), []byte(secret+"\n")); err != nil {
			return "", err
		}
	}
	if err := writeVaultFile(vaultPubPath(), []byte(pub+"\n")); err != nil {
		return "", err
	}
	if storedInOS {
		if err := os.Remove(vaultKeyPath()); err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}
	return backend, nil
}

// writeVaultFile publishes vault key/recipient files atomically with 0600 permissions.
// Managed paths use state.WritePrivateFile; custom HQ homes outside managed roots fall
// back to a private temp+fsync+rename in the destination directory.
func writeVaultFile(path string, data []byte) error {
	if state.IsManagedPath(path) {
		return state.WritePrivateFile(path, data)
	}
	dir := filepath.Dir(path)
	if err := state.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := state.CreateTemp(dir, ".vault-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// scrubSensitiveOpFields removes plaintext prose fragments from candidate sources and
// structured memory fields before a sensitive record is persisted to .ledger.jsonl.
func scrubSensitiveOpFields(op *knowledgeOp) bool {
	changed := false
	if op.Memory != nil && (op.Memory.Summary != "" || len(op.Memory.Exceptions) > 0) {
		mem := *op.Memory
		mem.Summary = ""
		mem.Exceptions = nil
		op.Memory = &mem
		changed = true
	}
	if len(op.Sources) > 0 {
		scrubbed := make([]Candidate, len(op.Sources))
		copy(scrubbed, op.Sources)
		anySrc := false
		for si := range scrubbed {
			if scrubbed[si].Lesson != "" || scrubbed[si].Context != "" {
				scrubbed[si].Lesson = ""
				scrubbed[si].Context = ""
				scrubbed[si].Digest = ""
				anySrc = true
			}
		}
		if anySrc {
			op.Sources = scrubbed
			changed = true
		}
	}
	return changed
}

func firstEncryptedBodyInLedger() (string, bool, error) {
	ops, err := readKnowledgeOps()
	if err != nil {
		return "", false, err
	}
	for _, op := range ops {
		if op.BodyEnc != "" {
			return op.BodyEnc, true, nil
		}
		if op.Alt != nil && op.Alt.BodyEnc != "" {
			return op.Alt.BodyEnc, true, nil
		}
	}
	return "", false, nil
}

// ensureVaultRecipient loads the public recipient for encryption without unlocking
// the private key when .vault.pub is already present, auto-initializing a fresh vault
// on first sensitive write. It fails closed if .vault.pub is corrupt, if the OS
// keystore returns a non-not-found error (for example a locked Keychain), or if
// .ledger.jsonl already contains encrypted entries.
func ensureVaultRecipient() (*age.X25519Recipient, bool, string, error) {
	if raw := strings.TrimSpace(os.Getenv("GTMUX_KB_KEY")); raw != "" {
		id, err := age.ParseX25519Identity(raw)
		if err != nil {
			return nil, false, "env", fmt.Errorf("invalid GTMUX_KB_KEY: %w", err)
		}
		return id.Recipient(), false, "env", nil
	}
	if b, err := os.ReadFile(vaultPubPath()); err == nil {
		pub := strings.TrimSpace(string(b))
		if pub == "" {
			return nil, false, "", fmt.Errorf("corrupt vault public key at %s: empty", vaultPubPath())
		}
		r, parseErr := age.ParseX25519Recipient(pub)
		if parseErr != nil {
			return nil, false, "", fmt.Errorf("corrupt vault public key at %s: %w", vaultPubPath(), parseErr)
		}
		return r, false, "", nil
	} else if !os.IsNotExist(err) {
		return nil, false, "", fmt.Errorf("read vault public key %s: %w", vaultPubPath(), err)
	}
	if id, backend, err := loadVaultIdentity(); err == nil {
		_ = state.MkdirAll(Dir(), 0o700)
		_ = writeVaultFile(vaultPubPath(), []byte(id.Recipient().String()+"\n"))
		return id.Recipient(), false, backend, nil
	} else if !errors.Is(err, ErrVaultKeyUnavailable) {
		return nil, false, backend, err
	}
	if _, hasEnc, err := firstEncryptedBodyInLedger(); err != nil {
		return nil, false, "", fmt.Errorf("inspect ledger before initializing vault: %w", err)
	} else if hasEnc {
		return nil, false, "", fmt.Errorf("ledger already contains encrypted entries, but vault key is unavailable; import your recovery key with `gtmux knowledge vault import-key`")
	}
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return nil, false, "", err
	}
	backend, err := storeVaultIdentity(id)
	if err != nil {
		return nil, false, "", err
	}
	return id.Recipient(), true, backend, nil
}

func encryptWithRecipient(plain string, r *age.X25519Recipient) (string, error) {
	if plain == "" {
		return "", nil
	}
	var buf bytes.Buffer
	w, err := age.Encrypt(&buf, r)
	if err != nil {
		return "", err
	}
	if _, err := io.WriteString(w, plain); err != nil {
		_ = w.Close()
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return encryptedBodyPrefix + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func decryptWithIdentity(enc string, id *age.X25519Identity) (string, error) {
	if enc == "" {
		return "", nil
	}
	if !strings.HasPrefix(enc, encryptedBodyPrefix) {
		return "", fmt.Errorf("unsupported encrypted body format")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(enc, encryptedBodyPrefix))
	if err != nil {
		return "", fmt.Errorf("decode encrypted body: %w", err)
	}
	r, err := age.Decrypt(bytes.NewReader(raw), id)
	if err != nil {
		return "", err
	}
	out, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func encryptVaultString(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	recipient, created, backend, err := ensureVaultRecipient()
	if err != nil {
		return "", err
	}
	if created {
		i18n.Sae("  initialized sensitive KB vault in local "+backend+" (zero daily prompts); for machine migration run `gtmux knowledge vault backup`",
			"  敏感知识库密钥已自动存入本机 "+backend+"（日常免操作）；换机/重装备份请运行 `gtmux knowledge vault backup`")
	}
	return encryptWithRecipient(plain, recipient)
}

func decryptVaultString(enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	id, _, err := loadVaultIdentity()
	if err != nil {
		return "", err
	}
	return decryptWithIdentity(enc, id)
}

func encryptSensitiveOp(op *knowledgeOp) error {
	if !op.Sensitive {
		return nil
	}
	if op.Body != "" && op.BodyEnc == "" {
		enc, err := encryptVaultString(op.Body)
		if err != nil {
			return err
		}
		op.BodyEnc = enc
		op.Body = ""
	}
	if op.Alt != nil && op.Alt.Body != "" && op.Alt.BodyEnc == "" {
		enc, err := encryptVaultString(op.Alt.Body)
		if err != nil {
			return err
		}
		alt := *op.Alt
		alt.BodyEnc = enc
		alt.Body = ""
		op.Alt = &alt
	}
	return nil
}

func revealEntry(op knowledgeOp) (knowledgeOp, error) {
	if !HasEncryptedContent(op) {
		return op, nil
	}
	id, _, err := loadVaultIdentity()
	if err != nil {
		return op, err
	}
	if op.BodyEnc != "" {
		plain, err := decryptWithIdentity(op.BodyEnc, id)
		if err != nil {
			return op, err
		}
		op.Body = plain
		op.BodyEnc = ""
	}
	if op.Alt != nil && op.Alt.BodyEnc != "" {
		plain, err := decryptWithIdentity(op.Alt.BodyEnc, id)
		if err != nil {
			return op, err
		}
		alt := *op.Alt
		alt.Body = plain
		alt.BodyEnc = ""
		op.Alt = &alt
	}
	return op, nil
}

func encryptedPlaceholder(id, lang string) string {
	if lang == "zh" {
		return "🔒 [已加密 — 运行 `gtmux knowledge show " + id + " --reveal` 查看]"
	}
	return "🔒 [encrypted — run `gtmux knowledge show " + id + " --reveal`]"
}

func vaultUnavailablePlaceholder(id, lang string) string {
	if lang == "zh" {
		return "🔒 [已加密 — 当前主机未找到密钥，请运行 `gtmux knowledge vault status` 或导入恢复密钥]"
	}
	return "🔒 [encrypted — vault key unavailable on this host; run `gtmux knowledge vault status` or import recovery key]"
}

// VaultStatus inspects the sensitive-entry vault without mutating state.
func VaultStatus() VaultStatusReport {
	var rep VaultStatusReport
	if b, err := os.ReadFile(vaultPubPath()); err == nil {
		pub := strings.TrimSpace(string(b))
		if _, parseErr := age.ParseX25519Recipient(pub); parseErr == nil {
			rep.Initialized = true
			rep.PublicKey = pub
			rep.PublicKeyFingerprint = publicKeyFingerprint(pub)
		}
	}
	if id, backend, err := loadVaultIdentity(); err == nil {
		rep.Initialized = true
		rep.KeyReachable = true
		rep.Backend = backend
		if rep.PublicKey == "" {
			rep.PublicKey = id.Recipient().String()
			rep.PublicKeyFingerprint = publicKeyFingerprint(rep.PublicKey)
		}
	} else if rep.Backend == "" {
		rep.Backend = "none"
	}
	if meta := readVaultMeta(); meta.LastBackupAt > 0 && (meta.PublicKeyFingerprint == "" || meta.PublicKeyFingerprint == rep.PublicKeyFingerprint) {
		rep.LastBackupAt = meta.LastBackupAt
		rep.LastBackupMethod = meta.LastBackupMethod
	}
	live, err := liveKnowledge()
	if err == nil {
		for _, op := range live {
			if !op.Sensitive {
				continue
			}
			rep.SensitiveTotal++
			hasPlain := strings.TrimSpace(op.Body) != "" || (op.Alt != nil && strings.TrimSpace(op.Alt.Body) != "")
			if hasPlain {
				rep.SensitivePlaintext++
			} else {
				rep.SensitiveEncrypted++
			}
		}
	}
	return rep
}

// InitVault initializes a fresh X25519 vault key if none exists yet.
// It fails closed if loadVaultIdentity returns a non-not-found error (for example
// a locked Keychain or corrupt keyfile), if .vault.pub exists or cannot be read,
// or if the ledger already contains encrypted entries.
func InitVault() (VaultStatusReport, bool, error) {
	var created bool
	err := withKnowledgeLock(func() error {
		if id, _, err := loadVaultIdentity(); err == nil {
			if _, statErr := os.Stat(vaultPubPath()); errors.Is(statErr, os.ErrNotExist) {
				_ = state.MkdirAll(Dir(), 0o700)
				_ = writeVaultFile(vaultPubPath(), []byte(id.Recipient().String()+"\n"))
			}
			return nil
		} else if !errors.Is(err, ErrVaultKeyUnavailable) {
			return err
		}
		if b, err := os.ReadFile(vaultPubPath()); err == nil {
			if strings.TrimSpace(string(b)) == "" {
				return fmt.Errorf("corrupt vault public key at %s: empty", vaultPubPath())
			}
			return fmt.Errorf("vault public key already exists at %s, but private key is unreachable; import your recovery key with `gtmux knowledge vault import-key`", vaultPubPath())
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("read vault public key %s: %w", vaultPubPath(), err)
		}
		if _, hasEnc, err := firstEncryptedBodyInLedger(); err != nil {
			return fmt.Errorf("inspect ledger before initializing vault: %w", err)
		} else if hasEnc {
			return fmt.Errorf("ledger already contains encrypted entries, but vault key is unavailable; import your recovery key with `gtmux knowledge vault import-key`")
		}
		id, err := age.GenerateX25519Identity()
		if err != nil {
			return err
		}
		if _, err := storeVaultIdentity(id); err != nil {
			return err
		}
		created = true
		return nil
	})
	return VaultStatus(), created, err
}

// ImportVaultKey validates and stores an age X25519 secret key into this host's vault backend.
func ImportVaultKey(raw string) (VaultStatusReport, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return VaultStatusReport{}, fmt.Errorf("empty vault key")
	}
	extracted, err := extractAgeSecretKey(trimmed)
	if err != nil {
		return VaultStatusReport{}, fmt.Errorf("invalid age secret key: %w", err)
	}
	id, err := age.ParseX25519Identity(extracted)
	if err != nil {
		return VaultStatusReport{}, fmt.Errorf("invalid age secret key: %w", err)
	}
	err = withKnowledgeLock(func() error {
		if b, readErr := os.ReadFile(vaultPubPath()); readErr == nil {
			pub := strings.TrimSpace(string(b))
			existingPub, parseErr := age.ParseX25519Recipient(pub)
			if parseErr != nil {
				return fmt.Errorf("existing vault public key at %s is corrupt: %w", vaultPubPath(), parseErr)
			}
			if id.Recipient().String() != existingPub.String() {
				return fmt.Errorf("imported vault key recipient (%s) does not match existing vault public key (%s); refusing to overwrite keystore",
					publicKeyFingerprint(id.Recipient().String()), publicKeyFingerprint(existingPub.String()))
			}
		} else if !os.IsNotExist(readErr) {
			return fmt.Errorf("read existing vault public key: %w", readErr)
		}
		if sampleEnc, hasEnc, ledErr := firstEncryptedBodyInLedger(); ledErr != nil {
			return fmt.Errorf("inspect encrypted ledger entries: %w", ledErr)
		} else if hasEnc {
			if _, decErr := decryptWithIdentity(sampleEnc, id); decErr != nil {
				return fmt.Errorf("imported vault key cannot decrypt existing encrypted knowledge entries; refusing to overwrite keystore: %w", decErr)
			}
		}
		_, err := storeVaultIdentity(id)
		return err
	})
	if err != nil {
		return VaultStatusReport{}, err
	}
	return VaultStatus(), nil
}

// EncryptSensitiveLedger encrypts all currently-sensitive live entries that still have
// plaintext bodies, scrubs historical plaintext bodies of currently-sensitive IDs from
// .ledger.jsonl atomically, and re-renders topic files with 0600 permissions.
func EncryptSensitiveLedger() (encryptedEntries int, scrubbedOps int, err error) {
	err = withKnowledgeLock(func() error {
		recipient, _, _, err := ensureVaultRecipient()
		if err != nil {
			return err
		}
		id, _, err := loadVaultIdentity()
		if err != nil {
			return fmt.Errorf("cannot verify vault decryption before encrypting ledger: %w", err)
		}
		if id.Recipient().String() != recipient.String() {
			return fmt.Errorf("vault private key does not match %s; run `gtmux knowledge vault status`", vaultPubPath())
		}
		ops, err := readKnowledgeOps()
		if err != nil {
			return err
		}
		live := foldKnowledge(ops)
		sensitiveLive := map[string]bool{}
		for _, op := range live {
			if op.Sensitive {
				sensitiveLive[op.ID] = true
			}
		}
		// Seed sensitiveHistory with every live sensitive ID plus any historical or
		// retired op marked Sensitive so retired sensitive records are scrubbed too.
		sensitiveHistory := map[string]bool{}
		for entryID := range sensitiveLive {
			sensitiveHistory[entryID] = true
		}
		for _, op := range ops {
			if op.Sensitive && op.ID != "" {
				sensitiveHistory[op.ID] = true
			}
		}
		if len(sensitiveHistory) == 0 {
			return nil
		}
		changed := true
		for changed {
			changed = false
			for _, op := range ops {
				if op.Op == knowledgeOpSupersede && op.Supersedes != "" && sensitiveHistory[op.ID] && !sensitiveHistory[op.Supersedes] {
					sensitiveHistory[op.Supersedes] = true
					changed = true
				}
			}
		}

		updated := make([]knowledgeOp, len(ops))
		copy(updated, ops)
		encryptedIDs := map[string]bool{}
		for i := range updated {
			op := &updated[i]
			if !sensitiveHistory[op.ID] {
				continue
			}
			opChanged := false
			if op.Body != "" {
				if sensitiveLive[op.ID] {
					enc, err := encryptWithRecipient(op.Body, recipient)
					if err != nil {
						return err
					}
					// Verify roundtrip before replacing the ledger.
					if got, err := decryptWithIdentity(enc, id); err != nil || got != op.Body {
						return fmt.Errorf("roundtrip verification failed for %s", op.ID)
					}
					op.BodyEnc = enc
					encryptedIDs[op.ID] = true
				}
				op.Body = ""
				opChanged = true
			}
			if op.Alt != nil && op.Alt.Body != "" {
				alt := *op.Alt
				if sensitiveLive[op.ID] {
					enc, err := encryptWithRecipient(alt.Body, recipient)
					if err != nil {
						return err
					}
					if got, err := decryptWithIdentity(enc, id); err != nil || got != alt.Body {
						return fmt.Errorf("roundtrip verification failed for %s alt", op.ID)
					}
					alt.BodyEnc = enc
					encryptedIDs[op.ID] = true
				}
				alt.Body = ""
				op.Alt = &alt
				opChanged = true
			}
			// Also scrub structured Memory prose and raw Candidate lesson/context sources so
			// sensitive records never retain plaintext fragments alongside ciphertext.
			if scrubSensitiveOpFields(op) {
				opChanged = true
			}
			if opChanged {
				scrubbedOps++
			}
		}
		encryptedEntries = len(encryptedIDs)
		if scrubbedOps == 0 {
			// Still ensure rendered files are up-to-date and 0600.
			return renderAllTopics(live, customTopics(ops), time.Now().Unix())
		}
		if err := rewriteLedgerAtomic(updated); err != nil {
			return err
		}
		newLive := foldKnowledge(updated)
		if err := renderAllTopics(newLive, customTopics(updated), time.Now().Unix()); err != nil {
			return err
		}
		if err := renderPromotions(newLive); err != nil {
			return err
		}
		events.AuditKnowledgeOutcome(fmt.Sprintf("vault encrypt: %d entries encrypted (%d ledger records updated)", encryptedEntries, scrubbedOps), time.Now().Unix(), "", "committed", "ledger")
		invalidateIndexCache()
		return nil
	})
	return encryptedEntries, scrubbedOps, err
}

// rewriteLedgerAtomic writes the complete op sequence to .ledger.jsonl atomically with 0600 mode.
// Caller must hold withKnowledgeLock.
func rewriteLedgerAtomic(ops []knowledgeOp) error {
	path := knowledgeLedgerPath()
	tmp, err := state.CreateTemp(filepath.Dir(path), ".knowledge-rewrite-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if err := tmp.Chmod(0o600); err != nil {
		return err
	}
	for _, op := range ops {
		b, err := json.Marshal(op)
		if err != nil {
			return err
		}
		if _, err := tmp.Write(append(b, '\n')); err != nil {
			return err
		}
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	if dir, err := os.Open(filepath.Dir(path)); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

func knowledgeVault(args []string) int {
	if len(args) == 0 {
		return knowledgeVaultUsage(0)
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "-h", "--help":
		return knowledgeVaultUsage(0)
	case "--clear-clipboard-if-hash":
		return knowledgeVaultClearClipboard(args)
	case "status":
		f, err := parseKnowledgeFlags(rest)
		if err != nil {
			i18n.Sae("gtmux knowledge vault status: "+err.Error(), "gtmux knowledge vault status: "+err.Error())
			return 2
		}
		rep := VaultStatus()
		if f.jsonOut {
			_ = json.NewEncoder(os.Stdout).Encode(rep)
			return 0
		}
		if !rep.Initialized {
			i18n.Say("vault: not initialized (created automatically on the first --sensitive entry, or run `gtmux knowledge vault init`)",
				"密钥库：尚未初始化（写入第一条 --sensitive 条目时自动创建，或运行 `gtmux knowledge vault init`）")
		} else {
			keyState := i18n.Tr("stored in local "+rep.Backend+" (zero daily prompts)", "已存入本机 "+rep.Backend+"（日常免操作）")
			if !rep.KeyReachable {
				keyState = i18n.Tr("key missing (run `gtmux knowledge vault restore` or set GTMUX_KB_KEY)", "缺少私钥（请运行 `gtmux knowledge vault restore` 或设置 GTMUX_KB_KEY）")
			}
			i18n.Say(fmt.Sprintf("vault: ready · %s · pub %s", keyState, rep.PublicKeyFingerprint),
				fmt.Sprintf("密钥库：已就绪 · %s · 公钥指纹 %s", keyState, rep.PublicKeyFingerprint))
			if rep.LastBackupAt > 0 {
				when := time.Unix(rep.LastBackupAt, 0).Format("2006-01-02")
				i18n.Say(fmt.Sprintf("off-device backup: recorded (%s · %s)", when, rep.LastBackupMethod),
					fmt.Sprintf("异地备份：已记录（%s · %s）", when, rep.LastBackupMethod))
			} else if rep.KeyReachable {
				i18n.Say("off-device backup: none recorded yet (only needed for machine migration/reinstall — run `gtmux knowledge vault backup`)",
					"异地备份：尚未备份（仅换机/重装时需要 — 运行 `gtmux knowledge vault backup` 一键备份）")
			}
		}
		i18n.Say(fmt.Sprintf("sensitive entries: %d total · %d encrypted · %d plaintext",
			rep.SensitiveTotal, rep.SensitiveEncrypted, rep.SensitivePlaintext),
			fmt.Sprintf("敏感条目：共 %d 条 · 已加密 %d 条 · 明文 %d 条",
				rep.SensitiveTotal, rep.SensitiveEncrypted, rep.SensitivePlaintext))
		if rep.SensitivePlaintext > 0 {
			i18n.Say("  run `gtmux knowledge vault encrypt` from HQ home to encrypt plaintext sensitive entries at rest",
				"  可在 HQ 目录运行 `gtmux knowledge vault encrypt` 将明文敏感条目就地加密")
		}
		return 0
	case "init":
		return knowledgeMutation(func() error {
			rep, created, err := InitVault()
			if err != nil {
				return err
			}
			if created {
				i18n.Say(fmt.Sprintf("✓ vault initialized in local %s (pub %s · zero daily prompts); for machine migration backup run `gtmux knowledge vault backup`",
					rep.Backend, rep.PublicKeyFingerprint),
					fmt.Sprintf("✓ 密钥已自动存入本机 %s（公钥指纹 %s · 日常免操作）；如需换机/重装备份请运行 `gtmux knowledge vault backup`",
						rep.Backend, rep.PublicKeyFingerprint))
			} else {
				i18n.Say(fmt.Sprintf("vault already initialized in local %s (pub %s)", rep.Backend, rep.PublicKeyFingerprint),
					fmt.Sprintf("密钥库已在本机 %s 就绪（公钥指纹 %s）", rep.Backend, rep.PublicKeyFingerprint))
			}
			return nil
		})
	case "backup":
		return knowledgeVaultBackup(rest)
	case "restore":
		return knowledgeVaultRestore(rest)
	case "export-key":
		id, backend, err := loadVaultIdentity()
		if err != nil {
			i18n.Sae("gtmux knowledge vault export-key: "+err.Error(), "gtmux knowledge vault export-key: "+err.Error())
			return 1
		}
		i18n.Sae("WARNING: raw age recovery key loaded from "+backend+". For a safer interactive backup (clipboard auto-clear or encrypted .age file), use `gtmux knowledge vault backup`.",
			"警告：以下为原始 age 恢复密钥（来源："+backend+"）。如需更省心且不留终端记录的备份，建议改用 `gtmux knowledge vault backup`。")
		fmt.Println(id.String())
		return 0
	case "import-key":
		keyFile := "-"
		for i := 0; i < len(rest); i++ {
			a := rest[i]
			switch {
			case a == "--key-file":
				if i+1 >= len(rest) {
					i18n.Sae("gtmux knowledge vault import-key: --key-file needs a path or -",
						"gtmux knowledge vault import-key: --key-file 需要文件路径或 -")
					return 2
				}
				i++
				keyFile = rest[i]
			case strings.HasPrefix(a, "--key-file="):
				keyFile = strings.TrimPrefix(a, "--key-file=")
			default:
				i18n.Sae("gtmux knowledge vault import-key: unknown option '"+a+"' (pass key via stdin or --key-file <path>, never argv)",
					"gtmux knowledge vault import-key: 未知选项 '"+a+"'（请通过标准输入或 --key-file <路径> 传入密钥，不要写在命令行参数里）")
				return 2
			}
		}
		raw, err := dispatch.ReadPayload(keyFile, os.Stdin)
		if err != nil {
			i18n.Sae("gtmux knowledge vault import-key: "+err.Error(), "gtmux knowledge vault import-key: "+err.Error())
			return 1
		}
		rep, err := ImportVaultKey(raw)
		if err != nil {
			i18n.Sae("gtmux knowledge vault import-key: "+err.Error(), "gtmux knowledge vault import-key: "+err.Error())
			return 1
		}
		i18n.Say(fmt.Sprintf("✓ vault key imported (%s · pub %s)", rep.Backend, rep.PublicKeyFingerprint),
			fmt.Sprintf("✓ 恢复密钥已导入（%s · 公钥指纹 %s）", rep.Backend, rep.PublicKeyFingerprint))
		return 0
	case "encrypt":
		return knowledgeMutation(func() error {
			encN, scrubN, err := EncryptSensitiveLedger()
			if err != nil {
				return err
			}
			i18n.Say(fmt.Sprintf("✓ encrypted %d sensitive entry(ies) and scrubbed %d ledger record(s)", encN, scrubN),
				fmt.Sprintf("✓ 已加密 %d 条敏感条目，并清理了 %d 条台账明文记录", encN, scrubN))
			return nil
		})
	default:
		i18n.Sae("gtmux knowledge vault: unknown subcommand '"+sub+"'", "gtmux knowledge vault: 未知子命令 '"+sub+"'")
		return knowledgeVaultUsage(2)
	}
}

func knowledgeVaultUsage(exitCode int) int {
	en := `usage: gtmux knowledge vault <subcommand>
  status [--json]                     # show local keystore backend, backup status, and encrypted counts
  init                                # initialize a new X25519 vault key in your local OS keystore
  backup [--copy | --file <path> | --to <target>] # guided off-device backup (clipboard, encrypted .age file, 1password, pass)
  restore [<file> | --from-clipboard] # restore a recovery bundle or key into this host's keystore
  encrypt                             # encrypt existing plaintext sensitive entries and scrub ledger history
  export-key                          # raw stdout export of the age recovery key (for scripts/pipes)
  import-key [--key-file <path|->]    # raw import of an age recovery key from stdin or file (never argv)`
	zh := `用法：gtmux knowledge vault <子命令>
  status [--json]                     # 查看本机密钥库状态、异地备份记录与敏感条目加密统计
  init                                # 初始化 X25519 密钥并自动存入本机密钥库（日常免操作）
  backup [--copy | --file <路径> | --to <目标>] # 一键异地备份（静默剪贴板、加密 .age 文件、1password、pass）
  restore [<文件> | --from-clipboard] # 从加密恢复文件或剪贴板还原密钥到本机密钥库
  encrypt                             # 将已有明文敏感条目就地加密并清理台账历史明文
  export-key                          # 原始标准输出导出 age 恢复密钥（脚本/管道用）
  import-key [--key-file <路径|->]     # 从标准输入或文件导入原始恢复密钥（不通过命令行参数传递）`
	if exitCode != 0 {
		i18n.Sae(en, zh)
	} else {
		i18n.Say(en, zh)
	}
	return exitCode
}
