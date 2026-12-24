package hqworkspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/chenchaoyi/gtmux/internal/state"
)

const (
	snapshotFile        = "records.json"
	RuntimeDirName      = "runtime"
	ArchivesDirName     = "archives"
	ArchiveManifestFile = "manifest.json"
)

// SnapshotArchivePath and MaxSnapshotBytes are shared with HQ archive validation.
const (
	SnapshotArchivePath = "workspace/" + snapshotFile
	MaxSnapshotBytes    = 64 << 20
)

var (
	errSnapshotTooLarge = fmt.Errorf("workspace snapshot exceeds %d MiB", MaxSnapshotBytes>>20)

	// Process-local stat-validated cache for read-only workspace checks.
	snapshotCacheMu sync.RWMutex
	snapshotCache   = map[string]cachedSnapshot{}

	// Deterministic operation counters for CI-safe performance regression guards.
	perfDecodeCount atomic.Int64
	perfWriteCount  atomic.Int64
)

const snapshotCacheMaxDirs = 16

type cachedSnapshot struct {
	info               os.FileInfo
	size               int64
	modNs              int64
	hasPendingMessages bool
	db                 Database
}

func invalidateSnapshotCache(dir string) {
	key := filepath.Clean(dir)
	snapshotCacheMu.Lock()
	delete(snapshotCache, key)
	snapshotCacheMu.Unlock()
}

func hasPendingMessages(d Database) bool {
	for _, m := range d.Messages {
		if m.Delivery == "pending" || m.Delivery == "submitting" {
			return true
		}
	}
	return false
}

// PerfCounters returns process-wide workspace JSON decode and snapshot write
// counts for deterministic performance regression tests.
func PerfCounters() (decodes, writes int64) {
	return perfDecodeCount.Load(), perfWriteCount.Load()
}

// Store is local to one HQ home. Tests always supply an isolated directory.
// Atomic snapshots preserve a complete previous version on pre-rename failures.
type Store struct {
	dir               string
	instructionCursor *int64
	recordingPolicy   string
	requireRecords    bool
}

// WithInstructionCursor attaches the original journal boundary only to a newly
// written user message. Idempotent retries return its first persisted boundary.
func (s *Store) WithInstructionCursor(seq int64, recordingPolicy string) *Store {
	copy := *s
	copy.instructionCursor = &seq
	copy.recordingPolicy = recordingPolicy
	return &copy
}

func New(home string) *Store { return &Store{dir: filepath.Join(home, "workspace")} }

// Dir returns the store's workspace directory path (<hq-home>/workspace).
func (s *Store) Dir() string { return s.dir }

// ExistingOnly keeps reconciliation bound to an established record. A
// temporarily missing snapshot cannot initialize a new workspace on a retry.
func (s *Store) ExistingOnly() *Store {
	copy := *s
	copy.requireRecords = true
	return &copy
}

func (s *Store) Read() (Database, error) {
	f, err := os.Open(filepath.Join(s.dir, snapshotFile))
	if !s.requireRecords && errors.Is(err, os.ErrNotExist) {
		return Empty(), nil
	}
	if err != nil {
		return Database{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxSnapshotBytes+1))
	if err != nil {
		return Database{}, err
	}
	return decodeRecords(b)
}

// SnapshotBytes returns the on-disk size of records.json using a single stat call.
// Missing snapshots return (0, nil) unless ExistingOnly is set.
func (s *Store) SnapshotBytes() (int64, error) {
	fi, err := os.Stat(filepath.Join(s.dir, snapshotFile))
	if !s.requireRecords && errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

// HasPendingMessages reports whether any workspace message is pending or
// submitting delivery, using a stat-validated cache so unchanged files perform
// zero reads and zero JSON decodes.
func (s *Store) HasPendingMessages() (bool, error) {
	path := filepath.Join(s.dir, snapshotFile)
	fi, err := os.Stat(path)
	if !s.requireRecords && errors.Is(err, os.ErrNotExist) {
		invalidateSnapshotCache(s.dir)
		return false, nil
	}
	if err != nil {
		return false, err
	}
	key := filepath.Clean(s.dir)
	snapshotCacheMu.RLock()
	entry, ok := snapshotCache[key]
	snapshotCacheMu.RUnlock()
	if ok && os.SameFile(entry.info, fi) && entry.size == fi.Size() && entry.modNs == fi.ModTime().UnixNano() {
		return entry.hasPendingMessages, nil
	}
	d, _, err := s.readCached()
	if err != nil {
		return false, err
	}
	return hasPendingMessages(d), nil
}

// readCached returns an immutable, stat-validated Database snapshot for internal
// read-only inspection. Callers MUST NOT mutate maps or slices in the returned value.
func (s *Store) readCached() (Database, bool, error) {
	path := filepath.Join(s.dir, snapshotFile)
	fi, err := os.Stat(path)
	if !s.requireRecords && errors.Is(err, os.ErrNotExist) {
		invalidateSnapshotCache(s.dir)
		return Empty(), false, nil
	}
	if err != nil {
		return Database{}, false, err
	}
	key := filepath.Clean(s.dir)
	snapshotCacheMu.RLock()
	entry, ok := snapshotCache[key]
	snapshotCacheMu.RUnlock()
	if ok && os.SameFile(entry.info, fi) && entry.size == fi.Size() && entry.modNs == fi.ModTime().UnixNano() {
		return entry.db, true, nil
	}
	f, err := os.Open(path)
	if !s.requireRecords && errors.Is(err, os.ErrNotExist) {
		invalidateSnapshotCache(s.dir)
		return Empty(), false, nil
	}
	if err != nil {
		return Database{}, false, err
	}
	defer f.Close()
	fi, err = f.Stat()
	if err != nil {
		return Database{}, false, err
	}
	b, err := io.ReadAll(io.LimitReader(f, MaxSnapshotBytes+1))
	if err != nil {
		return Database{}, false, err
	}
	d, err := decodeRecords(b)
	if err != nil {
		return Database{}, false, err
	}
	snapshotCacheMu.Lock()
	if len(snapshotCache) >= snapshotCacheMaxDirs {
		snapshotCache = map[string]cachedSnapshot{}
	}
	snapshotCache[key] = cachedSnapshot{
		info:               fi,
		size:               fi.Size(),
		modNs:              fi.ModTime().UnixNano(),
		hasPendingMessages: hasPendingMessages(d),
		db:                 d,
	}
	snapshotCacheMu.Unlock()
	return d, true, nil
}

func decodeRecords(b []byte) (Database, error) {
	if len(b) > MaxSnapshotBytes {
		return Database{}, errSnapshotTooLarge
	}
	perfDecodeCount.Add(1)
	var record diskRecord
	if err := json.Unmarshal(b, &record); err != nil {
		return Database{}, fmt.Errorf("workspace records: %w", err)
	}
	d := record.Database
	if err := unpackHistory(&d, record.History); err != nil {
		return Database{}, err
	}
	if (d.Schema != 1 && d.Schema != 2 && d.Schema != Schema) || d.Matters == nil || d.Messages == nil {
		return Database{}, errors.New("unsupported or incomplete workspace schema")
	}
	// Upgrade in memory; older binaries reject schema 3 instead of dropping goal debt.
	if d.Schema == 1 {
		d.Reconciliations = map[string]Reconciliation{}
		d.Assessments = map[string]AssessmentReceipt{}
		d.ObservationCursors = map[string]int64{}
	}
	if d.Schema < 3 {
		for id, m := range d.Matters {
			m.Responsibility = nil
			d.Matters[id] = m
		}
		d.IntentAttempts = map[string]IntentAttempt{}
	}
	d.Schema = Schema
	if d.IntentAttempts == nil {
		return Database{}, errors.New("incomplete goal responsibility schema")
	}
	if d.Reconciliations == nil || d.Assessments == nil || d.ObservationCursors == nil {
		return Database{}, errors.New("incomplete reconciliation schema")
	}
	if d.Changes == nil {
		d.Changes = []Change{}
	}
	if d.Proposals == nil {
		d.Proposals = map[string]Proposal{}
	}
	return d, nil
}

func (s *Store) transaction(fn func(*Database) error) error {
	if err := state.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	f, err := state.OpenFile(filepath.Join(s.dir, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	d, err := s.Read()
	if err != nil {
		return err
	}
	before := d.Revision
	if err := fn(&d); err != nil {
		return err
	}
	if before == d.Revision {
		return nil
	} // idempotent requests do not rewrite records
	return s.write(d, os.Rename)
}

func (s *Store) write(d Database, publish func(string, string) error) error {
	b, err := encodeRecords(d)
	if err != nil {
		return err
	}
	if len(b) > MaxSnapshotBytes {
		return fmt.Errorf("workspace write refused: %w", errSnapshotTooLarge)
	}
	// The transaction owns d and discards it after this call. Dry-run restore
	// against that copy after encoding the original bytes for publication, using
	// a safe fast-path bound when well below MaxSnapshotBytes.
	if err := validateRestoredSizeFast(&d, len(b)); err != nil {
		return fmt.Errorf("workspace write refused: %w", err)
	}
	f, err := state.CreateTemp(s.dir, ".records-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := f.Chmod(0600); err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := publish(f.Name(), filepath.Join(s.dir, snapshotFile)); err != nil {
		return err
	}
	perfWriteCount.Add(1)
	invalidateSnapshotCache(s.dir)
	// Surface a durability failure even after commit; never claim the mutation was undone.
	dir, err := os.Open(s.dir)
	if err != nil {
		return fmt.Errorf("workspace committed; directory sync: %w", err)
	}
	defer dir.Close()
	if err := dir.Sync(); err != nil {
		return fmt.Errorf("workspace committed; directory sync: %w", err)
	}
	return nil
}

func changed(d *Database, at int64, kind, matter, target, detail string) {
	d.Revision++
	d.Changes = append(d.Changes, Change{Seq: d.Revision, At: at, Kind: kind, Matter: matter, Target: target, Detail: detail})
}

func getMatter(d *Database, id string, revision uint64) (Matter, error) {
	m, ok := d.Matters[id]
	if !ok || m.MergedInto != "" {
		return Matter{}, ErrNotFound
	}
	if revision != 0 && m.Revision != revision {
		return Matter{}, ErrConflict
	}
	return m, nil
}

func saveMatter(d *Database, m Matter, at int64) {
	m.UpdatedAt, m.Revision = at, d.Revision
	d.Matters[m.ID] = m
}

// ValidateRestoreRecords checks the original bytes and the schema after restore.
func ValidateRestoreRecords(data []byte) error {
	d, err := decodeRecords(data)
	if err != nil {
		return err
	}
	return validateRestoredSize(&d)
}

func validateRestoredSizeFast(d *Database, rawLen int) error {
	pending := 0
	for _, m := range d.Messages {
		if m.Delivery == "pending" || m.Delivery == "submitting" {
			pending++
		}
	}
	if d.packed {
		return validateRestoredSize(d)
	}
	if pending == 0 {
		return nil
	}
	// Each restored pending/submitting message turns into "uncertain" plus one
	// compact audit Change (<512 bytes even with widest int64 timestamps). Only
	// run the full second JSON encode when within 1 MiB + worst-case margin.
	const safetyMargin = 1 << 20
	if rawLen > 0 && int64(rawLen)+int64(pending)*1024 < int64(MaxSnapshotBytes-safetyMargin) {
		return nil
	}
	return validateRestoredSize(d)
}

func validateRestoredSize(d *Database) error {
	// The widest int64 timestamp accounts for future restore times. Run the
	// real restore transformation, including its append-only audit changes.
	if !markRestored(d, math.MinInt64) && !d.packed {
		return nil
	}
	if d.packed {
		b, err := encodeRecords(*d)
		if err != nil {
			return err
		}
		if len(b) > MaxSnapshotBytes {
			return errSnapshotTooLarge
		}
		// Expansion must still fit after a restore.
	}
	var size encodedSize
	if err := json.NewEncoder(&size).Encode(d); err != nil {
		return err
	}
	if int(size)-1 > MaxSnapshotBytes { // Encode appends a newline, Marshal does not.
		return fmt.Errorf("restored workspace: %w", errSnapshotTooLarge)
	}
	return nil
}

// Count the preview without retaining another copy of the encoded snapshot.
type encodedSize int

func (s *encodedSize) Write(b []byte) (int, error) {
	*s += encodedSize(len(b))
	return len(b), nil
}
