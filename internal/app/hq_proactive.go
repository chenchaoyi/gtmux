package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chenchaoyi/gtmux/internal/advice"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/hq"
	"github.com/chenchaoyi/gtmux/internal/hqsurface"
	"github.com/chenchaoyi/gtmux/internal/hqworkspace"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/knowledge"
	"github.com/chenchaoyi/gtmux/internal/server"
)

type hqProposalsPayload struct {
	Proposals   []hqworkspace.Proposal `json:"proposals"`
	AdviceStats []advice.AboutStats    `json:"advice_stats,omitempty"`
	Presence    hq.PresenceSnapshot    `json:"presence"`
}

type hqProposalActResult struct {
	Proposal     hqworkspace.Proposal `json:"proposal"`
	PreferenceID string               `json:"preference_id,omitempty"`
}

func hqProposalsJSON(all bool) ([]byte, error) {
	now := time.Now().Unix()
	list, err := workspaceStore().ListProposals(all, now)
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []hqworkspace.Proposal{}
	}
	reconcileExpiredProposalAdvice(now)
	var stats []advice.AboutStats
	if adv, err := advice.List(); err == nil {
		since := now - 30*86400
		if since < 0 {
			since = 0
		}
		stats = advice.StatsByAboutAt(adv, now, since)
		if overrides, err := advice.LoadOverrides(); err == nil && len(overrides) > 0 {
			stats = advice.ApplyOverrides(stats, overrides)
		}
	}
	return json.Marshal(hqProposalsPayload{
		Proposals:   list,
		AdviceStats: stats,
		Presence:    hq.LoadPresence(),
	})
}

func reconcileExpiredProposalAdvice(now int64) {
	allProps, err := workspaceStore().ListProposals(true, now)
	if err != nil || len(allProps) == 0 {
		return
	}
	adv, err := advice.List()
	if err != nil || len(adv) == 0 {
		return
	}
	openAdv := make(map[string]bool, len(adv))
	for _, a := range adv {
		if a.Open() {
			openAdv[a.ID] = true
		}
	}
	for _, p := range allProps {
		if p.Status == hqworkspace.ProposalStatusExpired && p.AdviceID != "" && openAdv[p.AdviceID] {
			_, _ = advice.MarkIfOpen(p.AdviceID, advice.Moot, "proposal expired", now)
			delete(openAdv, p.AdviceID)
		}
	}
}

func hqCalibrationJSON() ([]byte, error) {
	now := time.Now().Unix()
	reconcileExpiredProposalAdvice(now)
	expired, _ := advice.ExpireStale(now, advice.DefaultAdviceTTLSec)
	snap, err := advice.BuildCalibrationSnapshot(now, 30*86400)
	if err != nil {
		return nil, err
	}
	snap.ExpiredStale = expired
	return json.Marshal(snap)
}

func hqCalibrationOverrideJSON(req server.HQCalibrationOverrideRequest) ([]byte, error) {
	now := time.Now().Unix()
	if _, err := advice.SetOverride(req.About, req.Mode, req.Reason, now); err != nil {
		if errors.Is(err, advice.ErrInvalidInput) {
			return nil, fmt.Errorf("%w: %v", server.ErrBadRequest, err)
		}
		return nil, err
	}
	normAbout := strings.ToLower(strings.TrimSpace(req.About))
	normMode, _ := advice.NormalizeOverrideMode(req.Mode)
	modeLabel := normMode
	if modeLabel == "" {
		modeLabel = "auto"
	}
	events.Append(events.Record{
		Ts:      now,
		Event:   "gtmux:audit:hq-calibration",
		Summary: fmt.Sprintf("override %s=%s", normAbout, modeLabel),
	})
	return hqCalibrationJSON()
}

func hqCalibrationOmissionJSON(req server.HQCalibrationOmissionRequest) ([]byte, error) {
	now := time.Now().Unix()
	about := strings.ToLower(strings.TrimSpace(req.About))
	if about == "" {
		about = "general"
	}
	harm := strings.TrimSpace(req.Harm)
	if harm == "" {
		harm = advice.HarmMedium
	}
	id, err := advice.RecordOmission(req.What, req.Why, about, harm, now)
	if err != nil {
		if errors.Is(err, advice.ErrInvalidInput) {
			return nil, fmt.Errorf("%w: %v", server.ErrBadRequest, err)
		}
		return nil, err
	}
	events.Append(events.Record{
		Ts:      now,
		Event:   "gtmux:audit:hq-calibration",
		Summary: fmt.Sprintf("omission %s (%s/%s)", id, about, harm),
	})
	snap, err := advice.BuildCalibrationSnapshot(now, 30*86400)
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		ID       string                     `json:"id"`
		Snapshot advice.CalibrationSnapshot `json:"snapshot"`
	}{ID: id, Snapshot: snap})
}

func hqProposalCreateWithAdvice(in hqworkspace.ProposalInput, now int64) (hqworkspace.Proposal, error) {
	if now <= 0 {
		now = time.Now().Unix()
	}
	if err := hqworkspace.ValidateProposalInput(in); err != nil {
		return hqworkspace.Proposal{}, err
	}
	createdAdviceID := ""
	if strings.TrimSpace(in.AdviceID) == "" {
		if advID, err := advice.GiveWithHarm(in.Summary, in.WhyNow, in.Category, in.HarmTier, now); err == nil && advID != "" {
			in.AdviceID = advID
			createdAdviceID = advID
		}
	}
	prop, err := workspaceStore().CreateProposal(in, now)
	if err != nil {
		if createdAdviceID != "" {
			_, _ = advice.MarkIfOpen(createdAdviceID, advice.Moot, "proposal creation failed", now)
		}
		return hqworkspace.Proposal{}, err
	}
	return prop, nil
}

func hqProposalActWithFeedback(req server.HQProposalActRequest, now int64) (hqProposalActResult, error) {
	if now <= 0 {
		now = time.Now().Unix()
	}
	updated, err := workspaceStore().ActProposal(hqworkspace.ProposalActInput{
		ID:       req.ID,
		Action:   req.Action,
		Reason:   req.Reason,
		DeferSec: req.DeferSec,
	}, now)
	if err != nil {
		if errors.Is(err, hqworkspace.ErrProposalExpired) && updated.AdviceID != "" {
			_, _ = advice.MarkIfOpen(updated.AdviceID, advice.Moot, "proposal expired", now)
		}
		return hqProposalActResult{}, err
	}

	res := hqProposalActResult{Proposal: updated}
	act := strings.ToLower(strings.TrimSpace(req.Action))
	reason := strings.TrimSpace(req.Reason)

	switch act {
	case hqworkspace.ProposalActionApprove:
		if updated.AdviceID != "" {
			_ = advice.Mark(updated.AdviceID, advice.Taken, reason, now)
		}
	case hqworkspace.ProposalActionAlways:
		if updated.AdviceID != "" {
			_ = advice.Mark(updated.AdviceID, advice.Taken, reason, now)
		}
		title := fmt.Sprintf("Auto-allow %s: %s", updated.Category, updated.Summary)
		if len(title) > 180 {
			cut := 180
			for cut > 0 && !utf8.RuneStart(title[cut]) {
				cut--
			}
			title = title[:cut]
		}
		body := fmt.Sprintf("Commander granted standing L2 auto-allow for reversible action (%s).\n\nAction: %s", updated.Category, updated.ProposedAction)
		if updated.Project != "" {
			body += "\nProject: " + updated.Project
		}
		if reason != "" {
			body += "\nNote: " + reason
		}
		tags := []string{"autonomy", updated.Category}
		if updated.Project != "" {
			tags = append(tags, updated.Project)
		}
		if prefID, prefErr := knowledge.RecordPreference(updated.ID, title, body, tags, now); prefErr == nil {
			res.PreferenceID = prefID
		}
	case hqworkspace.ProposalActionDismiss:
		if updated.AdviceID != "" {
			_ = advice.Mark(updated.AdviceID, advice.Declined, reason, now)
		}
		if reason != "" {
			lesson := fmt.Sprintf("Dismissed %s proposal (%s): %s", updated.Category, updated.Summary, reason)
			_, _ = knowledge.KnowledgeCapture("corrections", lesson)
		}
	}

	events.Append(events.Record{
		Ts:      now,
		Event:   "gtmux:audit:hq-proposal",
		Summary: fmt.Sprintf("%s %s (%s)", act, updated.ID, updated.Status),
	})
	return res, nil
}

func hqNotifyContext(now int64) (quietActive bool, presence string) {
	t := time.Unix(now, 0)
	quietActive = hqsurface.ResolveThresholdAt(t) == hqsurface.SurfaceCritical
	p := hq.LoadPresence()
	if p.State == "" {
		return quietActive, string(hq.PresenceAvailable)
	}
	return quietActive, string(p.State)
}

func hqNotifyVoI(req server.HQNotifyRequest, presence string, now int64) (bool, string) {
	focused, idleSec := hq.PaneFocusIdle(req.Pane, now)
	verdict := hq.EvaluateVoI(hq.VoIInput{
		HarmTier:            req.HarmTier,
		Presence:            hq.PresenceState(presence),
		UserFocusedOnTarget: focused,
		FocusedIdleSec:      idleSec,
	})
	if verdict.Band == hq.VoIBandCertifySkip {
		return true, "voi-" + verdict.Reason
	}
	return false, ""
}

func hqNotifyAudit(req server.HQNotifyRequest, res server.HQNotifyResult) {
	status := fmt.Sprintf("sent=%d", res.Sent)
	if res.Suppressed {
		status = "suppressed:" + res.Reason
	}
	harm := advice.EffectiveHarmTier(req.HarmTier)
	events.Append(events.Record{
		Ts:      time.Now().Unix(),
		Event:   "gtmux:audit:hq-notify",
		Pane:    req.Pane,
		Summary: fmt.Sprintf("%s · harm=%s · %s", status, harm, req.Title),
	})
}

func cmdHQDispatch(args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "workspace":
			return cmdHQWorkspace(args[1:])
		case "proposals":
			return cmdHQProposals(args[1:])
		case "calibration":
			return cmdHQCalibration(args[1:])
		case "notify":
			return cmdHQNotify(args[1:])
		}
	}
	return hq.CmdHQ(args)
}

func cmdHQProposals(args []string) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		hqProposalsUsage()
		return 0
	}
	var err error
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		err = cmdHQProposalsList(args)
	} else {
		switch args[0] {
		case "list", "ls":
			err = cmdHQProposalsList(args[1:])
		case "create", "add":
			err = cmdHQProposalsCreate(args[1:])
		case "act":
			err = cmdHQProposalsAct(args[1:])
		default:
			err = fmt.Errorf("unknown proposals subcommand %q (expected list|create|act)", args[0])
		}
	}
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gtmux hq proposals:", err)
		return 1
	}
	return 0
}

func hqProposalsUsage() {
	i18n.Say(`usage: gtmux hq proposals <list|create|act> [options]

  list [--all] [--json]
    List open (or all) HQ proposals, ranked by preventable harm tier first.

  create --category <neglect|momentum|hygiene|autonomy_upgrade>
         --summary <text> --why-now <text> --action <text>
         [--harm low|medium|high] [--level L1|L2|L3|L4]
         [--reversibility reversible|irreversible] [--project <name>]
         [--matter <id>] [--evidence a,b] [--ttl-hours 168] [--json]

  act <id> <approve|defer|dismiss|always> [--reason <text>] [--defer-hours 4] [--json]
    Apply a 1-tap disposition; standing auto-allow ("always") is restricted to
    reversible L1/L2 proposals.`,
		`用法：gtmux hq proposals <list|create|act> [参数]

  list [--all] [--json]
    查看待处理（或全部）HQ 主动提案，按可预防伤害等级优先排序。

  create --category <neglect|momentum|hygiene|autonomy_upgrade>
         --summary <摘要> --why-now <为何现在> --action <拟执行动作>
         [--harm low|medium|high] [--level L1|L2|L3|L4]
         [--reversibility reversible|irreversible] [--project <项目>]
         [--matter <事项ID>] [--evidence a,b] [--ttl-hours 168] [--json]

  act <id> <approve|defer|dismiss|always> [--reason <说明>] [--defer-hours 4] [--json]
    一键处置提案；常驻自动许可（always）仅限可逆 L1/L2 提案。`)
}

func hqNotifyUsage() {
	i18n.Say(`usage: gtmux hq notify --title <text> --body <text> [options]

  --title <text>       Short notification title (required)
  --body <text>        1-2 sentence HQ dynamic summary (required)
  --pane <%N>          Optional target tmux pane
  --session <id>       Optional target session ID
  --home <id>          Optional target home ID
  --matter <id>        Optional workspace matter ID
  --proposal <id>      Optional proposal ID
  --urgency <level>    normal|high|critical (default normal)
  --harm <tier>        Preventable harm tier: low|medium|high
  --away-only          Deliver only when commander presence is Away
  --port <port>        Local gtmux serve port
  --json               Output raw JSON response`,
		`用法：gtmux hq notify --title <标题> --body <内容> [参数]

  --title <标题>       简短通知标题（必填）
  --body <内容>        1-2 句 HQ 动态摘要（必填）
  --pane <%N>          可选目标 tmux pane
  --session <id>       可选目标会话 ID
  --home <id>          可选目标 home ID
  --matter <id>        可选工作区事项 ID
  --proposal <id>      可选提案 ID
  --urgency <级别>     normal|high|critical（默认 normal）
  --harm <等级>        可预防伤害等级：low|medium|high
  --away-only          仅在指挥官离开（Away）时推送
  --port <端口>        本地 gtmux serve 端口
  --json               输出原始 JSON 响应`)
}

// parseInterleavedFlags parses flags and positional arguments in any order
// while preserving Go flag semantics, `--` termination, and `-h`/`--help`.
func parseInterleavedFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	type boolFlag interface{ IsBoolFlag() bool }
	var pos []string
	for len(args) > 0 {
		a := args[0]
		if a == "--" {
			pos = append(pos, args[1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			pos = append(pos, a)
			args = args[1:]
			continue
		}
		name := strings.TrimLeft(a, "-")
		hasEq := false
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			name = name[:eq]
			hasEq = true
		}
		f := fs.Lookup(name)
		if f == nil {
			// Unknown flag or -h/--help: let fs.Parse invoke fs.Usage / return standard error.
			if err := fs.Parse(args[:1]); err != nil {
				return nil, err
			}
			args = args[1:]
			continue
		}
		isBool := false
		if bf, ok := f.Value.(boolFlag); ok && bf.IsBoolFlag() {
			isBool = true
		}
		take := 1
		if !hasEq && !isBool && len(args) >= 2 {
			take = 2
		}
		if err := fs.Parse(args[:take]); err != nil {
			return nil, err
		}
		args = args[take:]
	}
	return pos, nil
}

func cmdHQProposalsList(args []string) error {
	fs := flag.NewFlagSet("gtmux hq proposals list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = hqProposalsUsage
	asJSON := fs.Bool("json", false, "output JSON")
	all := fs.Bool("all", false, "include decided and expired proposals")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	b, err := hqProposalsJSON(*all)
	if err != nil {
		return err
	}
	if *asJSON {
		fmt.Println(string(b))
		return nil
	}
	var payload hqProposalsPayload
	_ = json.Unmarshal(b, &payload)
	if len(payload.Proposals) == 0 {
		i18n.Say("No open HQ proposals.", "当前没有待处理的 HQ 主动提案。")
		return nil
	}
	for _, p := range payload.Proposals {
		autoTag := ""
		if p.AllowsStandingAuto() {
			autoTag = " · auto-eligible"
		}
		harmTag := ""
		if p.HarmTier == hqworkspace.ProposalHarmHigh {
			harmTag = " · high-harm"
		}
		fmt.Printf("%-20s  [%s · %s%s%s]  %s\n", p.ID, p.Category, p.AutonomyLevel, harmTag, autoTag, p.Summary)
		fmt.Printf("  why: %s\n  action: %s\n", p.WhyNow, p.ProposedAction)
	}
	return nil
}

func cmdHQProposalsCreate(args []string) error {
	fs := flag.NewFlagSet("gtmux hq proposals create", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = hqProposalsUsage
	category := fs.String("category", hqworkspace.ProposalCategoryMomentum, "neglect|momentum|hygiene|autonomy_upgrade")
	project := fs.String("project", "", "project name")
	matterID := fs.String("matter", "", "linked workspace matter ID")
	summary := fs.String("summary", "", "concise proposal summary")
	whyNow := fs.String("why-now", "", "why this proposal matters right now")
	action := fs.String("action", "", "concrete proposed action")
	level := fs.String("level", "L1", "autonomy level: L1|L2|L3|L4")
	reversibility := fs.String("reversibility", hqworkspace.ProposalReversible, "reversible|irreversible")
	harm := fs.String("harm", "", "preventable harm tier: low|medium|high")
	evidence := fs.String("evidence", "", "comma-separated evidence references")
	ttlHours := fs.Int("ttl-hours", 168, "expiry window in hours")
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	now := time.Now().Unix()
	var refs []string
	if strings.TrimSpace(*evidence) != "" {
		for _, part := range strings.Split(*evidence, ",") {
			if s := strings.TrimSpace(part); s != "" {
				refs = append(refs, s)
			}
		}
	}
	var exp int64
	if *ttlHours > 0 {
		exp = now + int64(*ttlHours)*3600
	}
	created, err := hqProposalCreateWithAdvice(hqworkspace.ProposalInput{
		Category:       *category,
		Project:        *project,
		MatterID:       *matterID,
		Summary:        *summary,
		WhyNow:         *whyNow,
		EvidenceRefs:   refs,
		ProposedAction: *action,
		AutonomyLevel:  *level,
		Reversibility:  *reversibility,
		HarmTier:       *harm,
		ExpiresAt:      exp,
	}, now)
	if err != nil {
		return err
	}
	if *asJSON {
		b, _ := json.Marshal(created)
		fmt.Println(string(b))
		return nil
	}
	fmt.Printf("created proposal %s (%s · %s)\n", created.ID, created.Category, created.AutonomyLevel)
	return nil
}

func cmdHQProposalsAct(args []string) error {
	fs := flag.NewFlagSet("gtmux hq proposals act", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = hqProposalsUsage
	id := fs.String("id", "", "proposal ID")
	action := fs.String("action", "", "approve|defer|dismiss|always")
	reason := fs.String("reason", "", "optional note or dismissal reason")
	deferHours := fs.Int("defer-hours", 4, "defer duration in hours when --action defer")
	asJSON := fs.Bool("json", false, "output JSON")
	pos, err := parseInterleavedFlags(fs, args)
	if err != nil {
		return err
	}
	idx := 0
	if *id == "" && idx < len(pos) {
		*id = pos[idx]
		idx++
	}
	if *action == "" && idx < len(pos) {
		*action = pos[idx]
		idx++
	}
	if idx < len(pos) {
		return fmt.Errorf("unexpected argument %q", pos[idx])
	}
	res, err := hqProposalActWithFeedback(server.HQProposalActRequest{
		ID:       *id,
		Action:   *action,
		Reason:   *reason,
		DeferSec: int64(*deferHours) * 3600,
	}, time.Now().Unix())
	if err != nil {
		return err
	}
	if *asJSON {
		b, _ := json.Marshal(res)
		fmt.Println(string(b))
		return nil
	}
	fmt.Printf("proposal %s -> %s\n", res.Proposal.ID, res.Proposal.Status)
	if res.PreferenceID != "" {
		fmt.Printf("recorded standing preference %s\n", res.PreferenceID)
	}
	return nil
}

func cmdHQNotify(args []string) int {
	err := runHQNotify(args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gtmux hq notify:", err)
		return 1
	}
	return 0
}

func runHQNotify(args []string) error {
	fs := flag.NewFlagSet("gtmux hq notify", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = hqNotifyUsage
	title := fs.String("title", "", "short notification title")
	body := fs.String("body", "", "1-2 sentence HQ dynamic summary")
	pane := fs.String("pane", "", "optional target tmux pane (%N)")
	sessionID := fs.String("session", "", "optional target session ID")
	homeID := fs.String("home", "", "optional target home ID")
	matterID := fs.String("matter", "", "optional workspace matter ID")
	proposalID := fs.String("proposal", "", "optional proposal ID")
	urgency := fs.String("urgency", "normal", "normal|high|critical")
	harm := fs.String("harm", "", "preventable harm tier: low|medium|high")
	awayOnly := fs.Bool("away-only", false, "deliver only when commander presence is Away")
	port := fs.Int("port", defaultServePort, "local gtmux serve port")
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if strings.TrimSpace(*title) == "" || strings.TrimSpace(*body) == "" {
		return fmt.Errorf("gtmux hq notify requires --title and --body")
	}
	payload, err := json.Marshal(server.HQNotifyRequest{
		Title:      *title,
		Body:       *body,
		Pane:       *pane,
		SessionID:  *sessionID,
		HomeID:     *homeID,
		MatterID:   *matterID,
		ProposalID: *proposalID,
		Urgency:    *urgency,
		HarmTier:   *harm,
		AwayOnly:   *awayOnly,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/api/hq/notify", *port), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if tok := resolveServeToken(""); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("connect to local gtmux serve on :%d: %w", *port, err)
	}
	defer resp.Body.Close()
	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("hq notify failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	if *asJSON {
		fmt.Println(string(respBytes))
		return nil
	}
	var res server.HQNotifyResult
	_ = json.Unmarshal(respBytes, &res)
	if res.Suppressed {
		fmt.Fprintf(os.Stderr, "suppressed (%s · presence=%s)\n", res.Reason, res.Presence)
		return nil
	}
	fmt.Printf("sent hq-highlight to %d device(s) (presence=%s)\n", res.Sent, res.Presence)
	return nil
}

func cmdHQCalibration(args []string) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		hqCalibrationUsage()
		return 0
	}
	var err error
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		err = cmdHQCalibrationStatus(args)
	} else {
		switch args[0] {
		case "status", "list", "show":
			err = cmdHQCalibrationStatus(args[1:])
		case "override", "set":
			err = cmdHQCalibrationOverride(args[1:])
		case "omission", "report-omission":
			err = cmdHQCalibrationOmission(args[1:])
		default:
			err = fmt.Errorf("unknown subcommand %q (want status, override, or omission)", args[0])
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gtmux hq calibration:", err)
		return 1
	}
	return 0
}

func hqCalibrationUsage() {
	i18n.Say(`usage: gtmux hq calibration <subcommand> [flags]
  status [--json]                                               # show 30d scorecard, overrides & recent feedback
  override --about <cat> --mode auto|normal|quiet [--reason ...] [--json]
  omission --what "..." [--about <cat>] [--harm low|medium|high] [--why ...] [--json]`,
		`用法：gtmux hq calibration <子命令> [参数]
  status [--json]                                               # 查看 30 天校准成绩单、分类覆盖与近期反馈
  override --about <类别> --mode auto|normal|quiet [--reason ...] [--json]
  omission --what "..." [--about <类别>] [--harm low|medium|high] [--why ...] [--json]`)
}

func cmdHQCalibrationStatus(args []string) error {
	fs := flag.NewFlagSet("hq calibration status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = hqCalibrationUsage
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			hqCalibrationUsage()
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	b, err := hqCalibrationJSON()
	if err != nil {
		return err
	}
	if *asJSON {
		fmt.Println(string(b))
		return nil
	}
	var snap advice.CalibrationSnapshot
	if err := json.Unmarshal(b, &snap); err != nil {
		return err
	}
	i18n.Say(fmt.Sprintf("HQ calibration (%dd): %d given · %d taken · %d declined · %d omissions",
		snap.WindowDays, snap.Tally.Given, snap.Tally.Taken, snap.Tally.Declined, snap.Tally.Omissions),
		fmt.Sprintf("HQ 校准（近 %d 天）：提议 %d · 采纳 %d · 忽略 %d · 漏报 %d",
			snap.WindowDays, snap.Tally.Given, snap.Tally.Taken, snap.Tally.Declined, snap.Tally.Omissions))
	for _, st := range snap.Categories {
		rate := "—"
		if st.HasRate {
			rate = fmt.Sprintf("%.0f%%", st.TakenRate*100)
		}
		fmt.Printf("  %-18s %-10s %d/%d (%s)\n", st.About, st.EffectiveMode, st.Taken, st.Taken+st.Declined, rate)
	}
	return nil
}

func cmdHQCalibrationOverride(args []string) error {
	fs := flag.NewFlagSet("hq calibration override", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = hqCalibrationUsage
	about := fs.String("about", "", "category name")
	mode := fs.String("mode", "auto", "override mode: auto | normal | quiet")
	reason := fs.String("reason", "", "optional short note")
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			hqCalibrationUsage()
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	b, err := hqCalibrationOverrideJSON(server.HQCalibrationOverrideRequest{
		About:  *about,
		Mode:   *mode,
		Reason: *reason,
	})
	if err != nil {
		return err
	}
	if *asJSON {
		fmt.Println(string(b))
		return nil
	}
	normAbout := strings.ToLower(strings.TrimSpace(*about))
	normMode, _ := advice.NormalizeOverrideMode(*mode)
	modeLabel := normMode
	if modeLabel == "" {
		modeLabel = "auto"
	}
	i18n.Say(fmt.Sprintf("✓ calibration override set: %s -> %s", normAbout, modeLabel),
		fmt.Sprintf("✓ 已更新 HQ 校准覆盖：%s → %s", normAbout, modeLabel))
	return nil
}

func cmdHQCalibrationOmission(args []string) error {
	fs := flag.NewFlagSet("hq calibration omission", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = hqCalibrationUsage
	what := fs.String("what", "", "what HQ missed")
	about := fs.String("about", "general", "category name")
	harm := fs.String("harm", "medium", "harm tier: low | medium | high")
	why := fs.String("why", "", "optional context")
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			hqCalibrationUsage()
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	b, err := hqCalibrationOmissionJSON(server.HQCalibrationOmissionRequest{
		What:  *what,
		About: *about,
		Harm:  *harm,
		Why:   *why,
	})
	if err != nil {
		return err
	}
	if *asJSON {
		fmt.Println(string(b))
		return nil
	}
	i18n.Say("✓ omission recorded for HQ calibration", "✓ 已记录 HQ 漏报反馈，将用于后续校准")
	return nil
}
