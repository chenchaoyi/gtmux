package hqworkspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"syscall"

	"github.com/chenchaoyi/gtmux/internal/state"
)

const snapshotFile = "records.json"

// SnapshotArchivePath and MaxSnapshotBytes are shared with HQ archive validation.
const (
	SnapshotArchivePath = "workspace/" + snapshotFile
	MaxSnapshotBytes    = 64 << 20
)

var errSnapshotTooLarge = fmt.Errorf("workspace snapshot exceeds %d MiB", MaxSnapshotBytes>>20)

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

func decodeRecords(b []byte) (Database, error) {
	if len(b) > MaxSnapshotBytes {
		return Database{}, errSnapshotTooLarge
	}
	var d Database
	if err := json.Unmarshal(b, &d); err != nil {
		return Database{}, fmt.Errorf("workspace records: %w", err)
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
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if len(b) > MaxSnapshotBytes {
		return fmt.Errorf("workspace write refused: %w", errSnapshotTooLarge)
	}
	// The transaction owns d and discards it after this call. Dry-run restore
	// against that copy after encoding the original bytes for publication.
	if err := validateRestoredSize(&d); err != nil {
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

func validateRestoredSize(d *Database) error {
	// The widest int64 timestamp accounts for future restore times. Run the
	// real restore transformation, including its append-only audit changes.
	if !markRestored(d, math.MinInt64) {
		return nil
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
