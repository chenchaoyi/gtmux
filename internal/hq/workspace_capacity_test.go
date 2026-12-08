package hq

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
)

func TestLargeWorkspaceArchiveRoundTrip(t *testing.T) {
	root := seedMemory(t)
	d := hqworkspace.Empty()
	detail := strings.Repeat("x", 1024)
	for i := range 32 << 10 {
		d.Revision = uint64(i + 1)
		d.Changes = append(d.Changes, hqworkspace.Change{Seq: d.Revision, At: int64(i), Kind: "history", Detail: detail})
	}
	d.Messages["pending"] = hqworkspace.Message{ID: "pending", Delivery: "pending"}
	raw, err := json.Marshal(d)
	if err != nil || len(raw) <= 32<<20 {
		t.Fatalf("failed to make a snapshot over 32 MiB: %v", err)
	}
	putRecord(t, root, hqworkspace.SnapshotArchivePath, raw)
	full := filepath.Join(t.TempDir(), "full.tar.gz")
	if _, err := ExportMemory(full); err != nil {
		t.Fatalf("full export: %v", err)
	}
	var stream bytes.Buffer
	if _, err := WriteMemoryArchive(&stream); err != nil {
		t.Fatalf("stream export: %v", err)
	}
	streamed := filepath.Join(t.TempDir(), "stream.tar.gz")
	if err := os.WriteFile(streamed, stream.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	archive, err := readMemoryArchive(streamed, "")
	if err != nil || !bytes.Equal(archive.files[hqworkspace.SnapshotArchivePath].data, raw) {
		t.Fatalf("streamed workspace failed to validate: %v", err)
	}
	preview, err := previewMigration(archive, false)
	if err != nil || !preview.HasLocal {
		t.Fatalf("selective migration preview: %v", err)
	}
	stage, err := stageMigration(archive, migrationOptions{Local: true, AllowPlain: true})
	if err != nil || len(stage.Files) != 1 || stage.Files["LOCAL.md"] == "" {
		t.Fatalf("migration did not stage only the selected requirements: %v", err)
	}
	point, wrote, err := Snapshot(snapshotTime())
	if err != nil || !wrote {
		t.Fatalf("automatic backup wrote=%v: %v", wrote, err)
	}

	for _, name := range []string{full, point} {
		// Reinstate the pre-restore fixture so both restore paths must preserve it.
		putRecord(t, root, hqworkspace.SnapshotArchivePath, raw)
		moved, err := ImportMemory(name)
		if err != nil || moved == "" {
			t.Fatalf("restore %s: %v", filepath.Base(name), err)
		}
		if b, err := os.ReadFile(filepath.Join(moved, hqworkspace.SnapshotArchivePath)); err != nil || !bytes.Equal(b, raw) {
			t.Fatalf("displaced workspace changed: %v", err)
		}
		if b, err := os.ReadFile(filepath.Join(root, "notes/board.md")); err != nil || !bytes.Contains(b, []byte("%7 | a")) {
			t.Fatalf("ordinary note did not survive restore: %v", err)
		}
		s := hqworkspace.New(root)
		got, err := s.Read()
		if err != nil {
			t.Fatal(err)
		}
		if got.Schema != 3 || got.Revision != d.Revision+1 || len(got.Changes) != len(d.Changes)+1 ||
			!reflect.DeepEqual(got.Changes[:len(d.Changes)], d.Changes) {
			t.Fatal("restore lost or reordered workspace history")
		}
		if m := got.Messages["pending"]; m.Delivery != "uncertain" || m.Reason != "restored-backup" ||
			got.Changes[len(d.Changes)].Kind != "delivery-uncertain" {
			t.Fatal("restore did not neutralize and audit pending delivery")
		}
		if _, err := s.Create("after-restore", "Write after restore", 100); err != nil {
			t.Fatalf("write after restoring a large schema 3 snapshot: %v", err)
		}
	}
}

func TestArchiveWorkspaceCapacityExceptionIsExact(t *testing.T) {
	for _, tc := range []struct {
		name  string
		limit int64
	}{
		{name: "notes/ordinary.json", limit: 32 << 20},
		{name: "workspace/other.json", limit: 32 << 20},
		{name: hqworkspace.SnapshotArchivePath, limit: 64 << 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := seedMemory(t)
			point, wrote, err := Snapshot(snapshotTime())
			if err != nil || !wrote {
				t.Fatalf("seed prior point: %v", err)
			}
			before, err := os.ReadFile(point)
			if err != nil {
				t.Fatal(err)
			}
			putRecord(t, root, tc.name, nil)
			path := filepath.Join(root, tc.name)
			if err := os.Truncate(path, tc.limit+1); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(t.TempDir(), "previous.tar.gz")
			if err := os.WriteFile(target, before, 0600); err != nil {
				t.Fatal(err)
			}
			want := fmt.Sprintf("HQ file exceeds restore limit (%d MiB): %s", tc.limit>>20, tc.name)
			if _, err := ExportMemory(target); err == nil || err.Error() != want {
				t.Fatalf("oversized export returned %v", err)
			}
			if _, wrote, err := Snapshot(snapshotTime().Add(time.Hour)); wrote || err == nil || err.Error() != want {
				t.Fatalf("oversized backup wrote=%v: %v", wrote, err)
			}
			if got := ReadSnapshotOverview(); got.LastError != want || got.ManagedPoints != 1 {
				t.Fatal("backup status did not report the applicable limit and retained point")
			}
			for _, preserved := range []string{point, target} {
				if b, err := os.ReadFile(preserved); err != nil || !bytes.Equal(b, before) {
					t.Fatalf("invalid source replaced %s: %v", filepath.Base(preserved), err)
				}
			}

			// Only a header is needed to show that the importer rejects the size
			// before reading or allocating the declared payload.
			input := filepath.Join(t.TempDir(), "oversized.tar.gz")
			var compressed bytes.Buffer
			gz := gzip.NewWriter(&compressed)
			tw := tar.NewWriter(gz)
			if err := tw.WriteHeader(&tar.Header{Name: tc.name, Mode: 0600, Size: tc.limit + 1}); err != nil {
				t.Fatal(err)
			}
			if err := gz.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(input, compressed.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			want = fmt.Sprintf("archive file exceeds %d MiB: %s", tc.limit>>20, tc.name)
			if moved, err := ImportMemory(input); moved != "" || err == nil || err.Error() != want {
				t.Fatalf("oversized import moved=%q: %v", moved, err)
			}
			if b, err := os.ReadFile(filepath.Join(root, "LOCAL.md")); err != nil || string(b) != "the operator's own charter" {
				t.Fatalf("failed import changed the current home: %v", err)
			}
		})
	}
}

// TestAutomaticBackupExcludesWorkspaceRuntimeAndArchives verifies WSP-004:
// automatic HQ backups retain workspace/records.json while excluding ephemeral
// workspace/runtime/ cursors and cold workspace/archives/ JSONL shards.
func TestAutomaticBackupExcludesWorkspaceRuntimeAndArchives(t *testing.T) {
	root := seedMemory(t)
	d := hqworkspace.Empty()
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	putRecord(t, root, hqworkspace.SnapshotArchivePath, raw)
	putRecord(t, root, "workspace/"+hqworkspace.RuntimeDirName+"/scan-cursor.json", []byte(`{"goal_scan_after":"m1","updated_at":100}`))
	putRecord(t, root, "workspace/"+hqworkspace.ArchivesDirName+"/"+hqworkspace.ArchiveManifestFile, []byte(`{"schema":1}`))
	putRecord(t, root, "workspace/"+hqworkspace.ArchivesDirName+"/changes/2026-11.jsonl", []byte(`{"seq":1,"at":100,"kind":"seed"}`+"\n"))

	point, wrote, err := Snapshot(snapshotTime())
	if err != nil || !wrote {
		t.Fatalf("Snapshot failed: wrote=%v err=%v", wrote, err)
	}
	archive, err := readMemoryArchive(point, "")
	if err != nil {
		t.Fatalf("read automatic snapshot: %v", err)
	}
	if _, ok := archive.files[hqworkspace.SnapshotArchivePath]; !ok {
		t.Fatal("automatic backup omitted workspace/records.json")
	}
	for name := range archive.files {
		if name == "workspace/"+hqworkspace.RuntimeDirName+"/scan-cursor.json" ||
			name == "workspace/"+hqworkspace.ArchivesDirName+"/"+hqworkspace.ArchiveManifestFile ||
			name == "workspace/"+hqworkspace.ArchivesDirName+"/changes/2026-11.jsonl" {
			t.Fatalf("automatic backup unexpectedly included %s", name)
		}
	}
}
