// Package limits is the limits-watch layer (see openspec limits-watch): REAL
// subscription-window usage (Claude's 5-hour session window + weekly windows),
// obtained by running the agent's own `/usage` command headlessly and parsing
// its output — authoritative server data, not local estimation, via the user's
// sanctioned command (not a reverse-engineered endpoint).
//
// It spawns a process, so results are CACHED to state/limits.json with a TTL
// (15 min, shortened to 5 when a window is near its cap); the command is never
// run once per `gtmux usage`.
package limits

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agentenv"
	"github.com/chenchaoyi/gtmux/internal/agents"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/toolpath"
)

// Window is one subscription window (session / weekly / …).
//
// The two sources report a reset differently and both are kept: Claude's
// `/usage` prints a human string and nothing else, Codex's log gives an epoch.
// `ResetAt` stays the field every existing renderer reads; `ResetUnix` is added
// where it is known, because only a comparable time can tell a live reading from
// one that outlived its window.
type Window struct {
	Label     string `json:"label"`                // "claude session" | "claude week (all models)" | "codex week"
	PctUsed   int    `json:"pct_used"`             // 0–100, server-authoritative
	ResetAt   string `json:"reset_at"`             // human reset time, as reported ("Jul 17 at 10:59pm")
	Agent     string `json:"agent,omitempty"`      // which agent's plan this window belongs to
	AgentName string `json:"agent_name,omitempty"` // that agent's display label ("Codex")
	PlanType  string `json:"plan_type,omitempty"`  // source plan tier when agent logs provide it
	ResetUnix int64  `json:"reset_unix,omitempty"` // epoch reset, when the source gives one
	// Kind and Model are the window's identity as data, so a surface can WORD it in its
	// own language instead of showing the label the agent printed (the phone in Chinese
	// showed "week (all models) · Sep 18 at 11pm", 2026-09-15). Kind is one of
	// KindHour/KindSession/KindDay/KindWeek/KindMonth/KindWeekAll/KindWeekModel; Model
	// is set only for KindWeekModel ("Fable"). Both empty when the label had no known
	// shape; the label is then all there is.
	Kind  string `json:"kind,omitempty"`
	Model string `json:"model,omitempty"`
	// Tier is how the window stands against its line, decided here so no surface has to
	// judge a number for itself: TierWarn for a weekly window at or past the warn
	// threshold (the same rule the `limits·warn` wake and the amber usage modifier use),
	// TierFull for any window at 100%, empty otherwise. The phone and the menu bar colour
	// the window's bar from it (usage-bar-tiers, 2026-09-17).
	Tier       string `json:"tier,omitempty"`
	ObservedAt int64  `json:"observed_at,omitempty"`
	Stale      bool   `json:"stale,omitempty"`
}

// The tiers a window can stand at. An ordinary window carries no tier.
const (
	TierWarn = "warn"
	TierFull = "full"
)

// The window kinds a label can resolve to. "week-all" is Claude's "week (all models)",
// "week-model" its per-model week; the rest name a rolling window by its length.
const (
	KindHour         = "hour"
	KindSession      = "session"
	KindSessionModel = "session-model"
	KindDay          = "day"
	KindWeek         = "week"
	KindMonth        = "month"
	KindWeekAll      = "week-all"
	KindWeekModel    = "week-model"
)

// Name is the window's label in the reader's language: the label as printed in
// English, and a wording by Kind in Chinese, keeping the agent prefix ("claude 本周
// （全部模型）"). A window with no Kind keeps its label in either language.
func Name(w Window) string {
	// Claude calls its rolling five-hour window "current session", and on a gtmux
	// screen that word is already taken twice over: a tmux session, and the agent
	// conversations the usage screen lists right underneath. Name the window by its
	// length instead. The Label field keeps the agent's own wording for anything
	// reading the JSON.
	if w.Kind == KindSession {
		return qualify(w.Agent, i18n.Tr("5h", "5 小时"))
	}
	if w.Kind == KindSessionModel {
		return qualify(w.Agent, i18n.Tr("5h ("+w.Model+")", "5 小时（"+w.Model+"）"))
	}
	if i18n.Lang() != "zh" || w.Kind == "" {
		return w.Label
	}
	var k string
	switch w.Kind {
	case KindHour:
		k = "每小时"
	case KindDay:
		k = "每日"
	case KindWeek:
		k = "本周"
	case KindMonth:
		k = "本月"
	case KindWeekAll:
		k = "本周（全部模型）"
	case KindWeekModel:
		k = "本周（" + w.Model + "）"
	default:
		return w.Label
	}
	return qualify(w.Agent, k)
}

// UnknownPlan names an agent whose plan gtmux could NOT read, and why.
//
// It exists because a missing row and a healthy one look identical. Codex reports its
// windows passively — it writes them into a session log when it takes a turn, and gtmux
// reads them there — so its rows have a staleness cliff that Claude's live command does
// not: stop using Codex for a day, its last reading's windows roll over, and every Codex
// row disappears with no explanation. On 2026-09-07 that read to the operator as gtmux
// having broken.
//
// `Reason` is a key, not a sentence. Surfaces translate it, which is what keeps the
// wording in one place per language instead of embedded in a Go string here.
type UnknownPlan struct {
	Agent     string `json:"agent"`
	AgentName string `json:"agent_name,omitempty"` // display label, as for Window
	Reason    string `json:"reason"`               // "rolled-over" — a reading exists but its windows ended
}

// Report is the cached limits snapshot.
//
// `At` and `TryAt` are deliberately separate. `At` is the last SUCCESS and is what
// freshness is measured from, so a failure must never advance it — otherwise a bad
// reading would be cached as good. `TryAt`/`Fails` are the last ATTEMPT, and they are
// what stops a failing command from being retried on every poll. Keeping only the
// first pair is what produced the 2026-09-07 incident: 94 headless `claude -p /usage`
// sessions in 47 minutes, one every ten seconds, for as long as the command kept
// failing.
type Report struct {
	Windows []Window `json:"windows"`
	At      int64    `json:"at"`   // epoch seconds the command last ran ok
	Warn    string   `json:"warn"` // the first window over the warn threshold, "" = fine
	// TryAt is the last attempt, successful or not; Fails counts the consecutive
	// failures since the last success. Both are retry bookkeeping, never displayed.
	TryAt int64 `json:"try_at,omitempty"`
	// Unknown is additive: a client that does not know the field simply shows what it
	// always showed. Never a substitute for a window — an agent appears here only when
	// it has NO readable window at all.
	Unknown          []UnknownPlan `json:"unknown,omitempty"`
	Fails            int           `json:"fails,omitempty"`
	Balances         []Balance     `json:"balances,omitempty"`
	DSHAccountStatus string        `json:"dsh_account_status,omitempty"`
}

// Config controls the command + cadence + thresholds (from usage.json).
type Config struct {
	Command string // default "claude -p /usage"; "" disables. env-prefixable.
	TTLMin  int    // base cache TTL (default 15)
	NearMin int    // TTL when a window is near its cap (default 5)
	NearPct int    // "near" fraction (default 70)
	WarnPct int    // warn threshold (default 85)
	// TimeoutSec bounds ONE run of the command (default 60). A healthy `/usage`
	// answers in about ten seconds; this is the backstop for one that never does.
	TimeoutSec int
}

// DefaultConfig is used when usage.json carries no limits keys.
var DefaultConfig = Config{Command: "claude -p /usage", TTLMin: 15, NearMin: 5, NearPct: 70, WarnPct: 85, TimeoutSec: 60}

// path of the cache file.
func cachePath() string { return state.StorePath("limits.json") }

// Load returns the cached report (ok=false when there is no cache yet).
func Load() (Report, bool) {
	b, err := os.ReadFile(cachePath())
	if err != nil {
		return Report{}, false
	}
	var r Report
	if json.Unmarshal(b, &r) != nil {
		return Report{}, false
	}
	return r, true
}

// ttl chooses the cadence: NearMin when any window is at/over NearPct, else TTLMin.
func ttl(r Report, cfg Config) time.Duration {
	m := cfg.TTLMin
	for _, w := range r.Windows {
		if w.PctUsed >= cfg.NearPct {
			m = cfg.NearMin
			break
		}
	}
	return time.Duration(m) * time.Minute
}

// Fresh reports whether the cache is within its (near-aware) TTL as of now.
func Fresh(r Report, cfg Config, now time.Time) bool {
	if r.At == 0 {
		return false
	}
	return now.Sub(time.Unix(r.At, 0)) < ttl(r, cfg)
}

// Get returns limits, refreshing via the command only when the cache is stale
// (or force). When the command is disabled ("") or fails, the last good cache is
// returned (ok reflects whether ANY data is available). now is injectable.
//
// The display name is stamped HERE, on the way out, rather than at each place a window
// is built. Every route through `get` ends up in this one funnel, so a new agent cannot
// arrive carrying a plan and no name — which is the shape of the bug this fixes: the
// phone learned agent names from SESSION rows, so an agent with a plan and no live
// session showed its lowercase registry key ("codex") beside "Claude Code", and had no
// icon either (2026-09-10).
// ReadCached loads cached Claude, Agy, and DSH balance snapshots plus live local Codex
// rollouts without ever spawning external commands, acquiring refresh locks, or
// writing cache files. Windows whose ResetUnix has passed are dropped, and
// Stale/Tier/Warn are computed against cfg as of now.
func ReadCached(cfg Config, now time.Time) (Report, bool) {
	cached, hasCache := Load()
	r, ok := withCodex(cached, hasCache, cfg, now)
	if agyCached, hasAgy := loadAgyCache(); hasAgy {
		if agyWins := stampAgyObserved(agyCached, now); len(agyWins) > 0 {
			r.Windows = append(othersThan("agy", r.Windows), agyWins...)
			if r.At == 0 {
				r.At = agyWins[0].ObservedAt
			}
			ok = true
		} else {
			r.Windows = othersThan("agy", r.Windows)
		}
	}
	r.Balances, r.DSHAccountStatus = dshBalances(now)
	r.Windows = filterExpiredWindows(r.Windows, r.At, now)
	r = stampFreshnessAndTiers(r, cfg, now)
	return r, ok || len(r.Windows) > 0 || len(r.Unknown) > 0 || len(r.Balances) > 0
}

const sessionWindowMaxAge = 5 * time.Hour

func isSessionWindow(w Window) bool {
	if w.Kind == KindSession || w.Kind == KindSessionModel {
		return true
	}
	if w.Kind == "" {
		return w.Label == "session" || strings.HasSuffix(w.Label, " session")
	}
	return false
}

// isWindowExpired reports whether a cached window's quota cycle has already
// ended as of now. Windows with a known ResetUnix expire once ResetUnix <= now;
// rolling 5-hour session windows without ResetUnix expire once their
// observation time is at least 5 hours old.
func isWindowExpired(w Window, reportAt int64, now time.Time) bool {
	if w.ResetUnix > 0 {
		return w.ResetUnix <= now.Unix()
	}
	if isSessionWindow(w) {
		obs := w.ObservedAt
		if obs <= 0 {
			obs = reportAt
		}
		if obs > 0 && now.Sub(time.Unix(obs, 0)) >= sessionWindowMaxAge {
			return true
		}
	}
	return false
}

func filterExpiredWindows(wins []Window, reportAt int64, now time.Time) []Window {
	if len(wins) == 0 {
		return wins
	}
	live := make([]Window, 0, len(wins))
	for _, w := range wins {
		if isWindowExpired(w, reportAt, now) {
			continue
		}
		live = append(live, w)
	}
	return live
}

func stampFreshnessAndTiers(r Report, cfg Config, now time.Time) Report {
	freshness := cfg
	if freshness.TTLMin <= 0 {
		freshness.TTLMin = DefaultConfig.TTLMin
	}
	if freshness.NearMin <= 0 {
		freshness.NearMin = DefaultConfig.NearMin
	}
	if freshness.NearPct <= 0 {
		freshness.NearPct = DefaultConfig.NearPct
	}
	warnPct := cfg.WarnPct
	if warnPct <= 0 {
		warnPct = DefaultConfig.WarnPct
	}
	for i := range r.Windows {
		w := &r.Windows[i]
		if w.ObservedAt == 0 && w.Agent != "codex" {
			w.ObservedAt = r.At
		}
		if w.Agent == "claude" || w.Agent == "agy" {
			w.Stale = !Fresh(Report{At: w.ObservedAt, Windows: []Window{*w}}, freshness, now)
		} else if w.ObservedAt > 0 {
			w.Stale = now.Sub(time.Unix(w.ObservedAt, 0)) > 24*time.Hour || w.ObservedAt > now.Add(5*time.Minute).Unix()
		}
	}
	return tiered(named(r), warnPct)
}

func Get(cfg Config, force bool, now time.Time) (Report, bool) {
	r, ok := get(cfg, force, now)
	if agyWins := agyWindows(cfg, force, now); len(agyWins) > 0 {
		r.Windows = append(othersThan("agy", r.Windows), agyWins...)
		if r.At == 0 {
			r.At = agyWins[0].ObservedAt
		}
		ok = true
	}
	r.Balances, r.DSHAccountStatus = dshBalances(now)
	return stampFreshnessAndTiers(r, cfg, now), ok || len(r.Balances) > 0
}

// tiered stamps each window's Tier, and the report's Warn line, at read time, from the
// threshold in force now. A cached snapshot written before the field existed, or under a
// different threshold, is therefore still judged by today's rule. Warn used to keep the
// line it was saved with on the paths that serve the cache, so a raised threshold left
// "claude week 90%" warning beside a tier that no longer did (%12, 2026-10-06).
func tiered(r Report, warnPct int) Report {
	for i := range r.Windows {
		r.Windows[i].Tier = tierOf(r.Windows[i], warnPct)
	}
	r.Warn = warnOf(r.Windows, warnPct)
	return r
}

// tierOf is one window's tier. A full window is full whatever its length: a session at
// 100% stops the agent as surely as a week does.
func tierOf(w Window, warnPct int) string {
	if w.Stale {
		return ""
	}
	switch {
	case w.PctUsed >= 100:
		return TierFull
	case warnsAt(w, warnPct):
		return TierWarn
	}
	return ""
}

// warnsAt is the warning rule, shared by the report's Warn line and the window tier so
// the two can never disagree about which window is near its cap: a weekly window at or
// past the threshold.
func warnsAt(w Window, warnPct int) bool {
	return !w.Stale && strings.Contains(w.Label, "week") && w.PctUsed >= warnPct
}

// named fills in each window's and gap's display label from the agent registry, which
// is the one place an agent's spelling is declared.
func named(r Report) Report {
	names := agents.DisplayNames()
	for i := range r.Windows {
		if n := names[r.Windows[i].Agent]; n != "" {
			r.Windows[i].AgentName = n
		}
	}
	for i := range r.Balances {
		if n := names[r.Balances[i].Agent]; n != "" {
			r.Balances[i].AgentName = n
		}
	}
	for i := range r.Unknown {
		if n := names[r.Unknown[i].Agent]; n != "" {
			r.Unknown[i].AgentName = n
		}
	}
	return r
}

func get(cfg Config, force bool, now time.Time) (Report, bool) {
	cached, hasCache := Load()
	// Codex is re-read on EVERY path, cache hit included. Its source is a local file
	// this machine already has, not a command with a cost, so there is nothing to
	// amortise — and caching it was actively wrong twice over: a Codex window that had
	// since ended kept being served until the CLAUDE cache expired, and a Codex reading
	// that had rolled over could not report itself as unreadable, because the branch
	// that would have noticed returned before reaching it.
	if cfg.Command == "" || (cfg.Command == DefaultConfig.Command && toolpath.Look("claude") == "") {
		return withCodex(cached, hasCache, cfg, now)
	}
	if hasCache && !force && Fresh(cached, cfg, now) {
		return withCodex(cached, true, cfg, now)
	}
	// A command that keeps failing must not be re-run on every poll. Skipping the
	// SAVE on failure (below) is right — a failure must never be cached as fresh —
	// but on its own it turns "refresh every 15 minutes" into "refresh whenever
	// anyone asks", because the cache stays stale by construction. On 2026-09-07 an
	// upstream outage did exactly that: 94 headless `claude -p /usage` sessions in 47
	// minutes, roughly one every ten seconds, until the outage ended.
	if !force && inBackoff(cached, cfg, now) {
		return withCodex(cached, hasCache, cfg, now)
	}
	// One refresh at a time. Freshness and backoff are written only when a run ends, so
	// two callers that both saw a stale cache both ran the command: serve, the menu-bar
	// app and the CLI are separate processes (%12, 2026-10-06). The lock is a file lock,
	// so it holds across them, and it is only ever TRIED: a caller that finds a refresh
	// running does not start another. Without a forced refresh it serves what is known;
	// with one it waits for that run to end and takes its outcome, success or failure,
	// since that run is the refresh it asked for. (Deciding afterwards whether "a refresh
	// happened while I waited" from the cache's timestamps could not see a run within the
	// same second, nor a failed one, and ran the command twice.) A forced refresh that
	// finds nothing running still runs, backoff or not. With no lock to be had, nothing
	// runs: an unlocked run is exactly what the lock exists to prevent.
	unlock, st := lockRefresh()
	switch st {
	case lockUnavailable:
		return withCodex(cached, hasCache, cfg, now)
	case lockBusy:
		if force {
			waitForRefresh()
			if again, ok := Load(); ok {
				return withCodex(again, true, cfg, now)
			}
		}
		return withCodex(cached, hasCache, cfg, now)
	}
	defer unlock()
	if again, ok := Load(); ok {
		cached, hasCache = again, true
		if !force && (Fresh(cached, cfg, now) || inBackoff(cached, cfg, now)) {
			return withCodex(cached, true, cfg, now) // refreshed just before we got here
		}
	}
	wins, err := runAndParse(cfg.Command, cfg, now)
	if err != nil || len(wins) == 0 {
		// The command is Claude's only route, and it fails for ordinary reasons —
		// `claude` missing from a launchd PATH is the one observed on this machine,
		// where `gtmux serve` runs with PATH=/usr/bin:/bin:/usr/sbin:/sbin; an
		// upstream outage is the other.
		//
		// So ADD Codex's windows to the last good snapshot rather than replacing it.
		// Replacing made a transient failure delete Claude's plan from every surface
		// until the command worked again — the same loss `TestGetKeepsLastGoodCacheOnFailure`
		// exists to prevent, reintroduced by a path that did not exist when it was written.
		//
		// The WINDOWS and `At` are still not saved, deliberately: writing a fresh `At`
		// here would mark a snapshot built from a FAILURE as fresh. Only the attempt
		// bookkeeping is written, which is what the next caller's backoff reads.
		saveAttempt(cached, now)
		return withCodex(cached, hasCache, cfg, now)
	}
	// The command route parses Claude's own `/usage` phrasing, so its windows are
	// Claude's.
	for i := range wins {
		wins[i].Agent = "claude"
		wins[i].Label = qualify("claude", wins[i].Label)
	}
	cx, codexRecent := codexReadFn(now)
	hasCodex := len(cx) > 0
	if hasCodex {
		wins = append(wins, cx...)
	}
	r := Report{Windows: wins, At: now.Unix(), Warn: warnOf(wins, cfg.WarnPct), TryAt: now.Unix(),
		Unknown: unknownPlansFrom(hasCodex, codexRecent)}
	save(r) // Fails resets to 0 by omission — one success clears the backoff
	return r, true
}

// backoffFor is how long to wait before retrying after `fails` consecutive failures:
// 1, 2, 5 minutes, then the normal TTL. It is CAPPED at the TTL on purpose — a command
// that is simply broken should cost no more than one that is working, and no less
// often either, so recovery is noticed within one ordinary refresh.
func backoffFor(fails int, cfg Config) time.Duration {
	ttlMin := cfg.TTLMin
	if ttlMin <= 0 {
		ttlMin = DefaultConfig.TTLMin
	}
	var m int
	switch {
	case fails <= 0:
		return 0
	case fails == 1:
		m = 1
	case fails == 2:
		m = 2
	case fails == 3:
		m = 5
	default:
		m = ttlMin
	}
	if m > ttlMin {
		m = ttlMin
	}
	return time.Duration(m) * time.Minute
}

// inBackoff reports whether the last attempt failed recently enough that the command
// should not be run again yet.
func inBackoff(r Report, cfg Config, now time.Time) bool {
	if r.Fails <= 0 || r.TryAt == 0 {
		return false
	}
	return now.Sub(time.Unix(r.TryAt, 0)) < backoffFor(r.Fails, cfg)
}

// saveAttempt records a FAILED attempt: the same windows and the same `At` as before,
// with the retry bookkeeping advanced. Writing it is what makes the backoff hold across
// processes — `gtmux serve`, the menu-bar app and the CLI each call Get from their own
// process and share nothing but this file.
func saveAttempt(cached Report, now time.Time) {
	cached.TryAt = now.Unix()
	cached.Fails++
	save(cached)
}

// withCodex returns the last good snapshot (omitting expired cached windows)
// with Codex's windows grafted on, which is the best answer available when
// Claude's command did not run.
func withCodex(cached Report, _ bool, cfg Config, now time.Time) (Report, bool) {
	cx, codexRecent := codexReadFn(now)
	kept := filterExpiredWindows(othersThan("codex", cached.Windows), cached.At, now)
	if len(cx) == 0 {
		// No live Codex window — drop stale cached Codex rows and expired cached
		// windows, while still reporting when Codex recently rolled over.
		cached.Windows = kept
		cached.Warn = warnOf(kept, cfg.WarnPct)
		cached.Unknown = unknownPlansFrom(false, codexRecent)
		return cached, len(cached.Windows) > 0 || len(cached.Unknown) > 0
	}
	merged := append(kept, cx...)
	return Report{
		Windows: merged, At: cached.At, Warn: warnOf(merged, cfg.WarnPct),
		TryAt: cached.TryAt, Fails: cached.Fails, Unknown: unknownPlansFrom(true, codexRecent),
	}, true
}

// unknownPlansFrom turns a single codexRead result into the UnknownPlan slice
// without re-scanning all historical Codex rollout files.
func unknownPlansFrom(hasCodex, codexRecent bool) []UnknownPlan {
	if hasCodex || !codexRecent {
		return nil
	}
	return []UnknownPlan{{Agent: "codex", Reason: "rolled-over"}}
}

// unknownPlans lists the agents whose plan could not be read, when that absence is
// worth reporting. Only Codex has a passive source today, so only Codex can go quiet
// this way; Claude's route either answers or fails loudly.
func unknownPlans(hasCodex bool, now time.Time) []UnknownPlan {
	if hasCodex || !codexUnknown(now) {
		return nil
	}
	return []UnknownPlan{{Agent: "codex", Reason: "rolled-over"}}
}

// warnOf returns the first weekly window at/over the warn threshold ("" = fine).
// Session (5h) windows are excluded — they reset hourly, so a high session % is
// normal and not a plan-exhaustion signal.
//
// The label carries the agent for anything but Claude ("codex week"), so a
// warning names WHOSE plan is tight. That matters where it is acted on: the
// spawn preflight suggests a cheaper model, and a suggestion drawn from the
// other agent's plan is advice about the wrong thing.
// othersThan returns the windows that do NOT belong to one agent — used to graft
// a fresh reading onto a cached snapshot without duplicating that agent's rows.
func othersThan(agent string, wins []Window) []Window {
	out := make([]Window, 0, len(wins))
	for _, w := range wins {
		if w.Agent != agent {
			out = append(out, w)
		}
	}
	return out
}

// qualify prefixes a window label with whose plan it is.
//
// EVERY window carries it, the first agent's included. Leaving one bare reads as
// the general case with a special case beside it — "session 10%" next to "codex
// session 0%" invites exactly the guess that the first one is everyone's. A label
// is the only thing most renderers show, so the label is where this has to be
// true, not just the `Agent` field a shipped client does not know about.
func qualify(agent, label string) string {
	if agent == "" || strings.HasPrefix(label, agent+" ") {
		return label
	}
	return agent + " " + label
}

func warnOf(wins []Window, warnPct int) string {
	for _, w := range wins {
		if warnsAt(w, warnPct) {
			return w.Label + " " + itoa(w.PctUsed) + "%"
		}
	}
	return ""
}

func save(r Report) {
	if err := state.MkdirAll(state.Dir(), 0o755); err != nil {
		return
	}
	b, _ := json.Marshal(r)
	_ = state.WritePrivateFile(cachePath(), b)
}

// runAndParse executes the command (via the login shell so an env-prefixed
// string like `HTTPS_PROXY=… claude -p /usage` works) and parses its stdout.
//
// BOUNDED, because this spawns a real agent session: a healthy `/usage` answers in
// about ten seconds, and one that never answers used to be waited on forever, with
// the next poll starting another beside it. `CommandContext` + `WaitDelay` is enough
// here — unlike the abandon-the-process dance in `radar.boundedOutput`, which exists
// for a `ps` that can wedge UNKILLABLY in an uninterruptible kernel read. A hung
// `claude` is an ordinary userland process and dies when told.
func runAndParse(command string, cfg Config, now time.Time) ([]Window, error) {
	dir, err := probeDir()
	if err != nil {
		return nil, err // never in the caller's directory: see probeDir
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout(cfg))
	defer cancel()
	cmd := exec.CommandContext(ctx, loginShell(), "-lc", agentenv.Wrap(command))
	cmd.Dir = dir
	// Return once the kill has been sent rather than waiting on a child that is slow
	// to die, and on its grandchildren (the shell's `claude`) not at all.
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return parse(string(out), now), nil
}

// probeDir is where the limits command runs: an empty directory of gtmux's own.
//
// The command starts a real Claude Code session, and Claude Code looks through the
// directory it starts in. `gtmux serve` (a LaunchAgent) and the menu-bar app both run
// in "/", and so did every `claude -p /usage` they started: from the root of the disk
// it reached into the Photos library, Music, Calendars, Contacts, Downloads, Desktop
// and Documents, and macOS asked the user for each — in gtmux's name, since gtmux had
// started it (2026-10-04: 44 runs in three days, every request attributed to gtmux
// serve or the menu-bar app, 15 minutes apart). An empty directory gives it nothing to
// look through. When it cannot be made the command does not run, and the attempt counts
// as a failure for the backoff: an empty Dir means the caller's directory, which is the
// very thing this exists to avoid, and it used to be the fallback (%12, 2026-10-06).
func probeDir() (string, error) {
	d := state.StorePath("probe")
	if err := state.MkdirAll(d, 0o700); err != nil {
		return "", err
	}
	return d, nil
}

type lockState int

const (
	lockHeld lockState = iota
	lockBusy
	lockUnavailable
)

func refreshLockPath() string { return state.StorePath("limits.lock") }

// lockRefresh tries the refresh lock without waiting. lockBusy means another caller is
// refreshing; lockUnavailable means there is no lock to take at all.
func lockRefresh() (unlock func(), st lockState) {
	if err := state.MkdirAll(state.Dir(), 0o755); err != nil {
		return nil, lockUnavailable
	}
	f, err := state.OpenFile(refreshLockPath(), os.O_CREATE|os.O_RDWR, 0o644)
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

// waitForRefresh returns once the refresh that holds the lock has ended.
func waitForRefresh() {
	f, err := state.OpenFile(refreshLockPath(), os.O_RDWR, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX) == nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	}
}

// commandTimeout bounds one run, defaulting when unset so a zero-valued Config (or an
// old cached one) never means "no timeout".
func commandTimeout(cfg Config) time.Duration {
	s := cfg.TimeoutSec
	if s <= 0 {
		s = DefaultConfig.TimeoutSec
	}
	return time.Duration(s) * time.Second
}

// loginShell is the shell the limits command runs through.
//
// NOT `/bin/sh`, which is what this used and is why it failed under launchd. On
// macOS /bin/sh is bash in POSIX mode, and a POSIX login shell reads /etc/profile
// and ~/.profile ONLY — never ~/.bash_profile or ~/.bashrc, which is where a
// user's PATH addition actually lives. Measured on this machine: `claude` sits in
// ~/.local/bin, added by .bashrc/.zprofile; `sh -lc 'command -v claude'` cannot
// find it and `bash -lc` can. So `gtmux serve` — a LaunchAgent whose own PATH is
// /usr/bin:/bin:/usr/sbin:/sbin — could never run the command at all, and the
// subscription windows on every remote surface were only ever as fresh as the last
// time someone ran the CLI by hand.
//
// $SHELL is set even under launchd (verified on the running daemon), so it is the
// right answer. /bin/bash is the fallback because it reads strictly more startup
// files than /bin/sh, and an unusable $SHELL should not cost the feature.
func loginShell() string {
	if s := os.Getenv("SHELL"); s != "" {
		if fi, err := os.Stat(s); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return s
		}
	}
	return "/bin/bash"
}

// itoa avoids importing strconv for one int.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
