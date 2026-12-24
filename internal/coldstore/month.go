// Package coldstore handles closed JSONL months. All mutations run under
// the caller's normal writer lock. An uncompressed file can contain late rows.
package coldstore

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

const MaxMonth = 128 << 20

type Report struct {
	Months     int   `json:"months"`
	Rows       int   `json:"rows"`
	Duplicates int   `json:"duplicate_rows"`
	Changed    int   `json:"changed_months"`
	Saved      int64 `json:"bytes_saved"`
}

func (r *Report) Add(v Report) {
	r.Months += v.Months
	r.Rows += v.Rows
	r.Duplicates += v.Duplicates
	r.Changed += v.Changed
	r.Saved += v.Saved
}

// Decode verifies the checksum through EOF before exposing any archive record.
func Decode(r io.Reader, compressed bool) ([]byte, error) {
	if compressed {
		z, err := gzip.NewReader(r)
		if err != nil {
			return nil, err
		}
		defer z.Close()
		r = z
	}
	b, err := io.ReadAll(io.LimitReader(r, MaxMonth+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxMonth {
		return nil, errors.New("archive exceeds inspection budget")
	}
	return b, nil
}

func read(path string, compressed bool) ([]byte, os.FileInfo, error) {
	f, err := state.OpenPrivateRead(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if fi.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, nil, errors.New("shared archive inode")
	}
	b, err := Decode(f, compressed)
	return b, fi, err
}

func Validate(data []byte) error {
	if len(data) > 0 && data[len(data)-1] != '\n' {
		return errors.New("incomplete archive tail")
	}
	for line := range bytes.SplitSeq(data, []byte{'\n'}) {
		line = bytes.TrimSpace(line)
		if len(line) > 0 && (line[0] != '{' || !json.Valid(line)) {
			return errors.New("invalid archive row")
		}
	}
	return nil
}

// Run never examines arbitrary documents or current-month files for conversion.
func Run(dir, mode string, now time.Time) (Report, error) {
	var report Report
	if mode != "verify" && mode != "compact" && mode != "expand" {
		return report, errors.New("unknown archive action")
	}
	if err := state.CheckPrivateDirectory(dir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return report, nil
		}
		return report, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return report, err
	}
	months := map[string]bool{}
	for _, e := range entries {
		base := strings.TrimSuffix(e.Name(), ".gz")
		if !strings.HasSuffix(base, ".jsonl") {
			continue
		}
		month := strings.TrimSuffix(base, ".jsonl")
		if _, err := time.Parse("2006-01", month); err != nil {
			continue
		}
		if !e.Type().IsRegular() {
			return report, errors.New("unsafe archive entry")
		}
		months[month] = true
	}
	var names []string
	for name := range months {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, month := range names {
		path := filepath.Join(dir, month+".jsonl")
		action := mode
		if mode == "compact" && month >= now.UTC().Format("2006-01") {
			action = "verify"
		}
		if err := process(path, action, &report); err != nil {
			return report, fmt.Errorf("%s: %w", month, err)
		}
	}
	return report, nil
}

func process(path, action string, r *Report) error {
	cold, ci, err := read(path+".gz", true)
	if err != nil {
		return err
	}
	plain, pi, err := read(path, false)
	if err != nil {
		return err
	}
	if err = Validate(cold); err != nil {
		return err
	}
	if err = Validate(plain); err != nil {
		return err
	}
	r.Months++
	seen := map[[32]byte]bool{}
	for _, data := range [][]byte{cold, plain} {
		for line := range bytes.SplitSeq(data, []byte{'\n'}) {
			if len(line) == 0 {
				continue
			}
			h := sha256.Sum256(line)
			if seen[h] {
				r.Duplicates++
			}
			if len(seen) >= 1_000_000 {
				return errors.New("archive exceeds row inspection budget")
			}
			seen[h] = true
			r.Rows++
		}
	}
	if action == "verify" || (action == "compact" && pi == nil) || (action == "expand" && ci == nil) {
		return nil
	}
	// A durable receipt distinguishes a retry after publication from a real
	// late arrival with byte-identical content. Never infer overlap from data alone.
	marker := path + ".conversion"
	var data []byte
	if ci != nil && pi != nil {
		prior, _, e := read(marker, false)
		if e != nil {
			return e
		}
		switch {
		case bytes.Equal(prior, conversion("compact", plain, cold)):
			data = cold
		case bytes.Equal(prior, conversion("expand", cold, plain)):
			data = plain
		default:
			if len(plain)+len(cold) > MaxMonth {
				return errors.New("combined month exceeds inspection budget")
			}
			data = append(append(make([]byte, 0, len(plain)+len(cold)), cold...), plain...)
		}
	} else if ci != nil {
		data = cold
	} else {
		data = plain
	}
	src, dst, srcInfo, dstInfo := path, path+".gz", pi, ci
	if action == "expand" {
		src, dst, srcInfo, dstInfo = dst, src, dstInfo, srcInfo
	}
	source := plain
	if action == "expand" {
		source = cold
	}
	_, oldMarker, err := read(marker, false)
	if err != nil {
		return err
	}
	if _, err = publish(marker, conversion(action, source, data), false, oldMarker); err != nil {
		return err
	}
	size, err := publish(dst, data, action == "compact", dstInfo)
	if err != nil {
		return err
	}
	if !unchanged(src, srcInfo) {
		return errors.New("archive changed during conversion")
	}
	if err = os.Remove(src); err != nil {
		return err
	}
	if err = state.SyncPrivateDirectory(filepath.Dir(path)); err != nil {
		return err
	}
	if err = os.Remove(marker); err != nil {
		return err
	}
	r.Changed++
	r.Saved += srcInfo.Size() - size
	if dstInfo != nil {
		r.Saved += dstInfo.Size()
	}
	return nil
}

func unchanged(path string, prev os.FileInfo) bool {
	fi, err := os.Lstat(path)
	if prev == nil {
		return errors.Is(err, os.ErrNotExist)
	}
	return err == nil && os.SameFile(prev, fi) && prev.Size() == fi.Size() && prev.ModTime() == fi.ModTime()
}

func publish(path string, data []byte, compress bool, prev os.FileInfo) (int64, error) {
	dir := filepath.Dir(path)
	f, err := state.CreateTemp(dir, ".seal-*")
	if err != nil {
		return 0, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if compress {
		z, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
		if _, err = z.Write(data); err == nil {
			err = z.Close()
		}
	} else {
		_, err = f.Write(data)
	}
	if err != nil {
		return 0, err
	}
	if err = f.Sync(); err != nil {
		return 0, err
	}
	if err = f.Close(); err != nil {
		return 0, err
	}
	check, info, err := read(f.Name(), compress)
	if err != nil {
		return 0, err
	}
	if info == nil || !bytes.Equal(check, data) || !unchanged(path, prev) {
		return 0, errors.New("archive verification failed")
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return 0, err
	}
	return info.Size(), state.SyncPrivateDirectory(dir)
}

func conversion(action string, src, dst []byte) []byte {
	return []byte(fmt.Sprintf("%s %x %x", action, sha256.Sum256(src), sha256.Sum256(dst)))
}
