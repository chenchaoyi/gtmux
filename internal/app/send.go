package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/dispatchbridge"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hq"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/prompt"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/chenchaoyi/gtmux/internal/tmux"
)

var (
	sendDispatchIO    = dispatchbridge.DispatchIO
	sendYieldSnapshot = hq.GatherYieldSnapshot
)

// cmdSend types into a tmux pane (a WRITE) — it backs the menu-bar / notification
// in-place reply (A1/A2) and any scripted input. `gtmux send <pane> <text…>`
// delivers the text then Enter and, by DEFAULT, VERIFIES it landed (the same
// layered deliver-verify as `gtmux spawn`); `--no-verify` skips verification;
// `--force` overrides the re-send interlock; `--no-enter` skips Enter (implies
// no-verify); `--key NAME` sends a single whitelisted control key. Every text path
// here — verified or not — pastes and submits the same way; only the confirmation
// differs. The server's POST /api/send stays UNVERIFIED (the API is on the phone's
// latency budget), and `--key` is a single keystroke with nothing to verify.
// sendArgs is gtmux send's command line, parsed.
type sendArgs struct {
	enter, verify, force, asJSON, help, l2 bool
	observedSeq, plannedAt                 int64
	key, msgFile                           string
	attach, rest                           []string // rest: the pane, then the text's words
}

// parseSendArgs parses gtmux send's arguments, or returns a non-zero exit code when it
// refuses them. It never touches tmux, so a refused command line delivers nothing.
//
// An option it does not know is refused, not sent: it used to fall through to the text,
// so a mistyped flag (`--body-file <path>`, relay's flag) arrived in the other agent's
// input box as an instruction (%6, 2026-10-06). Text that starts with -- goes after a
// lone -- (which is dropped when it comes before the text), or in --message-file. Once
// the text has begun, a -- is part of it and ends option parsing.
func parseSendArgs(args []string) (sendArgs, int) {
	enter := true
	verify := true
	force := false
	asJSON := false
	l2 := false
	var observedSeq, plannedAt int64
	key := ""
	msgFile := ""
	var attach []string
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--message-file":
			if i+1 >= len(args) {
				return sendArgs{}, sendUsage()
			}
			i++
			msgFile = args[i]
		case strings.HasPrefix(a, "--message-file="):
			msgFile = strings.TrimPrefix(a, "--message-file=")
			if msgFile == "" {
				i18n.Sae("gtmux send: --message-file requires a path", "gtmux send: --message-file 需要指定文件路径")
				return sendArgs{}, 2
			}
		case a == "--attach":
			if i+1 >= len(args) {
				return sendArgs{}, sendUsage()
			}
			i++
			attach = append(attach, args[i])
		case strings.HasPrefix(a, "--attach="):
			v := strings.TrimPrefix(a, "--attach=")
			if v == "" {
				i18n.Sae("gtmux send: --attach requires a path", "gtmux send: --attach 需要指定文件路径")
				return sendArgs{}, 2
			}
			attach = append(attach, v)
		case a == "--no-enter":
			enter = false
			verify = false // nothing was submitted to verify
		case a == "--enter":
			enter = true
		case a == "--no-verify":
			verify = false
		case a == "--force":
			force = true
		case a == "--json":
			asJSON = true
		case a == "--l2":
			l2 = true
		case a == "--observed-seq":
			if i+1 >= len(args) {
				return sendArgs{}, sendUsage()
			}
			i++
			v, err := strconv.ParseInt(args[i], 10, 64)
			if err != nil || v < 0 {
				i18n.Sae("gtmux send: --observed-seq expects a non-negative integer", "gtmux send: --observed-seq 需要非负整数")
				return sendArgs{}, 2
			}
			observedSeq = v
		case strings.HasPrefix(a, "--observed-seq="):
			v, err := strconv.ParseInt(strings.TrimPrefix(a, "--observed-seq="), 10, 64)
			if err != nil || v < 0 {
				i18n.Sae("gtmux send: --observed-seq expects a non-negative integer", "gtmux send: --observed-seq 需要非负整数")
				return sendArgs{}, 2
			}
			observedSeq = v
		case a == "--planned-at":
			if i+1 >= len(args) {
				return sendArgs{}, sendUsage()
			}
			i++
			v, err := strconv.ParseInt(args[i], 10, 64)
			if err != nil || v < 0 {
				i18n.Sae("gtmux send: --planned-at expects a unix timestamp", "gtmux send: --planned-at 需要 Unix 时间戳")
				return sendArgs{}, 2
			}
			plannedAt = v
		case strings.HasPrefix(a, "--planned-at="):
			v, err := strconv.ParseInt(strings.TrimPrefix(a, "--planned-at="), 10, 64)
			if err != nil || v < 0 {
				i18n.Sae("gtmux send: --planned-at expects a unix timestamp", "gtmux send: --planned-at 需要 Unix 时间戳")
				return sendArgs{}, 2
			}
			plannedAt = v
		case a == "--key":
			if i+1 >= len(args) {
				return sendArgs{}, sendUsage()
			}
			i++
			key = args[i]
		case strings.HasPrefix(a, "--key="):
			key = strings.TrimPrefix(a, "--key=")
			if key == "" {
				i18n.Sae("gtmux send: --key requires a key name", "gtmux send: --key 需要指定按键名")
				return sendArgs{}, 2
			}
		case a == "-h" || a == "--help":
			return sendArgs{help: true}, 0
		case a == "--":
			if len(rest) > 1 {
				rest = append(rest, args[i:]...) // already in the text: it is text
			} else {
				rest = append(rest, args[i+1:]...)
			}
			i = len(args)
		case strings.HasPrefix(a, "--") || len(rest) == 0 && strings.HasPrefix(a, "-") && a != "-":
			i18n.Sae("gtmux send: unknown option "+a+" (nothing was sent). Text with a word that starts with -- goes after a lone -- (gtmux send <pane> -- make --dry-run), or in --message-file.",
				"gtmux send：不认识的选项 "+a+"（什么都没发）。文本里有以 -- 开头的词，就整段放在单独的 -- 后面（gtmux send <pane> -- make --dry-run），或者用 --message-file。")
			return sendArgs{}, 2
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) == 0 {
		return sendArgs{}, sendUsage()
	}
	return sendArgs{enter: enter, verify: verify, force: force, asJSON: asJSON, l2: l2, observedSeq: observedSeq, plannedAt: plannedAt, key: key, msgFile: msgFile, attach: attach, rest: rest}, 0
}

// Dedicated forms have no free text, attachment, key or force options.
func quotaArgs(args []string) (int64, string, bool) {
	if len(args) != 4 && len(args) != 6 || !state.IsPaneID(args[0]) || args[2] == "" || strings.HasPrefix(args[2], "-") {
		return 0, "", false
	}
	seq, err := strconv.ParseInt(args[3], 10, 64)
	if err != nil || seq <= 0 {
		return 0, "", false
	}
	if len(args) == 4 && args[1] == "--agy-quota-check" {
		return seq, "", true
	}
	if len(args) == 6 && args[1] == "--resume-agy-quota" && args[4] == "--authorized-unfinished" && args[5] != "" && !strings.HasPrefix(args[5], "-") {
		return seq, args[5], true
	}
	return 0, "", false
}

func cmdSend(args []string) int {
	if len(args) > 1 && state.IsPaneID(args[0]) && (args[1] == "--agy-quota-check" || args[1] == "--resume-agy-quota") {
		seq, token, valid := quotaArgs(args)
		if !valid {
			return sendUsage()
		}
		result, ok := hq.AgyQuotaRecovery(args[0], args[2], seq, token)
		if !ok {
			i18n.Sae("agy recovery held or unconfirmed. Keep the alert and inspect before any further action. "+result, "agy 续跑已拦截或未确认。保留告警，核查后再处理。"+result)
			return 1
		}
		fmt.Println(result)
		return 0
	}
	sa, code := parseSendArgs(args)
	if code != 0 {
		return code
	}
	if sa.help {
		sendHelp(false)
		return 0
	}
	enter, verify, force, asJSON, key, msgFile, attach, rest := sa.enter, sa.verify, sa.force, sa.asJSON, sa.key, sa.msgFile, sa.attach, sa.rest
	// A text submission has a result even when post-submit verification is skipped.
	if asJSON && (!enter || key != "") {
		return sendUsage()
	}
	pane := rest[0]
	text := strings.Join(rest[1:], " ")
	// The SHELL-FREE message channel. `gtmux send <pane> <text…>` makes the caller hand
	// a shell a safe rendering of arbitrary prose — a guarantee no caller can hold, since
	// a backtick inside double quotes is EXECUTED rather than sent. --message-file takes
	// the bytes straight off disk (or stdin), and they reach the pane's input box
	// verbatim via the paste buffer's pipe.
	if msgFile != "" {
		if text != "" {
			i18n.Sae("gtmux send: --message-file and positional text are mutually exclusive; pass one of them",
				"gtmux send: --message-file 与位置参数文本只能二选一")
			return 2
		}
		if key != "" {
			i18n.Sae("gtmux send: --message-file cannot be combined with --key",
				"gtmux send: --message-file 不能与 --key 同时使用")
			return 2
		}
		m, err := dispatch.ReadPayload(msgFile, os.Stdin)
		if err != nil {
			// An attachment can be the whole message: a screenshot sent without a note. Only
			// an EMPTY message is waived, and only then; a file that cannot be read stays an error.
			if !errors.Is(err, dispatch.ErrPayloadEmpty) || len(attach) == 0 {
				i18n.Sae("gtmux send: --message-file: "+err.Error(), "gtmux send: --message-file: "+err.Error())
				return 2
			}
			m = ""
		}
		text = m
	}

	if asJSON && !verify && text == "" && len(attach) == 0 {
		return sendUsage()
	}

	if len(attach) > 0 && key != "" {
		i18n.Sae("gtmux send: --attach cannot be combined with --key", "gtmux send: --attach 不能与 --key 同时使用")
		return 2
	}

	if tmux.Bin == "" || tmux.Display(pane, "#{pane_id}") == "" {
		i18n.Sae("gtmux send: pane not found", "gtmux send: 找不到该 pane")
		return 1
	}
	if sa.l2 {
		pid := tmux.Display(pane, "#{pane_id}")
		sess := tmux.Display(pane, "#{session_name}")
		cwd := tmux.Display(pane, "#{pane_current_path}")
		wt, branch, _, _ := dispatch.WorktreeContext(cwd)
		if wt != "" {
			if main := dispatch.MainRepo(wt); main != "" {
				wt = main
			}
		}
		obsSeq := sa.observedSeq
		if obsSeq == 0 {
			obsSeq = max(events.LatestSeq(), events.CurrentSeq())
		}
		verdict, releaseLease := hq.EnforceCommanderYield(hq.YieldRequest{
			TargetPane:    pid,
			TargetSession: sess,
			ObservedSeq:   obsSeq,
			PlannedAt:     sa.plannedAt,
			Now:           time.Now().Unix(),
		}, wt, branch, "send", sendYieldSnapshot)
		defer releaseLease()
		if verdict.Yield {
			if asJSON {
				printSendJSON(sendJSON{Delivered: false, State: "yielded", Evidence: verdict.Reason})
			} else {
				i18n.Say("• yielded to commander ("+verdict.Reason+"); nothing sent",
					"• 已礼让用户（"+verdict.Reason+"），未发送")
			}
			return 0
		}
	}
	// Files are copied only once the pane is known to exist, so a typo'd pane leaves
	// nothing behind in the uploads dir.
	var attached []string
	if len(attach) > 0 {
		var err error
		if attached, err = attachFiles(attach); err != nil {
			i18n.Sae("gtmux send: --attach: "+err.Error(), "gtmux send: --attach: "+err.Error())
			return 2
		}
		text = withAttachments(text, attached)
		// A message carrying a file is never typed into an agent that is waiting on the user:
		// its text and Enter could answer a permission prompt or a question. Asked here, and
		// again inside the delivery right before the paste and before every Enter (the
		// dispatch Hold below). A plain `gtmux send` is unchanged: answering a prompt is one
		// of its jobs.
		if why := attachHold(tmux.Display(pane, "#{pane_id}")); why != "" {
			return refusedWaiting(paneID(pane), text, why, attached, asJSON)
		}
	}
	if key != "" {
		if !allowedSendKeys[key] {
			const allowedList = "Enter Escape Tab BSpace Space Up Down Left Right C-c C-d C-u C-l q y n 1-9"
			i18n.Sae("gtmux send: key '"+key+"' not allowed (allowed: "+allowedList+")",
				"gtmux send: 不允许的按键 '"+key+"'（允许："+allowedList+"）")
			return 2
		}
		// A pane in copy/view-mode eats the key as a mode-nav command; drop out first.
		_ = tmux.ExitCopyMode(pane)
		err := tmux.SendKey(pane, key)
		diag.Did("act.send", paneID(pane), diag.Outcome(err), "pressed a key in a pane", "key", key, "error", err)
		if err != nil {
			i18n.Sae("gtmux send: "+err.Error(), "gtmux send: "+err.Error())
			return 1
		}
		return 0
	}
	// Verified text delivery (default). Returns as soon as landing is confirmed, so a
	// healthy send stays fast.
	if verify && enter {
		paneID := tmux.Display(pane, "#{pane_id}")
		// Resolve the agent from the pane's process subtree (Claude Code reports its
		// version as pane_current_command, so the foreground command misses "claude" and
		// hook-equipped would wrongly be false — see radar.AgentDriverKey).
		agentCmd, plain := resolvePaneAgent(paneID)
		if plain {
			// PLAIN TERMINAL: no agent input box to verify against — the box-confirm
			// pipeline false-fails on stale box borders in scrollback (see plainsend.go).
			// Type + Enter directly. No re-send interlock either: running the same shell
			// command twice in a row is normal shell usage, not a double-dispatch. No
			// MarkAwaited — there is no agent whose completion could be awaited.
			_ = tmux.ExitCopyMode(paneID)
			if err := typePlain(paneID, text); err != nil {
				return reportSendFailure(paneID, text, dispatch.InputFailureResult(err, 0), attached, asJSON)
			}
			events.AuditSend(paneID, statePlainSent, text, time.Now().Unix())
			if state.IsPaneID(paneID) {
				_, _ = radar.AutoClearReviewFlag(paneID)
			}
			if asJSON {
				b, _ := json.Marshal(sendJSON{Delivered: true, State: statePlainSent, Attachments: attached})
				fmt.Println(string(b))
			}
			return 0
		}
		tune := dispatch.LoadTuning()
		dio := sendDispatchIO(paneID, agentCmd)
		if len(attached) > 0 {
			dio.Hold = func() string { return attachHold(paneID) }
		}
		opts := dispatchbridge.DeliverOpts(paneID, agentCmd, force, tune)
		opts.ActiveImageInput = len(attached) > 0
		res := dispatch.Deliver(dio, opts, text)
		if !res.Submitted() {
			return reportSendFailure(paneID, text, res, attached, asJSON)
		}
		// The sender's side of the story (hq-action-journal): the target pane's hook
		// event carries the prompt's head but cannot say who drove it, and the
		// interlock keeps only an overwritten hash. Refusals are journaled too — the
		// attempt is part of the audit.
		events.AuditSend(paneID, string(res.State), text, time.Now().Unix())
		if state.IsPaneID(paneID) {
			_, _ = radar.AutoClearReviewFlag(paneID)
		}
		if res.Delivered {
			// HQ (or whoever drives `gtmux send`) awaits this pane's completion
			// (done-wake-keyed-on-awaited): mark it so its next `done` wakes HQ even when
			// the pane is attended — the send-driven case a plain attended-defer dropped.
			dispatch.MarkAwaited(paneID)
			// Close the loop on a RESCUE. The documented recovery for a spawn that failed
			// its ready gate is to re-send the same goal into the pane it left behind; the
			// ledger entry still says the dispatch never landed, so without this the row
			// would read `undelivered` forever while the worker is busy doing the job.
			// No-op for a pane with no entry, or one that already landed.
			dispatch.MarkDelivered(paneID, text, time.Now().Unix())
		}
		if asJSON {
			printSendJSON(sendJSON{Delivered: res.Delivered, State: string(res.State),
				JudgedBy: res.JudgedBy, Evidence: res.Evidence, Attachments: attached})
		} else if res.State == dispatch.StateQueued {
			i18n.Say("• queued; it will run after the current turn", "• 已排队，当前这轮结束后执行")
		}
		return 0
	}
	// Plain (unverified) path: --no-verify or --no-enter. It skips the post-submit
	// LANDED verification, not the delivery mechanics — text still rides a paste buffer
	// and Enter is still a separate key. For a text+Enter send it still confirms the
	// DRAFT before submitting (dispatch.PasteAndSubmit) so a multi-line message is not
	// raced into a truncated submit; --no-enter just stages the paste. Drop out of
	// copy/view-mode first — otherwise the pane swallows the text and Enter as mode-nav.
	_ = tmux.ExitCopyMode(pane)
	if text != "" && enter {
		id := paneID(pane)
		// A plain terminal takes the direct type path here too — the draft-confirm
		// inside PasteAndSubmit trips on the same stale-scrollback-box false negative
		// and silently withholds the Enter (see plainsend.go).
		agentCmd, plain := resolvePaneAgent(id)
		if plain {
			if err := typePlain(id, text); err != nil {
				return reportSendFailure(id, text, dispatch.InputFailureResult(err, 0), attached, asJSON)
			}
			events.AuditSend(id, statePlainSent, text, time.Now().Unix())
			if state.IsPaneID(id) {
				_, _ = radar.AutoClearReviewFlag(id)
			}
			if asJSON {
				printSendJSON(sendJSON{Delivered: true, State: statePlainSent, Attachments: attached})
			}
			return 0
		}
		// The unverified path still protects a draft — skipping VERIFICATION was never a
		// request to overwrite someone's unsubmitted line. `--force` waives it.
		// Build the opts through the bridge so this path gets the SAME draft-guard gating
		// (HasComposer) as the verified one — a hand-rolled Opts here is how the two
		// would drift apart.
		popts := dispatchbridge.DeliverOpts(id, agentCmd, force, dispatch.LoadTuning())
		popts.PasteRetries = 2
		pio := sendDispatchIO(id, agentCmd)
		if len(attached) > 0 {
			pio.Hold = func() string { return attachHold(id) }
		}
		result := dispatch.PasteAndSubmitResult(pio, popts, text)
		if !result.Submitted() {
			return reportSendFailure(id, text, result, attached, asJSON)
		}
		events.AuditSend(id, statePlainSent, text, time.Now().Unix())
		if state.IsPaneID(id) {
			_, _ = radar.AutoClearReviewFlag(id)
		}
		if asJSON {
			printSendJSON(sendJSON{Delivered: result.Delivered, State: string(result.State), JudgedBy: result.JudgedBy,
				Evidence: result.Evidence, Attachments: attached})
		}
		return 0
	}
	if text != "" {
		// Single-line, no submit → literal keystrokes (a numbered menu commits on the
		// digit keypress; a bracketed paste of "1" is inserted as text and selects
		// nothing). Multi-line still uses the paste buffer so newlines don't submit
		// line-by-line. Mirrors sendToPane (POST /api/send).
		var err error
		if keystrokeText(text) {
			err = tmux.SendText(pane, text, false)
		} else {
			err = tmux.Paste(pane, text)
		}
		if err != nil {
			i18n.Sae("gtmux send: "+err.Error(), "gtmux send: "+err.Error())
			return 1
		}
	}
	if enter {
		if err := tmux.SendKey(pane, "Enter"); err != nil {
			i18n.Sae("gtmux send: "+err.Error(), "gtmux send: "+err.Error())
			return 1
		}
	}
	if text != "" {
		events.AuditSend(paneID(pane), "staged", text, time.Now().Unix())
	}
	return 0
}

// paneID resolves a pane target to its stable %id (dispatchIO keys everything off it).
func paneID(pane string) string {
	if id := tmux.Display(pane, "#{pane_id}"); id != "" {
		return id
	}
	return pane
}

// statePlainSent reports a completed terminal Enter without a native receipt.
// It also preserves the plain-terminal audit state.
const statePlainSent = "sent"

// sendJSON is the `gtmux send --json` text submission result.
type sendJSON struct {
	Delivered  bool                      `json:"delivered"`
	State      string                    `json:"state"`
	JudgedBy   string                    `json:"judged_by,omitempty"` // driver | screen — the layer that judged it
	Evidence   string                    `json:"evidence,omitempty"`
	Code       dispatch.InputFailureCode `json:"code,omitempty"`
	Submission dispatch.Submission       `json:"submission,omitempty"`
	// Attachments are the uploads-dir paths `--attach` added to the message, in order.
	Attachments []string `json:"attachments,omitempty"`
}

func printSendJSON(result sendJSON) {
	b, _ := json.Marshal(result)
	fmt.Println(string(b))
}

func reportSendFailure(pane, text string, result dispatch.Result, attached []string, asJSON bool) int {
	var holdPrefix string
	holdReason, _, _ := strings.Cut(result.Evidence, "\n")
	for _, prefix := range []string{dispatch.EvidenceHeldBeforeEnter, dispatch.EvidenceHeldBeforeRetry, dispatch.EvidenceMenuOpen} {
		if strings.HasPrefix(holdReason, prefix) {
			holdPrefix = prefix
			holdReason = strings.TrimPrefix(holdReason, prefix)
			break
		}
	}
	switch holdReason {
	case "the agent is waiting on a decision (a permission prompt or a question)", "a choice menu is on the screen":
		if result.State == dispatch.StateRefusedWaiting && result.Submission == dispatch.SubmissionNotSubmitted {
			result.FailureCode = dispatch.InputQuestion
		}
	default:
		holdReason = ""
	}
	code, en, zh := sendFailureForResult(result)
	evidence := holdPrefix + string(code)
	switch result.State {
	case dispatch.StateRefusedDup:
		code, evidence = "", result.Evidence
		en, zh = "refused (identical payload re-sent within the window; use --force)", "已拒发（时间窗内重复相同内容，要重发用 --force）。"
	case dispatch.StateRefusedDraft:
		en, zh = "not sent: that pane has unsent text in its input box; clear it, or use --force", "未发送：终端输入框有草稿，请先清空，或用 --force。"
	}
	if holdPrefix == dispatch.EvidenceHeldBeforeEnter && result.Submission == dispatch.SubmissionNotSubmitted {
		if holdReason == "" {
			holdReason = en
		}
		en = holdPrefix + holdReason + "; the message may be in its input box, check it before sending again"
		zh += "内容可能已停在输入框中，重发前请先检查。"
	}
	// Legacy screenshot callers read these native association labels.
	if _, zh := associationRefusalMessage(result.Evidence); zh != "" ||
		result.Evidence == "input-thread-not-loaded" && result.Submission == dispatch.SubmissionNotSubmitted {
		evidence = result.Evidence
	}
	events.AuditSendFailure(pane, string(result.State), text, time.Now().Unix(), string(code), string(result.Submission))
	if asJSON {
		printSendJSON(sendJSON{State: string(result.State), JudgedBy: result.JudgedBy, Evidence: evidence,
			Code: code, Submission: result.Submission, Attachments: attached})
	}
	i18n.Sae("gtmux send: "+en, "gtmux send: "+zh)
	return 1
}

func sendHelp(toStderr bool) {
	out := i18n.Say
	if toStderr {
		out = i18n.Sae
	}
	en := `usage: gtmux send <pane> (--message-file <path|-> | [--] <text…>)
         [--attach FILE]… [--no-enter] [--no-verify] [--force] [--json]
         [--key NAME] [--l2] [--observed-seq <seq>]
  gtmux send %N --agy-quota-check SESSION FAILURE_SEQ
  gtmux send %N --resume-agy-quota SESSION FAILURE_SEQ --authorized-unfinished PLAN
  HQ only. Check scope and authority before confirming the 30-second plan.
  --message-file reads from a file (or - for stdin). Use it for anything
  longer than one short line: argument text must survive shell parsing first.
  --attach copies a file (≤30 MB) into gtmux's uploads dir and appends its path.
  --l2 --observed-seq <seq> enables Yield-to-Commander checks for autonomous
  L2 sends (aborts with gtmux:audit:yielded on newer human activity or lock).
  Unknown --options are refused, even mid-text: put such text after a lone --
  (gtmux send %5 -- make --dry-run), or use --message-file.`
	zh := `用法：gtmux send <pane> (--message-file <文件|-> | [--] <text…>)
        [--attach 文件]… [--no-enter] [--no-verify] [--force] [--json]
        [--key 键名] [--l2] [--observed-seq <seq>]
  gtmux send %N --agy-quota-check SESSION FAILURE_SEQ
  gtmux send %N --resume-agy-quota SESSION FAILURE_SEQ --authorized-unfinished PLAN
  仅 HQ 可用。核实跟进范围和未完授权后，在 30 秒内确认计划。
  --message-file 从文件（或 - 即 stdin）读取消息；超过一行都用它：
  作为命令行参数传的文本必须先过 shell 解析。
  --attach 把文件（≤30 MB）拷进 gtmux 的 uploads 目录并附在消息后。
  --l2 --observed-seq <seq> 为 L2 自主发送启用礼让核验（有更新的人类操作或
  冲突锁时立即零副作用中止并写 gtmux:audit:yielded）。
  不认识的 --选项 会被拒发，夹在正文中也一样：把正文放在单独的 -- 后
  （gtmux send %5 -- make --dry-run），或用 --message-file。`
	out(strings.TrimSuffix(wrapHelpLines(en, helpWidth()), "\n"),
		strings.TrimSuffix(wrapHelpLines(zh, helpWidth()), "\n"))
}

func sendUsage() int {
	sendHelp(true)
	return 2
}

// cmdOptions prints a waiting pane's interactive choice block as JSON
// ([{n,label}…]) using the shared parser — the menu-bar / notifications call this
// to render the 1/2/3 reply buttons. Empty array when there's no parseable menu.
func cmdOptions(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		i18n.Sae("usage: gtmux options <pane>", "用法：gtmux options <pane>")
		return 2
	}
	opts := prompt.ParseOptions(tmux.CapturePane(args[0]))
	if opts == nil {
		opts = []prompt.Option{}
	}
	b, _ := json.Marshal(opts)
	fmt.Println(string(b))
	return 0
}

// refusedWaiting reports a message with a file that was not typed, or not submitted,
// because the agent is asking the user something. why says what was seen.
func refusedWaiting(pane, text, why string, attached []string, asJSON bool) int {
	st := string(dispatch.StateRefusedWaiting)
	events.AuditSend(pane, st, text, time.Now().Unix())
	if asJSON {
		b, _ := json.Marshal(sendJSON{State: st, Evidence: why, Attachments: attached})
		fmt.Println(string(b))
	}
	if en, zh := associationRefusalMessage(why); en != "" {
		i18n.Sae("gtmux send: "+en+"\n"+why, "gtmux send: "+zh+"\n"+why)
		return 1
	}
	i18n.Sae("gtmux send: refused. The agent is waiting on a decision (a permission prompt or a question); answer it first.\n"+why,
		"gtmux send: 已拒发，该 agent 正在等你做决定（权限提示或提问），请先回应它。\n"+why)
	return 1
}

// Adapter evidence distinguishes a missing attachment from an observed menu.
// Keep the legacy structured state/evidence for older clients; do not invent a
// human decision, force a retry, or switch transport when identity is unavailable.
func associationRefusalMessage(evidence string) (string, string) {
	switch evidence {
	case "codex-frontend-unavailable":
		return "not sent: conversation association is unavailable; no input was submitted", "未发送：当前会话关联不可用，内容未提交。"
	case "expected-conversation-changed", "codex-input-target-changed":
		return "not sent: the target conversation changed; select the current session before sending", "未发送：目标会话已变化，请重新选择当前会话。"
	}
	return "", ""
}
