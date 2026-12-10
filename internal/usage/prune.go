package usage

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/transcript"
)

// DefaultStaleCounterMaxAge bounds how long an orphaned per-session usage counter
// (whose backing native transcript log no longer exists on disk) is retained before
// disk hygiene removes it.
const DefaultStaleCounterMaxAge = 60 * 24 * time.Hour

// decodeCounterKey decodes a usage/*.json filename back into (agent, sessionID).
// Legacy files encode only sessionID without a NUL separator.
func decodeCounterKey(filename string) (agent, sessionID string, ok bool) {
	if !strings.HasSuffix(filename, ".json") {
		return "", "", false
	}
	stem := strings.TrimSuffix(filename, ".json")
	if stem == "" {
		return "", "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(stem)
	if err != nil || len(raw) == 0 {
		return "", "", false
	}
	s := string(raw)
	if a, sid, found := strings.Cut(s, "\x00"); found {
		return a, sid, sid != ""
	}
	return "", s, true
}

// PruneStaleCounters removes per-session counter files in Dir() that are older than
// maxAge AND whose backing native session transcript no longer exists on disk.
// Recent counters and counters backed by an existing transcript are always kept.
func PruneStaleCounters(now time.Time, maxAge time.Duration, logExists func(agent, sessionID string) bool) int {
	if maxAge <= 0 {
		return 0
	}
	if logExists == nil {
		logExists = func(agent, sessionID string) bool {
			if agent == "" {
				agent = transcript.AgentForSession(sessionID)
			}
			if agent == "" {
				return false
			}
			p := transcript.LogPath(agent, sessionID)
			if p == "" {
				return false
			}
			_, err := os.Stat(p)
			return err == nil
		}
	}
	dir := Dir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	cutoff := now.Add(-maxAge)
	removed := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		agent, sid, ok := decodeCounterKey(entry.Name())
		if !ok {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		if logExists(agent, sid) {
			continue
		}
		if os.Remove(filepath.Join(dir, entry.Name())) == nil {
			removed++
		}
	}
	return removed
}
