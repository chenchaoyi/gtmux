// The HQ self-check sensor (hq-attention-system §8): gtmux SENSES, LLM-free in the
// serve slow-tick, when HQ should run a self-maintenance pass and raises a
// `self-check` control record into the feed. HQ (the LLM) does the actual review and
// cleanup on its OWN artifacts and briefs only on real action — gtmux never runs the
// cleanup itself (no LLM in the timing loop; the split of §5). Deliberately
// infrequent: rate-limited to ≤ 1/h, and the expensive condition reads happen only
// after the cheap rate-limit gate passes.
package hq

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/advice"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/hqsurface"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/knowledge"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/sessionpolicy"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// Self-check timing (seconds) — deliberately coarse (design §8.2).
const (
	selfCheckMinInterval = 60 * 60      // rate limit: at most one self-check per hour
	selfCheckIdleQuiet   = 2 * 60 * 60  // "no attention needed" window (resting user)
	selfCheckIdleSince   = 12 * 60 * 60 // and this long since the last self-check
	selfCheckDailyFloor  = 24 * 60 * 60 // a daily pass no matter what
	selfCheckLedgerCap   = 200          // open-ledger threshold that triggers immediately
)

func selfCheckAtPath() string { return state.StorePath("hq-feed", "last-self-check") }

func readSelfCheckAt() int64 {
	n, _ := strconv.ParseInt(state.ReadMarker(selfCheckAtPath()), 10, 64)
	return n
}

func writeSelfCheckAt(now int64) {
	_ = state.WriteInt64Marker(selfCheckAtPath(), now)
}

// shouldSelfCheck is the pure decision (design §8.2), testable without tmux/disk. It
// assumes the caller wants a decision now; the rate limit (≤ 1/h) is enforced here so
// the test covers it. Precedence once past the rate limit: a THRESHOLD trip fires
// immediately; else a DAILY floor; else the IDLE (resting-user) trigger.
func shouldSelfCheck(now, lastCheck int64, recentAttention bool, openLedger int, journalOver, cursorGap bool) (bool, string) {
	if now-lastCheck < selfCheckMinInterval {
		return false, "" // rate limited
	}
	if openLedger > selfCheckLedgerCap || journalOver || cursorGap {
		return true, "threshold"
	}
	if now-lastCheck >= selfCheckDailyFloor {
		return true, "daily"
	}
	// Idle: nothing needed the user's attention for a while AND it's been long enough.
	if !recentAttention && now-lastCheck >= selfCheckIdleSince {
		return true, "idle"
	}
	return false, ""
}

// recentAttentionEvent reports whether any notable-or-important event landed in the
// last idle-quiet window — the LLM-free proxy for "the user was recently pinged".
//
// gtmux's OWN control records are excluded: a self-check trigger is notable-severity and
// now lands in the journal, so counting it would mean each raised self-check suppressed
// the next one's idle condition for two hours — the sensor silencing itself.
func recentAttentionEvent(now int64) bool {
	for _, r := range events.Read(selfCheckIdleQuiet, now) {
		if !sessionpolicy.ObserveEvent(r.Pane, r.Agent, r.AgentSession, r.Client, r.Ts, r.HomeID) {
			continue
		}
		if events.IsControl(r) {
			continue
		}
		if events.SeverityRank(r.Severity) >= events.SeverityRank(events.SevNotable) {
			return true
		}
	}
	return false
}

// selfCheckSensor raises a self-check trigger to HQ when due. It runs from the serve
// slow-tick; only with a live HQ (nothing to trigger otherwise), and the expensive
// condition reads run only after the cheap rate-limit gate passes.
func selfCheckSensor(now int64) {
	if inStartupCooldown(now) {
		return
	}
	pane := hqpane.Find()
	if pane == "" {
		return
	}
	lastCheck := readSelfCheckAt()
	if maintenanceRequestPending("self-check", lastCheck) {
		return
	}
	if now-lastCheck < selfCheckMinInterval {
		return // cheap rate-limit gate — skip the condition reads entirely
	}
	recentAttn := recentAttentionEvent(now)
	openLedger := len(dispatch.ListTasks())
	journalOver := events.OverCeiling()
	boardBytes, boardLines, boardOver := OversizeBoard()
	overCells, longestCell := OversizeBoardCells()
	_, gap := events.ReadSince(hqwake.Consumed())
	fire, reason := shouldSelfCheck(now, lastCheck, recentAttn, openLedger, journalOver, gap)
	if !fire && (boardOver || overCells > 0) {
		fire, reason = true, "threshold"
	}
	if !fire {
		return
	}
	writeSelfCheckAt(now)
	_ = state.Touch(maintenanceRequestVersionPath("self-check"))
	sev := events.SevNotable
	if journalOver || gap {
		sev = events.SevImportant // a broken log / cursor gap is a severe finding — surface it
	}
	// The knowledge lint rides the self-check: its summary is the hint, so HQ sees the
	// base's health in the same knock that asks it to tidy up. Read-only; an unreadable
	// ledger is simply no hint.
	var hints []string
	if rep, err := knowledge.Lint(now); err == nil {
		if s := rep.Summary(); s != "" {
			hints = append(hints, s)
		}
	}
	if boardHint := boardSelfCheckHint(boardBytes, boardLines, boardOver, overCells, longestCell); boardHint != "" {
		hints = append(hints, boardHint)
	}
	// Auto-expire standalone advices older than 7 days so obsolete one-off advice
	// never lingers indefinitely in the calibration ledger.
	_, _ = advice.ExpireStale(now, advice.DefaultAdviceTTLSec)
	// Bounded daily silent spot-check rides only on due self-checks to break
	// Selective Labels blindness on throttled categories and >=24h idle worker panes.
	var adviceStats []advice.AboutStats
	if liveAdvice, err := advice.List(); err == nil && len(liveAdvice) > 0 {
		adviceStats = advice.StatsByAboutAt(liveAdvice, now, now-distillCalibrationWindow)
		if overrides, err := advice.LoadOverrides(); err == nil && len(overrides) > 0 {
			adviceStats = advice.ApplyOverrides(adviceStats, overrides)
		}
	}
	if scHint := spotCheckSelfCheckHint(SelectSilentSpotChecks(adviceStats, radar.CachedAgents(), pane, now, SpotCheckDefaultBudget)); scHint != "" {
		hints = append(hints, scHint)
	}
	recentRecs := events.Read(2*60*60, now)
	if poHint := passiveOmissionSelfCheckHint(DetectPassiveOmissions(recentRecs, ExtractSuppressedAlerts(recentRecs), pane, DefaultPassiveOmissionWindowSec)); poHint != "" {
		hints = append(hints, poHint)
	}
	hint := strings.Join(hints, "; ")
	raiseMaintenance(pane, hqwake.ClassSelfCheck, hqsurface.ControlSelfCheck, "due ("+reason+")",
		"review feed/ledger/memory health, clean silently, brief only on real action",
		hint, sev, now)
}

// boardSelfCheckHint summarizes board budget issues for HQ's internal self-check pass
// so HQ trims long cells or handoff history itself instead of escalating routine cleanup.
func boardSelfCheckHint(boardBytes, boardLines int, boardOver bool, overCells, longestCell int) string {
	var parts []string
	if boardOver {
		parts = append(parts, fmt.Sprintf("board oversize (%dB, %d lines > %dB/%d lines): prune handoff log to <=10",
			boardBytes, boardLines, BoardByteBudget, BoardLineBudget))
	}
	if overCells > 0 {
		parts = append(parts, fmt.Sprintf("board has %d entries over %d chars (longest %d): keep conclusions on board.md and move details to notes/knowledge",
			overCells, BoardCellBudget, longestCell))
	}
	return strings.Join(parts, "; ")
}
