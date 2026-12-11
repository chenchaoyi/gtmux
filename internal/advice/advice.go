// The ADVICE LEDGER (hq-counsel): what HQ proposed, and what became of it.
//
// Why this exists at all. The supervisor's other ledgers record what it KNOWS (the
// knowledge base), what it DISPATCHED (tasks), and what it SAW (events). None of them
// record what it ADVISED. Without that number neither the commander nor HQ can answer the
// question that decides whether a chief of staff is worth having: is its judgement getting
// better, and is it still speaking up at all? A supervisor that has quietly stopped
// offering a view looks, in every other ledger, exactly like one that has nothing to say.
//
// Shape, borrowed from the knowledge ledger because the reasons are the same: append-only
// JSONL, one operation per line, folded into a live set at read time. An outcome never
// edits the advice it belongs to; it is its own record, so the history of a reversal
// survives. Writes are gated to the HQ home, like knowledge mutations: this is the
// supervisor's own record of its own work, and the commander is never asked to file
// anything.
package advice

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

// schemaV is stamped on every record.
const schemaV = 1

// Operations.
const (
	opGive = "give"
	opMark = "mark"
)

// Outcomes. An advice with none of these is still open.
const (
	// Taken: the commander did what was advised, or changed course because of it.
	Taken = "taken"
	// Declined: they considered it and went another way. Their own words are kept when
	// they gave them, because the reason is the part worth reading later.
	Declined = "declined"
	// Moot: events settled it before the commander did. Neither a hit nor a miss, and
	// counting it as either would bend the tally.
	Moot = "moot"
	// Omission: a verified silent miss where HQ skipped/throttled/suppressed an alert
	// and the commander had to intervene or a silent spot-check uncovered real harm.
	Omission = "omission"
)

// Preventable harm tiers (Proactive HQ Phase 5 / SilentEvo).
const (
	HarmLow    = "low"
	HarmMedium = "medium"
	HarmHigh   = "high"

	HarmWeightLow    = 1
	HarmWeightMedium = 3
	HarmWeightHigh   = 10
)

// NormalizeHarmTier canonicalizes a harm tier string. Empty input returns "".
// Unknown non-empty values return "" alongside ok=false.
func NormalizeHarmTier(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return "", true
	case HarmLow:
		return HarmLow, true
	case HarmMedium:
		return HarmMedium, true
	case HarmHigh:
		return HarmHigh, true
	default:
		return "", false
	}
}

// EffectiveHarmTier maps unset or unknown harm tiers to HarmMedium.
func EffectiveHarmTier(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case HarmLow:
		return HarmLow
	case HarmHigh:
		return HarmHigh
	default:
		return HarmMedium
	}
}

// HarmWeight returns the preventable-harm weight for a tier (low=1, medium=3, high=10).
func HarmWeight(s string) int {
	switch EffectiveHarmTier(s) {
	case HarmLow:
		return HarmWeightLow
	case HarmHigh:
		return HarmWeightHigh
	default:
		return HarmWeightMedium
	}
}

// Bounds. They refuse loudly rather than truncate: a half-recorded piece of advice is
// worse than none, because it reads as complete.
const (
	whatMax  = 400
	whyMax   = 600
	aboutMax = 200
	wordsMax = 600
)

// record is one line of the ledger.
type record struct {
	V  int    `json:"v"`
	Op string `json:"op"`
	ID string `json:"id"`
	At int64  `json:"at"`
	// give
	What     string `json:"what,omitempty"`
	Why      string `json:"why,omitempty"`
	About    string `json:"about,omitempty"`
	HarmTier string `json:"harmTier,omitempty"`
	// mark
	Outcome string `json:"outcome,omitempty"`
	Words   string `json:"words,omitempty"`
}

// Advice is one folded piece of advice with whatever became of it.
type Advice struct {
	ID       string `json:"id"`
	At       int64  `json:"at"`
	What     string `json:"what"`
	Why      string `json:"why,omitempty"`
	About    string `json:"about,omitempty"`
	HarmTier string `json:"harmTier,omitempty"`
	Outcome  string `json:"outcome,omitempty"`
	Words    string `json:"words,omitempty"`
	MarkAt   int64  `json:"markedAt,omitempty"`
}

// Open reports whether this advice is still waiting on an outcome.
func (a Advice) Open() bool { return a.Outcome == "" }

// Dir is where the ledger lives: beside the knowledge base, inside HQ's home.
func Dir() string { return state.HQHome() }

// Path is the ledger file.
func Path() string { return filepath.Join(Dir(), "advice.jsonl") }

func lockPath() string { return filepath.Join(Dir(), ".advice.lock") }

func withAdviceLock(fn func() error) error {
	if err := state.MkdirAll(Dir(), 0o700); err != nil {
		return err
	}
	f, err := state.OpenFile(lockPath(), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return fn()
}

func normalizeDirPath(p string) string {
	if p == "" {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return filepath.Clean(r)
	}
	return filepath.Clean(p)
}

// FromHQHome reports whether this process is running as the supervisor inside
// HQ's home directory or any subdirectory beneath it, normalizing symlinks so
// logical and physical paths agree.
func FromHQHome() bool {
	cwd, err := os.Getwd()
	if err != nil {
		return false
	}
	home := normalizeDirPath(state.HQHome())
	cur := normalizeDirPath(cwd)
	if home == "" || cur == "" {
		return false
	}
	return cur == home || strings.HasPrefix(cur, home+string(filepath.Separator))
}

// read returns every record in order, skipping lines that do not parse (a truncated write
// must not take the whole ledger down with it).
func read() ([]record, error) {
	f, err := os.Open(Path())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []record
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r record
		if json.Unmarshal([]byte(line), &r) != nil || r.ID == "" {
			continue
		}
		out = append(out, r)
	}
	return out, sc.Err()
}

// append writes one record.
func appendRecord(r record) error {
	if err := state.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	f, err := state.OpenFile(Path(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return err
}

// fold turns the operation log into the live set, oldest first.
func fold(rs []record) []Advice {
	byID := map[string]*Advice{}
	var order []string
	for _, r := range rs {
		switch r.Op {
		case opGive:
			if _, seen := byID[r.ID]; !seen {
				order = append(order, r.ID)
			}
			byID[r.ID] = &Advice{ID: r.ID, At: r.At, What: r.What, Why: r.Why, About: r.About, HarmTier: r.HarmTier}
		case opMark:
			if a, ok := byID[r.ID]; ok {
				// The LAST mark wins: the commander is allowed to change their mind,
				// and the earlier record stays in the log as history.
				a.Outcome, a.Words, a.MarkAt = r.Outcome, r.Words, r.At
			}
		}
	}
	out := make([]Advice, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	return out
}

// List returns every piece of advice, oldest first.
func List() ([]Advice, error) {
	rs, err := read()
	if err != nil {
		return nil, err
	}
	return fold(rs), nil
}

// nextID is the next free short id: a1, a2, … Short because HQ types it by hand when it
// marks an outcome, and a uuid there would be a transcription error waiting to happen.
func nextID(live []Advice) string {
	max := 0
	for _, a := range live {
		var n int
		if _, err := fmt.Sscanf(a.ID, "a%d", &n); err == nil && n > max {
			max = n
		}
	}
	return fmt.Sprintf("a%d", max+1)
}

// Give records a piece of advice and returns its id.
func Give(what, why, about string, now int64) (string, error) {
	return GiveWithHarm(what, why, about, "", now)
}

// ErrInvalidInput flags caller validation failures (missing fields, unknown mode/harm,
// or byte-limit violations) so HTTP handlers can distinguish 400 from 500 storage errors.
var ErrInvalidInput = errors.New("advice: invalid input")

func validateGiveInputs(what, why, about, harmTier string) (string, string, string, string, error) {
	what, why, about = strings.TrimSpace(what), strings.TrimSpace(why), strings.TrimSpace(about)
	if what == "" {
		return "", "", "", "", fmt.Errorf("%w: nothing to record (say what you advised)", ErrInvalidInput)
	}
	if len(what) > whatMax {
		return "", "", "", "", fmt.Errorf("%w: what is %d bytes, over the %d limit", ErrInvalidInput, len(what), whatMax)
	}
	if len(why) > whyMax {
		return "", "", "", "", fmt.Errorf("%w: why is %d bytes, over the %d limit", ErrInvalidInput, len(why), whyMax)
	}
	if len(about) > aboutMax {
		return "", "", "", "", fmt.Errorf("%w: about is %d bytes, over the %d limit", ErrInvalidInput, len(about), aboutMax)
	}
	normHarm, ok := NormalizeHarmTier(harmTier)
	if !ok {
		return "", "", "", "", fmt.Errorf("%w: unknown harm tier %q (low | medium | high)", ErrInvalidInput, harmTier)
	}
	return what, why, about, normHarm, nil
}

func giveWithHarmLocked(what, why, about, normHarm string, now int64) (string, error) {
	live, err := List()
	if err != nil {
		return "", err
	}
	id := nextID(live)
	return id, appendRecord(record{V: schemaV, Op: opGive, ID: id, At: now, What: what, Why: why, About: about, HarmTier: normHarm})
}

// GiveWithHarm records a piece of advice tagged with an optional harm tier (low|medium|high).
func GiveWithHarm(what, why, about, harmTier string, now int64) (string, error) {
	what, why, about, normHarm, err := validateGiveInputs(what, why, about, harmTier)
	if err != nil {
		return "", err
	}
	var id string
	err = withAdviceLock(func() error {
		var gerr error
		id, gerr = giveWithHarmLocked(what, why, about, normHarm, now)
		return gerr
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// RecordOmission logs a verified silent omission (HQ skipped, throttled, or missed an
// issue that later caused user intervention or failed a silent spot-check). It uses the
// existing append-only give+mark ledger format for full backward compatibility.
func RecordOmission(what, why, about, harmTier string, now int64) (string, error) {
	what, why, about, normHarm, err := validateGiveInputs(what, why, about, harmTier)
	if err != nil {
		return "", err
	}
	if about != "" {
		about = strings.ToLower(about)
	}
	var id string
	err = withAdviceLock(func() error {
		var gerr error
		id, gerr = giveWithHarmLocked(what, why, about, normHarm, now)
		if gerr != nil {
			return gerr
		}
		return appendRecord(record{V: schemaV, Op: opMark, ID: id, At: now, Outcome: Omission, Words: why})
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// MarkIfOpen atomically marks an advice entry only if it is currently open under
// the ledger lock, preventing TOCTOU races from duplicating marks or overwriting
// a concurrent Taken/Declined verdict with Moot.
func MarkIfOpen(id, outcome, words string, now int64) (bool, error) {
	switch outcome {
	case Taken, Declined, Moot, Omission:
	default:
		return false, fmt.Errorf("%w: unknown outcome %q (taken | declined | moot | omission)", ErrInvalidInput, outcome)
	}
	words = strings.TrimSpace(words)
	if len(words) > wordsMax {
		return false, fmt.Errorf("%w: their words are %d bytes, over the %d limit", ErrInvalidInput, len(words), wordsMax)
	}
	marked := false
	err := withAdviceLock(func() error {
		live, err := List()
		if err != nil {
			return err
		}
		for _, a := range live {
			if a.ID == id {
				if !a.Open() {
					return nil
				}
				if err := appendRecord(record{V: schemaV, Op: opMark, ID: id, At: now, Outcome: outcome, Words: words}); err != nil {
					return err
				}
				marked = true
				return nil
			}
		}
		return fmt.Errorf("advice: no advice called %q", id)
	})
	return marked, err
}

// Mark records what became of one piece of advice.
func Mark(id, outcome, words string, now int64) error {
	switch outcome {
	case Taken, Declined, Moot, Omission:
	default:
		return fmt.Errorf("advice: unknown outcome %q (taken | declined | moot | omission)", outcome)
	}
	words = strings.TrimSpace(words)
	if len(words) > wordsMax {
		return fmt.Errorf("advice: their words are %d bytes, over the %d limit", len(words), wordsMax)
	}
	return withAdviceLock(func() error {
		live, err := List()
		if err != nil {
			return err
		}
		found := false
		for _, a := range live {
			if a.ID == id {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("advice: no advice called %q", id)
		}
		return appendRecord(record{V: schemaV, Op: opMark, ID: id, At: now, Outcome: outcome, Words: words})
	})
}

// Tally is the count over a window: the answer to "am I still advising, and is any of it
// landing".
type Tally struct {
	SinceSec  int64 `json:"sinceSec,omitempty"`
	Given     int   `json:"given"`
	Taken     int   `json:"taken"`
	Declined  int   `json:"declined"`
	Moot      int   `json:"moot"`
	Open      int   `json:"open"`
	Omissions int   `json:"omissions,omitempty"`
}

// TakenRate is taken over the advice that got an answer either way. Advice still open, and
// advice overtaken by events, are not in the denominator: neither one is a verdict on the
// judgement behind it.
func (t Tally) TakenRate() (float64, bool) {
	d := t.Taken + t.Declined
	if d == 0 {
		return 0, false
	}
	return float64(t.Taken) / float64(d), true
}

// Count tallies the advice given at or after `since` (0 = all of it).
func Count(live []Advice, since int64) Tally {
	t := Tally{SinceSec: since}
	for _, a := range live {
		if since > 0 && a.At < since {
			continue
		}
		t.Given++
		switch a.Outcome {
		case Taken:
			t.Taken++
		case Declined:
			t.Declined++
		case Moot:
			t.Moot++
		case Omission:
			t.Omissions++
		default:
			t.Open++
		}
	}
	return t
}

// Recent returns the newest n first, for a listing.
func Recent(live []Advice, n int, openOnly bool) []Advice {
	var out []Advice
	for _, a := range live {
		if openOnly && !a.Open() {
			continue
		}
		out = append(out, a)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At > out[j].At })
	if n > 0 && len(out) > n {
		out = out[:n]
	}
	return out
}

// ParseSince turns "30d" / "12h" / "all" into a unix second floor.
func ParseSince(s string, now int64) (int64, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" || s == "all" {
		return 0, nil
	}
	var n int
	var unit rune
	if _, err := fmt.Sscanf(s, "%d%c", &n, &unit); err != nil || n <= 0 {
		return 0, fmt.Errorf("advice: cannot read a window from %q (try 30d, 12h, or all)", s)
	}
	switch unit {
	case 'd':
		return now - int64(n)*86400, nil
	case 'h':
		return now - int64(n)*3600, nil
	default:
		return 0, fmt.Errorf("advice: unknown unit %q in %q (d or h)", string(unit), s)
	}
}

// ThrottleMinDecided / ThrottleRateFloor govern the automatic acceptance-rate
// circuit breaker, and GraduateMinDecided / GraduateRateFloor govern L2-to-L3
// autonomy graduation proposals (docs/design/PROACTIVE-HQ.md):
//   - >= 5 decided outcomes with < 30% acceptance → ShouldThrottle
//   - >= 5 decided outcomes with >= 85% acceptance → EligibleForL3 (prompt user, never silent)
//
// Phase 5 (SilentEvo) adds:
//   - Dual-Window Hold Gate: compare recent 7d short window (>=3 decided) vs long window;
//     hold policy flips when short and long windows disagree in direction.
//   - High-harm conservative floor: predominantly high-harm categories require >=8 decided
//     and <20% acceptance before throttling.
//   - Silent omission recovery: a recent verified omission un-throttles a category
//     (ThrottleRecovered = true) and blocks L3 graduation.
const (
	ThrottleMinDecided         = 5
	ThrottleRateFloor          = 0.30
	GraduateMinDecided         = 5
	GraduateRateFloor          = 0.85
	HighHarmThrottleMinDecided = 8
	HighHarmThrottleRateFloor  = 0.20

	DualWindowShortSec         int64 = 7 * 86400
	DualWindowMinShortDecided        = 3
	DualWindowThrottleDisagree       = 0.45
	DualWindowGraduateDisagree       = 0.70
	OmissionRecoveryWindowSec  int64 = 14 * 86400

	HoldStateHold            = "hold"
	HoldStateChangeThrottle  = "change_throttle"
	HoldStateChangeGraduate  = "change_graduate"
	HoldStateRecoverOmission = "recover_omission"
)

// AboutStats summarizes advice acceptance, preventable harm weights, silent omissions,
// and Dual-Window Hold Gate decisions for a single normalized `About` category.
type AboutStats struct {
	About              string  `json:"about"`
	Given              int     `json:"given"`
	Taken              int     `json:"taken"`
	Declined           int     `json:"declined"`
	Moot               int     `json:"moot"`
	Open               int     `json:"open"`
	Omissions          int     `json:"omissions,omitempty"`
	HighHarmOmissions  int     `json:"highHarmOmissions,omitempty"`
	HarmPrevented      int     `json:"harmPrevented,omitempty"`
	HarmMissed         int     `json:"harmMissed,omitempty"`
	HarmWeightedRate   float64 `json:"harmWeightedRate,omitempty"`
	TakenRate          float64 `json:"takenRate,omitempty"`
	ShortTakenRate     float64 `json:"shortTakenRate,omitempty"`
	LongTakenRate      float64 `json:"longTakenRate,omitempty"`
	HasRate            bool    `json:"hasRate,omitempty"`
	ShouldThrottle     bool    `json:"shouldThrottle,omitempty"`
	EligibleForL3      bool    `json:"eligibleForL3,omitempty"`
	ThrottleRecovered  bool    `json:"throttleRecovered,omitempty"`
	HoldState          string  `json:"holdState,omitempty"`
	HoldReason         string  `json:"holdReason,omitempty"`
	UserOverride       string  `json:"userOverride,omitempty"`
	UserOverrideReason string  `json:"userOverrideReason,omitempty"`
	EffectiveMode      string  `json:"effectiveMode,omitempty"`
}

// StatsByAbout aggregates advice acceptance grouped by normalized About (empty
// collapses into "general"), sorted by ShouldThrottle first then total volume.
func StatsByAbout(live []Advice, since int64) []AboutStats {
	return StatsByAboutAt(live, 0, since)
}

// StatsByAboutAt evaluates per-category calibration anchored at `now` (unix seconds).
// When `now <= 0`, the latest advice timestamp in `live` is used as the reference clock
// so pure tests with synthetic timestamps remain deterministic.
func StatsByAboutAt(live []Advice, now, since int64) []AboutStats {
	refNow := now
	if refNow <= 0 {
		for _, a := range live {
			if a.At > refNow {
				refNow = a.At
			}
			if a.MarkAt > refNow {
				refNow = a.MarkAt
			}
		}
	}
	shortFloor := refNow - DualWindowShortSec
	omissionFloor := refNow - OmissionRecoveryWindowSec

	type catAccum struct {
		st                     AboutStats
		declinedHarm           int
		highHarmDecided        int
		shortTaken             int
		shortDeclined          int
		recentOmissions        int
		recentHighHarmOmission int
		latestOmissionAt       int64
		latestDeclinedAt       int64
	}

	byCat := map[string]*catAccum{}
	for _, a := range live {
		if since > 0 && a.At < since {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(a.About))
		if key == "" {
			key = "general"
		}
		acc, ok := byCat[key]
		if !ok {
			acc = &catAccum{st: AboutStats{About: key}}
			byCat[key] = acc
		}
		st := &acc.st
		st.Given++
		w := HarmWeight(a.HarmTier)
		effTier := EffectiveHarmTier(a.HarmTier)
		eventAt := a.At
		if a.MarkAt > eventAt {
			eventAt = a.MarkAt
		}
		inShort := refNow <= 0 || a.At >= shortFloor
		inOmissionWin := refNow <= 0 || eventAt >= omissionFloor

		switch a.Outcome {
		case Taken:
			st.Taken++
			st.HarmPrevented += w
			if effTier == HarmHigh {
				acc.highHarmDecided++
			}
			if inShort {
				acc.shortTaken++
			}
		case Declined:
			st.Declined++
			acc.declinedHarm += w
			if effTier == HarmHigh {
				acc.highHarmDecided++
			}
			if inShort {
				acc.shortDeclined++
			}
			if eventAt > acc.latestDeclinedAt {
				acc.latestDeclinedAt = eventAt
			}
		case Moot:
			st.Moot++
		case Omission:
			st.Omissions++
			st.HarmMissed += w
			if effTier == HarmHigh {
				st.HighHarmOmissions++
			}
			if inOmissionWin {
				acc.recentOmissions++
				if effTier == HarmHigh {
					acc.recentHighHarmOmission++
				}
			}
			if eventAt > acc.latestOmissionAt {
				acc.latestOmissionAt = eventAt
			}
		default:
			st.Open++
		}
	}

	out := make([]AboutStats, 0, len(byCat))
	for _, acc := range byCat {
		st := &acc.st
		decided := st.Taken + st.Declined
		shortDecided := acc.shortTaken + acc.shortDeclined
		if decided > 0 {
			st.TakenRate = float64(st.Taken) / float64(decided)
			st.LongTakenRate = st.TakenRate
			st.HasRate = true
			if harmDenom := st.HarmPrevented + acc.declinedHarm; harmDenom > 0 {
				st.HarmWeightedRate = float64(st.HarmPrevented) / float64(harmDenom)
			}
		}
		if shortDecided > 0 {
			st.ShortTakenRate = float64(acc.shortTaken) / float64(shortDecided)
		}

		// Determine whether the category is predominantly high-harm.
		highHarmDominant := decided > 0 && acc.highHarmDecided*2 >= decided

		// Check if a verified recent omission should override throttling and block L3.
		hasOmissionRecovery := acc.recentHighHarmOmission > 0 ||
			acc.recentOmissions >= 2 ||
			(acc.recentOmissions > 0 && acc.latestOmissionAt > acc.latestDeclinedAt)

		wouldThrottle := decided >= ThrottleMinDecided && st.TakenRate < ThrottleRateFloor
		wouldGraduate := decided >= GraduateMinDecided && st.TakenRate >= GraduateRateFloor

		switch {
		case wouldThrottle:
			if hasOmissionRecovery {
				st.ShouldThrottle = false
				st.ThrottleRecovered = true
				st.HoldState = HoldStateRecoverOmission
				if acc.recentHighHarmOmission > 0 {
					st.HoldReason = "high-harm-omission-guard"
				} else {
					st.HoldReason = "omission-recovery"
				}
			} else if highHarmDominant && (decided < HighHarmThrottleMinDecided || st.TakenRate >= HighHarmThrottleRateFloor) {
				st.ShouldThrottle = false
				st.HoldState = HoldStateHold
				st.HoldReason = "high-harm-conservative-floor"
			} else if shortDecided >= DualWindowMinShortDecided && st.ShortTakenRate >= DualWindowThrottleDisagree {
				st.ShouldThrottle = false
				st.HoldState = HoldStateHold
				st.HoldReason = "short-long-disagree"
			} else {
				st.ShouldThrottle = true
				st.HoldState = HoldStateChangeThrottle
				st.HoldReason = "windows-agree"
			}
		case wouldGraduate:
			if acc.recentOmissions > 0 || st.HighHarmOmissions > 0 {
				st.EligibleForL3 = false
				st.HoldState = HoldStateHold
				st.HoldReason = "recent-omission-guard"
			} else if shortDecided >= DualWindowMinShortDecided && st.ShortTakenRate < DualWindowGraduateDisagree {
				st.EligibleForL3 = false
				st.HoldState = HoldStateHold
				st.HoldReason = "short-long-disagree"
			} else {
				st.EligibleForL3 = true
				st.HoldState = HoldStateChangeGraduate
				st.HoldReason = "windows-agree"
			}
		default:
			st.HoldState = HoldStateHold
			if decided < ThrottleMinDecided {
				st.HoldReason = "insufficient-samples"
			} else {
				st.HoldReason = "within-band"
			}
		}

		st.EffectiveMode = computeEffectiveMode(*st)
		out = append(out, *st)
	}
	sortAboutStats(out)
	return out
}

// CalibrationReport partitions advice categories across Phase 4–5 calibration actions.
type CalibrationReport struct {
	Throttled []string
	Eligible  []string
	Recovered []string
	Held      []string
}

// CalibrationSummaryExtended extracts sorted category lists for throttling, L3 graduation
// proposals, omission-driven throttle recovery, and active dual-window holds.
func CalibrationSummaryExtended(stats []AboutStats) CalibrationReport {
	var rep CalibrationReport
	for _, st := range stats {
		switch {
		case st.ShouldThrottle && st.UserOverride != OverrideQuiet:
			rep.Throttled = append(rep.Throttled, st.About)
		case st.ThrottleRecovered:
			rep.Recovered = append(rep.Recovered, st.About)
		case st.EligibleForL3:
			rep.Eligible = append(rep.Eligible, st.About)
		case st.HoldState == HoldStateHold && (st.HoldReason == "short-long-disagree" || st.HoldReason == "high-harm-conservative-floor" || st.HoldReason == "recent-omission-guard"):
			rep.Held = append(rep.Held, st.About)
		}
	}
	sort.Strings(rep.Throttled)
	sort.Strings(rep.Eligible)
	sort.Strings(rep.Recovered)
	sort.Strings(rep.Held)
	return rep
}

// CalibrationSummary extracts sorted category names that should be throttled or
// are eligible for an explicit L2-to-L3 autonomy graduation proposal.
func CalibrationSummary(stats []AboutStats) (throttled, eligible []string) {
	rep := CalibrationSummaryExtended(stats)
	return rep.Throttled, rep.Eligible
}

// OpenOlderThan returns open advice recorded at or before cutoff (unix seconds),
// oldest first, for horizon open-loop audits.
func OpenOlderThan(live []Advice, cutoff int64) []Advice {
	var out []Advice
	for _, a := range live {
		if a.Open() && a.At <= cutoff {
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

// Now is the clock, a var so tests can pin it.
var Now = func() int64 { return time.Now().Unix() }
