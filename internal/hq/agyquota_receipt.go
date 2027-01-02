package hq

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// A pending receipt can only observe a landed send. It carries no prompt,
// authorization token or retry instruction.
type quotaReceipt struct {
	Plan      quotaPlan
	Submitted int64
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
		started := false
		if now >= r.Submitted && now-r.Submitted < 300 {
			steps, ok := read(r.Plan)
			if ok && !quotaStarted(steps, r.Plan.Step, r.Submitted) {
				continue
			}
			started = ok
		}
		if os.Remove(path) == nil {
			settle(r, started)
		}
	}
}

func reportQuotaReceipt(r quotaReceipt, started bool) {
	outcome := "work-unconfirmed"
	hint := i18n.Tr("agy work still unconfirmed. Keep the alert. Do not resend.", "agy 仍未确认开工。保留告警，禁止重发。")
	if started {
		outcome = "started"
		hint = i18n.Tr("agy work confirmed after delivery. Verify the result separately.", "agy 已确认开工，任务结果仍需验收。")
	}
	p := r.Plan
	events.Append(events.Record{Ts: time.Now().Unix(), Event: "gtmux:audit:agy-quota", Pane: p.Pane, AgentSession: p.SID, Summary: fmt.Sprintf("failure=%d late %s", p.Failure, outcome)})
	hqnudge.EnqueueKeyed("agy-receipt-"+quotaHash(p.SID)[:16], hqwake.Line(hqwake.ClassLimitsWarn, p.Pane, fmt.Sprintf("StopFailure #%d", p.Failure), hint))
}
