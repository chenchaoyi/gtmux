package relay

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/coldstore"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// DefaultArchiveMaxAge keeps active records and the recent 30 days in the hot
// relay directory before moving eligible terminal/orphaned records to cold JSONL.
const DefaultArchiveMaxAge = 30 * 24 * time.Hour

const maxArchiveLineBytes = 4 * 1024 * 1024

// processAliveFn checks whether a local PID still exists. Overridden in tests.
var processAliveFn = processAlive

func archiveDir() string { return filepath.Join(dir(), "archive") }

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func sourceProcessAlive(r Request) bool {
	if r.SourcePID > 0 && processAliveFn(r.SourcePID) {
		return true
	}
	if panePID, err := strconv.Atoi(strings.TrimSpace(r.PanePID)); err == nil && panePID > 0 && panePID != r.SourcePID {
		if processAliveFn(panePID) {
			return true
		}
	}
	return false
}

func requestActivityTime(r Request, modTime, now time.Time) time.Time {
	var latest int64
	for _, ts := range []int64{r.CreatedAt, r.ClaimedAt, r.ReplyAt, r.FetchedAt} {
		if ts > latest {
			latest = ts
		}
	}
	if r.Notice != nil && r.Notice.At > latest {
		latest = r.Notice.At
	}
	if latest > 0 {
		act := time.Unix(latest, 0)
		// Respect a newer mtime (e.g. close time on closed records where Request
		// carries no separate closed_at field), unless wall-clock mtime is ahead
		// of an injected historical test clock.
		if !modTime.IsZero() && modTime.After(act) && !modTime.After(now) {
			return modTime
		}
		return act
	}
	return modTime
}

func archiveEligible(r Request, modTime, now time.Time, maxAge time.Duration) bool {
	if maxAge <= 0 {
		return false
	}
	act := requestActivityTime(r, modTime, now)
	if act.IsZero() || now.Sub(act) <= maxAge {
		return false
	}
	switch r.State {
	case "closed":
		return true
	case "replied":
		return r.FetchedAt > 0 || r.Delivered
	case "pending":
		// Never archive user-directed requests or pending asks; only archive
		// non-user pending reports whose source process is no longer alive.
		if r.Kind != "report" || r.For == "user" {
			return false
		}
		return !sourceProcessAlive(r)
	default:
		return false
	}
}

func archiveMonth(r Request, fallback time.Time) string {
	t := fallback
	if r.CreatedAt > 0 {
		t = time.Unix(r.CreatedAt, 0)
	}
	return t.UTC().Format("2006-01")
}

// ArchiveStale moves eligible stale records from the hot relay directory into
// lossless monthly cold archive files (<relayDir>/archive/YYYY-MM.jsonl) under
// the relay transaction lock. Hot files are removed only after the archive
// append has been synced to disk.
func ArchiveStale(now time.Time, maxAge time.Duration) (archived int, err error) {
	if maxAge <= 0 {
		return 0, nil
	}
	if _, statErr := os.Stat(dir()); errors.Is(statErr, os.ErrNotExist) {
		return 0, nil
	}
	type candidate struct {
		req      Request
		filePath string
		month    string
	}
	err = transaction(func() error {
		entries, readErr := os.ReadDir(dir())
		if readErr != nil {
			if errors.Is(readErr, os.ErrNotExist) {
				return nil
			}
			return readErr
		}
		byMonth := make(map[string][]candidate)
		for _, entry := range entries {
			if entry.IsDir() || !entry.Type().IsRegular() {
				continue
			}
			name := entry.Name()
			if !strings.HasSuffix(name, ".json") {
				continue
			}
			id := strings.TrimSuffix(name, ".json")
			if !validID(id) {
				continue
			}
			fi, infoErr := entry.Info()
			if infoErr != nil {
				continue
			}
			r, decErr := read(id)
			if decErr != nil {
				continue // Preserve unreadable or corrupt records untouched.
			}
			if r.ID == "" {
				r.ID = id
			}
			if !archiveEligible(r, fi.ModTime(), now, maxAge) {
				continue
			}
			month := archiveMonth(r, fi.ModTime())
			byMonth[month] = append(byMonth[month], candidate{
				req:      r,
				filePath: path(id),
				month:    month,
			})
		}
		if len(byMonth) == 0 {
			return nil
		}
		archDir := archiveDir()
		if mkErr := state.MkdirAll(archDir, 0o700); mkErr != nil {
			return mkErr
		}
		months := make([]string, 0, len(byMonth))
		for m := range byMonth {
			months = append(months, m)
		}
		sort.Strings(months)

		for _, month := range months {
			items := byMonth[month]
			sort.Slice(items, func(i, j int) bool {
				if items[i].req.CreatedAt == items[j].req.CreatedAt {
					return items[i].req.ID < items[j].req.ID
				}
				return items[i].req.CreatedAt < items[j].req.CreatedAt
			})
			archPath := filepath.Join(archDir, month+".jsonl")
			existing, idErr := existingArchiveIDs(archPath)
			if idErr != nil {
				return idErr
			}
			var buf bytes.Buffer
			for _, item := range items {
				if existing[item.req.ID] {
					continue
				}
				line, mErr := json.Marshal(item.req)
				if mErr != nil {
					return mErr
				}
				buf.Write(line)
				buf.WriteByte('\n')
				existing[item.req.ID] = true
			}
			if buf.Len() > 0 {
				if appErr := appendArchiveSynced(archPath, buf.Bytes()); appErr != nil {
					return appErr
				}
				_ = syncDir(archDir)
			}
			for _, item := range items {
				if rmErr := os.Remove(item.filePath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
					return rmErr
				}
				archived++
			}
		}
		_ = syncDir(dir())
		return nil
	})
	return archived, err
}

func appendArchiveSynced(archPath string, data []byte) error {
	f, err := state.OpenFile(archPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func syncDir(p string) error {
	d, err := os.Open(p)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func existingArchiveIDs(archPath string) (map[string]bool, error) {
	ids := map[string]bool{}
	for _, path := range []string{archPath + ".gz", archPath} {
		rows, err := archiveFileIDs(path)
		if err != nil {
			return nil, err
		}
		for id := range rows {
			ids[id] = true
		}
	}
	return ids, nil
}

func archiveFileIDs(archPath string) (map[string]bool, error) {
	ids := make(map[string]bool)
	f, err := state.OpenPrivateRead(archPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ids, nil
		}
		return nil, err
	}
	defer f.Close()
	reader, err := archiveReader(f)
	if err != nil {
		return nil, err
	}
	scanner := newArchiveScanner(reader)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var header struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(line, &header) == nil && header.ID != "" {
			ids[header.ID] = true
		}
	}
	return ids, scanner.Err()
}

func newArchiveScanner(r io.Reader) *bufio.Scanner {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 0, 64*1024), maxArchiveLineBytes)
	return s
}

func sortedArchiveNames(entries []os.DirEntry, newestFirst bool) []string {
	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.TrimSuffix(e.Name(), ".gz"), ".jsonl") {
			continue
		}
		if e.Type()&os.ModeSymlink != 0 {
			continue
		}
		names = append(names, e.Name())
	}
	// Process a sealed base before its later uncompressed tail.
	sort.Slice(names, func(i, j int) bool {
		a, b := strings.TrimSuffix(names[i], ".gz"), strings.TrimSuffix(names[j], ".gz")
		if a == b {
			return len(names[i]) > len(names[j])
		}
		return a < b
	})
	if newestFirst {
		for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
			names[i], names[j] = names[j], names[i]
		}
	}
	return names
}

func scanArchiveForID(r io.Reader, id string) (Request, bool, error) {
	needle := []byte(`"` + id + `"`)
	scanner := newArchiveScanner(r)
	var matched Request
	var found bool
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 || !bytes.Contains(line, needle) {
			continue
		}
		var req Request
		if json.Unmarshal(line, &req) == nil && req.ID == id {
			matched = req
			found = true
		}
	}
	if err := scanner.Err(); err != nil {
		return Request{}, false, err
	}
	return matched, found, nil
}

func readArchived(id string) (Request, error) {
	archDir := archiveDir()
	entries, err := os.ReadDir(archDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Request{}, ErrMissing
		}
		return Request{}, err
	}
	for _, name := range sortedArchiveNames(entries, true) {
		f, openErr := os.Open(filepath.Join(archDir, name))
		if openErr != nil {
			if errors.Is(openErr, os.ErrNotExist) {
				continue
			}
			return Request{}, openErr
		}
		reader, decodeErr := archiveReader(f)
		if decodeErr != nil {
			f.Close()
			return Request{}, decodeErr
		}
		req, found, scanErr := scanArchiveForID(reader, id)
		_ = f.Close()
		if scanErr != nil {
			return Request{}, scanErr
		}
		if found {
			return req, nil
		}
	}
	return Request{}, ErrMissing
}

func readArchivedFromRoot(root *os.Root, id string) (Request, error) {
	archDir, err := root.Open("archive")
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Request{}, ErrMissing
		}
		return Request{}, err
	}
	entries, readErr := archDir.ReadDir(-1)
	_ = archDir.Close()
	if readErr != nil {
		return Request{}, readErr
	}
	for _, name := range sortedArchiveNames(entries, true) {
		f, openErr := root.Open("archive/" + name)
		if openErr != nil {
			if errors.Is(openErr, os.ErrNotExist) {
				continue
			}
			return Request{}, openErr
		}
		reader, decodeErr := archiveReader(f)
		if decodeErr != nil {
			f.Close()
			return Request{}, decodeErr
		}
		req, found, scanErr := scanArchiveForID(reader, id)
		_ = f.Close()
		if scanErr != nil {
			return Request{}, scanErr
		}
		if found {
			return req, nil
		}
	}
	return Request{}, ErrMissing
}

// ListArchived reads all cold-archived relay records across monthly JSONL files,
// deduplicating by ID (keeping the latest occurrence) and returning them sorted
// by CreatedAt ascending, then ID.
func ListArchived() []Request {
	archDir := archiveDir()
	entries, err := os.ReadDir(archDir)
	if err != nil {
		return nil
	}
	byID := make(map[string]Request)
	for _, name := range sortedArchiveNames(entries, false) {
		f, openErr := os.Open(filepath.Join(archDir, name))
		if openErr != nil {
			continue
		}
		reader, err := archiveReader(f)
		if err != nil {
			f.Close()
			continue
		}
		scanner := newArchiveScanner(reader)
		for scanner.Scan() {
			line := bytes.TrimSpace(scanner.Bytes())
			if len(line) == 0 {
				continue
			}
			var r Request
			if json.Unmarshal(line, &r) == nil && r.ID != "" {
				byID[r.ID] = r
			}
		}
		_ = f.Close()
	}
	out := make([]Request, 0, len(byID))
	for _, r := range byID {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt == out[j].CreatedAt {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt < out[j].CreatedAt
	})
	return out
}

// Consume gzip through EOF before returning any request, including on lookup.
func archiveReader(f *os.File) (io.Reader, error) {
	if !strings.HasSuffix(f.Name(), ".gz") {
		return f, nil
	}
	b, err := coldstore.Decode(f, true)
	if err != nil {
		return nil, err
	}
	if err = coldstore.Validate(b); err != nil {
		return nil, err
	}
	return bytes.NewReader(b), nil
}

// MaintainArchives uses the same lock as ArchiveStale when converting files.
func MaintainArchives(mode string, now time.Time) (coldstore.Report, error) {
	var r coldstore.Report
	if err := state.CheckPrivateDirectory(dir()); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return r, nil
		}
		return r, err
	}
	if mode == "verify" {
		return coldstore.Run(archiveDir(), mode, now)
	}
	err := transaction(func() error { var e error; r, e = coldstore.Run(archiveDir(), mode, now); return e })
	return r, err
}
