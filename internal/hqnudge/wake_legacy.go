package hqnudge

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/driver"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqinput"
	"github.com/chenchaoyi/gtmux/internal/state"
)

const legacyUncertainSuffix = ".legacy-uncertain"
const legacyUncertainRetireTTL = 24 * time.Hour
const enterRepairMaxAttempts = 2
const enterRepairBackoff = 3 * time.Second
const pasteSettlePolls = 6
const ackSettlePolls = 3
const legacyRescueMaxAttempts = 4

type attemptRecord struct {
	ID             string   `json:"id"`
	Payload        string   `json:"payload"`
	PriorMatches   int      `json:"prior_matches,omitempty"`
	Cursor         int64    `json:"cursor,omitempty"`
	Since          int64    `json:"since"`
	Entries        []string `json:"entries"`
	Pane           string   `json:"pane,omitempty"`
	Target         string   `json:"target,omitempty"`
	RescueAttempts int      `json:"rescue_attempts,omitempty"`
	NextRescueAt   int64    `json:"next_rescue_at,omitempty"`
}

func legacyRescueBackoff(attempt int) time.Duration {
	switch attempt {
	case 0:
		return 15 * time.Second
	case 1:
		return 30 * time.Second
	case 2:
		return 60 * time.Second
	default:
		return 120 * time.Second
	}
}

func updateAttemptFile(path string, r attemptRecord) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return state.WritePrivateFile(path, b)
}

func attemptsDir() string { return state.WorkflowPath("hq-nudge-attempts") }

func legacyAttempt(claims []string, payload, id string, since int64) attemptRecord {
	r := attemptRecord{ID: id, Payload: payload, Since: since}
	for _, path := range claims {
		r.Entries = append(r.Entries, identityOf(claimBase(filepath.Base(path))))
	}
	return r
}

func attemptPath(r attemptRecord, body []byte) string {
	id := strings.TrimPrefix(r.ID, "#")
	if r.Target != "" {
		sum := sha256.Sum256(body)
		id = fmt.Sprintf("%s-%x", id, sum[:12])
	}
	return filepath.Join(attemptsDir(), id+".json")
}

func writeAttempt(r attemptRecord) (string, error) {
	b, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	p := attemptPath(r, b)
	return p, state.WritePrivateFile(p, b)
}

// Retain orphan claims from either terminal transport. Age establishes that a
// process is gone, and says nothing about whether its input reached the receiver.
func holdOrphanClaims(x io, protected map[string]bool) bool {
	nowNano := x.nowNano()
	for _, e := range readQueue() {
		if protected[e.Name()] || !isOrphanClaimAt(e, nowNano) {
			continue
		}
		src := filepath.Join(queueDir(), e.Name())
		dst := claimBase(src) + legacyUncertainSuffix
		err := parkNativeClaimAt(src, dst)
		if errors.Is(err, errNativeClaimConflict) {
			if ok, recErr := reconcileAgedSlotCollision(src, dst, nowNano); recErr != nil {
				err = recErr
			} else if ok {
				err = parkNativeClaimAt(src, dst)
			}
		}
		if err != nil {
			diag.ReportStoreFailure("hq-wake-queue", err)
			if !errors.Is(err, errNativeClaimConflict) {
				recordIssue(issueRecoveryUnsafe, nowNano)
				return false
			}
			protected[e.Name()] = true
			recordIssue(issueClaimConflict, nowNano)
			continue
		}
		recordIssue(issueUnknownLegacyInput, nowNano)
		wakeStage("act.wake.outcome.unknown", claimBase(src), "", diag.Failed, "orphaned-claim")
	}
	return true
}

func wakeBusy(x io, pane string) bool {
	return x.busy != nil && x.busy(pane)
}

// legacyTargetState distinguishes a proven target identity mismatch from a
// transient empty tmux probe or momentary busy/copy-mode state.
func legacyTargetState(x io, pane, target string) (ready bool, provenMismatch bool) {
	if !validWakeTarget(target) {
		return false, true
	}
	actual := wakeIdentity(x, pane)
	if actual != "" && actual != target {
		return false, true
	}
	if actual != target {
		return false, false
	}
	if wakeBusy(x, pane) || (x.inMode != nil && x.inMode(pane)) {
		return false, false
	}
	return true, false
}

func readyLegacyTarget(x io, pane, target string) bool {
	ready, _ := legacyTargetState(x, pane, target)
	return ready
}

func attemptLegacyWakeWithPrecheck(x io, pane, payload, id string, claims []string, precheckedEmpty bool) {
	r := legacyAttempt(claims, payload, id, x.nowNano()/int64(time.Second))
	if x.captureFull != nil {
		history, _, _ := dispatch.SplitInputRegion(x.captureFull(pane))
		r.PriorMatches = batchOccurrences(history, id)
	}
	r.Cursor = events.CurrentSeq()
	r.Pane, r.Target = pane, wakeIdentity(x, pane)
	if !readyLegacyTarget(x, pane, r.Target) {
		for _, claim := range claims {
			diag.ReportStoreFailure("hq-wake-queue", returnClaim(claim))
		}
		return
	}
	path, err := writeAttempt(r)
	if err != nil {
		diag.ReportStoreFailure("hq-wake-attempt", err)
		recordIssue(issueRecoveryUnsafe, x.nowNano())
		return
	}
	switch deliverPayloadWithPrecheck(x, pane, r, precheckedEmpty) {
	case delivered:
		finishDelivered(pane, payload, claims)
		diag.ReportStoreFailure("hq-wake-attempt", ignoreNativeMissing(os.Remove(path)))
	case notAttempted:
		diag.ReportStoreFailure("hq-wake-attempt", ignoreNativeMissing(os.Remove(path)))
		for _, claim := range claims {
			diag.ReportStoreFailure("hq-wake-queue", returnClaim(claim))
		}
	case unsubmitted:
		m := repairState{attemptRecord: r, RecordPath: filepath.Base(path), NextAt: x.nowNano() + int64(enterRepairBackoff)}
		for _, c := range claims {
			if err := parkNativeClaimAt(c, claimBase(c)+stuckSuffix); err != nil {
				diag.ReportStoreFailure("hq-wake-attempt", err)
				recordIssue(issueRecoveryUnsafe, x.nowNano())
				return
			}
		}
		if err := writeRepair(m); err != nil {
			diag.ReportStoreFailure("hq-wake-attempt", err)
			recordIssue(issueRecoveryUnsafe, x.nowNano())
		}
	default:
		holdLegacyWake(x, r, claims)
	}
}

type outcome int

const (
	delivered outcome = iota
	unacked
	unsubmitted
	notAttempted
)

func legacyCaptureColor(x io) func(string) string {
	if x.captureColor != nil {
		return x.captureColor
	}
	return x.capture
}

func prePasteBoxEmpty(x io, pane string, precheckedEmpty bool) bool {
	if precheckedEmpty {
		return singleFrameBoxEmpty(x, pane)
	}
	return boxEmpty(x, pane)
}

// A singleton can exceed the batch budget. Keep one journal entry and one
// submission, proving the entire accumulated prefix before every append.
func pasteWake(x io, pane string, r attemptRecord) bool {
	text := r.Payload
	for start := 0; start < len(text); {
		end := min(start+maxBatchChars, len(text))
		for end < len(text) && end > start && !utf8.RuneStart(text[end]) {
			end--
		}
		if end <= start || x.paste(pane, text[start:end]) != nil {
			return false
		}
		if end < len(text) && !waitExactWakeDraft(x, pane, r.Target, text[:end], pasteSettlePolls) {
			recordIssue(issueBlockedDraft, x.nowNano())
			return false
		}
		start = end
	}
	return true
}

func deliverPayloadWithPrecheck(x io, pane string, r attemptRecord, precheckedEmpty bool) outcome {
	target, payload, id := r.Target, r.Payload, r.ID
	if !readyLegacyTarget(x, pane, target) || !prePasteBoxEmpty(x, pane, precheckedEmpty) ||
		!readyLegacyTarget(x, pane, target) {
		return notAttempted
	}
	if !pasteWake(x, pane, r) {
		return unacked
	}
	diag.For("hq").Act("act.wake.pasted", "system", pane, diag.OK, "Terminal paste returned success", "batch", id)
	if waitExactWakeDraft(x, pane, target, payload, pasteSettlePolls) {
		if err := x.enter(pane); err != nil {
			diag.For("hq").Act("act.wake.enter-failed", "system", pane, diag.Failed, "Terminal Enter failed", "batch", id)
		} else {
			diag.For("hq").Act("act.wake.entered", "system", pane, diag.OK, "Terminal Enter returned success", "batch", id)
		}
		x.sleep()
	}
	if wakeIdentity(x, pane) != target {
		return unacked
	}
	if waitAckConfirmed(r.fenced(x), pane, target, payload, id, r.Since, ackSettlePolls) {
		return delivered
	}
	if exactWakeDraft(x, pane, target, payload) || exactWakeDraftPresent(x, pane, target, payload) {
		return unsubmitted
	}
	return unacked
}

// waitExactWakeDraft polls boundedly after Paste for the TUI to render the exact
// wake batch into its composer, then verifies a second agreeing frame before Enter.
// A transient empty tmux probe waits for remaining polls to settle, while a proven
// different target identity aborts immediately.
func waitExactWakeDraft(x io, pane, target, payload string, maxPolls int) bool {
	capture := legacyCaptureColor(x)
	if maxPolls < 1 {
		maxPolls = 1
	}
	for poll := 0; poll < maxPolls; poll++ {
		ready, mismatch := legacyTargetState(x, pane, target)
		if mismatch {
			return false
		}
		if ready {
			draft, structured := dispatch.DraftOfColored(capture(pane))
			if structured && dispatch.SubmissionDraftMatches(draft, payload) {
				x.sleep()
				ready2, mismatch2 := legacyTargetState(x, pane, target)
				if mismatch2 {
					return false
				}
				if ready2 {
					draft2, structured2 := dispatch.DraftOfColored(capture(pane))
					if structured2 && dispatch.SubmissionDraftMatches(draft2, payload) {
						ready3, mismatch3 := legacyTargetState(x, pane, target)
						if mismatch3 {
							return false
						}
						if ready3 {
							return true
						}
					}
				}
			}
		}
		if poll+1 < maxPolls {
			x.sleep()
		}
	}
	return false
}

// waitAckConfirmed polls boundedly for delivery confirmation once Enter has cleared
// the composer. If the exact draft is still sitting unsubmitted, it exits immediately
// so the caller can park the batch for Enter-only repair.
func waitAckConfirmed(x io, pane, target, payload, id string, since int64, maxPolls int) bool {
	if maxPolls < 1 {
		maxPolls = 1
	}
	capture := legacyCaptureColor(x)
	for poll := 0; poll < maxPolls; poll++ {
		actual := wakeIdentity(x, pane)
		if actual != "" && actual != target {
			return false
		}
		if actual == target {
			if ackConfirmed(x, pane, id, since) {
				return true
			}
			if draft, structured := dispatch.DraftOfColored(capture(pane)); structured && dispatch.SubmissionDraftMatches(draft, payload) {
				return false
			}
		}
		if poll+1 < maxPolls {
			x.sleep()
		}
	}
	return false
}

// foldedWakeDraft is for health reporting only.
func foldedWakeDraft(x io, pane string, r attemptRecord) bool {
	capture := legacyCaptureColor(x)
	var prev string
	for i := 0; i < 2; i++ {
		if !readyLegacyTarget(x, pane, r.Target) {
			return false
		}
		draft, ok := dispatch.DraftOfColored(capture(pane))
		if !ok || !dispatch.FoldedPasteMatches(draft, r.Payload) {
			return false
		}
		if i == 1 {
			return draft == prev && readyLegacyTarget(x, pane, r.Target)
		}
		prev = draft
		x.sleep()
	}
	return false
}

func exactWakeDraft(x io, pane, target, payload string) bool {
	capture := legacyCaptureColor(x)
	for frame := 0; frame < 2; frame++ {
		if !readyLegacyTarget(x, pane, target) {
			return false
		}
		draft, structured := dispatch.DraftOfColored(capture(pane))
		if !structured || !dispatch.SubmissionDraftMatches(draft, payload) {
			return false
		}
		if frame == 0 {
			x.sleep()
		}
	}
	return readyLegacyTarget(x, pane, target)
}

// exactWakeDraftPresent verifies two agreeing frames of the exact wake batch in the
// same verified target's composer without requiring !wakeBusy. It never authorizes
// Enter; it only classifies a post-paste busy transition as unsubmitted so
// repairStranded can wait for idle instead of abandoning the draft.
func exactWakeDraftPresent(x io, pane, target, payload string) bool {
	sameTarget := func() bool {
		return validWakeTarget(target) && wakeIdentity(x, pane) == target &&
			(x.inMode == nil || !x.inMode(pane))
	}
	capture := legacyCaptureColor(x)
	for frame := 0; frame < 2; frame++ {
		if !sameTarget() {
			return false
		}
		draft, structured := dispatch.DraftOfColored(capture(pane))
		if !structured || !dispatch.SubmissionDraftMatches(draft, payload) {
			return false
		}
		if frame == 0 {
			x.sleep()
		}
	}
	return sameTarget()
}

func holdLegacyWake(x io, r attemptRecord, claims []string) {
	outcome := diag.Failed
	if validWakeTarget(r.Target) && r.RescueAttempts < legacyRescueMaxAttempts {
		outcome = diag.Refused
	}
	for _, claim := range claims {
		base := claimBase(claim)
		if err := parkNativeClaimAt(claim, base+legacyUncertainSuffix); err != nil {
			diag.ReportStoreFailure("hq-wake-attempt", err)
			recordIssue(issueRecoveryUnsafe, x.nowNano())
		}
		wakeStage("act.wake.outcome.unknown", base, r.ID, outcome, "terminal-ack-missing")
	}
	recordIssue(issueUnknownLegacyInput, x.nowNano())
	writeFailCount(readFailCount() + 1)
}

type repairState struct {
	attemptRecord
	RecordPath string `json:"record_path,omitempty"`
	Attempts   int    `json:"attempts"`
	NextAt     int64  `json:"next_at,omitempty"`
	InFlight   bool   `json:"in_flight,omitempty"`
}

func repairPath() string { return filepath.Join(queueDir(), "enter-repair") }

func readRepair() (repairState, bool) {
	var m repairState
	b, err := readNativeBytes(repairPath())
	if err != nil || json.Unmarshal(b, &m) != nil || !validLegacyAttempt(m.attemptRecord) {
		return repairState{}, false
	}
	return m, true
}

func writeRepair(m repairState) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return state.WritePrivateFile(repairPath(), b)
}

func validLegacyAttempt(r attemptRecord) bool {
	return len(r.ID) == 7 && strings.HasPrefix(r.ID, "#") &&
		strings.Trim(r.ID[1:], "0123456789abcdef") == "" && r.Payload != ""
}

func repairClaims(m repairState) []string {
	var paths []string
	for _, entry := range readQueue() {
		if !strings.HasSuffix(entry.Name(), stuckSuffix) {
			continue
		}
		if len(m.Entries) == 0 || slices.Contains(m.Entries, identityOf(claimBase(entry.Name()))) {
			paths = append(paths, filepath.Join(queueDir(), entry.Name()))
		}
	}
	return paths
}

func repairStranded(x io, pane string) (entered bool) {
	m, ok := readRepair()
	if !ok {
		return
	}
	claims := repairClaims(m)
	targetMatches := m.Pane == pane && validWakeTarget(m.Target) && wakeIdentity(x, pane) == m.Target
	pathValid := m.RecordPath != "" && filepath.Base(m.RecordPath) == m.RecordPath
	settleConfirmed := func() {
		finishDelivered(pane, m.Payload, claims)
		if pathValid {
			diag.ReportStoreFailure("hq-wake-attempt", ignoreNativeMissing(os.Remove(filepath.Join(attemptsDir(), m.RecordPath))))
		}
		diag.ReportStoreFailure("hq-wake-attempt", ignoreNativeMissing(os.Remove(repairPath())))
	}
	if targetMatches && ackConfirmed(m.fenced(x), pane, m.ID, m.Since) {
		settleConfirmed()
		return
	}
	if targetMatches && !m.InFlight && len(claims) > 0 && m.Attempts < enterRepairMaxAttempts {
		window, err := hqinput.RotationWindow(pane, x.nowNano()/int64(time.Second))
		if err != nil || window == hqinput.RotationHandoff {
			return
		}
		if !readyLegacyTarget(x, pane, m.Target) {
			return
		}
		if exactWakeDraft(x, pane, m.Target, m.Payload) {
			if x.nowNano() < m.NextAt {
				return
			}
			m.InFlight = true
			m.Attempts++
			if err := writeRepair(m); err != nil {
				diag.ReportStoreFailure("hq-wake-attempt", err)
				recordIssue(issueRecoveryUnsafe, x.nowNano())
				return
			}
			if exactWakeDraft(x, pane, m.Target, m.Payload) {
				if receiptConfirmed(m.fenced(x), pane, m.ID, m.Since) {
					settleConfirmed()
					return
				}
				entered = true
				_ = x.enter(pane)
				x.sleep()
				if waitAckConfirmed(m.fenced(x), pane, m.Target, m.Payload, m.ID, m.Since, ackSettlePolls) {
					settleConfirmed()
					return
				}
				if m.Attempts < enterRepairMaxAttempts &&
					(exactWakeDraft(x, pane, m.Target, m.Payload) || exactWakeDraftPresent(x, pane, m.Target, m.Payload)) {
					m.InFlight = false
					m.NextAt = x.nowNano() + int64(enterRepairBackoff)
					diag.ReportStoreFailure("hq-wake-attempt", writeRepair(m))
					return
				}
			}
		}
	}
	if pathValid {
		recPath := filepath.Join(attemptsDir(), m.RecordPath)
		if b, err := readNativeBytes(recPath); err == nil {
			var rec attemptRecord
			if json.Unmarshal(b, &rec) == nil && validLegacyAttempt(rec) {
				rec.NextRescueAt = x.nowNano() + int64(legacyRescueBackoff(rec.RescueAttempts))
				diag.ReportStoreFailure("hq-wake-attempt", updateAttemptFile(recPath, rec))
			}
		}
	}
	holdLegacyWake(x, m.attemptRecord, claims)
	diag.ReportStoreFailure("hq-wake-attempt", ignoreNativeMissing(os.Remove(repairPath())))
	return
}

// rescueStrandedLegacyAttempts runs before boxEmpty so a previously parked
// .legacy-uncertain attempt (or an aged orphan .sending claim from a crash
// between Paste and Enter) cannot deadlock the HQ composer indefinitely behind
// its own unsubmitted text. It settles already-confirmed attempts without input
// and performs strictly bounded, backed-off Enter-only rescue only when the same
// verified target holds the exact unedited payload across two agreeing frames.
func rescueStrandedLegacyAttempts(x io, pane string) (entered bool) {
	if _, activeRepair := readRepair(); activeRepair {
		return
	}
	files, err := os.ReadDir(attemptsDir())
	if err != nil || len(files) == 0 {
		return
	}
	nowNano := x.nowNano()
	queue := readQueue()
	hasUncertain := false
	hasOrphanSending := false
	for _, e := range queue {
		if strings.HasSuffix(e.Name(), legacyUncertainSuffix) {
			hasUncertain = true
		} else if isOrphanClaimAt(e, nowNano) {
			hasOrphanSending = true
		}
	}
	if !hasUncertain && !hasOrphanSending {
		return
	}
	var protected map[string]bool
	if hasOrphanSending {
		var recErr error
		protected, recErr = recoverNativeIntentsWithProtectionAt(nowNano)
		if recErr != nil {
			diag.ReportStoreFailure("hq-native-wake", recErr)
			if protected == nil {
				recordIssue(issueRecoveryUnsafe, nowNano)
				return
			}
			recordIssue(issueClaimConflict, nowNano)
		}
		if !holdOrphanClaims(x, protected) {
			return
		}
		queue = readQueue()
	}
	target := wakeIdentity(x, pane)
	if !validWakeTarget(target) {
		return
	}
	settleMembers := func(r attemptRecord, p string, members []string) {
		if protected == nil {
			var recErr error
			protected, recErr = recoverNativeIntentsWithProtectionAt(nowNano)
			if recErr != nil && protected == nil {
				diag.ReportStoreFailure("hq-native-wake", recErr)
				recordIssue(issueRecoveryUnsafe, nowNano)
				return
			}
		}
		var claimed []string
		for _, src := range members {
			base := strings.TrimSuffix(src, legacyUncertainSuffix)
			if protected[filepath.Base(base)+sendingSuffix] {
				continue
			}
			dst := base + sendingSuffix
			if takeQueued(src, dst) {
				claimed = append(claimed, dst)
			}
		}
		if len(claimed) > 0 {
			finishDelivered(pane, r.Payload, claimed)
		}
		if len(claimed) == len(members) {
			diag.ReportStoreFailure("hq-wake-attempt", ignoreNativeMissing(os.Remove(p)))
		}
	}
	for _, file := range files {
		if strings.HasPrefix(file.Name(), ".private-") {
			continue
		}
		p := filepath.Join(attemptsDir(), file.Name())
		var r attemptRecord
		b, err := readNativeBytes(p)
		if err != nil || json.Unmarshal(b, &r) != nil || !validLegacyAttempt(r) {
			continue
		}
		if r.Pane != pane || !validWakeTarget(r.Target) || r.Target != target {
			continue
		}
		members := legacyAttemptMembers(r, queue)
		if len(members) == 0 {
			continue
		}
		if ackConfirmed(r.fenced(x), pane, r.ID, r.Since) {
			settleMembers(r, p, members)
			continue
		}
		if r.RescueAttempts >= legacyRescueMaxAttempts {
			continue
		}
		minReadyAt := r.NextRescueAt
		if minReadyAt == 0 {
			minReadyAt = r.Since*int64(time.Second) + int64(legacyRescueBackoff(0))
		}
		if nowNano < minReadyAt {
			continue
		}
		window, err := hqinput.RotationWindow(pane, nowNano/int64(time.Second))
		if err != nil || window == hqinput.RotationHandoff {
			return
		}
		if !readyLegacyTarget(x, pane, r.Target) {
			return
		}
		if !exactWakeDraft(x, pane, r.Target, r.Payload) {
			if foldedWakeDraft(x, pane, r) {
				recordIssue(issueBlockedDraft, nowNano)
			}
			continue
		}
		r.RescueAttempts++
		r.NextRescueAt = nowNano + int64(legacyRescueBackoff(r.RescueAttempts))
		if err := updateAttemptFile(p, r); err != nil {
			diag.ReportStoreFailure("hq-wake-attempt", err)
			recordIssue(issueRecoveryUnsafe, nowNano)
			return
		}
		if !exactWakeDraft(x, pane, r.Target, r.Payload) {
			return
		}
		if receiptConfirmed(r.fenced(x), pane, r.ID, r.Since) {
			settleMembers(r, p, members)
			continue
		}
		diag.For("hq").Act("act.wake.rescued", "system", pane, diag.OK, "Retrying Enter on stranded exact wake draft",
			"batch", r.ID, "attempt", r.RescueAttempts)
		entered = true
		_ = x.enter(pane)
		x.sleep()
		if waitAckConfirmed(r.fenced(x), pane, r.Target, r.Payload, r.ID, r.Since, ackSettlePolls) {
			settleMembers(r, p, members)
		} else if r.RescueAttempts >= legacyRescueMaxAttempts {
			if exactWakeDraft(x, pane, r.Target, r.Payload) {
				recordIssue(issueBlockedDraft, x.nowNano())
			}
			for _, m := range members {
				wakeStage("act.wake.outcome.unknown", strings.TrimSuffix(m, legacyUncertainSuffix), r.ID, diag.Failed, "rescue-exhausted")
			}
		}
		return
	}
	return
}

// Late receipts can close only their original entries. The legacy same-name
// slot protection is applied before any rename, including during an upgrade.
func settleEarlierAttempts(x io, pane string, protected map[string]bool) bool {
	files, err := os.ReadDir(attemptsDir())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		diag.ReportStoreFailure("hq-wake-attempt", err)
		recordIssue(issueRecoveryUnsafe, x.nowNano())
		return false
	}
	clean := true
	queue := readQueue()
	target := wakeIdentity(x, pane)
	for _, file := range files {
		if strings.HasPrefix(file.Name(), ".private-") {
			continue
		}
		p := filepath.Join(attemptsDir(), file.Name())
		var r attemptRecord
		b, err := readNativeBytes(p)
		if err != nil || json.Unmarshal(b, &r) != nil || !validLegacyAttempt(r) {
			recordIssue(issueRecoveryUnsafe, x.nowNano())
			clean = false
			continue
		}
		if r.Target != "" && (r.Pane != pane || r.Target != target) {
			if !legacyAttemptOwnsSource(r, queue) && x.nowNano()/int64(time.Second)-r.Since > int64(orphanClaimAge.Seconds()) {
				diag.ReportStoreFailure("hq-wake-attempt", ignoreNativeMissing(os.Remove(p)))
			}
			continue
		}
		members := legacyAttemptMembers(r, queue)
		if len(members) == 0 {
			// Cleanup only an attempt that has no matching source in any phase
			// and has outlived a drainer, including the previous on-disk format.
			if !legacyAttemptOwnsSource(r, queue) && x.nowNano()/int64(time.Second)-r.Since > int64(orphanClaimAge.Seconds()) {
				diag.ReportStoreFailure("hq-wake-attempt", ignoreNativeMissing(os.Remove(p)))
			}
			continue
		}
		if !ackConfirmed(r.fenced(x), pane, r.ID, r.Since) {
			continue
		}
		var claimed []string
		for _, src := range members {
			base := strings.TrimSuffix(src, legacyUncertainSuffix)
			if protected[filepath.Base(base)+sendingSuffix] {
				continue
			}
			dst := base + sendingSuffix
			if takeQueued(src, dst) {
				claimed = append(claimed, dst)
			}
		}
		if len(claimed) > 0 {
			finishDelivered(pane, r.Payload, claimed)
		}
		if len(claimed) == len(members) {
			diag.ReportStoreFailure("hq-wake-attempt", ignoreNativeMissing(os.Remove(p)))
		}
	}
	return clean
}

func legacyAttemptMembers(r attemptRecord, queue []os.DirEntry) []string {
	var paths []string
	for _, entry := range queue {
		name := entry.Name()
		base, parked := strings.CutSuffix(name, legacyUncertainSuffix)
		if !isPendingWake(base) || (!parked && isRelayAttention(base)) || parked != (r.Target != "") {
			continue
		}
		if !parked && attemptsOf(base) == 0 {
			continue // a reused pre-upgrade name cannot prove ownership
		}
		if slices.Contains(r.Entries, identityOf(base)) {
			paths = append(paths, filepath.Join(queueDir(), name))
		}
	}
	return paths
}

func legacyAttemptOwnsSource(r attemptRecord, queue []os.DirEntry) bool {
	for _, entry := range queue {
		name := strings.TrimSuffix(entry.Name(), legacyUncertainSuffix)
		name = strings.TrimSuffix(name, nativeUncertainSuffix)
		if slices.Contains(r.Entries, identityOf(claimBase(name))) {
			return true
		}
	}
	return false
}

// hasActionableLegacyAttempt reports whether attemptsDir holds any corrupt/unparseable
// attempt record or any valid legacy attempt for the active HQ pane and target with
// remaining rescue budget and live parked/queued members. Exhausted or dead-session
// .legacy-uncertain attempts return false so they neither suppress the unread sensor
// nor spin drain while HQ is busy.
func hasActionableLegacyAttempt(x io, pane string, queue []os.DirEntry) bool {
	files, err := os.ReadDir(attemptsDir())
	if err != nil {
		return !errors.Is(err, os.ErrNotExist)
	}
	if len(files) == 0 {
		return false
	}
	target := ""
	if pane != "" {
		target = wakeIdentity(x, pane)
	}
	for _, file := range files {
		if strings.HasPrefix(file.Name(), ".private-") {
			continue
		}
		p := filepath.Join(attemptsDir(), file.Name())
		var r attemptRecord
		b, err := readNativeBytes(p)
		if err != nil || json.Unmarshal(b, &r) != nil || !validLegacyAttempt(r) {
			return true
		}
		if r.RescueAttempts >= legacyRescueMaxAttempts {
			continue
		}
		if pane == "" || r.Pane != pane || !validWakeTarget(r.Target) || !validWakeTarget(target) || r.Target != target {
			continue
		}
		if len(legacyAttemptMembers(r, queue)) > 0 {
			return true
		}
	}
	return false
}

// hasConfirmedLegacyAttempt checks (without touching tmux) whether a parked legacy
// attempt for pane now has a matching driver receipt so drain can settle it even
// after its rescue attempts were exhausted.
func hasConfirmedLegacyAttempt(x io, pane string) bool {
	if pane == "" || (x.receipt == nil && x.fencedReceipt == nil) {
		return false
	}
	files, err := os.ReadDir(attemptsDir())
	if err != nil || len(files) == 0 {
		return false
	}
	queue := readQueue()
	for _, file := range files {
		if strings.HasPrefix(file.Name(), ".private-") {
			continue
		}
		p := filepath.Join(attemptsDir(), file.Name())
		var r attemptRecord
		b, err := readNativeBytes(p)
		if err != nil || json.Unmarshal(b, &r) != nil || !validLegacyAttempt(r) {
			continue
		}
		if r.Pane != pane || len(legacyAttemptMembers(r, queue)) == 0 {
			continue
		}
		if receiptConfirmed(r.fenced(x), pane, r.ID, r.Since) {
			return true
		}
	}
	return false
}

func legacyUncertainAgeNano(entry os.DirEntry, base string, att attemptRecord, hasAtt bool, nowNano int64) int64 {
	created := int64(0)
	if hasAtt && att.Since > 0 {
		created = att.Since * int64(time.Second)
	} else if due := dueOf(base); due > 0 {
		created = due
	}
	if info, err := entry.Info(); err == nil {
		modNano := info.ModTime().UnixNano()
		if modNano <= nowNano && modNano > created {
			// Measure retention from when the file was parked on disk when the
			// filesystem mtime is newer than older/synthetic metadata.
			created = modNano
		} else if created <= 0 {
			created = modNano
		}
	}
	if created <= 0 || nowNano < created {
		return 0
	}
	return nowNano - created
}

func hasRemainingLegacyUncertain() bool {
	queue, err := inspectQueue()
	if err != nil {
		return true
	}
	for _, entry := range queue {
		name := entry.Name()
		if strings.HasSuffix(name, legacyUncertainSuffix) || attemptsOf(name) > 0 {
			return true
		}
	}
	return false
}

// retireStaleLegacyUncertain removes dead/rotated cross-session and exhausted
// .legacy-uncertain wake files once their age reaches legacyUncertainRetireTTL.
// Active-session rescuable files matching the live HQ pane and target are kept.
// Each retirement is audited via events.AuditWakeDropped(DropExpiredDeadSession)
// and clears issueUnknownLegacyInput once no .legacy-uncertain entries remain.
func retireStaleLegacyUncertain(x io, pane string) int {
	queue, err := inspectQueue()
	if err != nil || len(queue) == 0 {
		return 0
	}
	activeSlots := map[string]bool{}
	var uncertain []os.DirEntry
	for _, entry := range queue {
		name := entry.Name()
		switch {
		case strings.HasSuffix(name, sendingSuffix), strings.HasSuffix(name, stuckSuffix):
			activeSlots[claimBase(name)] = true
		case strings.HasSuffix(name, legacyUncertainSuffix):
			uncertain = append(uncertain, entry)
		}
	}
	if len(uncertain) == 0 {
		return 0
	}

	nowNano := x.nowNano()
	attemptsByEntry := readLegacyAttemptsByEntry()
	targetProbed := false
	target := ""
	resolveTarget := func() string {
		if !targetProbed {
			targetProbed = true
			if pane != "" {
				target = wakeIdentity(x, pane)
			}
		}
		return target
	}

	type candidate struct {
		name   string
		base   string
		att    attemptRecord
		hasAtt bool
	}
	var toRetire []candidate
	for _, entry := range uncertain {
		name := entry.Name()
		base := strings.TrimSuffix(name, legacyUncertainSuffix)
		if activeSlots[base] {
			continue
		}
		att, hasAtt := attemptsByEntry[identityOf(base)]
		if legacyUncertainAgeNano(entry, base, att, hasAtt, nowNano) < int64(legacyUncertainRetireTTL) {
			continue
		}
		// Keep active-session rescuable entries matching the live pane/target; also
		// hold if a same-pane probe returns empty instead of a proven target mismatch.
		if hasAtt && att.RescueAttempts < legacyRescueMaxAttempts && validWakeTarget(att.Target) {
			if pane == "" {
				continue
			}
			if att.Pane == pane {
				liveTarget := resolveTarget()
				if !validWakeTarget(liveTarget) || liveTarget == att.Target {
					continue
				}
			}
		}
		toRetire = append(toRetire, candidate{
			name:   name,
			base:   base,
			att:    att,
			hasAtt: hasAtt,
		})
	}
	if len(toRetire) == 0 {
		return 0
	}

	release, err := lockQueue()
	if err != nil {
		queueFailure(nowNano, err)
		return 0
	}
	nowSec := nowNano / int64(time.Second)
	retired := 0
	for _, item := range toRetire {
		fullPath := filepath.Join(queueDir(), item.name)
		basePath := filepath.Join(queueDir(), item.base)
		if _, err := os.Lstat(basePath + sendingSuffix); !errors.Is(err, os.ErrNotExist) {
			continue
		}
		if _, err := os.Lstat(basePath + stuckSuffix); !errors.Is(err, os.ErrNotExist) {
			continue
		}
		line := ""
		if b, err := readNativeBytes(fullPath); err == nil {
			if wake, err := readWakeLine(fullPath, b); err == nil {
				line = strings.TrimSpace(wake.Line)
			}
		}
		if line == "" && item.hasAtt {
			line = strings.TrimSpace(item.att.Payload)
		}
		if line == "" {
			line = "(unreadable: " + item.name + ")"
		}
		if err := os.Remove(fullPath); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				queueFailure(nowNano, err)
			}
			continue
		}
		events.AuditWakeDropped(events.DropExpiredDeadSession, line, nowSec)
		retired++
	}
	release()

	if retired > 0 {
		pruneOrphanLegacyAttempts(nowSec)
		if !hasRemainingLegacyUncertain() {
			noteLegacyUnknownSettled(nowNano)
		}
	}
	return retired
}

// Reuse the original fence for delayed acknowledgement and Enter-only repair.
func (r attemptRecord) fenced(x io) io {
	x.priorMatches = r.PriorMatches
	if x.fencedReceipt != nil {
		x.receipt = func(pane, needle string, since int64) driver.Verdict {
			return x.fencedReceipt(pane, needle, since, r.Cursor)
		}
	}
	return x
}
