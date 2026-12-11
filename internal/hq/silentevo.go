// Proactive HQ Phase 5 (SilentEvo) deterministic decision primitives:
//  1. Value-of-Information (VoI) check & notify ranking (`EvaluateVoI`):
//     h_i = L(let go) - L(act), certifying zero preventable harm when the commander is
//     already actively focused on the target pane or already mitigating.
//  2. Small-budget daily silent spot-checks (`SelectSilentSpotChecks`):
//     breaks the Selective Labels permanent-blindness deadlock by deterministically
//     sampling throttled advice categories and silently idle active panes (`>=24h`) on
//     due self-check passes without pushing routine notifications.
//  3. Zero-interruption passive omission detection (`DetectPassiveOmissions`):
//     identifies panes where HQ skipped or suppressed an alert and the commander
//     subsequently stepped in manually within a bounded rescue window.
package hq

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/advice"
	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/radar"
)

const (
	// VoI decision bands (SilentEvo: certify_act / unresolved_inspect / certify_skip).
	VoIBandCertifyAct        = "certify_act"
	VoIBandUnresolvedInspect = "unresolved_inspect"
	VoIBandCertifySkip       = "certify_skip"

	// VoIActiveFocusSec is the idle ceiling below which a commander actively focused on
	// the target pane already sees the issue (preventable harm = 0).
	VoIActiveFocusSec int64 = 60

	// SpotCheckDefaultBudget bounds daily silent background spot-checks.
	SpotCheckDefaultBudget = 2
	SpotCheckMaxBudget     = 3
	// SpotCheckIdlePaneSec marks active non-HQ worker panes silently idle for >= 24h.
	SpotCheckIdlePaneSec int64 = 24 * 3600

	// DefaultPassiveOmissionWindowSec is the post-suppression window (30m) in which a
	// manual commander rescue counts as a passive omission signal.
	DefaultPassiveOmissionWindowSec int64 = 30 * 60
)

// VoIInput carries the deterministic state needed to estimate preventable harm
// h_i = L(let go) - L(act) and rank whether to act, inspect silently, or skip.
type VoIInput struct {
	HarmTier            string        // low | medium | high (empty defaults to medium)
	Presence            PresenceState // deep_focus | breakpoint | available | away
	UserFocusedOnTarget bool          // true when a human terminal client is focused on target pane
	FocusedIdleSec      int64         // seconds since last human input in target pane
	AlreadyMitigating   bool          // true when issue is already being resolved or user stepped in
	StaleMinutes        int           // how long the issue/pane has gone unattended
	Confidence          float64       // [0,1]; <=0 defaults to 1.0
	InterruptCost       float64       // optional explicit cost override (>0)
}

// VoIVerdict is the deterministic output of EvaluateVoI.
type VoIVerdict struct {
	PreventableHarm float64 `json:"preventableHarm"`
	InterruptCost   float64 `json:"interruptCost"`
	NetUtility      float64 `json:"netUtility"`
	Band            string  `json:"band"` // certify_act | unresolved_inspect | certify_skip
	Reason          string  `json:"reason"`
}

func defaultInterruptCost(p PresenceState) float64 {
	switch p {
	case PresenceDeepFocus:
		return 4.0
	case PresenceBreakpoint:
		return 0.6
	case PresenceAway:
		return 0.5
	default:
		return 1.5
	}
}

// EvaluateVoI computes preventable harm h_i = L(let go) - L(act) and classifies an
// intervention candidate into certify_act, unresolved_inspect, or certify_skip.
func EvaluateVoI(in VoIInput) VoIVerdict {
	cost := in.InterruptCost
	if cost <= 0 {
		cost = defaultInterruptCost(in.Presence)
	}
	if in.AlreadyMitigating {
		return VoIVerdict{
			PreventableHarm: 0,
			InterruptCost:   cost,
			NetUtility:      -cost,
			Band:            VoIBandCertifySkip,
			Reason:          "already-mitigating",
		}
	}
	if in.UserFocusedOnTarget && in.FocusedIdleSec >= 0 && in.FocusedIdleSec < VoIActiveFocusSec {
		return VoIVerdict{
			PreventableHarm: 0,
			InterruptCost:   cost,
			NetUtility:      -cost,
			Band:            VoIBandCertifySkip,
			Reason:          "user-actively-focused",
		}
	}

	conf := in.Confidence
	if conf <= 0 {
		conf = 1.0
	} else if conf < 0.1 {
		conf = 0.1
	} else if conf > 1.0 {
		conf = 1.0
	}

	escalation := 1.0
	if in.StaleMinutes > 0 {
		extra := float64(in.StaleMinutes) / 120.0
		if extra > 0.5 {
			extra = 0.5
		}
		escalation += extra
	}

	tier := advice.EffectiveHarmTier(in.HarmTier)
	harm := float64(advice.HarmWeight(tier)) * conf * escalation
	net := harm - cost

	switch {
	case net >= 2.0 || (tier == advice.HarmHigh && net > 0):
		return VoIVerdict{
			PreventableHarm: harm,
			InterruptCost:   cost,
			NetUtility:      net,
			Band:            VoIBandCertifyAct,
			Reason:          "high-preventable-harm",
		}
	case net >= -0.5:
		return VoIVerdict{
			PreventableHarm: harm,
			InterruptCost:   cost,
			NetUtility:      net,
			Band:            VoIBandUnresolvedInspect,
			Reason:          "borderline-inspect-silently",
		}
	default:
		return VoIVerdict{
			PreventableHarm: harm,
			InterruptCost:   cost,
			NetUtility:      net,
			Band:            VoIBandCertifySkip,
			Reason:          "low-net-utility",
		}
	}
}

// SpotCheckTarget is one bounded background verification target emitted on a due
// self-check pass. Silent is always true so spot-checks never push phone alerts unless
// HQ confirms medium or high preventable harm.
type SpotCheckTarget struct {
	Kind   string `json:"kind"` // throttled-category | silent-idle-pane
	Target string `json:"target"`
	Detail string `json:"detail"`
	Silent bool   `json:"silent"`
}

func daySeedHash(dayBucket int64, kind, key string) uint64 {
	sum := sha256.Sum256([]byte(fmt.Sprintf("gtmux-spotcheck:%d:%s:%s", dayBucket, kind, key)))
	return binary.BigEndian.Uint64(sum[:8])
}

// SelectSilentSpotChecks deterministically chooses up to `budget` (clamped to [0, 3])
// background audit targets for the UTC day of `now`:
//  1. Currently throttled advice categories (breaks Selective Labels permanent blindness).
//  2. Non-HQ worker panes silently idle for >= 24h (catches stalled work with no wake).
func SelectSilentSpotChecks(stats []advice.AboutStats, panes []radar.Pane, hqPaneID string, now int64, budget int) []SpotCheckTarget {
	if budget <= 0 {
		return nil
	}
	if budget > SpotCheckMaxBudget {
		budget = SpotCheckMaxBudget
	}
	dayBucket := now / 86400

	type candidate struct {
		priority int // 0 = throttled category, 1 = silent idle pane
		hash     uint64
		target   SpotCheckTarget
	}
	var cands []candidate
	seenCat := map[string]bool{}
	for _, st := range stats {
		if !st.ShouldThrottle || st.UserOverride == advice.OverrideQuiet || st.About == "" || seenCat[st.About] {
			continue
		}
		seenCat[st.About] = true
		cands = append(cands, candidate{
			priority: 0,
			hash:     daySeedHash(dayBucket, "cat", st.About),
			target: SpotCheckTarget{
				Kind:   "throttled-category",
				Target: st.About,
				Detail: fmt.Sprintf("throttled category %q (%d/%d taken) — silent background check for missed issues", st.About, st.Taken, st.Taken+st.Declined),
				Silent: true,
			},
		})
	}

	seenPane := map[string]bool{}
	for _, p := range panes {
		if p.PaneID == "" || p.PaneID == hqPaneID || seenPane[p.PaneID] {
			continue
		}
		if p.Status != "idle" || p.Errored || p.Since <= 0 || now <= p.Since {
			continue
		}
		idleSec := now - p.Since
		if idleSec < SpotCheckIdlePaneSec {
			continue
		}
		seenPane[p.PaneID] = true
		label := p.PaneID
		if p.Loc != "" {
			label = fmt.Sprintf("%s (%s)", p.Loc, p.PaneID)
		}
		cands = append(cands, candidate{
			priority: 1,
			hash:     daySeedHash(dayBucket, "pane", p.PaneID),
			target: SpotCheckTarget{
				Kind:   "silent-idle-pane",
				Target: p.PaneID,
				Detail: fmt.Sprintf("pane %s silently idle for %dh — verify no unclosed loop", label, idleSec/3600),
				Silent: true,
			},
		})
	}

	sort.Slice(cands, func(i, j int) bool {
		if cands[i].priority != cands[j].priority {
			return cands[i].priority < cands[j].priority
		}
		if cands[i].hash != cands[j].hash {
			return cands[i].hash < cands[j].hash
		}
		return cands[i].target.Target < cands[j].target.Target
	})

	if len(cands) > budget {
		cands = cands[:budget]
	}
	out := make([]SpotCheckTarget, 0, len(cands))
	for _, c := range cands {
		out = append(out, c.target)
	}
	return out
}

// spotCheckSelfCheckHint formats a bounded self-check hint for silent spot-check targets.
func spotCheckSelfCheckHint(targets []SpotCheckTarget) string {
	if len(targets) == 0 {
		return ""
	}
	parts := make([]string, 0, len(targets))
	for _, t := range targets {
		parts = append(parts, t.Kind+":"+t.Target)
	}
	return "spot-check (" + strings.Join(parts, ", ") + "; silent audit only — record `gtmux advice --omission` if real miss, never push unless medium/high harm)"
}

// SuppressedAlert describes a recent HQ skip, throttle, or notification suppression for
// passive omission cross-checking against subsequent human instructions.
type SuppressedAlert struct {
	Pane         string
	Category     string
	HarmTier     string
	Reason       string
	SuppressedAt int64
}

// PassiveOmission represents a zero-interruption omission signal detected when the
// commander manually intervened on a pane shortly after HQ suppressed an alert there.
type PassiveOmission struct {
	Pane             string `json:"pane"`
	Category         string `json:"category"`
	HarmTier         string `json:"harmTier"`
	SuppressedReason string `json:"suppressedReason,omitempty"`
	SuppressedAt     int64  `json:"suppressedAt"`
	IntervenedAt     int64  `json:"intervenedAt"`
	Summary          string `json:"summary,omitempty"`
}

func isRescueSignal(summary string) bool {
	s := strings.ToLower(strings.TrimSpace(summary))
	if s == "" {
		return false
	}
	cues := []string{
		"fix", "retry", "restart", "stuck", "failed", "error", "broken", "rollback", "revert", "why didn", "missed",
		"修复", "重试", "重启", "卡住", "失败", "报错", "回滚", "漏", "怎么没", "为什么没",
	}
	for _, cue := range cues {
		if strings.Contains(s, cue) {
			return true
		}
	}
	return false
}

// machineSendEntry records one landed HQ/agent `gtmux:audit:send` for filtering
// machine-dispatched prompts out of passive omission detection.
type machineSendEntry struct {
	ts    int64
	head  string
	actor string
}

func indexMachineSends(recs []events.Record) map[string][]machineSendEntry {
	byPane := map[string][]machineSendEntry{}
	for _, r := range recs {
		if r.Event != events.AuditEventSend || r.Pane == "" || !isMachineSendActor(r.Actor) {
			continue
		}
		state, payload, cut := strings.Cut(r.Summary, ": ")
		if cut {
			if events.Outcome(state) != diag.OK {
				continue
			}
		} else {
			payload = r.Summary
		}
		byPane[r.Pane] = append(byPane[r.Pane], machineSendEntry{
			ts:    r.Ts,
			head:  events.PayloadHead(payload),
			actor: r.Actor,
		})
	}
	return byPane
}

func isMachineDispatchedPrompt(r events.Record, authors map[int64]string, sendsByPane map[string][]machineSendEntry) bool {
	if r.Seq != 0 && isMachineSendActor(authors[r.Seq]) {
		return true
	}
	sends := sendsByPane[r.Pane]
	if len(sends) == 0 {
		return false
	}
	promptHead := events.PayloadHead(r.Summary)
	for _, s := range sends {
		if s.ts > 0 && r.Ts > 0 {
			// Match events.AuthorOf delivery bounds: audit may follow prompt by up to 120s
			// (verified delivery) or precede it by up to 60s (unverified send).
			diff := s.ts - r.Ts
			if diff > 120 || -diff > 60 {
				continue
			}
		}
		if promptHead != "" && s.head != "" {
			if events.MatchHead(map[string]string{s.head: s.actor}, promptHead) != "" {
				return true
			}
			continue
		}
		// Summary-less UserPromptSubmit right beside a machine send on the same pane.
		if promptHead == "" && s.ts > 0 && r.Ts > 0 {
			diff := s.ts - r.Ts
			if diff <= 15 && -diff <= 5 {
				return true
			}
		}
	}
	return false
}

// DetectPassiveOmissions cross-checks suppressed/throttled alerts against subsequent
// human instructions in the event journal. Any human intervention on the same non-HQ
// pane within `windowSec` (default 30m) carrying a rescue/correction cue—or any manual
// takeover after a suppressed high-harm alert—produces one deduplicated PassiveOmission.
// Prompts attributable to HQ/agent `gtmux:audit:send` dispatches are excluded.
func DetectPassiveOmissions(recs []events.Record, suppressed []SuppressedAlert, hqPaneID string, windowSec int64) []PassiveOmission {
	if len(recs) == 0 || len(suppressed) == 0 {
		return nil
	}
	if windowSec <= 0 {
		windowSec = DefaultPassiveOmissionWindowSec
	}

	authors := events.AuthorOf(recs)
	machineSends := indexMachineSends(recs)

	var out []PassiveOmission
	seen := map[string]bool{}
	for _, sup := range suppressed {
		pane := strings.TrimSpace(sup.Pane)
		if pane == "" || pane == hqPaneID || sup.SuppressedAt <= 0 {
			continue
		}
		cat := strings.ToLower(strings.TrimSpace(sup.Category))
		if cat == "" {
			cat = "general"
		}
		dedupKey := pane + "|" + cat
		if seen[dedupKey] {
			continue
		}
		tier := advice.EffectiveHarmTier(sup.HarmTier)
		for _, r := range recs {
			if r.Pane != pane || r.Ts <= sup.SuppressedAt || r.Ts-sup.SuppressedAt > windowSec {
				continue
			}
			if events.IsControl(r) {
				continue
			}
			isHuman := r.Origin == "instruction" || r.Event == "UserPromptSubmit"
			if !isHuman {
				continue
			}
			if isMachineDispatchedPrompt(r, authors, machineSends) {
				continue
			}
			if tier != advice.HarmHigh && !isRescueSignal(r.Summary) {
				continue
			}
			seen[dedupKey] = true
			out = append(out, PassiveOmission{
				Pane:             pane,
				Category:         cat,
				HarmTier:         tier,
				SuppressedReason: sup.Reason,
				SuppressedAt:     sup.SuppressedAt,
				IntervenedAt:     r.Ts,
				Summary:          strings.TrimSpace(r.Summary),
			})
			break
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IntervenedAt != out[j].IntervenedAt {
			return out[i].IntervenedAt < out[j].IntervenedAt
		}
		if out[i].Pane != out[j].Pane {
			return out[i].Pane < out[j].Pane
		}
		return out[i].Category < out[j].Category
	})
	return out
}

// ExtractSuppressedAlerts derives recent suppressed or yielded alerts from the event
// journal (`gtmux:audit:hq-notify` with `suppressed:` prefix and `gtmux:audit:yielded`)
// so due self-check passes can cross-check them for passive omissions with zero extra files.
func ExtractSuppressedAlerts(recs []events.Record) []SuppressedAlert {
	var out []SuppressedAlert
	for _, r := range recs {
		pane := strings.TrimSpace(r.Pane)
		if pane == "" || r.Ts <= 0 {
			continue
		}
		switch r.Event {
		case "gtmux:audit:hq-notify":
			sum := strings.TrimSpace(r.Summary)
			if !strings.HasPrefix(sum, "suppressed:") {
				continue
			}
			reason := strings.TrimPrefix(sum, "suppressed:")
			if idx := strings.Index(reason, " · "); idx >= 0 {
				reason = strings.TrimSpace(reason[:idx])
			}
			switch strings.ToLower(strings.TrimSpace(reason)) {
			case "voi-user-actively-focused", "voi-already-mitigating":
				// Commander was already actively watching or mitigating: not an omission candidate.
				continue
			}
			harm := advice.HarmMedium
			for _, part := range strings.Split(sum, " · ") {
				part = strings.TrimSpace(part)
				if strings.HasPrefix(part, "harm=") {
					if norm, ok := advice.NormalizeHarmTier(strings.TrimPrefix(part, "harm=")); ok && norm != "" {
						harm = norm
					}
				}
			}
			out = append(out, SuppressedAlert{
				Pane:         pane,
				Category:     "hq-notify",
				HarmTier:     harm,
				Reason:       reason,
				SuppressedAt: r.Ts,
			})
		case AuditEventYielded:
			reason := "yielded-to-user"
			if idx := strings.Index(r.Summary, " · "); idx >= 0 {
				reason = strings.TrimSpace(strings.TrimSuffix(r.Summary[idx+len(" · "):], ")"))
			}
			switch strings.ToLower(strings.TrimSpace(reason)) {
			case "active-user-focus", "draft-or-unclear-composer", "user-instruction-after-plan", "pane-busy":
				// Active human ownership/interaction caused the yield: subsequent human typing is expected.
				continue
			}
			out = append(out, SuppressedAlert{
				Pane:         pane,
				Category:     "l2-yield",
				HarmTier:     advice.HarmMedium,
				Reason:       reason,
				SuppressedAt: r.Ts,
			})
		}
	}
	return out
}

// passiveOmissionSelfCheckHint formats a bounded self-check hint for passive omission
// candidates detected from suppressed alerts followed by manual human intervention.
func passiveOmissionSelfCheckHint(omissions []PassiveOmission) string {
	if len(omissions) == 0 {
		return ""
	}
	limit := len(omissions)
	if limit > 3 {
		limit = 3
	}
	parts := make([]string, 0, limit)
	for _, o := range omissions[:limit] {
		parts = append(parts, fmt.Sprintf("%s/%s(%s)", o.Pane, o.Category, o.HarmTier))
	}
	return "passive-omission (" + strings.Join(parts, ", ") + "; verify whether HQ missed a real issue and record `gtmux advice --omission` if confirmed)"
}
