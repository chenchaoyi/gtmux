package insights

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dsh"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

// Dir returns the single-ledger insights storage directory.
func Dir() string { return state.StorePath("insights") }

func indexPath(dir string) string { return filepath.Join(dir, "index.json") }
func lockPath(dir string) string  { return filepath.Join(dir, "insights.lock") }

// DefaultRoots returns the native transcript globs across all supported agents.
func DefaultRoots() []Root {
	globs := transcript.LogGlobs()
	agents := make([]string, 0, len(globs))
	for a := range globs {
		agents = append(agents, a)
	}
	sort.Strings(agents)
	var out []Root
	for _, agent := range agents {
		for _, pattern := range globs[agent] {
			out = append(out, Root{Agent: agent, Glob: pattern})
			if agent == "agy" {
				out = append(out, Root{Agent: agent, Glob: filepath.Join(filepath.Dir(pattern), "transcript_full.jsonl")})
			}
			if agent == "codex" {
				out = append(out, Root{Agent: agent, Glob: pattern + ".zst"})
			}
		}
	}
	if home := state.Home(); home != "" {
		// Pure-Go Cursor Agent JSONL transcripts and Gemini CLI session files (no cgo/SQLite).
		out = append(out,
			Root{Agent: "cursor", Glob: filepath.Join(home, ".cursor", "projects", "*", "agent-transcripts", "*", "*.jsonl")},
			Root{Agent: "cursor", Glob: filepath.Join(home, ".cursor", "projects", "*", "agent-transcripts", "*.jsonl")},
			Root{Agent: "gemini", Glob: filepath.Join(home, ".gemini", "tmp", "*", "chats", "session-*.json")},
			Root{Agent: "gemini", Glob: filepath.Join(home, ".gemini", "tmp", "*", "chats", "session-*.jsonl")},
		)
	}
	return out
}

// LoadIndex reads the persisted single-ledger index (or returns an empty one when absent).
func LoadIndex(dir string) (Index, int64, error) {
	if dir == "" {
		dir = Dir()
	}
	p := indexPath(dir)
	fi, err := os.Stat(p)
	if err != nil {
		if os.IsNotExist(err) {
			return Index{Version: indexSchemaVersion, Files: map[string]fileEntry{}}, 0, nil
		}
		return Index{}, 0, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return Index{}, 0, err
	}
	var idx Index
	if err := json.Unmarshal(b, &idx); err != nil {
		return Index{}, 0, err
	}
	if idx.Version > indexSchemaVersion {
		return Index{}, 0, fmt.Errorf("unsupported insights index version %d", idx.Version)
	}
	if idx.Version != indexSchemaVersion {
		return Index{Version: indexSchemaVersion, Files: map[string]fileEntry{}}, 0, nil
	}
	// Old planner errors were synthetic results without a corresponding call.
	// They cannot be attributed after cleanup, so omit them even while the
	// remaining v3 files are waiting for their first reindex.
	for path, f := range idx.Files {
		if f.Extractor == 0 && f.Summary.Agent == "agy" {
			if _, ok := f.Summary.Tools["planner"]; ok {
				delete(f.Summary.Tools, "planner")
				(&sessionAccumulator{s: &f.Summary}).finalizeFriction()
				idx.Files[path] = f
			}
		}
	}
	if idx.Files == nil {
		idx.Files = map[string]fileEntry{}
	}
	return idx, fi.Size(), nil
}

func saveIndex(dir string, idx Index) error {
	if err := state.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	idx.Version = indexSchemaVersion
	b, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	p := indexPath(dir)
	return writeAtomicPrivate(p, b)
}

func writeAtomicPrivate(path string, data []byte) error {
	if state.IsManagedPath(path) {
		return state.WritePrivateFile(path, data)
	}
	f, err := state.CreateTemp(filepath.Dir(path), ".insights-tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	keep := false
	defer func() {
		if !keep {
			_ = os.Remove(tmp)
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	keep = true
	return nil
}

// LastSyncAt returns the epoch seconds of the most recent completed Sync pass (0 if never).
func LastSyncAt(dir string) int64 {
	idx, _, err := LoadIndex(dir)
	if err != nil {
		return 0
	}
	return idx.LastSyncAt
}

func lockInsightsDir(dir string) (func(), error) {
	if err := state.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	lp := lockPath(dir)
	var f *os.File
	var err error
	if state.IsManagedPath(lp) {
		f, err = state.OpenPrivateLock(lp)
	} else {
		f, err = state.OpenFile(lp, os.O_CREATE|os.O_RDWR, 0o600)
	}
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

// Sync incrementally scans all configured agent transcript roots from per-file
// byte watermarks and atomically publishes the updated historical ledger.
func Sync(dir string, opts SyncOptions) (SyncResult, error) {
	if dir == "" {
		dir = Dir()
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	unlock, err := lockInsightsDir(dir)
	if err != nil {
		return SyncResult{}, err
	}
	defer unlock()

	idx, _, err := LoadIndex(dir)
	if err != nil {
		return SyncResult{}, err
	}

	type discovered struct {
		agent string
		path  string
		size  int64
		mtime int64
	}

	roots := opts.Roots
	includeDSH := opts.IncludeDSH
	if roots == nil {
		roots = DefaultRoots()
		includeDSH = true
	}

	seen := map[string]bool{}
	var candidates []discovered
	for _, root := range roots {
		pattern := root.Glob
		if root.Dir != "" {
			pattern = filepath.Join(root.Dir, root.Glob)
		}
		matches, _ := filepath.Glob(pattern)
		for _, p := range matches {
			p = filepath.Clean(p)
			if seen[p] {
				continue
			}
			fi, err := os.Stat(p)
			if err != nil || !fi.Mode().IsRegular() {
				continue
			}
			if root.Agent == "agy" && filepath.Base(p) == "transcript_full.jsonl" {
				// The compact transcript carries the same metrics and bounds tool output.
				compact := filepath.Join(filepath.Dir(p), "transcript.jsonl")
				if info, err := os.Stat(compact); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
					continue
				}
			}
			seen[p] = true
			candidates = append(candidates, discovered{
				agent: root.Agent,
				path:  p,
				size:  fi.Size(),
				mtime: fi.ModTime().UnixNano(),
			})
		}
	}
	if includeDSH {
		if sessions, err := dsh.Sessions.List(); err == nil {
			for _, s := range sessions {
				p := filepath.Clean(s.Path)
				if seen[p] {
					continue
				}
				fi, err := os.Stat(p)
				if err != nil || !fi.Mode().IsRegular() {
					continue
				}
				seen[p] = true
				candidates = append(candidates, discovered{
					agent: "dsh",
					path:  p,
					size:  fi.Size(),
					mtime: fi.ModTime().UnixNano(),
				})
			}
		}
	}

	// Scan newest files first so bounded background ticks surface recent activity immediately.
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].mtime != candidates[j].mtime {
			return candidates[i].mtime > candidates[j].mtime
		}
		return candidates[i].path < candidates[j].path
	})

	var res SyncResult
	res.SyncedAt = now.Unix()
	dirty := false

	// Globs can miss a temporarily inaccessible directory or an omitted root.
	// Only a confirmed missing path can turn a live entry into a tombstone.
	for path, entry := range idx.Files {
		if seen[path] || entry.Summary.SourceDeleted {
			continue
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			continue
		}
		if entry.Summary.PromptCount > 0 {
			entry.Summary.SourceDeleted = true
			entry.Carry = carryState{}
			idx.Files[path] = entry
		} else {
			delete(idx.Files, path)
			res.PrunedFiles++
		}
		dirty = true
	}

	started := time.Now()
	for _, cand := range candidates {
		if opts.Budget > 0 && res.FilesScanned > 0 && time.Since(started) >= opts.Budget {
			res.BudgetHit = true
			break
		}
		existing, ok := idx.Files[cand.path]
		current := ok && existing.Extractor == extractionVersion && !existing.Summary.SourceDeleted && existing.Agent == cand.agent
		if current && existing.Size == cand.size && existing.Mtime == cand.mtime {
			continue
		}
		snapshot := strings.HasSuffix(cand.path, ".json") || strings.HasSuffix(cand.path, ".zst")
		if !current || cand.size <= existing.Size || snapshot {
			existing = fileEntry{
				Extractor: extractionVersion,
				Path:      cand.path,
				Agent:     cand.agent,
				Summary: SessionSummary{
					Agent:      cand.agent,
					SourcePath: cand.path,
				},
			}
		}
		acc := newAccumulator(&existing.Summary, &existing.Carry, opts.MachineHeads)
		nextOffset, bytesRead, err := scanFile(cand.agent, cand.path, existing.Offset, acc)
		if err != nil {
			continue
		}
		if strings.HasSuffix(cand.path, ".zst") {
			nextOffset, bytesRead = cand.size, cand.size
		}
		acc.finalizeFriction()
		existing.Size = cand.size
		existing.Mtime = cand.mtime
		existing.Offset = nextOffset
		idx.Files[cand.path] = existing
		res.FilesScanned++
		res.BytesRead += bytesRead
		dirty = true
	}

	// Keep watermarks for coexisting live copies. Retire superseded tombstones
	// only after a replacement produced a usable summary.
	winners := canonicalPaths(idx)
	for path, f := range idx.Files {
		if f.Summary.SourceDeleted && winners[identity(path, f.Summary)] != path {
			delete(idx.Files, path)
			res.PrunedFiles++
			dirty = true
		}
	}
	res.TotalFiles = len(idx.Files)
	if dirty || idx.LastSyncAt == 0 {
		idx.LastSyncAt = now.Unix()
		if err := saveIndex(dir, idx); err != nil {
			return res, err
		}
	}
	return res, nil
}

type sessionKey struct{ agent, id, path string }

func identity(path string, s SessionSummary) sessionKey {
	if s.SessionID == "" {
		return sessionKey{agent: s.Agent, path: path}
	}
	return sessionKey{agent: s.Agent, id: s.SessionID}
}

// Select before applying filters so a stale copy cannot reappear under a
// previous project name. Break exact ties by path for deterministic replay.
func canonicalPaths(idx Index) map[sessionKey]string {
	paths := make(map[sessionKey]string)
	for path, f := range idx.Files {
		s := f.Summary
		if s.PromptCount == 0 {
			continue
		}
		key := identity(path, s)
		prev, ok := paths[key]
		other := idx.Files[prev].Summary
		switch {
		case !ok:
		case s.SourceDeleted != other.SourceDeleted:
			if s.SourceDeleted {
				continue
			}
		case s.LastAt != other.LastAt:
			if s.LastAt < other.LastAt {
				continue
			}
		case s.PromptCount != other.PromptCount:
			if s.PromptCount < other.PromptCount {
				continue
			}
		case path >= prev:
			continue
		}
		paths[key] = path
	}
	return paths
}
