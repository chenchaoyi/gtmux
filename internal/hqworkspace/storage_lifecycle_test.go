package hqworkspace

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStorageRetry(t *testing.T) {
	s := New(t.TempDir())
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		t.Fatal(err)
	}
	d := Empty()
	now := time.Now().Unix()
	then := now - 90*86400
	d.Revision = 99
	for _, id := range []string{"first", "second"} {
		d.Reconciliations[id] = Reconciliation{Observation: Observation{ID: id, OccurredAt: then}, State: "assessed", ReceivedAt: then}
	}
	if err := s.write(d, os.Rename); err != nil {
		t.Fatal(err)
	}
	// Simulate a crash between manifest publication and the hot rename.
	root := filepath.Join(s.dir, ArchivesDirName)
	plan := planCompaction(d, now, DefaultCompactionPolicy())
	if _, err := markArchiveWrite(filepath.Join(s.dir, ".compact-pending")); err != nil {
		t.Fatal(err)
	}
	names, err := writeArchiveShards(root, plan, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = updateArchiveManifest(root, now, d.Revision, plan, names, false); err != nil {
		t.Fatal(err)
	}
	r := d.Reconciliations["second"]
	r.Observation.Body = "different revision"
	d.Reconciliations["second"] = r
	d.Revision++
	if err = s.write(d, os.Rename); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Compact(now, DefaultCompactionPolicy()); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, ArchiveManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	var m ArchiveManifest
	if err = json.Unmarshal(raw, &m); err != nil || m.Totals.Reconciliations != 3 {
		t.Fatal(m, err)
	}
	raw, err = os.ReadFile(filepath.Join(root, names[0]))
	if err != nil || bytes.Count(raw, []byte{'\n'}) != 3 || !bytes.Contains(raw, []byte("different revision")) {
		t.Fatal(string(raw), err)
	}
}

func TestStoragePack(t *testing.T) {
	s := New(t.TempDir())
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		t.Fatal(err)
	}
	d := Empty()
	for _, id := range []string{"done", "open", "unknown", "pending"} {
		m := Matter{ID: id, State: "completed", UpdatedAt: 1}
		if id == "open" {
			m.State = "open"
		}
		msg := Message{ID: id, Body: "historical", MatterID: id, At: 1}
		if id == "unknown" {
			msg.Delivery = "uncertain"
		}
		if id == "pending" {
			msg.Delivery = "pending"
		}
		d.Matters[id], d.Messages[id] = m, msg
	}
	if err := s.write(d, os.Rename); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.dir, snapshotFile)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	future := append([]byte(`{"future":true,`), original[1:]...)
	if err = os.WriteFile(path, future, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Maintain("compact", time.Now(), true); err == nil {
		t.Fatal("discarded unknown field")
	}
	if err = os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Maintain("compact", time.Now(), true); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(s.dir, snapshotFile))
	if err != nil {
		t.Fatal(err)
	}
	var disk diskRecord
	if err = json.Unmarshal(b, &disk); err != nil || disk.Schema != packedSchema || len(disk.Messages) != 3 || disk.Messages["done"].ID != "" {
		t.Fatal(disk.Schema, err)
	}
	if err = ValidateRestoreRecords(b); err != nil {
		t.Fatal(err)
	}
	disk.History[0] ^= 1
	bad, _ := json.Marshal(disk)
	if ValidateRestoreRecords(bad) == nil {
		t.Fatal("accepted corrupt block")
	}
	if err = s.MarkRestored(10); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Maintain("expand", time.Now(), false); err != nil {
		t.Fatal(err)
	}
	after, err := s.Read()
	if err != nil || after.packed || after.Messages["pending"].Delivery != "uncertain" || after.Messages["done"].Body != "historical" || len(after.Matters) != 4 {
		t.Fatal(after, err)
	}
}
