package hq

import (
	"fmt"
	"time"

	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/limits"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resume"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// SlowTickEval is the only caller. Only pending receipts need transcript reads.
// No provider probes or worker input. Check the ledger once per usable observation.
var lastQuotaObservation int64

func agyQuotaSweep(wins []limits.Window, gather func() []radar.Pane) {
	now := time.Now()
	quotaReceiptSweep(now.Unix(), quotaWorkEvidence, reportQuotaReceipt)
	seen := quotaRecovered(wins, 0, now.Unix())
	if seen == 0 || seen == lastQuotaObservation || hqpane.Find() == "" {
		return
	}
	var workers []radar.Pane
	for _, p := range gather() {
		if quotaIdle(p) {
			workers = append(workers, p)
		}
	}
	if len(workers) == 0 {
		return
	}
	if quotaRecovered(limits.CachedAgy(now), 0, now.Unix()) != seen {
		return
	}
	lastQuotaObservation = seen
	db, err := hqworkspace.New(state.HQHome()).ExistingOnly().Read()
	if err != nil {
		return
	}
	rows := events.Read(7*24*3600, now.Unix())
	for _, p := range workers {
		r, ok := resume.LoadLive(p.Loc)
		if !ok || r.Agent != "agy" || r.SessionID == "" || r.HomeID != "" {
			continue
		}
		for i := len(rows) - 1; i >= 0; i-- {
			f := rows[i]
			if f.Pane != p.PaneID || f.Event != "StopFailure" {
				continue
			}
			if _, ok := quotaFailure(rows[i:], p.PaneID, r.SessionID, f.Seq); ok && f.Ts < seen && quotaScope(db, r.SessionID, f.Ts) != "" &&
				quotaUnclaimed(quotaPath(r.SessionID, f.Seq, "notified")) && quotaSheet(quotaFrame(p.PaneID)) != "" {
				quotaNotice(f, hqnudge.EnqueueKeyed)
			}
			break
		}
	}
}

func quotaNotice(f events.Record, enqueue func(string, string)) {
	if !quotaUnclaimed(quotaPath(f.AgentSession, f.Seq, "claimed")) {
		return
	}
	if quotaClaim(quotaPath(f.AgentSession, f.Seq, "notified")) != nil {
		return
	}
	hint := i18n.Tr("agy Gemini capacity available. Review scope and unfinished work in the dispatch runbook.", "agy Gemini 额度已恢复。按派活手册复核跟进范围和未完授权。")
	enqueue("agy-quota-"+quotaHash(f.AgentSession)[:16], hqwake.Line(hqwake.ClassLimitsWarn, f.Pane, fmt.Sprintf("StopFailure #%d", f.Seq), hint))
}
