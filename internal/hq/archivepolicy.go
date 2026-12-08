package hq

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
)

// Generated observation exports include a relays phase suffix. Conclusions and
// ordinary structured notes do not share this naming contract; an include
// override still protects an explicitly retained export.
var generatedRelayObservation = regexp.MustCompile(`^[a-z][a-z0-9-]*-relays-(before|after|final(-check)?|verified|closed|closeout|closure|current|follow|first|second|latest|next|[0-9]+)\.json$`)

type archiveEntry struct {
	path, name string
	info       os.FileInfo
}

func archiveEntryLimit(name string) int64 {
	if name == hqworkspace.SnapshotArchivePath {
		return hqworkspace.MaxSnapshotBytes
	}
	return archiveFileMaxBytes
}

// Automatic recovery protects instructions, knowledge, workspace and notes. Raw
// report payloads, archives, and media attachments have an explicit process scope;
// unknown notes outside that scope remain protected. Include overrides preserve unique files.
func automaticFile(name string, include []string) bool {
	if explicitlyIncluded(name, include) {
		return true
	}
	base := filepath.Base(name)
	ext := strings.ToLower(filepath.Ext(name))
	if base == ".DS_Store" {
		return false
	}
	if !strings.HasPrefix(name, "notes/") {
		// Runtime polling cursors and cold monthly workspace archives live outside
		// automatic 15-minute core backups so snapshots stay small and recoverable.
		if strings.HasPrefix(name, "workspace/"+hqworkspace.RuntimeDirName+"/") ||
			strings.HasPrefix(name, "workspace/"+hqworkspace.ArchivesDirName+"/") {
			return false
		}
		// Outside notes/, protect managed HQ roots (root instructions, knowledge/,
		// workspace/, runbooks/) while skipping stray binary/archive/media clutter
		// dropped into the HQ directory.
		switch ext {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".mp4", ".mov", ".pdf", ".zip", ".gz", ".tgz", ".tar", ".bundle", ".ipa", ".log":
			return false
		}
		return true
	}
	if ext == ".md" || ext == ".txt" {
		return true
	}
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".mp4", ".mov", ".pdf", ".zip", ".gz", ".tgz", ".tar", ".bundle", ".ipa", ".log":
		return false
	}
	if ext == ".json" && (base == "relays.json" || strings.HasSuffix(base, "-relays.json") || strings.HasPrefix(base, "relays-") || generatedRelayObservation.MatchString(base)) {
		return false
	}
	if strings.HasPrefix(name, "notes/reports/") {
		switch strings.ToLower(base) {
		case "summary.json", "final.json", "index.json", "owner.json", "retained.json", "retention.json":
			return true
		}
		return false
	}
	return true
}

func selectArchive(root string, core bool, include []string) ([]archiveEntry, error) {
	var entries []archiveEntry
	var total int64
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	err = filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if name == "." || strings.HasPrefix(name, "workspace/.") || fi.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		if fi.IsDir() {
			if core && len(include) == 0 && (name == "workspace/"+hqworkspace.RuntimeDirName || name == "workspace/"+hqworkspace.ArchivesDirName) {
				return filepath.SkipDir
			}
			return nil
		} // restore recreates parents; empty dirs carry no records
		if core && !automaticFile(name, include) {
			return nil
		}
		if core && !explicitlyIncluded(name, include) && legacyRelayObservation(p, name, fi) {
			return nil
		}
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("unsupported HQ file type: %s", name)
		}
		if limit := archiveEntryLimit(name); fi.Size() > limit {
			return fmt.Errorf("HQ file exceeds restore limit (%d MiB): %s", limit>>20, name)
		}
		total += fi.Size() + 1024 // tar headers/padding are additionally bounded while writing
		if total > archiveMaxBytes || len(entries) >= archiveMaxEntries {
			return fmt.Errorf("HQ records exceed restore limits (128 MiB, %d entries); destination unchanged", archiveMaxEntries)
		}
		entries = append(entries, archiveEntry{p, name, fi})
		return nil
	})
	return entries, err
}

type archiveLimitWriter struct {
	dst       io.Writer
	remaining int64
}

func (w *archiveLimitWriter) Write(b []byte) (int, error) {
	if int64(len(b)) > w.remaining {
		return 0, errors.New("HQ archive exceeds the selected packing limit")
	}
	n, e := w.dst.Write(b)
	w.remaining -= int64(n)
	return n, e
}

func writeSelectedArchive(w io.Writer, root string, core bool, include []string) error {
	return writeSelectedArchiveLimit(w, root, core, include, archiveMaxBytes)
}

var errArchiveSourceChanged = errors.New("HQ source changed during export")

// archiveBeforeEntryOpen is a test seam invoked right before each selected
// entry is opened for streaming or digesting.
var archiveBeforeEntryOpen func(name string)

func writeSelectedArchiveLimit(w io.Writer, root string, core bool, include []string, compressedLimit int64) error {
	entries, err := selectArchive(root, core, include)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(&archiveLimitWriter{w, compressedLimit})
	tw := tar.NewWriter(&archiveLimitWriter{gz, archiveMaxBytes})
	var total int64
	for _, e := range entries {
		f, actual, err := openArchiveEntry(e)
		if err != nil {
			return err
		}
		total += actual.Size() + 1024
		if total > archiveMaxBytes {
			_ = f.Close()
			return fmt.Errorf("HQ records exceed restore limits (128 MiB, %d entries); destination unchanged", archiveMaxEntries)
		}
		h, err := tar.FileInfoHeader(actual, "")
		if err != nil {
			_ = f.Close()
			return err
		}
		h.Name = e.name
		if err := tw.WriteHeader(h); err != nil {
			_ = f.Close()
			return err
		}
		if err := copyOpenArchiveEntry(tw, e.name, f, actual); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

func exportOutsideHQ(dst string) error {
	root, err := filepath.EvalSymlinks(MemoryRoot())
	if err != nil {
		return err
	}
	parent, err := filepath.Abs(filepath.Dir(dst))
	if err != nil {
		return err
	}
	if real, e := filepath.EvalSymlinks(parent); e == nil {
		parent = real
	}
	rel, err := filepath.Rel(root, parent)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("export destination must be outside HQ records")
	}
	return nil
}

// openArchiveEntry pins the current regular inode at open time rather than
// relying on the FileInfo captured earlier during directory walk. Atomic-rename
// writers such as hqworkspace therefore produce a complete, consistent snapshot
// while symlink swaps, non-regular replacements, and in-place mutations still fail closed.
func openArchiveEntry(e archiveEntry) (*os.File, os.FileInfo, error) {
	if archiveBeforeEntryOpen != nil {
		archiveBeforeEntryOpen(e.name)
	}
	lfi, err := os.Lstat(e.path)
	if err != nil {
		return nil, nil, err
	}
	if !lfi.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%w: %s", errArchiveSourceChanged, e.name)
	}
	f, err := os.Open(e.path)
	if err != nil {
		return nil, nil, err
	}
	actual, err := f.Stat()
	if err != nil || !actual.Mode().IsRegular() || !os.SameFile(lfi, actual) {
		_ = f.Close()
		return nil, nil, fmt.Errorf("%w: %s", errArchiveSourceChanged, e.name)
	}
	if limit := archiveEntryLimit(e.name); actual.Size() > limit {
		_ = f.Close()
		return nil, nil, fmt.Errorf("HQ file exceeds restore limit (%d MiB): %s", limit>>20, e.name)
	}
	return f, actual, nil
}

func copyOpenArchiveEntry(w io.Writer, name string, f *os.File, info os.FileInfo) error {
	_, err := io.CopyN(w, f, info.Size())
	after, statErr := f.Stat()
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if statErr != nil {
		return statErr
	}
	if closeErr != nil {
		return closeErr
	}
	if after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) || after.Mode() != info.Mode() {
		return fmt.Errorf("%w: %s", errArchiveSourceChanged, name)
	}
	return nil
}

func selectedContentDigest(root string, include []string) (string, error) {
	entries, err := selectArchive(root, true, include)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	var total int64
	for _, e := range entries {
		f, actual, err := openArchiveEntry(e)
		if err != nil {
			return "", err
		}
		total += actual.Size() + 1024
		if total > archiveMaxBytes {
			_ = f.Close()
			return "", fmt.Errorf("HQ records exceed restore limits (128 MiB, %d entries); destination unchanged", archiveMaxEntries)
		}
		writeMemoryDigestHeader(h, e.name, actual.Size(), actual.Mode())
		if err := copyOpenArchiveEntry(h, e.name, f, actual); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
