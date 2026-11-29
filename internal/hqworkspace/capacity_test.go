package hqworkspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestWorkspaceSnapshotOver32MiBPreservesHistory(t *testing.T) {
	s := New(t.TempDir())
	original := Empty()
	body := strings.Repeat("x", 64<<10)
	for i := range 512 {
		id := fmt.Sprintf("history-%03d", i)
		observation := Observation{ID: id, Kind: "recorded-history", Body: body, OccurredAt: int64(i)}
		original.Reconciliations[id] = Reconciliation{Observation: observation, State: "assessed", ReceiptID: id}
		original.Assessments[id] = AssessmentReceipt{Assessment: Assessment{ID: id, ObservationID: id, Decision: "noted"}}
		changed(&original, int64(i), "observation", "", id, observation.Kind)
	}
	original.ObservationCursors["events"] = 512
	b := marshalWorkspaceFixture(t, original)
	if len(b) <= 32<<20 {
		t.Fatal("fixture is below the former capacity limit")
	}
	seedWorkspaceSnapshot(t, s, b)
	loaded, err := s.Read()
	if err != nil || !reflect.DeepEqual(loaded, original) {
		t.Fatalf("load large schema 3 snapshot: %v", err)
	}
	next := Observation{ID: "new-observation", Kind: "terminal-outcome", Body: "new evidence", OccurredAt: 513}
	if err := s.Ingest("events", 512, 513, []Observation{next}, 513); err != nil {
		t.Fatal(err)
	}
	got, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	if got.Schema != 3 || got.Revision != original.Revision+2 || got.ObservationCursors["events"] != 513 ||
		!reflect.DeepEqual(got.Reconciliations[next.ID].Observation, next) {
		t.Fatal("observation and cursor did not commit together under schema 3")
	}
	delete(got.Reconciliations, next.ID)
	if !reflect.DeepEqual(got.Reconciliations, original.Reconciliations) ||
		!reflect.DeepEqual(got.Assessments, original.Assessments) ||
		!reflect.DeepEqual(got.Changes[:len(original.Changes)], original.Changes) {
		t.Fatal("a large workspace write changed existing history")
	}
}

func TestWorkspaceSnapshotCapacityBoundary(t *testing.T) {
	s := New(t.TempDir())
	const limit = 64 << 20
	d := workspaceFixtureAtSize(t, limit, false)
	if err := s.transaction(func(candidate *Database) error { *candidate = d; return nil }); err != nil {
		t.Fatalf("write at inclusive limit: %v", err)
	}
	file := filepath.Join(s.dir, snapshotFile)
	info, err := os.Stat(file)
	if err != nil || info.Size() != limit {
		t.Fatalf("write did not publish the exact-limit fixture: %v", err)
	}
	if _, err := s.Read(); err != nil {
		t.Fatalf("read at inclusive limit: %v", err)
	}
	if err := os.Truncate(file, limit+1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read(); !errors.Is(err, errSnapshotTooLarge) {
		t.Fatalf("one-byte read overflow returned %v", err)
	}
}

func TestWorkspaceSnapshotCapacityFailuresPreserveSavedBytes(t *testing.T) {
	s := New(t.TempDir())
	if _, err := s.Create("saved", "Saved matter", 1); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(s.dir, snapshotFile)
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		bytes   int
		pending bool
	}{
		{name: "raw overflow", bytes: 64<<20 + 1},
		{name: "restore growth", bytes: 64 << 20, pending: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := workspaceFixtureAtSize(t, tc.bytes, tc.pending)
			if tc.pending {
				raw := marshalWorkspaceFixture(t, candidate)
				if len(raw) != tc.bytes {
					t.Fatal("restore-growth fixture already exceeded the raw bound")
				}
				if err := ValidateRestoreRecords(raw); !errors.Is(err, errSnapshotTooLarge) {
					t.Fatalf("restore validation returned %v", err)
				}
			}
			err := s.transaction(func(d *Database) error { *d = candidate; return nil })
			if !errors.Is(err, errSnapshotTooLarge) {
				t.Fatalf("oversized write returned %v", err)
			}
			assertWorkspaceUnchanged(t, file, before)
		})
	}
}

func TestWorkspaceSnapshotPublicationFailurePreservesSavedBytes(t *testing.T) {
	s := New(t.TempDir())
	previous := workspaceFixtureAtSize(t, 33<<20, false)
	before := marshalWorkspaceFixture(t, previous)
	seedWorkspaceSnapshot(t, s, before)
	file := filepath.Join(s.dir, snapshotFile)
	changed(&previous, 2, "next", "", "", "new history")
	wanted := marshalWorkspaceFixture(t, previous)
	injected := errors.New("injected atomic rename failure")
	called := false
	err := s.write(previous, func(staged, destination string) error {
		called = true
		if filepath.Dir(staged) != s.dir || destination != file {
			t.Fatal("replacement was staged outside the destination directory")
		}
		b, err := os.ReadFile(staged)
		if err != nil || !bytes.Equal(b, wanted) {
			t.Fatalf("replacement bytes were incomplete at publication: %v", err)
		}
		b, err = os.ReadFile(destination)
		if err != nil || !bytes.Equal(b, before) {
			t.Fatalf("previous snapshot changed before publication: %v", err)
		}
		return injected
	})
	if !called || !errors.Is(err, injected) {
		t.Fatalf("rename failure was not surfaced: %v", err)
	}
	assertWorkspaceUnchanged(t, file, before)
}

func workspaceFixtureAtSize(t *testing.T, size int, pending bool) Database {
	t.Helper()
	d := Empty()
	changed(&d, 1, "history", "", "", "x")
	changed(&d, 2, "history", "", "", "")
	if pending {
		d.Messages["pending"] = Message{ID: "pending", Delivery: "pending"}
	}
	d.Changes[0].Detail = strings.Repeat("x", size-len(marshalWorkspaceFixture(t, d))+1)
	return d
}

func marshalWorkspaceFixture(t *testing.T, d Database) []byte {
	t.Helper()
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func seedWorkspaceSnapshot(t *testing.T, s *Store, b []byte) {
	t.Helper()
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.dir, snapshotFile), b, 0600); err != nil {
		t.Fatal(err)
	}
}

func assertWorkspaceUnchanged(t *testing.T, file string, before []byte) {
	t.Helper()
	after, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatalf("failed publication changed the saved bytes: %v", err)
	}
	if temps, err := filepath.Glob(filepath.Join(filepath.Dir(file), ".records-*")); err != nil || len(temps) != 0 {
		t.Fatalf("failed publication left temporary files: %v (%v)", temps, err)
	}
}
