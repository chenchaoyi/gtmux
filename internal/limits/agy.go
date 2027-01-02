package limits

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agentenv"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/toolpath"
	"github.com/chenchaoyi/gtmux/internal/transcript"
)

// Antigravity CLI (`agy`) exposes server-authoritative quota windows via
// `agy -p /quota --output-format json`, completing locally in under a second with zero
// model turns and zero token cost. Its cache and failure backoff live under
// `account-usage/agy-limits.json` so a broken or unauthenticated Claude command in
// `limits.json` never suppresses Antigravity quota reads (and vice versa).

var (
	agyLookPath = toolpath.Look
	agyRunQuota func(cfg Config, now time.Time) ([]byte, error)
)

type agyQuotaEnvelope struct {
	Status   string `json:"status"`
	Response string `json:"response"`
	Command  *struct {
		Name string `json:"name"`
		Data *struct {
			Groups []agyQuotaGroup `json:"groups"`
		} `json:"data"`
	} `json:"command"`
}

type agyQuotaGroup struct {
	Name    string           `json:"name"`
	Buckets []agyQuotaBucket `json:"buckets"`
}

type agyQuotaBucket struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Window            string   `json:"window"`
	RemainingFraction *float64 `json:"remaining_fraction"`
	ResetTime         string   `json:"reset_time"`
	Disabled          bool     `json:"disabled"`
}

func agyCachePath() string {
	return state.StorePath("account-usage", "agy-limits.json")
}

func agyLockPath() string {
	return state.StorePath("account-usage", "agy-limits.lock")
}

func agyAvailable() bool {
	if agyRunQuota != nil {
		return true
	}
	home := transcript.AgyHome()
	if home == "" {
		return false
	}
	fi, err := os.Stat(home)
	if err != nil || !fi.IsDir() {
		return false
	}
	return agyLookPath("agy") != ""
}

func loadAgyCache() (Report, bool) {
	b, err := os.ReadFile(agyCachePath())
	if err != nil {
		return Report{}, false
	}
	var r Report
	if json.Unmarshal(b, &r) != nil {
		return Report{}, false
	}
	return r, true
}

func saveAgyCache(r Report) {
	dir := filepath.Dir(agyCachePath())
	if state.MkdirAll(dir, 0o700) != nil {
		return
	}
	b, err := json.Marshal(r)
	if err != nil {
		return
	}
	f, err := state.CreateTemp(dir, ".agy-limits-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	if f.Chmod(0o600) != nil {
		_ = f.Close()
		return
	}
	_, werr := f.Write(b)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		return
	}
	_ = os.Rename(f.Name(), agyCachePath())
}

func saveAgyAttempt(cached Report, now time.Time) {
	cached.TryAt = now.Unix()
	cached.Fails++
	saveAgyCache(cached)
}

func lockAgyRefresh() (unlock func(), st lockState) {
	dir := filepath.Dir(agyLockPath())
	if err := state.MkdirAll(dir, 0o700); err != nil {
		return nil, lockUnavailable
	}
	f, err := state.OpenFile(agyLockPath(), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, lockUnavailable
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, lockBusy
		}
		return nil, lockUnavailable
	}
	return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN); _ = f.Close() }, lockHeld
}

func waitForAgyRefresh() {
	f, err := state.OpenFile(agyLockPath(), os.O_RDWR, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX) == nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	}
}

func agyCacheFresh(r Report, cfg Config, now time.Time) bool {
	if !Fresh(r, cfg, now) {
		return false
	}
	// If a cached window's reset time has passed and at least 30s elapsed since the
	// last read, allow a fresh probe so replenished capacity appears promptly.
	if now.Sub(time.Unix(r.At, 0)) >= 30*time.Second {
		for _, w := range r.Windows {
			if w.ResetUnix > 0 && w.ResetUnix <= now.Unix() {
				return false
			}
		}
	}
	return true
}

func stampAgyObserved(r Report, now time.Time) []Window {
	if r.At <= 0 || len(r.Windows) == 0 {
		return nil
	}
	out := make([]Window, 0, len(r.Windows))
	for _, w := range r.Windows {
		w.ObservedAt = r.At
		if isWindowExpired(w, r.At, now) {
			continue
		}
		out = append(out, w)
	}
	return out
}

func agyWindows(cfg Config, force bool, now time.Time) []Window {
	cached, hasCache := loadAgyCache()
	if cfg.Command == "" || !agyAvailable() {
		if !hasCache {
			return nil
		}
		return stampAgyObserved(cached, now)
	}
	if hasCache && !force && agyCacheFresh(cached, cfg, now) {
		return stampAgyObserved(cached, now)
	}
	if !force && inBackoff(cached, cfg, now) {
		return stampAgyObserved(cached, now)
	}
	unlock, st := lockAgyRefresh()
	switch st {
	case lockUnavailable:
		return stampAgyObserved(cached, now)
	case lockBusy:
		if force {
			waitForAgyRefresh()
			if again, ok := loadAgyCache(); ok {
				return stampAgyObserved(again, now)
			}
		}
		return stampAgyObserved(cached, now)
	}
	defer unlock()
	if again, ok := loadAgyCache(); ok {
		cached, hasCache = again, true
		if !force && (agyCacheFresh(cached, cfg, now) || inBackoff(cached, cfg, now)) {
			return stampAgyObserved(cached, now)
		}
	}
	raw, err := execAgyQuota(cfg, now)
	if err != nil {
		saveAgyAttempt(cached, now)
		if !hasCache {
			return nil
		}
		return stampAgyObserved(cached, now)
	}
	wins := parseAgyQuota(string(raw), now)
	if len(wins) == 0 {
		saveAgyAttempt(cached, now)
		if !hasCache {
			return nil
		}
		return stampAgyObserved(cached, now)
	}
	next := Report{
		Windows: wins,
		At:      now.Unix(),
		TryAt:   now.Unix(),
	}
	saveAgyCache(next)
	return stampAgyObserved(next, now)
}

func execAgyQuota(cfg Config, now time.Time) ([]byte, error) {
	if agyRunQuota != nil {
		return agyRunQuota(cfg, now)
	}
	bin := agyLookPath("agy")
	if bin == "" {
		return nil, errors.New("agy executable not found")
	}
	dir, err := probeDir()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout(cfg))
	defer cancel()
	// Execute the resolved agy binary directly without a login shell so user shell
	// startup hooks (such as PROMPT_COMMAND/DEBUG OSC title escapes) never pollute stdout.
	cmd := exec.CommandContext(ctx, bin, "-p", "/quota", "--output-format", "json", "--print-timeout", "25s")
	cmd.Dir = dir
	if proxy := agentenv.Active(); proxy != "" {
		env := os.Environ()
		hasHTTPS, hasHTTP := false, false
		for _, kv := range env {
			if strings.HasPrefix(kv, "HTTPS_PROXY=") {
				hasHTTPS = true
			}
			if strings.HasPrefix(kv, "HTTP_PROXY=") {
				hasHTTP = true
			}
		}
		if !hasHTTPS {
			env = append(env, "HTTPS_PROXY="+proxy)
		}
		if !hasHTTP {
			env = append(env, "HTTP_PROXY="+proxy)
		}
		cmd.Env = env
	}
	cmd.WaitDelay = 5 * time.Second
	return cmd.Output()
}

func agyShortGroupName(raw string) string {
	s := strings.TrimSpace(raw)
	low := strings.ToLower(s)
	switch low {
	case "gemini models", "gemini":
		return "Gemini"
	case "claude and gpt models", "claude & gpt models", "claude and gpt":
		return "Claude & GPT"
	}
	for _, suf := range []string{" Models", " models"} {
		if strings.HasSuffix(s, suf) {
			trimmed := strings.TrimSpace(strings.TrimSuffix(s, suf))
			if trimmed != "" {
				return trimmed
			}
		}
	}
	return s
}

func agyPctUsedFromRemaining(rem float64) int {
	switch {
	case rem <= 0:
		return 100
	case rem >= 1:
		return 0
	default:
		pct := int((1.0-rem)*100.0 + 0.5)
		if pct < 0 {
			return 0
		}
		if pct >= 100 {
			// Positive remaining fraction is not exhausted; avoid false TierFull.
			return 99
		}
		return pct
	}
}

func agyParseReset(raw string) (string, int64) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", 0
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t, err = time.Parse(time.RFC3339Nano, s)
	}
	if err != nil {
		return "", 0
	}
	// Antigravity emits 1970-01-01T00:00:00Z when an unused 5h bucket has not started
	// its rolling timer yet. Omit reset metadata rather than rendering Jan 1, 1970.
	if t.Unix() <= 0 {
		return "", 0
	}
	return t.Local().Format("Jan 2 at 3:04pm"), t.Unix()
}

func agyWindowKindAndLabel(groupShort, winKey, bucketName string) (kind, label string, ok bool) {
	w := strings.ToLower(strings.TrimSpace(winKey))
	n := strings.ToLower(strings.TrimSpace(bucketName))
	switch {
	case w == "weekly" || w == "week" || strings.Contains(n, "weekly") || strings.Contains(n, "week"):
		if groupShort != "" {
			return KindWeekModel, qualify("agy", "week ("+groupShort+")"), true
		}
		return KindWeek, qualify("agy", "week"), true
	case w == "5h" || strings.Contains(n, "five hour") || strings.Contains(n, "5h") || strings.Contains(n, "5 hour"):
		if groupShort != "" {
			return KindSessionModel, qualify("agy", "5h ("+groupShort+")"), true
		}
		return KindSession, qualify("agy", "session"), true
	case w == "daily" || w == "day" || strings.Contains(n, "daily"):
		return KindDay, qualify("agy", "day"), true
	default:
		return "", "", false
	}
}

func stripAgyEscapes(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != 0x1b {
			b.WriteByte(s[i])
			continue
		}
		if i+1 >= len(s) {
			break
		}
		switch s[i+1] {
		case ']': // OSC ... BEL or ST (\x1b\\)
			i += 2
			for i < len(s) {
				if s[i] == 0x07 {
					break
				}
				if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
					i++
					break
				}
				i++
			}
		case '[': // CSI ... final byte 0x40..0x7e
			i += 2
			for i < len(s) && (s[i] < 0x40 || s[i] > 0x7e) {
				i++
			}
		default:
			i++
		}
	}
	return b.String()
}

func parseAgyQuota(text string, now time.Time) []Window {
	trimmed := strings.TrimSpace(stripAgyEscapes(text))
	if trimmed == "" {
		return nil
	}
	candidates := []string{trimmed}
	if start, end := strings.IndexByte(trimmed, '{'), strings.LastIndexByte(trimmed, '}'); start >= 0 && end > start {
		sub := trimmed[start : end+1]
		if sub != trimmed {
			candidates = append(candidates, sub)
		}
	}
	for _, cand := range candidates {
		var env agyQuotaEnvelope
		if json.Unmarshal([]byte(cand), &env) == nil {
			if env.Command != nil && env.Command.Data != nil && len(env.Command.Data.Groups) > 0 {
				if wins := parseAgyQuotaGroups(env.Command.Data.Groups, now); len(wins) > 0 {
					return wins
				}
			}
			if strings.TrimSpace(env.Response) != "" {
				return parseAgyQuotaTSV(env.Response, now)
			}
		}
	}
	return parseAgyQuotaTSV(trimmed, now)
}

func parseAgyQuotaGroups(groups []agyQuotaGroup, now time.Time) []Window {
	var out []Window
	for _, g := range groups {
		grp := agyShortGroupName(g.Name)
		for _, b := range g.Buckets {
			if b.Disabled || b.RemainingFraction == nil {
				continue
			}
			kind, label, ok := agyWindowKindAndLabel(grp, b.Window, b.Name)
			if !ok {
				continue
			}
			resetAt, resetUnix := agyParseReset(b.ResetTime)
			if resetUnix > 0 && resetUnix <= now.Unix() {
				continue
			}
			out = append(out, Window{
				Agent:     "agy",
				Label:     label,
				Kind:      kind,
				Model:     grp,
				PctUsed:   agyPctUsedFromRemaining(*b.RemainingFraction),
				ResetAt:   resetAt,
				ResetUnix: resetUnix,
			})
		}
	}
	return out
}

func parseAgyQuotaTSV(tsv string, now time.Time) []Window {
	var out []Window
	for _, line := range strings.Split(tsv, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) < 3 {
			continue
		}
		grp := agyShortGroupName(cols[0])
		bucketName := strings.TrimSpace(cols[1])
		remField := strings.TrimSpace(cols[2])
		if strings.EqualFold(remField, "disabled") {
			continue
		}
		remStr := strings.TrimSuffix(remField, "%")
		remPct, err := strconv.ParseFloat(strings.TrimSpace(remStr), 64)
		if err != nil {
			continue
		}
		kind, label, ok := agyWindowKindAndLabel(grp, "", bucketName)
		if !ok {
			continue
		}
		var resetAt string
		var resetUnix int64
		if len(cols) >= 4 {
			resetAt, resetUnix = agyParseReset(cols[3])
		}
		if resetUnix > 0 && resetUnix <= now.Unix() {
			continue
		}
		out = append(out, Window{
			Agent:     "agy",
			Label:     label,
			Kind:      kind,
			Model:     grp,
			PctUsed:   agyPctUsedFromRemaining(remPct / 100.0),
			ResetAt:   resetAt,
			ResetUnix: resetUnix,
		})
	}
	return out
}

// CachedAgy reads only the last successful Antigravity probe. A failed
// refresh must not turn fallback display data into permission to act.
func CachedAgy(now time.Time) []Window {
	cfg := LoadConfig()
	r, ok := loadAgyCache()
	if !ok || cfg.Command == "" || r.Fails != 0 || r.TryAt > r.At || r.At > now.Unix() || !agyCacheFresh(r, cfg, now) {
		return nil
	}
	return stampAgyObserved(r, now)
}
