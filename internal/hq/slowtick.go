// The serve slow-tick evaluator (resource-watch + limits-watch): the SINGLE
// place that samples machine resources + subscription limits and nudges a live
// gtmux HQ on a NEW warning. It runs from the hub's one goroutine (server
// OnSlowTick), so its dedup markers have no read-check-write race — this is the
// fix for the limits·warn 3× bug (its nudge used to live in gatherUsage, which
// /api/usage + the HQ card + the CLI call concurrently).
package hq

import (
	"fmt"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/dispatchbridge"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/hqpane"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/limits"
	"github.com/chenchaoyi/gtmux/internal/prompt"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resource"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tabalert"
	"github.com/chenchaoyi/gtmux/internal/tmux"
	"github.com/chenchaoyi/gtmux/internal/usage"
)

// SlowTickEval is wired to server Deps.OnSlowTick. It evaluates resource +
// subscription-limit warnings, delivers the HQ summary tick, and nudges HQ once
// per new/changed warning.
func SlowTickEval() {
	endScope := hqpane.CacheScope()
	defer endScope()
	agents := radar.CachedAgents
	DrainHQNudges() // maintenance first, also on the 3s fast tick
	// Commander presence & flow estimator (proactive-hq Phase 2): CGO-free HID + tmux
	// activity classification (DeepFocus / Breakpoint / Available / Away).
	pres := presenceSweep(time.Now().Unix(), false)
	// Resource: sample + nudge on a NEW machine warn TIER. Dedup keys on the tier
	// (amber/red), NOT the exact warn value — disk-free jittering 40→39→38 GB stays
	// amber and must NOT re-nudge per GB (the by-tier fix) — and the tier itself is
	// damped three ways (hysteresis + confirmation + restate interval) so a value
	// dithering ON a threshold can't re-alert either.
	rep := radar.CurrentResource()
	if resourceTierGate(rep.Machine, time.Now().Unix()) {
		nudgeHQPane(resourceWarnLine(rep), "")
	}
	// Limits: cache-gated refresh (spawns claude at most once per TTL), nudge on
	// a new weekly-window crossing. (Moved here from gatherUsage — the 3× fix.)
	// Dedup keys on the WINDOW identity, so a % climbing within the same window
	// (93→94→95%) doesn't re-nudge. Deliberately NOT tier-gated like resource: a
	// window identity has no severity order, so "less severe" is undefined and a
	// suppressed first warning for a new window would be a loss, not a damped flap.
	lr, _ := limits.Get(limits.LoadConfig(), false, time.Now())
	nudgeOnChange("limitswarn", limitsTierKey(lr.Warn),
		hqwake.Line(hqwake.ClassLimitsWarn, "", lr.Warn), "")
	agyQuotaSweep(lr.Windows, agents)
	// Terminal-tab attention marker: the BACKSTOP. The hook updates it instantly on a
	// waiting transition; this catches a pane whose event never landed, a session created
	// since, and a marker left behind by a pane that is gone. No-op when the feature is off.
	tabalert.Reconcile()
	// Lifecycle watchdog (charter M5): escalate a pane stuck waiting past the timeout.
	watchdogSweep(time.Now().Unix(), agents)
	// Spinning-worker watchdog (proactive-hq): alert HQ once per continuous working
	// episode when a non-HQ pane works past the stall threshold without finishing.
	spinWatchSweep(time.Now().Unix(), agents)
	// Workspace neglect sensor (proactive-hq): wake HQ with 24h per-matter dedup when
	// open matters become stale or require hold closure audit.
	matterNeglectSweep(time.Now().Unix())
	// Scheduled horizon brief (proactive-hq): emit morning/EOD digest trigger only
	// outside quiet hours and only when material items exist (zero-change gated).
	horizonBriefSweep(time.Now(), agents)
	// Off-pane Git hygiene & opt-in PR/CI sensors + conditional GoalHold evaluator (Phase 3).
	gitWatchSweep(time.Now().Unix())
	prWatchSweep(time.Now().Unix())
	holdTriggerSweep(time.Now().Unix(), agents, rep, pres)
	// Stuck-dispatch (stuck-dispatch-waiting): a dispatched worker blocked BEFORE running
	// a turn (startup/permission gate, or its goal left unsubmitted) fires no hook, so it
	// would read idle → done. Persist a `waiting` marker + fire one `waiting` wake so HQ
	// unblocks it instead of being told the task finished.
	stuckDispatchSweep(agents)
	// Resolved backstop (hq-send-delivery-reliability B): fire a `resolved` wake when a
	// pane LEAVES the waiting state via a path no hook event covers — a permission/
	// question approved in the source window, after which the agent just resumes (Claude
	// registers no PostToolUse, so its wait marker lingers until the eventual Stop). The
	// hook's resolved emit is event-gated; this observes the radar's status transition.
	resolvedTransitionSweep(agents)
	// HQ self-heal (hq-self-heal-robustness): clear optional CLI feedback surveys
	// blocking an idle HQ composer, enqueue at most one bounded recovery wake on a
	// transient HQ error, and trigger guarded auto-rotation on consecutive broken-
	// session errors (reusing the cached radar snapshot — zero extra radar scans).
	hqSelfHealSweep(time.Now().Unix(), agents)
	// Wake-channel watchdog (hq-wake-reliability): the knock itself can break —
	// escalate OUT of band when it does.
	wakeWatchdog(time.Now().Unix())
	// Remote access (diagnostics 2.9): tell HQ when the tunnel goes down or comes back,
	// from the tunnel's own status.
	tunnelWatch(time.Now().Unix())
	// Self-check sensor (hq-attention-system §8): raise a self-check trigger to HQ when
	// due (idle/threshold/daily), rate-limited to ≤ 1/h. No LLM here —HQ does the pass.
	selfCheckSensor(time.Now().Unix())
	// Learn each model's real context window from the logs already on disk, once
	// (model-window-evidence). Without it a 1M model reads against 200k until it grows
	// past 200k — and HQ never grows past it, because at 75%% of the wrong denominator it
	// is told to rotate. Resident trigger on purpose: a periodic job without one does not
	// run at all, which this codebase has paid for.
	usage.BackfillWindows()
	// Automatic core recovery is interval/size bounded and content-deduplicated.
	// A new point must be durably validated before managed retention can retire an
	// old one. Legacy archives are protected independently of the new defaults.
	if _, _, err := Snapshot(time.Now()); err != nil {
		// A failed snapshot is not worth interrupting anyone; doctor reports the gap.
		_ = err
	}
	// Distill sensor (hq-knowledge-distillation): raise a periodic knowledge-distillation
	// trigger when due (weekly floor / event-volume floor, zero-change gated, ≤ 1/day).
	// No LLM here —HQ distils the fleet delta into the KB and prunes stale.
	distillSensor(time.Now().Unix())
	// Transcript miner (hq-transcript-mining): once a day, read what the agents' logs
	// gained, subtract what the machine wrote, queue correction-shaped exchanges and
	// recurring tool errors as distill candidates. Deliberately AFTER the distill sensor:
	// a pass that fills the spool is seen by the next tick's spool floor, not this one's,
	// so a distill wake never carries a queue HQ has not been told about.
	mineSensor(time.Now().Unix())
	// Session insights incremental index (session-insights): keep the single-ledger
	// analytics index warm within a tight 250ms budget every 5 minutes (0 LLM tokens).
	insightsSensor(time.Now().Unix())
	// Summary tick (hq-perception-v2): deliver the periodic brief wake ONLY when
	// outcome-level changes accumulated (the zero-change gate — a quiet interval
	// injects nothing and costs no tokens).
	hqSummaryTick(time.Now().Unix())
	// Completeness net (hq-watermark-wakes): knock when the stream has moved past HQ's
	// consumption watermark and stayed there. Deliberately LAST of the wake-raising
	// sensors — everything above has already had its chance to knock about the specific
	// events it recognizes, so this only ever speaks about what none of them claimed.
	unreadSensor(time.Now().Unix())
	// HQ session health (hq-self-rotate): the one sensor whose subject is the supervisor
	// itself — is this session still fit to judge, or is it long/full enough that its own
	// output starts reading back as input? HQ cannot self-detect that (the failing faculty
	// is the one that would have to notice) and cannot self-schedule it (no timer between
	// wakes), so the resident tick asks on its behalf and HQ does the rotation.
	selfRotateSensor(time.Now().Unix())
	// Disk hygiene (resource-watch): cap the never-rotated launchd logs + prune the
	// uploads sink so gtmux can't fill the disk with its own output. Time-gated to
	// ≤ 1/30 min; silent housekeeping (no HQ nudge).
	diskHygieneSweep(time.Now().Unix())
	// Live-pane hygiene (restore-durability): drop pane-keyed state whose pane tmux no
	// longer has. Not a disk-space concern — a pane id is a REUSED number, so a record
	// outliving its pane doesn't go quiet, it starts describing somebody else's session.
	deadPaneSweep(time.Now().Unix())
}

// hqSummaryTick delivers the `tick` wake when due: at least one pending outcome
// AND (interval elapsed OR burst threshold). Gated on a live HQ; the tally keeps
// accumulating when HQ is away and the first tick after it returns covers it all.
func hqSummaryTick(now int64) {
	if inStartupCooldown(now) {
		return
	}
	if !hqwake.TickDue(now, hqwake.Load()) {
		return
	}
	pane := hqpane.Find()
	if pane == "" {
		return // no HQ to wake — leave the tally accumulating
	}
	if line := hqwake.ConsumeTick(now, events.LatestSeq()); line != "" {
		hqnudge.Deliver(pane, line)
	}
}

// DrainHQNudges flushes any HQ nudges queued behind a half-typed draft (or a pane in
// copy-mode, or a moment with no resolvable HQ). Wired to the 3s fast tick: a knock
// that arrives while the user is typing must land in seconds, not wait on the
// resource-sampling cadence. Cheap-gated on Pending() — a dir scan — so a quiet queue
// costs no tmux at all.
func DrainHQNudges() {
	hqnudge.ObserveWakeEvidence(time.Now())
	ProcessPendingHQRotation() // reserve a ready window before any new automatic wake
	if hqnudge.Pending() {
		hqnudge.Drain(hqpane.Find())
	}
}

// journalDegradation appends one perception-degradation control record to the
// session JOURNAL — the carrier the pull side actually reads. These records used
// to go through hqsurface.EmitControl, which writes ONLY to the feed spool: neither
// reader could receive them there (the playbook tells HQ not to tail the feed,
// and `gtmux events` reads the journal), so 75 degradation records accumulated
// invisible to every query — the same #647 failure shape the maintenance
// triggers already escaped. NOT an audit record: a degradation is new
// information for HQ, so it counts toward the consumption debt and reaches HQ
// through the completeness net even when the wake channel is the casualty.
func journalDegradation(event, summary string, now int64) {
	events.Append(events.Record{
		Ts: now, Event: event, Summary: summary, Severity: events.SevImportant,
	})
}

// wakeWatchdog uses the independent notice channel even when HQ is absent.
func wakeWatchdog(now int64) {
	watchWakeHealth(now, hqnudge.ReadHealth(now))
}

// wakeHeldCause names why gtmux cannot type into the HQ pane, in the words the journal
// keeps (English, machine-side); "" when it can, or when there is no HQ to ask about.
// The decision itself is dispatch.Reach — the one answer to "may I type here?".
func wakeHeldCause() string {
	pane := hqpane.Find()
	if pane == "" {
		return ""
	}
	if state.Exists(state.WaitingPath(pane)) {
		return "the HQ agent is waiting for user input"
	}
	if state.Exists(state.ActivePath(pane)) {
		return "the HQ pane is busy or its active marker has not cleared"
	}
	why, ok := dispatch.Reach(dispatchbridge.DispatchIO(pane))
	if ok {
		return ""
	}
	switch why {
	case dispatch.ReachCopyMode:
		return "the HQ pane " + pane + " is scrolled into copy-mode (press q there)"
	case dispatch.ReachDraft:
		return "the HQ pane " + pane + " has unsent text in its input box"
	case dispatch.ReachWaiting:
		return "the HQ pane " + pane + " is waiting for user input"
	case dispatch.ReachFeedbackSurvey:
		return "the HQ pane " + pane + " has an optional CLI feedback survey blocking the composer"
	default:
		return "no input box could be read in the HQ pane " + pane
	}
}

// wakeNotifyMessage is the desktop alarm's line. It is the carrier that does not depend
// on the broken channel, so it is the one that most needs to say what to DO.
func wakeNotifyMessage(cause string) string {
	switch {
	case strings.Contains(cause, "copy-mode"):
		return i18n.Tr("The HQ pane is scrolled into copy-mode. Press q there and the queued wakes deliver.",
			"HQ 窗格滚进了 copy-mode，在那里按 q，积压的唤醒就会送达。")
	case strings.Contains(cause, "unsent text"):
		return i18n.Tr("The HQ pane has unsent text in its input box, so wakes wait instead of appending to it.",
			"HQ 窗格输入框里有未提交的内容，唤醒会等着，不会拼在它后面。")
	case strings.Contains(cause, "feedback survey"):
		return i18n.Tr("An optional CLI feedback survey is blocking the HQ composer. Dismiss it (e.g. press 0/Skip) if auto-dismiss did not clear it, and queued wakes will resume.",
			"一个可选的 CLI 体验评分条占住了 HQ 输入框。如自动跳过未生效，在 HQ 窗格按 0（Skip）关闭后，积压的唤醒会自动恢复。")
	case strings.Contains(cause, "waiting for user input"):
		return i18n.Tr("HQ is paused waiting for your input. Answer the prompt in HQ and queued wakes will resume.",
			"HQ 正在等待你的输入确认，在 HQ 窗格处理后积压的唤醒会自动恢复送达。")
	case strings.Contains(cause, "busy or its active marker"):
		return i18n.Tr("HQ has been marked busy for an extended period. Check the HQ pane if the turn appears stuck.",
			"HQ 长时间处于忙碌标记状态，若当前回合卡住请打开 HQ 窗格检查。")
	}
	return i18n.Tr("Wake lines aren't reaching the HQ pane. Check its input box for text stuck there.",
		"唤醒信号没能进入 HQ 窗格，检查输入框里是不是卡着没提交的内容。")
}

// resourceHeldPath records the tier the anti-flap rules currently HOLD for the
// machine — the memory a sticky threshold needs (was 14.9 GB a fall out of red, or a
// dither inside its exit band?). Distinct from the gate's own state, which tracks
// belief and speech rather than the reading.
func resourceHeldPath() string { return state.StorePath("resourcewarn-held") }

// resourceTierGate runs one machine sample through the three anti-flap rules and
// reports whether to nudge: hysteresis on the thresholds (internal/resource), then
// the confirmation window + restate interval + escalation exemption (the tier gate).
// Single-writer (the serve tick), so its markers have no read-modify-write race.
func resourceTierGate(m resource.Machine, now int64) bool {
	held := tierFromString(state.ReadMarker(resourceHeldPath()))
	sticky := resource.MachineTierSticky(held, m)
	if sticky != held {
		_ = state.WriteMarker(resourceHeldPath(), sticky.String())
	}
	key := ""
	if sticky != resource.TierNormal {
		key = sticky.String()
	}
	return tierGate("resourcewarn", key, now, resource.ConfirmSamples(), resource.MinRestateSecs())
}

// tierFromString parses a persisted tier name (anything unrecognized = normal, which
// is also the correct reading of a first-ever sample).
func tierFromString(s string) resource.Tier {
	switch s {
	case resource.TierAmber.String():
		return resource.TierAmber
	case resource.TierRed.String():
		return resource.TierRed
	default:
		return resource.TierNormal
	}
}

// stuckDispatchSweep persists a `waiting` marker + fires ONE immediate `waiting` wake
// for a tracked dispatch stuck before running OR a Codex approval whose ownerless hook
// could not safely name a pane. Both are screen-confirmed and have no hook marker.
// Single-writer (slow-tick only);
// the marker-existence check dedups (one wake per stuck episode). It clears when the pane
// un-sticks — `resolveWaiting` removes a stale marker once the pane is genuinely idle.
func stuckDispatchSweep(gather func() []radar.Pane) {
	for _, p := range gather() {
		// Only a screen-confirmed wait without a hook marker needs this backstop.
		if p.Status != "waiting" || state.Exists(state.WaitingPath(p.PaneID)) {
			continue
		}
		src := hqnudge.WaitingSourceForPane(p.PaneID)
		kind := radar.StuckDispatchKind(p.PaneID, p.Agent)
		if kind == "" {
			kind = radar.ScreenWaitKind(p.PaneID, p.Agent)
		}
		if kind == "" {
			continue
		}
		if state.WriteMarker(state.WaitingPath(p.PaneID), kind) == nil {
			detail := "stuck before running — " + kind
			if kind == "permission" {
				detail = "approval menu on screen"
			}
			if target := hqpane.Find(); target != "" {
				hqnudge.DeliverWaiting(target, hqwake.Line(hqwake.ClassWaiting, p.Loc+" ("+p.PaneID+")", detail),
					src, kind, "", "", "", "")
			}
		}
	}
}

// resolvedVerdict is resolvedDecide's outcome for one pane sample.
type resolvedVerdict int

const (
	resolvedHold  resolvedVerdict = iota // no change (not tracked, or a flicker to keep tracking)
	resolvedTrack                        // (re)record the pane as waiting on `kind`
	resolvedEmit                         // waiting→clear CONFIRMED: emit resolved + clear tracker/marker
)

// resolvedDecide is the PURE transition rule (no IO, testable). From the pane's
// DISPLAYED status, the kind we last tracked it waiting on, the current waiting-marker
// kind, and whether the screen STILL shows a wait (menu/gate), it decides the
// resolved-backstop action. On resolvedTrack the tracker value is the returned `kind`;
// on resolvedEmit the cleared kind is the caller's lastTracked.
//
// The signal is the DISPLAYED status (resolveWaiting flips a fresh-marked pane to
// "working" once the approved tool runs, even while the hook marker lingers), so a
// permission approved in the source window reads as waiting→working here even though no
// hook cleared the marker. screenWaits is the flicker guard: a one-tick liveWorking flip
// while the approval card is still on screen must NOT read as resolved.
func resolvedDecide(status, lastTracked, markerKind string, screenWaits bool) (resolvedVerdict, string) {
	if status == "waiting" {
		if markerKind == "" {
			markerKind = "pending"
		}
		return resolvedTrack, markerKind
	}
	if lastTracked == "" || screenWaits {
		return resolvedHold, ""
	}
	return resolvedEmit, ""
}

// resolvedTrackPath is the slow-tick's per-pane tracker of the kind it last saw a pane
// waiting on — the state resolvedDecide compares against to detect a waiting→clear edge.
// Single-writer (slow-tick only), so no read-modify-write race.
func resolvedTrackPath(pane string) string {
	return state.WorkflowPath("hqwake", "resolved-track-"+pane)
}

// resolvedTransitionSweep fires a `resolved` wake when a pane LEAVES the waiting state
// via a path no hook event covers (hq-send-delivery-reliability B). It is the BACKSTOP
// to the hook's event-gated resolved emit: the hook fires only on
// {UserPromptSubmit,Resumed,Stop,StopFailure}, but a permission/question approved in the
// pane's OWN window and resumed produces none of those promptly (Claude registers no
// PostToolUse), so HQ would hold a stale needs-you until the eventual Stop. This tracks
// each pane's waiting kind and, on a confirmed waiting→non-waiting edge, emits ONE
// resolved — deduped against the hook via hqwake.ClaimResolved and delivered on the
// acked hqnudge channel. On emit it also drops the lingering hook waiting marker (safe:
// the edge is screen-confirmed clear), so a later Stop can't double-announce it.
func resolvedTransitionSweep(gather func() []radar.Pane) {
	now := time.Now().Unix()
	for _, p := range gather() {
		pane := p.PaneID
		last := state.ReadMarker(resolvedTrackPath(pane))
		markerKind := state.ReadMarker(state.WaitingPath(pane))
		// Capture only for a transition CANDIDATE (was tracked waiting, now not) — the
		// flicker guard, paid once per edge rather than per pane per tick.
		screenWaits := false
		if p.Status != "waiting" && last != "" {
			colorCap := tmux.CaptureFullColor(pane)
			plainCap := tmux.CaptureFull(pane)
			screenWaits = prompt.ActionableWaitingOptions(plainCap) != nil || prompt.IsStartupGate(colorCap, p.Agent)
		}
		switch v, kind := resolvedDecide(p.Status, last, markerKind, screenWaits); v {
		case resolvedTrack:
			if kind != last {
				_ = state.WriteMarker(resolvedTrackPath(pane), kind)
			}
		case resolvedEmit:
			if hqwake.ClaimResolved(pane, now) {
				nudgeHQPane(hqwake.Line(hqwake.ClassResolved, p.Loc+" ("+pane+")", "was "+last), "")
			}
			state.Remove(resolvedTrackPath(pane))
			state.Remove(state.WaitingPath(pane)) // screen-confirmed clear → drop the lingering marker
		}
	}
}

// wakeExtraSep joins a wake line and the free text nudgeHQPane appends to it.
const wakeExtraSep = " — "

// resourceWarnLine is the `resource·warn` line for a report, the same at the tick that
// raises it and at the probe that re-reads it before delivery.
func resourceWarnLine(rep resource.Report) string {
	line := hqwake.Line(hqwake.ClassResourceWarn, "", rep.Machine.Warn)
	if t := orphanTail(rep); t != "" {
		line += wakeExtraSep + t
	}
	return line
}

// nudgeHQPane types msg into a live HQ pane, with extra appended when non-empty (the
// reclaim hint). For an alert whose dedup already decided it should speak.
func nudgeHQPane(msg, extra string) {
	pane := hqpane.Find()
	if pane == "" {
		return
	}
	if extra != "" {
		msg += wakeExtraSep + extra
	}
	hqnudge.Deliver(pane, msg) // draft-guarded like every other HQ injection
}

// limitsTierKey reduces a limits warn ("week (fable) 93%") to its window identity
// ("week (fable)") so the dedup fires once per window crossing, not per % it climbs.
// "" (no warn) clears the marker.
func limitsTierKey(warn string) string {
	warn = strings.TrimSpace(warn)
	if warn == "" {
		return ""
	}
	if i := strings.LastIndexByte(warn, ' '); i > 0 {
		return strings.TrimSpace(warn[:i])
	}
	return warn
}

// nudgeOnChange sends msg to a live HQ pane only when the dedupKey DIFFERS from the
// key recorded in the marker; a same-key repeat is suppressed. Pass a TIER/LAYER key
// (not the raw jittering value) so intra-tier drift doesn't re-nudge. extra is
// appended to the message (e.g. the reclaim hint), when non-empty.
func nudgeOnChange(marker, dedupKey, msg, extra string) {
	if !markerChanged(marker, dedupKey) {
		return
	}
	nudgeHQPane(msg, extra)
}

// markerChanged reports whether dedupKey differs from the marker's last value, and
// persists the new key when it does. An empty key CLEARS the marker and returns false
// (nothing to nudge). This is the by-TIER dedup core — testable without tmux.
func markerChanged(marker, dedupKey string) bool {
	path := state.StorePath(marker)
	if dedupKey == state.ReadMarker(path) {
		return false // unchanged tier → never re-nudge
	}
	if dedupKey == "" {
		state.Remove(path)
		return false
	}
	return state.WriteMarker(path, dedupKey) == nil
}

// orphanTail is the ADVISORY half of a resource warning: one suggestion of what could be
// reclaimed. It is deliberately decoupled from the alarm (standing-wake-backoff §4.2) —
// the alarm is "the machine is short of X" and stands on its own, while the suggestion is
// a guess. The iOS-Simulator-runtime suggestion in particular was measured wrong ×6 while
// being the only information the line carried, which is how a true alarm came to read as
// a false one. So it is marked as a guess, and its absence never withholds the alarm.
//
// It must also be a suggestion for the SHORTAGE AT HAND, which it was not. An orphan is a
// PROCESS and its size is sampled resident memory, not a disk-reclaim estimate —
// yet the tail rode every warning, including "disk getting low". Acting on it did the
// wrong thing, and on 2026-09-08 that cost a day across two HQ sessions: a three-day-old
// "kill 568MB or 902MB?" question that gave no disk-reclaim evidence, then the
// same disk line suggesting ten simulator processes while the one candidate on the list
// held 56MB. The second HQ re-measured, read `rss_mb: 48`, and relayed it anyway —
// because nothing in the sentence said which quantity it was.
//
// So this HQ tail is limited to memory/load warnings and labels the sampled RSS as memory,
// not guaranteed savings. The full resource CLI can still show disk and candidates together.
// Ending a process does not itself delete its disk files; indirect disk effects depend on
// swap or open references to already unlinked files. Measure actual before/after resource
// use for any authorized action. A candidate grants no permission: verify current identity,
// purpose and dependencies within the existing scope (docs/development-storage.md, section 3).
// Reported as an issue by the machine that hit it (#1109).
func orphanTail(rep resource.Report) string {
	if len(rep.Orphans) == 0 {
		return ""
	}
	switch rep.Machine.WarnKey {
	case resource.WarnMemoryCritical, resource.WarnMemoryWarn,
		resource.WarnLoadCritical, resource.WarnLoadHigh:
	default:
		// Keep disk and battery warning tails free of process guesses; sampled RSS
		// cannot establish a remedy for either condition.
		return ""
	}
	o := rep.Orphans[0]
	tail := "maybe reclaimable: " + o.Comm
	if o.RSSMB > 0 {
		tail += fmt.Sprintf(i18n.Tr(" · %dMB memory", " · %dMB 内存"), o.RSSMB)
	}
	return tail
}
