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
	var stats []advice.AboutStats
	if adv, err := advice.List(); err == nil {
		stats = advice.StatsByAbout(adv, 0)
	}
	return json.Marshal(hqProposalsPayload{
		Proposals:   list,
		AdviceStats: stats,
		Presence:    hq.LoadPresence(),
	})
}

func hqProposalCreateWithAdvice(in hqworkspace.ProposalInput, now int64) (hqworkspace.Proposal, error) {
	if now <= 0 {
		now = time.Now().Unix()
	}
	if strings.TrimSpace(in.AdviceID) == "" {
		if advID, err := advice.GiveWithHarm(in.Summary, in.WhyNow, in.Category, in.HarmTier, now); err == nil && advID != "" {
			in.AdviceID = advID
		}
	}
	return workspaceStore().CreateProposal(in, now)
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
			title = title[:180]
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

func cmdHQProposalsList(args []string) error {
	fs := flag.NewFlagSet("gtmux hq proposals list", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "output JSON")
	all := fs.Bool("all", false, "include decided and expired proposals")
	if err := fs.Parse(args); err != nil {
		return err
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
	id := fs.String("id", "", "proposal ID")
	action := fs.String("action", "", "approve|defer|dismiss|always")
	reason := fs.String("reason", "", "optional note or dismissal reason")
	deferHours := fs.Int("defer-hours", 4, "defer duration in hours when --action defer")
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *id == "" && fs.NArg() >= 1 {
		*id = fs.Arg(0)
	}
	if *action == "" && fs.NArg() >= 2 {
		*action = fs.Arg(1)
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
