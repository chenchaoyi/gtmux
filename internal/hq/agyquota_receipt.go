package hq

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// A pending receipt tracks a single attempt. It carries no prompt,
// authorization token or retry instruction.
type quotaReceipt struct {
	Plan         quotaPlan
	Submitted    int64
	Stage        string
	WritingUntil int64
}

func quotaPendingDir() string { return state.StorePath("dispatch", "agy-quota", "pending") }

func (r quotaReceipt) path() string {
	return filepath.Join(quotaPendingDir(), quotaHash([]any{r.Plan.SID, r.Plan.Failure})+".json")
}

func (r quotaReceipt) save() error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return state.WritePrivateFile(r.path(), data)
}

func quotaWorkEvidence(p quotaPlan) ([]quotaStep, bool) {
	db, err := hqworkspace.New(state.HQHome()).ExistingOnly().Read()
	if err != nil || quotaScope(db, p.SID, p.FailedAt) != p.Scope || !p.sameTarget() {
		return nil, false
	}
	steps, err := quotaTail(p.SID)
	return steps, err == nil
}

func quotaReceiptSweep(now int64, read func(quotaPlan) ([]quotaStep, bool), settle func(quotaReceipt, bool)) {
	sweepQuotaStages(now, read, settle, notifyQuotaPending)
}

func sweepQuotaStages(now int64, read func(quotaPlan) ([]quotaStep, bool), settle func(quotaReceipt, bool), notify func(quotaReceipt)) {
	files, err := os.ReadDir(quotaPendingDir())
	if err != nil {
		return
	}
	for _, file := range files {
		if !file.Type().IsRegular() {
			continue
		}
		path := filepath.Join(quotaPendingDir(), file.Name())
		data, err := os.ReadFile(path)
		var r quotaReceipt
		if err != nil || json.Unmarshal(data, &r) != nil || r.path() != path || !state.IsPaneID(r.Plan.Pane) || r.Plan.SID == "" || r.Plan.Scope == "" {
			continue
		}
		if r.WritingUntil > now && now >= r.Submitted && now-r.Submitted < 300 {
			continue
		}
		started := false
		if now >= r.Submitted && now-r.Submitted < 300 {
			steps, ok := read(r.Plan)
			received, work := quotaProgress(steps, r.Plan.Step, r.Submitted)
			if ok && !work {
				if r.Stage != "" && (r.WritingUntil != 0 || received && r.Stage != quotaReceived) {
					r.WritingUntil = 0
					if received {
						r.Stage = quotaReceived
					}
					if r.save() == nil {
						notify(r)
					}
				}
				continue
			}
			started = ok && work
		}
		if os.Remove(path) == nil {
			settle(r, started)
		}
	}
}

func reportQuotaReceipt(r quotaReceipt, started bool) {
	outcome := "work-unconfirmed"
	if r.Stage != "" {
		outcome += " " + r.Stage
	}
	hint := i18n.Tr("agy work still unconfirmed. Keep the alert. Do not resend.", "agy 仍未确认开工。保留告警，禁止重发。")
	if started {
		outcome = "started"
		hint = i18n.Tr("agy work confirmed after delivery. Verify the result separately.", "agy 已确认开工，任务结果仍需验收。")
	}
	p := r.Plan
	events.Append(events.Record{Ts: time.Now().Unix(), Event: "gtmux:audit:agy-quota", Pane: p.Pane, AgentSession: p.SID, Summary: fmt.Sprintf("failure=%d late %s", p.Failure, outcome)})
	hqnudge.EnqueueKeyed("agy-receipt-"+quotaHash(p.SID)[:16], hqwake.Line(hqwake.ClassLimitsWarn, p.Pane, fmt.Sprintf("StopFailure #%d %s", p.Failure, outcome), hint))
}

const (
	quotaPasteUnknown  = "paste-unknown"
	quotaPasted        = "pasted-not-submitted"
	quotaSubmitUnknown = "submission-unknown"
	quotaReceived      = "landed-work-pending"
)

// Save the ambiguous boundary before touching the terminal. A crash cannot
// turn a possible Enter into a known unsent draft. Recheck after disk I/O.
func (r *quotaReceipt) track(io dispatch.IO, guard func(bool) bool, save func(quotaReceipt) error) dispatch.IO {
	paste, enter := io.Paste, io.Enter
	record := func(stage string) error {
		next := *r
		next.Stage, next.WritingUntil = stage, r.Submitted+60
		if err := save(next); err != nil {
			return err
		}
		*r = next
		return nil
	}
	io.Paste = func(text string) error {
		if err := record(quotaPasteUnknown); err != nil {
			return err
		}
		if !guard(false) {
			return errors.New("quota paste guard changed")
		}
		if err := paste(text); err != nil {
			return err
		}
		return record(quotaPasted)
	}
	io.Enter = func() error {
		if err := record(quotaSubmitUnknown); err != nil {
			return err
		}
		if !guard(true) {
			r.Stage = quotaPasted
			return errors.New("quota submission guard changed")
		}
		return enter()
	}
	return io
}

func (r quotaReceipt) finish(result string, read func(quotaPlan) ([]quotaStep, bool), notify func(quotaReceipt)) string {
	if result == "started" {
		_ = os.Remove(r.path())
		return result
	}
	if steps, ok := read(r.Plan); ok {
		received, worked := quotaProgress(steps, r.Plan.Step, r.Submitted)
		if worked {
			_ = os.Remove(r.path())
			return "started"
		}
		if received {
			r.Stage = quotaReceived
		}
	}
	r.WritingUntil = 0
	err := r.save()
	notify(r)
	if err != nil {
		return r.Stage + " tracking-error " + result
	}
	if r.Stage == quotaReceived {
		return r.Stage
	}
	return r.Stage + " " + result
}

func notifyQuotaPending(r quotaReceipt) {
	p := r.Plan
	hint := i18n.Tr("agy paste uncertain. Inspect the original attempt. Do not resend.", "agy 粘贴未确认。核查原尝试，禁止重发。")
	switch r.Stage {
	case quotaPasted:
		hint = i18n.Tr("agy pasted but not submitted. Preserve the draft and follow up now. Do not press Enter.", "agy 已粘贴未提交。立即跟进，保留草稿，禁止补回车。")
	case quotaSubmitUnknown:
		hint = i18n.Tr("agy submission uncertain. Check the original receipt. Do not resend.", "agy 提交结果未知。核对原回执，禁止重发。")
	case quotaReceived:
		hint = i18n.Tr("agy input received. Work not yet confirmed. Do not resend.", "agy 已接收，尚未确认开工。禁止重发。")
	}
	hqnudge.EnqueueKeyed("agy-receipt-"+quotaHash(p.SID)[:16], hqwake.Line(hqwake.ClassLimitsWarn, p.Pane, fmt.Sprintf("StopFailure #%d %s", p.Failure, r.Stage), hint))
}
