package hq

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSyntheticTarGz(t *testing.T, dst string, entries []struct {
	name string
	body string
}) {
	t.Helper()
	f, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		hdr := &tar.Header{
			Name:     e.name,
			Mode:     0o600,
			Size:     int64(len(e.body)),
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestW2H002_VerifyMemoryArchiveMatchesReadValidationStreaming(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	hqRoot := MemoryRoot()
	if err := os.MkdirAll(filepath.Join(hqRoot, "notes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hqRoot, "AGENTS.md"), []byte("# HQ\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hqRoot, "notes", "board.md"), []byte(strings.Repeat("line\n", 1024)), 0o600); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "export.tar.gz")
	if n, err := ExportMemory(out); err != nil || n <= 0 {
		t.Fatalf("ExportMemory failed: n=%d err=%v", n, err)
	}
	// Streaming verification must accept valid archives while retaining zero regular payloads.
	a, err := readMemoryArchiveMode(out, "", false)
	if err != nil {
		t.Fatalf("verifyMemoryArchive valid export: %v", err)
	}
	if len(a.files) != 0 {
		t.Fatalf("expected streaming verify to retain 0 payloads in memory, got %d", len(a.files))
	}
	if err := verifyMemoryArchive(out, ""); err != nil {
		t.Fatalf("verifyMemoryArchive: %v", err)
	}

	// Malformed archives must be rejected by streaming verification identically to full read.
	cases := []struct {
		name    string
		entries []struct{ name, body string }
		wantErr string
	}{
		{
			name:    "unrecognized",
			entries: []struct{ name, body string }{{"random.txt", "hello"}},
			wantErr: "carries no HQ records",
		},
		{
			name:    "unsafe-traversal",
			entries: []struct{ name, body string }{{"../escape.txt", "bad"}, {"AGENTS.md", "ok"}},
			wantErr: "unsafe path",
		},
		{
			name:    "duplicate-path",
			entries: []struct{ name, body string }{{"AGENTS.md", "a"}, {"AGENTS.md", "b"}},
			wantErr: "duplicate archive path",
		},
		{
			name:    "file-and-dir-collision",
			entries: []struct{ name, body string }{{"notes", "file"}, {"notes/board.md", "inside"}},
			wantErr: "both a file and a directory",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), tc.name+".tar.gz")
			writeSyntheticTarGz(t, p, tc.entries)
			err := verifyMemoryArchive(p, "")
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("verifyMemoryArchive(%s) err=%v, want substring %q", tc.name, err, tc.wantErr)
			}
		})
	}

	// Truncated gzip stream must also fail verification (footer check).
	trunc := filepath.Join(t.TempDir(), "truncated.tar.gz")
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(trunc, raw[:len(raw)-6], 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyMemoryArchive(trunc, ""); err == nil {
		t.Fatalf("expected truncated gzip archive to fail verifyMemoryArchive")
	}
}
