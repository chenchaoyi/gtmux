// `gtmux events` — read or --follow the session event stream (session-events):
// the hook appends every lifecycle event of every session to a rotated log, and
// this is the terminal-native SUBSCRIPTION to it — gtmux HQ tails it to stay
// aware of any session's execution, the equivalent of the apps' SSE stream.
package hq

import (
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/agentcaller"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hqwake"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/sessionpolicy"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// parseSince turns "10m"/"2h"/"90s"/"3d"/"45" (bare = seconds) into seconds, 0 on error.
func parseSince(s string) int64 {
	sec, _ := parseSinceWindow(s)
	return sec
}

func parseSinceWindow(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	mult := int64(1)
	switch s[len(s)-1] {
	case 's':
		s = s[:len(s)-1]
	case 'm':
		mult, s = 60, s[:len(s)-1]
	case 'h':
		mult, s = 3600, s[:len(s)-1]
	case 'd':
		mult, s = 86400, s[:len(s)-1]
	}
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0, false
	}
	return int64(n) * mult, true
}

// validSeverity reports whether a --severity value is one of the known tiers.
func validSeverity(level string) bool {
	switch level {
	case events.SevRoutine, events.SevNotable, events.SevImportant:
		return true
	}
	return false
}

// A finite read has one caller. Resolving it can enumerate tmux panes and
// processes. Keep the lookup local to this read, and recheck on a live stream.
func eventVisibility(all, streaming bool, isHQ func() bool) func(events.Record) bool {
	if !streaming {
		isHQ = sync.OnceValue(isHQ)
	}
	return func(r events.Record) bool {
		return all || events.IsAudit(r) || !isHQ() ||
			sessionpolicy.ObserveEvent(r.Pane, r.Agent, r.AgentSession, r.Client, r.Ts, r.HomeID)
	}
}

// CmdEvents implements `gtmux events [--follow] [--json] [--since <dur>]
// [--since-seq <n>] [--severity <level>]`.
func CmdEvents(args []string) int {
	follow, jsonOut, all, acts := false, false, false, false
	since := int64(0)
	sinceSet := false     // --since given, 0 included: `--follow --since 0` means new events only
	sinceSeq := int64(-1) // -1 = not given (0 is a valid cursor: "everything retained")
	ackSeq := int64(-1)   // -1 = not given (0 is a valid ack: "back to the start")
	minSeverity := ""     // "" = no filter
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--follow" || a == "-f":
			follow = true
		case a == "--json":
			jsonOut = true
		case a == "--all":
			all = true
		case a == "--acts":
			// The supervisor's OWN acts (dispatch, reap, knowledge, rotate, self-check…),
			// the same partition GET /api/hq/events?acts=1 applies. The wake plumbing
			// outnumbers the acts forty to one on a real machine, so a consumer asking
			// "what did HQ do today" must not have to read it.
			acts = true
		case a == "--since":
			if i+1 >= len(args) {
				i18n.Sae("gtmux events: --since requires a duration (e.g. 10m, 2h, 90s)", "gtmux events: --since 需要指定时间范围（如 10m、2h、90s）")
				return 2
			}
			i++
			sec, ok := parseSinceWindow(args[i])
			if !ok {
				i18n.Sae("gtmux events: invalid --since value '"+args[i]+"' (use e.g. 10m, 2h, 90s, or 0)", "gtmux events: 无效的 --since 值 '"+args[i]+"'（可用 10m、2h、90s 或 0）")
				return 2
			}
			since, sinceSet = sec, true
		case strings.HasPrefix(a, "--since="):
			raw := strings.TrimPrefix(a, "--since=")
			sec, ok := parseSinceWindow(raw)
			if !ok {
				i18n.Sae("gtmux events: invalid --since value '"+raw+"' (use e.g. 10m, 2h, 90s, or 0)", "gtmux events: 无效的 --since 值 '"+raw+"'（可用 10m、2h、90s 或 0）")
				return 2
			}
			since, sinceSet = sec, true
		case a == "--since-seq":
			if i+1 >= len(args) {
				i18n.Sae("gtmux events: --since-seq requires a non-negative integer", "gtmux events: --since-seq 需要指定非负整数")
				return 2
			}
			i++
			n, err := strconv.ParseInt(strings.TrimSpace(args[i]), 10, 64)
			if err != nil || n < 0 {
				i18n.Sae("gtmux events: invalid --since-seq '"+args[i]+"' (expected integer >= 0)", "gtmux events: 无效的 --since-seq '"+args[i]+"'（需为 >= 0 的整数）")
				return 2
			}
			sinceSeq = n
		case strings.HasPrefix(a, "--since-seq="):
			raw := strings.TrimPrefix(a, "--since-seq=")
			n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
			if err != nil || n < 0 {
				i18n.Sae("gtmux events: invalid --since-seq '"+raw+"' (expected integer >= 0)", "gtmux events: 无效的 --since-seq '"+raw+"'（需为 >= 0 的整数）")
				return 2
			}
			sinceSeq = n
		case a == "--ack":
			if i+1 >= len(args) {
				i18n.Sae("gtmux events: --ack requires a non-negative integer", "gtmux events: --ack 需要指定非负整数")
				return 2
			}
			i++
			n, err := strconv.ParseInt(strings.TrimSpace(args[i]), 10, 64)
			if err != nil || n < 0 {
				i18n.Sae("gtmux events: invalid --ack '"+args[i]+"' (expected integer >= 0)", "gtmux events: 无效的 --ack '"+args[i]+"'（需为 >= 0 的整数）")
				return 2
			}
			ackSeq = n
		case strings.HasPrefix(a, "--ack="):
			raw := strings.TrimPrefix(a, "--ack=")
			n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
			if err != nil || n < 0 {
				i18n.Sae("gtmux events: invalid --ack '"+raw+"' (expected integer >= 0)", "gtmux events: 无效的 --ack '"+raw+"'（需为 >= 0 的整数）")
				return 2
			}
			ackSeq = n
		case a == "--severity":
			if i+1 >= len(args) {
				i18n.Sae("gtmux events: --severity requires routine, notable, or important", "gtmux events: --severity 需要指定 routine、notable 或 important")
				return 2
			}
			i++
			if !validSeverity(args[i]) {
				i18n.Sae("gtmux events: invalid --severity '"+args[i]+"' (use routine|notable|important)", "gtmux events: 无效的 --severity '"+args[i]+"'（可选：routine | notable | important）")
				return 2
			}
			minSeverity = args[i]
		case strings.HasPrefix(a, "--severity="):
			v := strings.TrimPrefix(a, "--severity=")
			if !validSeverity(v) {
				i18n.Sae("gtmux events: invalid --severity '"+v+"' (use routine|notable|important)", "gtmux events: 无效的 --severity '"+v+"'（可选：routine | notable | important）")
				return 2
			}
			minSeverity = v
		case a == "-h" || a == "--help":
			return eventsUsage()
		default:
			i18n.Sae("gtmux events: unknown option '"+a+"'", "gtmux events: 未知选项 '"+a+"'")
			return 2
		}
	}

	if ackSeq >= 0 {
		return cmdEventsAck(ackSeq) // explicit writeback; reads nothing
	}

	// Filter to "this level and above" so a supervisor can triage without reading every
	// raw line (an absent severity on a legacy record ranks as routine). A filtered read
	// is a SHORTCUT, not a complete picture: `important` is the escalation subset, and
	// reconciling is the unfiltered `--since-seq` delta's job.
	minRank := events.SeverityRank(minSeverity)
	// Colour is decided ONCE, not per line: a terminal reader gets the attention grade in
	// the same palette the wake lines use, and a pipe / file / --json consumer gets the
	// bytes it always got (hq-signal-ergonomics §6).
	color := i18n.ColorEnabled()
	// Read-time attribution for a record the hook could not name a pane for (see
	// eventsattr.go). Lazily built, so a stream without such records costs nothing.
	var attr attributor
	// Read-time attribution of the OTHER question: who wrote the prompt (issue #1156).
	// Filled in for a delta read below, where the whole window is in hand; empty for the
	// follow/tail paths, which see one record at a time and have nothing to join against.
	author := map[int64]string{}
	visible := eventVisibility(all, follow && sinceSeq < 0, isHQRead)
	print := func(r events.Record) {
		if minSeverity != "" && events.SeverityRank(r.Severity) < minRank {
			return
		}
		if acts && !events.IsSupervisorAct(r) {
			return
		}
		if !visible(r) {
			return
		}
		att := attr.attributedPane(r)
		who := author[r.Seq]
		if jsonOut {
			b, _ := json.Marshal(r)
			if who != "" {
				// Alongside the record, like attributed_pane and for the same reason: a
				// consumer has to be able to tell what was OBSERVED from what was worked
				// out. Absent means no delivery answers for the prompt (normally the person
				// at the keyboard; not proof of it).
				b = append(b[:len(b)-1], []byte(`,"author":`+strconv.Quote(who)+`}`)...)
			}
			if att != "" {
				// Added ALONGSIDE the record, never merged into `pane`: a consumer must
				// be able to tell what was observed from what was worked out, and a
				// record that arrives with a pane it was never recorded with is exactly
				// the kind of quiet fiction this whole change is about.
				b = append(b[:len(b)-1], []byte(`,"attributed_pane":`+strconv.Quote(att)+`}`)...)
			}
			fmt.Println(string(b))
		} else {
			line := events.FormatAttributed(r, att)
			if who != "" {
				line += "  ← " + who
			}
			fmt.Println(hqwake.GradeOfSeverity(r.Severity).Paint(line, color))
		}
	}

	if sinceSeq >= 0 {
		// Sequence-filtered delta read (hq-perception-v2): everything retained with
		// seq strictly greater than the cursor, oldest first — the pull-on-wake
		// primitive. Combinable with --severity/--json; --follow is ignored (one-shot).
		//
		// The read audits itself at the moment of consumption (retire-perception-spool):
		// a hole between the cursor and the retained tail, or inside it, means events
		// rotated away unread. The warning rides stderr so --json stdout stays parseable,
		// and it directs a digest-snapshot rebuild BEFORE acking — acking over a gap
		// would silently forgive the loss.
		delta, gap := events.ReadSince(sinceSeq)
		maxSeq := sinceSeq
		for _, r := range delta {
			if r.Seq > maxSeq {
				maxSeq = r.Seq
			}
		}
		if gap {
			// The suggested ack target is the COUNTER, not the retained tail: with an
			// empty tail maxSeq would equal the cursor (a no-op suggestion), and the
			// counter is what "reconciled through now" actually means. --ack clamps to
			// it anyway.
			ackTo := events.CurrentSeq()
			i18n.Sae("⚠ CRITICAL: event-sequence gap. Events between your cursor and the retained tail were rotated away unread. This read did not advance how far you have read: rebuild from `gtmux digest --json`, then write it back with `gtmux events --ack "+strconv.FormatInt(ackTo, 10)+"`",
				"⚠ 严重：事件序号断档。游标到留存事件之间有事件在未读时被轮转掉了。本次读取没有推进你读到的位置：先用 `gtmux digest --json` 重建，再用 `gtmux events --ack "+strconv.FormatInt(ackTo, 10)+"` 回写")
		}
		// WHO wrote each prompt, worked out from the WHOLE delta — including the audit
		// trail the pull view is about to hide. The evidence is read for the answer, not
		// for display: what is hidden and what is owed are both untouched (issue #1156).
		author = events.AuthorOf(delta)
		// The debt view hides HQ's own echo and gtmux's audit trail, which is exactly what
		// --acts asks for, so an acts read skips it (%12, 2026-10-06: `--acts --since-seq`
		// printed nothing over an audit:send).
		shown, hidden := pullView(delta, minSeverity == "" && !all && !acts)
		for _, r := range shown {
			print(r)
		}
		noteHiddenEcho(hidden)
		stampHQPull()
		// This delta read IS HQ's consumption writeback (hq-watermark-wakes): the everyday
		// path needs no new discipline, because pulling on a wake is what HQ already does.
		//
		// A FILTERED read deliberately does not count. `--severity important` shows the
		// escalation subset, so treating it as consumption would let HQ mark a range read
		// while never seeing most of it — the playbook's "a filter is a triage shortcut,
		// never your model of the world" turned from advice into mechanism. Reading
		// filtered simply leaves the debt standing, and the next knock names it again.
		//
		// --acts is filtered the same way, with or without --all: it shows the acts and
		// none of the fleet, so consuming would mark unseen fleet events read (%12: it
		// advanced the watermark over a Stop it never printed).
		if minSeverity == "" && !acts && !gap {
			// A gap read is NOT consumption (gap-holds-the-debt): advancing the
			// watermark here would give the warning exactly one chance to be seen
			// before the loss was forgiven. The debt stands until the explicit --ack.
			consumeHQRead(sinceSeq, maxSeq)
		}
		return 0
	}

	if !follow {
		// A bare `gtmux events` shows a recent window by default so it's useful
		// without a flag; --since overrides.
		if since == 0 {
			since = 3600 // last hour
		}
		window := events.Read(since, time.Now().Unix())
		author = events.AuthorOf(window) // the whole window is in hand, so who wrote it is too
		for _, r := range window {
			print(r)
		}
		stampHQPull()
		return 0
	}

	// --follow: replay the recent window, then stream each new event. Ctrl-C stops.
	since = followWindow(since, sinceSet)
	stop := make(chan struct{})
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-sig; close(stop) }()
	events.Follow(since, time.Now().Unix(), print, stop)
	return 0
}

// followWindow is how far back --follow replays before it streams: the bare read's last
// hour unless --since says otherwise, and `--since 0` for new events only. It defaulted
// to none, against the spec's "recent events, then each new one" (%12, 2026-10-06).
func followWindow(since int64, sinceSet bool) int64 {
	if !sinceSet {
		return 3600
	}
	return since
}

func eventsUsage() int {
	i18n.Say("usage: gtmux events [--follow|-f] [--json] [--all] [--acts] [--since 10m|2h|90s] [--since-seq N] [--severity routine|notable|important] [--ack N]",
		"用法：gtmux events [--follow|-f] [--json] [--all] [--acts] [--since 10m|2h|90s] [--since-seq N] [--severity routine|notable|important] [--ack N]")
	i18n.Say("  The live stream of every agent conversation's lifecycle events. It is the feed",
		"  每段 agent 对话的生命周期事件的实时流，gtmux HQ 和脚本都订阅它。")
	i18n.Say("  gtmux HQ and scripts tail. The bare form shows the last hour; --follow shows it",
		"  裸命令显示最近一小时；--follow 先显示这一小时，")
	i18n.Say("  too, then each new event as it lands, across rotation (--since 0: new only).",
		"  再逐条跟随新事件，跨 rotation 不断（--since 0 只看新事件）。")
	i18n.Say("  --severity filters to that tier and above: `important` = the escalation",
		"  --severity 过滤到该等级及以上：important = 升级流（阻塞/提问/崩溃），")
	i18n.Say("  subset (blocked/asking/crashed), `notable` = fleet changes too. A filter",
		"  notable = 连同变化流（指令、回合结束、生命周期）。过滤只是分诊捷径，")
	i18n.Say("  is a triage shortcut; reconcile it with the unfiltered --since-seq delta.",
		"  只是捷径，对账请用不过滤的 --since-seq 增量。")
	i18n.Say("  --acts: only the supervision's own records (every gtmux:* event except the wake",
		"  --acts：只看 HQ 这一侧的记录（所有 gtmux:* 事件，只去掉唤醒投递的")
	i18n.Say("  plumbing, gtmux:audit:wake-delivered and wake-dropped; self-check, distill and",
		"  gtmux:audit:wake-delivered 和 wake-dropped；自检、蒸馏、wake-degraded 都在）：")
	i18n.Say("  wake-degraded stay): what HQ did, without the knocks that woke it.",
		"  即 HQ 做了什么，不含把它敲醒的那些投递记录。")
	i18n.Say("  --since-seq N: one-shot delta read of everything after sequence N",
		"  --since-seq N：一次性读取序号 N 之后的全部事件（唤醒后拉增量用）。")
	i18n.Say("  (after a wake, HQ reads from the cursor the wake names, including anything since).",
		"  （唤醒之后，HQ 从唤醒给出的游标往后读，之后新到的事件也一并读到）。")
	i18n.Say("  An unfiltered --since-seq read from the HQ home or its subdirectories advances",
		"  在 HQ home 本目录或子目录运行不过滤的 --since-seq 读取，会推进已读水位；")
	i18n.Say("  the watermark unless the cursor skips ahead or a sequence gap is reported.",
		"  起点超前或报了序号断裂时不推进。--severity/--acts 过滤的读，加 --all 也不推进。")
	i18n.Say("  --severity/--acts reads do not consume, even with --all. In the HQ root, the",
		"  HQ home 本目录默认隐藏不计数的记录：自己的记录、无 pane 闪断与 gtmux 审计留痕；")
	i18n.Say("  default hides records that never counted; subdirectories and --all show the raw view.",
		"  子目录和 --all 显示原始视图；显示全量不豁免上面的消费条件。")
	i18n.Say("  --ack N: write that read position back explicitly (within the HQ home tree), when the",
		"  --ack N：显式回写读到的位置（仅 HQ home 目录树），用于以别的方式（如 digest 全量对账）")
	i18n.Say("  stream was reconciled another way (a full `gtmux digest`).",
		"  完成消费的场合。")
	return 0
}

// stampHQPull records HQ's pull freshness when THIS invocation ran from the HQ
// home (cwd-keyed — the same role rule the radar uses). Any other caller is not
// the supervisor and must not refresh its consumer stamp.
func stampHQPull() {
	if isHQRead() {
		hqwake.StampPull()
	}
}

// fromHQHome reports whether this invocation is the supervisor speaking — the cwd-keyed
// role rule the radar and the pull stamp already use. HQ's watermark is HQ's alone: a
// worker running `gtmux events` in some repo must never be able to declare the
// supervisor caught up.
func fromHQHome() bool {
	cwd, err := os.Getwd()
	if err != nil {
		return false
	}
	if cwd == state.HQHome() {
		return true
	}
	// macOS may report /private/var for a cwd opened through /var, and HQ home
	// itself may be a symlink. Compare the directories, not their spellings.
	a, errA := os.Stat(cwd)
	b, errB := os.Stat(state.HQHome())
	return errA == nil && errB == nil && os.SameFile(a, b)
}

// isHQRead reports whether this invocation is the supervisor's — at the HQ home, or
// anywhere inside it.
//
// Inside COUNTS. gtmux already concluded a read from `notes/` is HQ's read (that is what
// insideHQHome is for); refusing to count it and asking HQ to go stand in the right
// directory made the watermark depend on a discipline, and the discipline lost — the
// failure was reproduced seven times over eight days, each time as "HQ pulled, saw the
// events, and the same cursor knocked again". Nobody but HQ works in that tree (spawn
// refuses to start there, hq-home-quarantine), so a read from it is HQ's read wherever
// in it they were standing.
func isHQRead() bool {
	if agentcaller.HasCodexRuntime() {
		return agentcaller.IsHQ()
	}
	return fromHQHome() || insideHQHome()
}

// insideHQHome reports the cd-DRIFT shape: a cwd strictly inside the HQ home (`notes/`,
// `knowledge/`, …) rather than at it. Nobody but HQ works in there, so a read from there
// is HQ's read — made from the wrong directory.
//
// This is deliberately the ONLY widening of the role rule. Keying on `$TMUX_PANE == the HQ
// pane` as well would catch a drift to an unrelated cwd, but it would put tmux resolution
// on a path that today touches no tmux at all — and a wedged tmux hanging the pull HQ makes
// on every wake is the exact failure mode that froze the radar once already. The measured
// B9 evidence is 5 for 5 inside the home, so the cheap rule covers every observed case; a
// cwd fully outside the home is indistinguishable from a bystander's read, which must stay
// silent.
func insideHQHome() bool {
	cwd, err := os.Getwd()
	if err != nil {
		return false
	}
	home := state.HQHome()
	if home == "" {
		return false
	}
	norm := func(p string) string {
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Clean(resolved)
		}
		return filepath.Clean(p)
	}
	c, h := norm(cwd), norm(home)
	return c != h && strings.HasPrefix(c, h+string(os.PathSeparator))
}

// pullView applies the SUPERVISOR'S PULL VIEW: the delta HQ reads to clear its debt shows
// exactly the records that made up that debt, and nothing else. It returns what to print
// and how many records it withheld. The hidden set is the tally's exclusion set — own-pane
// echo, pane-less blinks, and gtmux's `gtmux:audit:*` trail — and the two must not drift:
// a set hidden here but counted there would re-open the silent-loss hole, and the reverse
// would re-open the 68.7 % echo cost.
//
// This closes an asymmetry that was, measured, the single largest cost in HQ perception
// (hq-unread-noise audit, 2026-08-08): the COUNT excluded HQ's own records and pane-less
// blinks, while the READ that clears it returned everything — so 68.7 % of what a knock
// sent HQ to read was its own echo (75.1 % for the ≤2-event knocks that are 79 % of them),
// and the median knock spent a whole HQ turn reading ~3.4 records to find ONE new fact.
// One set said what HQ owed; a larger, different set was what HQ had to read.
//
// It is NOT a filter in the sense the consumption rule forbids. A `--severity` read shows a
// SUBSET of what HQ owes, which is why it cannot count; this shows precisely what HQ owes,
// so consumption is untouched. `--all` restores the raw view for the times HQ needs to see
// its own trail (and still consumes — it is a superset).
//
// HQ's own records use the executing conversation's verified pane. Shared Codex
// tools can inherit another frontend's TMUX_PANE; an unresolved source hides no
// pane's events. Ordinary shell callers retain the original physical pane route.
func pullView(delta []events.Record, apply bool) (shown []events.Record, hidden int) {
	if !apply || !fromHQHome() {
		return delta, 0
	}
	own := agentcaller.Pane()
	blink := unreadBlinks(delta)
	for i, r := range delta {
		if (own != "" && r.Pane == own) || blink[i] || events.IsAudit(r) || !sessionpolicy.ObserveEvent(r.Pane, r.Agent, r.AgentSession, r.Client, r.Ts, r.HomeID) {
			hidden++
			continue
		}
		shown = append(shown, r)
	}
	return shown, hidden
}

// noteHiddenEcho tells HQ what the pull view withheld. Silent hiding would be the same
// failure as the silent non-consumption B9 fixed: a read that quietly shows less than it
// says is one HQ cannot reason about. stdout stays the read's product; this goes to stderr.
func noteHiddenEcho(hidden int) {
	if hidden <= 0 {
		return
	}
	n := strconv.Itoa(hidden)
	i18n.Sae(n+" records outside HQ attention hidden (none of them is owed); `--all` includes them",
		n+" 条不属于 HQ 跟进范围的记录已隐藏（它们不算欠账）；需要全量请加 `--all`")
}

// consumeHQRead advances HQ's consumption watermark for a completed delta read.
//
// It counts a read from ANYWHERE in the HQ home. The earlier rule required the home
// exactly and merely warned about a subdirectory, which turned the watermark into
// something HQ had to remember to earn — and the failure was reproduced seven times over
// eight days, each one reading as "I pulled, I saw the events, and the same cursor
// knocked again". A rule that a careful reader loses to seven times is not a discipline,
// it is a trap; gtmux already knew whose read it was.
func consumeHQRead(from, to int64) {
	if !isHQRead() {
		return
	}
	if cursor := hqwake.Consumed(); cursor != hqwake.WatermarkUnset && from > cursor {
		retry := "`gtmux events --since-seq " + strconv.FormatInt(cursor, 10) + " --json`"
		i18n.Sae("HQ event preview started ahead of the saved read position. It did not advance the watermark. Read the full delta with "+retry,
			"本次预览从 HQ 已读水位之后开始，未推进水位。请用 "+retry+" 读取完整增量。")
		return
	}
	hqwake.ConsumeRead(from, to)
}

// cmdEventsAck implements `gtmux events --ack <seq>`: the EXPLICIT writeback, for when HQ
// consumed the stream some way other than an unfiltered delta read (a full `gtmux digest`
// reconcile, a filtered read it judged complete). It performs no read of its own — it only
// moves the cursor, monotonically, and never past the end of the stream, so a mistyped
// value cannot blind HQ to everything up to it.
func cmdEventsAck(seq int64) int {
	if !isHQRead() {
		i18n.Sae("gtmux events --ack: only the HQ session can acknowledge how far it has read (run it from "+state.HQHome()+")",
			"gtmux events --ack：只有 HQ 会话能回写自己读到的位置（请在 "+state.HQHome()+" 下运行）")
		return 1
	}
	if latest := events.CurrentSeq(); seq > latest {
		seq = latest
	}
	hqwake.Consume(seq)
	i18n.Say("consumed through seq "+strconv.FormatInt(hqwake.Consumed(), 10),
		"已消费至序号 "+strconv.FormatInt(hqwake.Consumed(), 10))
	return 0
}
