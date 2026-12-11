package connect

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"unicode"

	"github.com/chenchaoyi/gtmux/internal/state"
	"golang.org/x/sys/unix"
)

var (
	remotesMu                sync.Mutex
	allowInsecureAltsForTest atomic.Bool
)

// AllowInsecureAltsForTest permits http:// and loopback remote alternate URLs
// within unit tests that mock remote hosts with httptest.NewServer.
func AllowInsecureAltsForTest() func() {
	if !testing.Testing() {
		return func() {}
	}
	prev := allowInsecureAltsForTest.Swap(true)
	return func() { allowInsecureAltsForTest.Store(prev) }
}

// ValidRemoteAltURL validates a remote server alternate URL before saving or
// probing. It requires an https:// URL with a non-empty, non-loopback host,
// rejecting http://, localhost, 127.0.0.1, ::1, and other loopback/unspecified IPs.
func ValidRemoteAltURL(raw string) (string, bool) {
	clean := normalizeRemoteKey(raw)
	if clean == "" {
		return "", false
	}
	u, err := url.Parse(clean)
	if err != nil || u.Host == "" || u.User != nil {
		return "", false
	}
	if allowInsecureAltsForTest.Load() && testing.Testing() {
		if strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https") {
			return clean, true
		}
		return "", false
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "", false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return "", false
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsUnspecified() {
			return "", false
		}
	}
	return clean, true
}

// FilterRemoteAlts returns a deduplicated slice containing only valid remote alternate URLs.
func FilterRemoteAlts(alts []string) []string {
	if len(alts) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(alts))
	out := make([]string, 0, len(alts))
	for _, raw := range alts {
		clean, ok := ValidRemoteAltURL(raw)
		if !ok {
			continue
		}
		if _, dup := seen[clean]; dup {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func withRemotesLock(fn func() error) error {
	remotesMu.Lock()
	defer remotesMu.Unlock()
	p := remotesPath()
	if err := state.MkdirAll(filepath.Dir(p), state.PrivateDir); err != nil {
		return err
	}
	lockFile, err := state.OpenPrivateLock(p + ".lock")
	if err != nil {
		return err
	}
	defer lockFile.Close()
	if err := unix.Flock(int(lockFile.Fd()), unix.LOCK_EX); err != nil {
		return err
	}
	defer unix.Flock(int(lockFile.Fd()), unix.LOCK_UN)
	return fn()
}

// remotes.json persists the OWNER device tokens this machine's terminal earned by
// redeeming pair codes (pair-share-model S2): {"<base-url>": "<device-token>"}.
// Mode 0600 — it holds live credentials; `gtmux pair revoke` on the host kills an
// entry's power instantly (the next request fails auth).
func remotesPath() string {
	return filepath.Join(state.ConfigDir(), "remotes.json")
}

// Remote is what this terminal knows about one host: a stable URL-safe id, a display
// name, the owner token, and every address that host said it answers at (GET /api/addresses).
// The addresses are how a bare `gtmux attach <host>` still finds a Mac that moved to another
// Direct server (openspec/changes/direct-server-choice); they are not credentials.
type Remote struct {
	ID    string   `json:"id,omitempty"`
	Name  string   `json:"name,omitempty"`
	Token string   `json:"token"`
	Alts  []string `json:"alts,omitempty"`
}

// RemoteEntry is the token-free public view of one paired remote server.
type RemoteEntry struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	URL  string   `json:"url"`
	Alts []string `json:"alts,omitempty"`
}

// loadRemotes reads the file in BOTH shapes. Records written before this change are a
// bare token string, and a terminal that has paired before must not lose its pairing to
// a format change.
func loadRemotes() map[string]Remote {
	out := map[string]Remote{}
	b, err := os.ReadFile(remotesPath())
	if err != nil {
		return out
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(b, &raw) != nil {
		return out
	}
	for k, v := range raw {
		var tok string
		if json.Unmarshal(v, &tok) == nil {
			out[k] = Remote{Token: tok}
			continue
		}
		var r Remote
		if json.Unmarshal(v, &r) == nil && r.Token != "" {
			out[k] = r
		}
	}
	return out
}

func saveRemotes(m map[string]Remote) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return state.WritePrivateFile(remotesPath(), b)
}

// LoadRemote returns everything known about base.
func LoadRemote(base string) Remote { return loadRemotes()[normalizeRemoteKey(base)] }

// LoadRemoteToken returns the persisted owner token for base ("" when none).
func LoadRemoteToken(base string) string { return LoadRemote(base).Token }

// SaveRemoteToken persists base → token (0600, creating the config dir), keeping any
// metadata and addresses already known for that host.
func SaveRemoteToken(base, token string) error {
	_, err := SaveRemote(base, token, "", nil)
	return err
}

// SaveRemote persists a paired remote host (0600), assigning a deterministic unique ID
// when creating a new record and preserving existing metadata when fields are blank.
func SaveRemote(base, token, name string, alts []string) (RemoteEntry, error) {
	key := normalizeRemoteKey(base)
	if key == "" {
		return RemoteEntry{}, fmt.Errorf("missing remote URL")
	}
	if strings.TrimSpace(token) == "" {
		return RemoteEntry{}, fmt.Errorf("missing remote token")
	}
	filteredAlts := FilterRemoteAlts(alts)
	var out RemoteEntry
	err := withRemotesLock(func() error {
		m := loadRemotes()
		r := m[key]
		r.Token = token
		if n := strings.TrimSpace(name); n != "" {
			r.Name = n
		}
		if len(filteredAlts) > 0 {
			r.Alts = filteredAlts
		}
		if r.ID == "" {
			used := usedRemoteIDs(m, key)
			r.ID = deriveRemoteID(r.Name, key, used)
		}
		if r.Name == "" {
			r.Name = fallbackRemoteName(key)
		}
		m[key] = r
		if err := saveRemotes(m); err != nil {
			return err
		}
		out = RemoteEntry{ID: r.ID, Name: r.Name, URL: key, Alts: append([]string(nil), r.Alts...)}
		return nil
	})
	return out, err
}

// ListRemotes returns every saved remote host without exposing bearer tokens.
// Legacy records without explicit id/name receive deterministic values.
func ListRemotes() []RemoteEntry {
	entries, _ := resolveAllRemotes(loadRemotes())
	return entries
}

func findRemoteIn(m map[string]Remote, idOrURL string) (RemoteEntry, string, bool) {
	needle := strings.TrimSpace(idOrURL)
	if needle == "" {
		return RemoteEntry{}, "", false
	}
	normURL := normalizeRemoteKey(needle)
	entries, tokens := resolveAllRemotes(m)
	for _, e := range entries {
		if strings.EqualFold(e.ID, needle) || normalizeRemoteKey(e.URL) == normURL {
			return e, tokens[e.URL], true
		}
	}
	return RemoteEntry{}, "", false
}

// FindRemote looks up a saved remote by stable ID (case-insensitive) or normalized URL
// and returns its safe metadata plus its owner bearer token.
func FindRemote(idOrURL string) (RemoteEntry, string, bool) {
	return findRemoteIn(loadRemotes(), idOrURL)
}

// RenameRemote updates the human-readable display name for a saved remote server.
func RenameRemote(idOrURL, newName string) (RemoteEntry, error) {
	name := strings.TrimSpace(newName)
	if name == "" {
		return RemoteEntry{}, fmt.Errorf("name is required")
	}
	var out RemoteEntry
	err := withRemotesLock(func() error {
		m := loadRemotes()
		e, _, ok := findRemoteIn(m, idOrURL)
		if !ok {
			return fmt.Errorf("remote %q not found", idOrURL)
		}
		key := normalizeRemoteKey(e.URL)
		r := m[key]
		r.ID = e.ID
		r.Name = name
		m[key] = r
		if err := saveRemotes(m); err != nil {
			return err
		}
		e.Name = name
		out = e
		return nil
	})
	return out, err
}

// RemoveRemote deletes a saved remote server by ID or normalized URL.
func RemoveRemote(idOrURL string) (bool, error) {
	removed := false
	err := withRemotesLock(func() error {
		m := loadRemotes()
		e, _, ok := findRemoteIn(m, idOrURL)
		if !ok {
			return nil
		}
		delete(m, normalizeRemoteKey(e.URL))
		if err := saveRemotes(m); err != nil {
			return err
		}
		removed = true
		return nil
	})
	return removed, err
}

func resolveAllRemotes(m map[string]Remote) ([]RemoteEntry, map[string]string) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	used := map[string]bool{"local": true}
	for _, k := range keys {
		if id := strings.ToLower(strings.TrimSpace(m[k].ID)); id != "" {
			used[id] = true
		}
	}
	entries := make([]RemoteEntry, 0, len(keys))
	tokens := make(map[string]string, len(keys))
	for _, k := range keys {
		r := m[k]
		if r.Token == "" {
			continue
		}
		id := strings.ToLower(strings.TrimSpace(r.ID))
		name := strings.TrimSpace(r.Name)
		if name == "" {
			name = fallbackRemoteName(k)
		}
		if id == "" {
			id = deriveRemoteID(name, k, used)
		}
		used[id] = true
		entries = append(entries, RemoteEntry{
			ID:   id,
			Name: name,
			URL:  k,
			Alts: append([]string(nil), r.Alts...),
		})
		tokens[k] = r.Token
	}
	sort.Slice(entries, func(i, j int) bool {
		ni, nj := strings.ToLower(entries[i].Name), strings.ToLower(entries[j].Name)
		if ni != nj {
			return ni < nj
		}
		return entries[i].ID < entries[j].ID
	})
	return entries, tokens
}

func usedRemoteIDs(m map[string]Remote, excludeKey string) map[string]bool {
	used := map[string]bool{"local": true}
	keys := make([]string, 0, len(m))
	for k := range m {
		if k != excludeKey {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		r := m[k]
		if id := strings.ToLower(strings.TrimSpace(r.ID)); id != "" {
			used[id] = true
		} else {
			name := strings.TrimSpace(r.Name)
			if name == "" {
				name = fallbackRemoteName(k)
			}
			used[deriveRemoteID(name, k, used)] = true
		}
	}
	return used
}

func fallbackRemoteName(baseURL string) string {
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" {
		return baseURL
	}
	p := strings.Trim(u.Path, "/")
	if p != "" {
		return u.Hostname() + "/" + p
	}
	return u.Host
}

func deriveRemoteID(name, baseURL string, used map[string]bool) string {
	base := slugifyRemote(name)
	if base == "" {
		u, err := url.Parse(baseURL)
		if err == nil && u.Host != "" {
			candidate := u.Hostname()
			if p := strings.Trim(u.Path, "/"); p != "" {
				candidate = p + "-" + candidate
			}
			base = slugifyRemote(candidate)
		}
	}
	if base == "" || base == "local" {
		base = "remote"
	}
	if !used[base] {
		return base
	}
	for n := 2; n < 1000; n++ {
		cand := fmt.Sprintf("%s-%d", base, n)
		if !used[cand] {
			return cand
		}
	}
	return fmt.Sprintf("%s-%d", base, len(used)+1)
}

func slugifyRemote(raw string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_' || r == '.' || r == '/' || unicode.IsSpace(r):
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
		if b.Len() >= 32 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

// SaveRemoteAddresses records where else this host answers. Nothing else changes: the
// token stays exactly as it was.
func SaveRemoteAddresses(base string, alts []string) error {
	filtered := FilterRemoteAlts(alts)
	return withRemotesLock(func() error {
		m := loadRemotes()
		key := normalizeRemoteKey(base)
		r, ok := m[key]
		if !ok {
			return nil // a host this terminal has no pairing with has nothing to remember
		}
		r.Alts = filtered
		m[key] = r
		return saveRemotes(m)
	})
}

// MoveRemote records that a host now answers at another address: the record moves with
// its token, so the next `gtmux attach <new host>` needs no pairing, and the old key is
// dropped rather than left to look live.
func MoveRemote(from, to string) error {
	fromKey, toKey := normalizeRemoteKey(from), normalizeRemoteKey(to)
	if fromKey == toKey {
		return nil
	}
	return withRemotesLock(func() error {
		m := loadRemotes()
		r, ok := m[fromKey]
		if !ok {
			return nil
		}
		delete(m, fromKey)
		m[toKey] = r
		return saveRemotes(m)
	})
}

// normalizeRemoteKey keys entries by the normalized base URL so `gtmux attach host`
// and the full URL land on the same record.
func normalizeRemoteKey(base string) string {
	return strings.TrimRight(strings.TrimSpace(base), "/")
}

// FindMoved asks each address this terminal remembers for a host, in order, and answers
// with the first that is there AND takes our token. "" when none is: the host is simply
// unreachable, which is what the caller then says.
//
// Trying another address is safe by construction: a Mac's reverse port is unique across
// the whole fleet, so nothing but that Mac is ever behind it, on any Direct server.
func FindMoved(ctx context.Context, base, token string) string {
	baseKey := normalizeRemoteKey(base)
	for _, rawAlt := range LoadRemote(base).Alts {
		alt, ok := ValidRemoteAltURL(rawAlt)
		if !ok || alt == baseKey {
			continue
		}
		probe := NewClient(alt, token)
		if !probe.Health(ctx) {
			continue
		}
		if _, err := probe.Share(ctx); err != nil {
			continue // answered, but not to us: not this host
		}
		return alt
	}
	return ""
}
