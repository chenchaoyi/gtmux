package hqworkspace

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/coldstore"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// The packed disk format is opt-in. Older binaries reject it instead of
// silently rewriting a partial database. WireSchema and the public view stay unchanged.
const packedSchema = 4

type historyBlock struct {
	Matters  map[string]Matter  `json:"matters"`
	Messages map[string]Message `json:"messages"`
}

type diskRecord struct {
	Database
	History []byte `json:"completed_history_gzip,omitempty"`
}

func splitHistory(d Database, cutoff int64) (Database, historyBlock) {
	cold := historyBlock{map[string]Matter{}, map[string]Message{}}
	hot := d
	hot.Matters = map[string]Matter{}
	hot.Messages = map[string]Message{}
	for id, m := range d.Matters {
		if (m.State == "closed" || m.State == "completed") && m.UpdatedAt > 0 && m.UpdatedAt < cutoff && m.ID == id {
			cold.Matters[id] = m
		} else {
			hot.Matters[id] = m
		}
	}
	for id, msg := range d.Messages {
		if m, ok := cold.Matters[msg.MatterID]; ok && (msg.ID != id || msg.At <= 0 || msg.At >= cutoff || (msg.Delivery != "" && msg.Delivery != "delivered" && msg.Delivery != "cancelled")) {
			hot.Matters[m.ID] = m
			delete(cold.Matters, m.ID)
		}
	}
	for id, msg := range d.Messages {
		if _, ok := cold.Matters[msg.MatterID]; ok {
			cold.Messages[id] = msg
		} else {
			hot.Messages[id] = msg
		}
	}
	return hot, cold
}

func encodeRecords(d Database) ([]byte, error) {
	if !d.packed {
		return json.Marshal(d)
	}
	hot, cold := splitHistory(d, time.Now().Add(-30*24*time.Hour).Unix())
	data, err := json.Marshal(cold)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxSnapshotBytes {
		return nil, errSnapshotTooLarge
	}
	var buf bytes.Buffer
	w, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if _, err = w.Write(data); err != nil {
		return nil, err
	}
	if err = w.Close(); err != nil {
		return nil, err
	}
	hot.Schema = packedSchema
	return json.Marshal(diskRecord{hot, buf.Bytes()})
}

func unpackHistory(d *Database, b []byte) error {
	invalid := errors.New("invalid completed workspace history")
	if d.Schema != packedSchema {
		if len(b) > 0 {
			return invalid
		}
		return nil
	}
	if d.Messages == nil || d.Matters == nil {
		return invalid
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return invalid
	}
	defer z.Close()
	data, err := io.ReadAll(io.LimitReader(z, MaxSnapshotBytes+1))
	if err != nil || len(data) > MaxSnapshotBytes {
		return invalid
	}
	var c historyBlock
	if strictHistory(data, &c) != nil || c.Matters == nil || c.Messages == nil {
		return invalid
	}
	for id, m := range c.Matters {
		if _, ok := d.Matters[id]; ok || id == "" || id != m.ID || (m.State != "completed" && m.State != "closed") {
			return invalid
		}
		d.Matters[id] = m
	}
	for id, m := range c.Messages {
		if _, ok := d.Messages[id]; ok || id == "" || id != m.ID {
			return invalid
		}
		if _, ok := c.Matters[m.MatterID]; !ok {
			return invalid
		}
		d.Messages[id] = m
	}
	d.Schema = Schema
	d.packed = true
	return nil
}

func strictHistory(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errors.New("trailing workspace data")
	}
	return nil
}

// Maintain serializes conversions with Compact and transactions. Verification
// uses no writer lease so it can run on read-only snapshots.
func (s *Store) Maintain(mode string, now time.Time, pack bool) (coldstore.Report, error) {
	var report coldstore.Report
	if err := state.CheckPrivateDirectory(s.dir); errors.Is(err, os.ErrNotExist) {
		return report, nil
	} else if err != nil {
		return report, err
	}
	if mode != "verify" {
		f, err := state.OpenFile(filepath.Join(s.dir, ".lock"), os.O_RDWR|os.O_CREATE, 0600)
		if err != nil {
			return report, err
		}
		defer f.Close()
		if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return report, err
		}
	}
	path := filepath.Join(s.dir, snapshotFile)
	exists := true
	if fi, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		exists = false
	} else if err != nil {
		return report, err
	} else if !fi.Mode().IsRegular() {
		return report, errors.New("unsafe workspace snapshot")
	}
	d, err := s.Read()
	if err != nil {
		return report, err
	}
	convert := exists && (mode == "expand" && d.packed || mode == "compact" && pack && !d.packed)
	if convert {
		f, e := state.OpenPrivateRead(path)
		if e != nil {
			return report, e
		}
		raw, e := io.ReadAll(io.LimitReader(f, MaxSnapshotBytes+1))
		f.Close()
		var original diskRecord
		if e != nil || len(raw) > MaxSnapshotBytes || strictHistory(raw, &original) != nil || (original.Schema != Schema && original.Schema != packedSchema) {
			return report, errors.New("cannot safely convert workspace snapshot")
		}
	}
	root := filepath.Join(s.dir, ArchivesDirName)
	if err = state.CheckPrivateDirectory(root); err == nil {
		for _, group := range []string{"changes", "assessments", "reconciliations"} {
			r, e := coldstore.Run(filepath.Join(root, group), mode, now)
			report.Add(r)
			if e != nil {
				return report, e
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return report, err
	}
	if convert {
		d.packed = mode == "compact"
		before, _ := s.SnapshotBytes()
		if err = s.write(d, os.Rename); err != nil {
			return report, err
		}
		after, _ := s.SnapshotBytes()
		report.Saved += before - after
	}
	return report, nil
}
