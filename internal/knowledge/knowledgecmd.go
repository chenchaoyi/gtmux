// `gtmux knowledge` — the supervisor's write path into the knowledge ledger
// (hq-knowledge-ledger). Mutations are gated to the HQ home itself by cwd:
// the quality gate is the supervisor, and a
// worker's input stays `gtmux capture`. Every mutation appends one ledger
// operation, re-renders the affected topic files, and journals one
// `gtmux:audit:knowledge` record — so the base's change history is a stream
// query, not an archaeology dig.
package knowledge

import (
	"encoding/json"
	"fmt"
	"github.com/chenchaoyi/gtmux/internal/humanize"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// CmdKnowledge implements `gtmux knowledge <add|supersede|retire|dismiss|list|show|render>`.
func CmdKnowledge(args []string) int {
	if len(args) == 0 {
		return knowledgeUsage()
	}
	verb, rest := args[0], args[1:]
	if verb != "vault" {
		for _, a := range rest {
			if a == "--" {
				break
			}
			if a == "-h" || a == "--help" {
				return knowledgeUsage()
			}
		}
	}
	switch verb {
	case "add":
		return knowledgeMutation(func() error { return knowledgeAdd(rest) })
	case "supersede":
		return knowledgeMutation(func() error { return knowledgeSupersede(rest) })
	case "retire":
		return knowledgeMutation(func() error { return knowledgeRetire(rest) })
	case "dismiss":
		return knowledgeMutation(func() error { return knowledgeDismiss(rest) })
	case "render":
		return knowledgeMutation(func() error { return knowledgeRender(rest) })
	case "promote":
		return knowledgeMutation(func() error { return knowledgePromote(rest) })
	case "land":
		return knowledgeMutation(func() error { return knowledgeLand(rest) })
	case "withdraw":
		return knowledgeMutation(func() error { return knowledgeWithdraw(rest) })
	case "sync":
		return knowledgeSync(rest)
	case "lint":
		return knowledgeLint(rest)
	case "style":
		return knowledgeStyle(rest)
	case "search":
		return knowledgeSearch(rest)
	case "neighbours", "neighbors":
		return knowledgeNeighbours(rest)
	case "carriers":
		return knowledgeCarriers(rest)
	case "topic":
		return knowledgeMutation(func() error { return knowledgeTopic(rest) })
	case "kind":
		return knowledgeMutation(func() error { return knowledgeKind(rest) })
	case "sensitive":
		return knowledgeMutation(func() error { return knowledgeSensitive(rest) })
	case "alt":
		return knowledgeMutation(func() error { return knowledgeAlt(rest) })
	case "hit":
		return knowledgeMutation(func() error { return knowledgeHit(rest) })
	case "confirm":
		return knowledgeMutation(func() error { return knowledgeConfirm(rest) })
	case "promotions":
		return knowledgePromotions(rest)
	case "list":
		return knowledgeList(rest)
	case "show":
		return knowledgeShow(rest)
	case "receipts":
		return knowledgeReceipts(rest)
	case "consult":
		return knowledgeConsult(rest)
	case "review":
		return knowledgeReview(rest)
	case "revise":
		return knowledgeMutation(func() error { return knowledgeReviseCmd(rest) })
	case "history":
		return knowledgeHistoryCmd(rest)
	case "usage":
		return knowledgeMemoryUsage(rest)
	case "dream":
		return knowledgeDream(rest)
	case "vault":
		return knowledgeVault(rest)
	case "compact":
		return knowledgeMutation(func() error { return knowledgeCompact(rest) })
	case "-h", "--help":
		return knowledgeUsage()
	default:
		// Name the verbs here. Finding out which ones exist used to mean running the
		// command again with no arguments, and that round trip is the whole cost.
		// The near matches come first: `search` is one line from `neighbours`.
		if near := i18n.Nearest(verb, knowledgeVerbs, 3); len(near) > 0 {
			i18n.Sae("gtmux knowledge: no verb called '"+verb+"'. Did you mean: "+strings.Join(near, ", ")+"?",
				"gtmux knowledge: 没有 '"+verb+"' 这个子命令。你是想用："+strings.Join(near, "、")+"？")
		} else {
			i18n.Sae("gtmux knowledge: no verb called '"+verb+"'.", "gtmux knowledge: 没有 '"+verb+"' 这个子命令。")
		}
		i18n.Sae("  all "+strconv.Itoa(len(knowledgeVerbs))+": "+strings.Join(knowledgeVerbs, " "),
			"  全部 "+strconv.Itoa(len(knowledgeVerbs))+" 个："+strings.Join(knowledgeVerbs, " "))
		return 2
	}
}

// knowledgeVerbs is what the switch above accepts, in the order the usage lists them.
// TestTheErrorNamesEveryVerb keeps the two from drifting apart.
var knowledgeVerbs = []string{
	"add", "supersede", "retire", "dismiss", "render", "promote", "land", "withdraw",
	"sync", "lint", "style", "search", "neighbours", "carriers", "topic", "kind", "sensitive", "alt",
	"hit", "confirm", "promotions", "list", "show", "receipts",
	"consult", "review", "revise", "history", "usage", "dream", "vault", "compact",
}

// knowledgeMutation is the shared mutation wrapper: the HQ-home role gate first
// (loud, mirroring `events --ack`), then the verb, with its error reported once.
func knowledgeMutation(run func() error) int {
	if !fromHQHome() {
		i18n.Sae("gtmux knowledge: only the HQ session can write knowledge (run it from "+hqHomeForMessage()+"); workers record candidates with `gtmux capture`",
			"gtmux knowledge: 只有 HQ 会话能写知识库（请在 "+hqHomeForMessage()+" 下运行）；worker 请用 `gtmux capture` 记候选")
		return 1
	}
	if err := run(); err != nil {
		i18n.Sae("gtmux knowledge: "+err.Error(), "gtmux knowledge: "+err.Error())
		return 1
	}
	return 0
}

// hqHomeForMessage names the HQ home in refusal messages.
func hqHomeForMessage() string { return state.HQHome() }

// fromHQHome is the cwd-keyed role rule: only a process whose cwd is the HQ home or
// a subdirectory beneath it (e.g. notes/, knowledge/) writes knowledge, matching the
// HQ-subtree rule used by `events --since-seq`.
func fromHQHome() bool {
	cwd, err := os.Getwd()
	if err != nil {
		return false
	}
	home := state.HQHome()
	if cwd == home {
		return true
	}
	if r, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = r
	}
	if r, err := filepath.EvalSymlinks(home); err == nil {
		home = r
	}
	cwd = filepath.Clean(cwd)
	home = filepath.Clean(home)
	return cwd == home || strings.HasPrefix(cwd, home+string(os.PathSeparator))
}

// knowledgeFlags is the shared flag set of the content-carrying verbs.
type knowledgeFlags struct {
	topic, title, bodyFile, seqRange, why string
	target, ref, revision, descText       string
	// captures: every --capture key given (repeatable, or comma-separated). Same-family
	// candidates are ONE lesson; consuming them into one entry keeps every provenance,
	// where accepting one and dismissing ten scattered it across dismissal records.
	captures   []string
	jsonOut    bool
	positional []string
	// refGiven: --ref appeared, even as "". land must tell "no ref" (gtmux carries it)
	// from an empty one (a mistake), which f.ref alone cannot (%12, review of 6655742d).
	refGiven bool
	// The axes on add / supersede / list: --kind, --tags, --provenance, --hypothesis.
	kind, provenance string
	tags             []string
	hypothesis       bool
	// kb-sensitive-entries: --sensitive marks the entry; --confirmed carries the
	// commander's confirmation, which a sensitive write requires; --off unmarks.
	sensitive bool
	confirmed string
	off       bool
	n         int
	// --for <hq|machine|repo:<path>|everyone> on promote; --force on sync / land.
	audience, audienceRepo string
	force                  bool
	repo                   string
	text                   string // --text on neighbours
	// kb-bilingual: the entry's language, and its other half.
	lang        string // --lang: the entry's language on add/supersede, the reader's on list/show, the alternate's on alt
	altLang     string
	altTitle    string
	altBodyFile string
	// kb-scaling-and-consult: optional structured MemoryRule authoring on add/supersede
	// and lightweight index projection on list.
	scope       string
	project     string
	summaryText string
	summaryOnly bool
	actions     []string
	// kb-active-learning-and-vault: explicit reveal for encrypted entries and
	// detailed output for lint backlog findings.
	reveal bool
	detail bool
}

func parseKnowledgeFlags(args []string) (knowledgeFlags, error) {
	var f knowledgeFlags
	take := func(i *int, name string) (string, error) {
		if *i+1 >= len(args) {
			return "", fmt.Errorf("%s needs a value", name)
		}
		*i++
		return args[*i], nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		var err error
		switch {
		case a == "--topic":
			f.topic, err = take(&i, a)
		case strings.HasPrefix(a, "--topic="):
			f.topic = strings.TrimPrefix(a, "--topic=")
		case a == "--title":
			f.title, err = take(&i, a)
		case strings.HasPrefix(a, "--title="):
			f.title = strings.TrimPrefix(a, "--title=")
		case a == "--body-file":
			f.bodyFile, err = take(&i, a)
		case strings.HasPrefix(a, "--body-file="):
			f.bodyFile = strings.TrimPrefix(a, "--body-file=")
		case a == "--capture":
			var v string
			v, err = take(&i, a)
			f.captures = append(f.captures, splitKeys(v)...)
		case strings.HasPrefix(a, "--capture="):
			f.captures = append(f.captures, splitKeys(strings.TrimPrefix(a, "--capture="))...)
		case a == "--seq-range":
			f.seqRange, err = take(&i, a)
		case strings.HasPrefix(a, "--seq-range="):
			f.seqRange = strings.TrimPrefix(a, "--seq-range=")
		case a == "--why":
			f.why, err = take(&i, a)
		case strings.HasPrefix(a, "--why="):
			f.why = strings.TrimPrefix(a, "--why=")
		case a == "--target":
			f.target, err = take(&i, a)
		case strings.HasPrefix(a, "--target="):
			f.target = strings.TrimPrefix(a, "--target=")
		case a == "--ref":
			f.ref, err = take(&i, a)
			f.refGiven = true
		case strings.HasPrefix(a, "--ref="):
			f.ref = strings.TrimPrefix(a, "--ref=")
			f.refGiven = true
		case a == "--revision":
			f.revision, err = take(&i, a)
		case strings.HasPrefix(a, "--revision="):
			f.revision = strings.TrimPrefix(a, "--revision=")
		case a == "--desc":
			f.descText, err = take(&i, a)
		case strings.HasPrefix(a, "--desc="):
			f.descText = strings.TrimPrefix(a, "--desc=")
		case a == "--kind":
			f.kind, err = take(&i, a)
		case strings.HasPrefix(a, "--kind="):
			f.kind = strings.TrimPrefix(a, "--kind=")
		case a == "--provenance":
			f.provenance, err = take(&i, a)
		case strings.HasPrefix(a, "--provenance="):
			f.provenance = strings.TrimPrefix(a, "--provenance=")
		case a == "--tags":
			var v string
			v, err = take(&i, a)
			f.tags = append(f.tags, splitKeys(v)...)
		case strings.HasPrefix(a, "--tags="):
			f.tags = append(f.tags, splitKeys(strings.TrimPrefix(a, "--tags="))...)
		case a == "--hypothesis":
			f.hypothesis = true
		case a == "--sensitive":
			f.sensitive = true
		case a == "--off":
			f.off = true
		case a == "--confirmed":
			f.confirmed, err = take(&i, a)
		case strings.HasPrefix(a, "--confirmed="):
			f.confirmed = strings.TrimPrefix(a, "--confirmed=")
		case a == "--force":
			f.force = true
		case a == "--text":
			f.text, err = take(&i, a)
		case a == "--lang":
			f.lang, err = take(&i, a)
		case strings.HasPrefix(a, "--lang="):
			f.lang = strings.TrimPrefix(a, "--lang=")
		case a == "--alt-lang":
			f.altLang, err = take(&i, a)
		case strings.HasPrefix(a, "--alt-lang="):
			f.altLang = strings.TrimPrefix(a, "--alt-lang=")
		case a == "--alt-title":
			f.altTitle, err = take(&i, a)
		case strings.HasPrefix(a, "--alt-title="):
			f.altTitle = strings.TrimPrefix(a, "--alt-title=")
		case a == "--alt-body-file":
			f.altBodyFile, err = take(&i, a)
		case strings.HasPrefix(a, "--alt-body-file="):
			f.altBodyFile = strings.TrimPrefix(a, "--alt-body-file=")
		case a == "--repo":
			f.repo, err = take(&i, a)
		case strings.HasPrefix(a, "--repo="):
			f.repo = strings.TrimPrefix(a, "--repo=")
		case a == "--scope":
			f.scope, err = take(&i, a)
		case strings.HasPrefix(a, "--scope="):
			f.scope = strings.TrimPrefix(a, "--scope=")
		case a == "--project":
			f.project, err = take(&i, a)
		case strings.HasPrefix(a, "--project="):
			f.project = strings.TrimPrefix(a, "--project=")
		case a == "--summary":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				i++
				f.summaryText = args[i]
			} else {
				f.summaryOnly = true
			}
		case strings.HasPrefix(a, "--summary="):
			f.summaryText = strings.TrimPrefix(a, "--summary=")
		case a == "--actions":
			var v string
			v, err = take(&i, a)
			f.actions = append(f.actions, splitKeys(v)...)
		case strings.HasPrefix(a, "--actions="):
			f.actions = append(f.actions, splitKeys(strings.TrimPrefix(a, "--actions="))...)
		case a == "--for":
			var v string
			v, err = take(&i, a)
			if err == nil {
				f.audience, f.audienceRepo, err = parseAudience(v)
			}
		case strings.HasPrefix(a, "--for="):
			f.audience, f.audienceRepo, err = parseAudience(strings.TrimPrefix(a, "--for="))
		case a == "--n":
			var v string
			v, err = take(&i, a)
			if err == nil {
				f.n, err = strconv.Atoi(v)
			}
		case a == "--json":
			f.jsonOut = true
		case a == "--reveal":
			f.reveal = true
		case a == "--detail":
			f.detail = true
		case strings.HasPrefix(a, "--"):
			return f, fmt.Errorf("unknown option '%s'", a)
		default:
			f.positional = append(f.positional, a)
		}
		if err != nil {
			return f, err
		}
	}
	return f, nil
}

// readBody loads --body-file (path or `-` for stdin) through the shared
// shell-free payload channel — the dispatch-file-channel lesson: prose as argv
// must survive a shell first, so it never rides argv here.
func readBody(bodyFile string) (string, error) {
	if bodyFile == "" {
		return "", nil
	}
	return dispatch.ReadPayload(bodyFile, os.Stdin)
}

// parseSeqRange validates "a..b" (both positive, a ≤ b).
func parseSeqRange(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	parts := strings.SplitN(s, "..", 2)
	if len(parts) != 2 {
		return "", fmt.Errorf("--seq-range wants a..b, got %q", s)
	}
	a, err1 := strconv.ParseInt(parts[0], 10, 64)
	b, err2 := strconv.ParseInt(parts[1], 10, 64)
	if err1 != nil || err2 != nil || a <= 0 || b < a {
		return "", fmt.Errorf("--seq-range wants a..b with 0 < a ≤ b, got %q", s)
	}
	return s, nil
}

func knowledgeAdd(args []string) error {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		return err
	}
	if f.topic == "" || f.title == "" {
		return fmt.Errorf("add needs --topic and --title")
	}
	live, custom, err := readKnowledgeState()
	if err != nil {
		return err
	}
	if !validKnowledgeTopic(f.topic, custom) {
		return fmt.Errorf("unknown topic %q (want %s; declare your own with `gtmux knowledge topic <name> --desc …`)",
			f.topic, strings.Join(knowledgeTopics(custom), " | "))
	}
	body, err := readBody(f.bodyFile)
	if err != nil {
		return err
	}
	seqRange, err := parseSeqRange(f.seqRange)
	if err != nil {
		return err
	}
	addID, err := entryID(f.topic, f.title)
	if err != nil {
		return err
	}
	op := knowledgeOp{
		Op: knowledgeOpAdd, ID: addID, Topic: f.topic,
		Title: f.title, Body: body, At: time.Now().Unix(),
		Seq: events.LatestSeq(), SeqRange: seqRange,
		Kind: f.kind, Tags: f.tags, Provenance: f.provenance,
	}
	if op.Kind == "" {
		op.Kind = kindForTopic(f.topic) // a stated topic implies the kind; --kind overrides
	}
	if err := setLanguage(&op, f); err != nil {
		return err
	}
	if err := setSensitive(&op, f); err != nil {
		return err
	}
	if err := setMemoryRule(&op, f, nil); err != nil {
		return err
	}
	if f.hypothesis {
		op.Status = StatusHypothesis
	}
	if _, exists := findLive(live, op.ID); exists {
		return fmt.Errorf("id %s is a live entry; `gtmux knowledge supersede %s --title …` replaces it, or retitle this one", op.ID, op.ID)
	}
	// The closest live entries, named at the moment a near-duplicate is about to be
	// written: `supersede` beats `add` when one of these is the same lesson.
	if near := neighboursOf(live, entryText(op), op.Kind, "", 3); len(near) > 0 {
		var names []string
		for _, n := range near {
			names = append(names, fmt.Sprintf("%s (%.2f)", n.ID, n.Score))
		}
		i18n.Sae("  closest live entries: "+strings.Join(names, " · ")+"; same lesson? supersede instead",
			"  最像的已有条目："+strings.Join(names, " · ")+"；是同一件事就用 supersede")
	}
	if op.Provenance == "" && len(f.captures) == 0 {
		op.Provenance = ProvSelf
	}
	if err := validateKnowledgeContent(op.Title, op.Body, op.Why); err != nil {
		return err
	}
	if err := encryptSensitiveOp(&op); err != nil {
		return err
	}
	return commitKnowledgeWithSources(op, f.captures, "add "+op.ID)
}

func knowledgeSupersede(args []string) error {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		return err
	}
	if len(f.positional) != 1 || f.title == "" {
		return fmt.Errorf("supersede needs <id> and --title")
	}
	predID := f.positional[0]
	live, err := liveKnowledge()
	if err != nil {
		return err
	}
	pred, ok := findLive(live, predID)
	if !ok {
		return fmt.Errorf("no live entry %q (gtmux knowledge list)", predID)
	}
	body, err := readBody(f.bodyFile)
	if err != nil {
		return err
	}
	supersedeID, err := entryID(pred.Topic, f.title)
	if err != nil {
		return err
	}
	op := knowledgeOp{
		Op: knowledgeOpSupersede, Supersedes: predID,
		ID: supersedeID, Topic: pred.Topic,
		Title: f.title, Body: body, At: time.Now().Unix(),
		Seq: events.LatestSeq(), Why: f.why,
		Kind: f.kind, Tags: f.tags, Provenance: f.provenance,
	}
	if err := setLanguage(&op, f); err != nil {
		return err
	}
	if err := setSensitive(&op, f); err != nil {
		return err
	}
	if !op.Sensitive && pred.Sensitive {
		op.Sensitive, op.Confirmed = true, pred.Confirmed
	}
	if err := setMemoryRule(&op, f, &pred); err != nil {
		return err
	}
	if f.hypothesis {
		op.Status = StatusHypothesis
	}
	if op.ID != predID {
		if _, exists := findLive(live, op.ID); exists {
			return fmt.Errorf("retitled id %s collides with a live entry; pick another title", op.ID)
		}
	}
	if err := validateKnowledgeContent(op.Title, op.Body, op.Why); err != nil {
		return err
	}
	if err := encryptSensitiveOp(&op); err != nil {
		return err
	}
	return commitKnowledgeWithSources(op, f.captures, "supersede "+predID+" → "+op.ID)
}

func knowledgeRetire(args []string) error {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		return err
	}
	if len(f.positional) != 1 || strings.TrimSpace(f.why) == "" {
		return fmt.Errorf("retire needs <id> and --why (the reason survives; make it worth reading)")
	}
	// The verb itself lives in knowledgeapi.go, which serve calls too. This function is
	// argument parsing; there is one implementation of what retiring an entry MEANS.
	return KnowledgeRetire(f.positional[0], f.why)
}

// knowledgeTopic DECLARES a custom topic (hq-open-topics): the vocabulary is the
// ledger's to extend, judged by the same validation capture uses.
func knowledgeTopic(args []string) error {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		return err
	}
	if len(f.positional) != 1 || f.why != "" {
		return fmt.Errorf("topic needs <name> and --desc (what belongs here)")
	}
	name := f.positional[0]
	desc := f.target // parsed below via --desc alias
	if f.descText != "" {
		desc = f.descText
	}
	if desc == "" {
		return fmt.Errorf("topic needs --desc; the description becomes the rendered file's intro")
	}
	_, custom, err := readKnowledgeState()
	if err != nil {
		return err
	}
	if err := validateTopicName(name, custom); err != nil {
		return err
	}
	if err := validateKnowledgeContent(desc, "", ""); err != nil {
		return err
	}
	op := knowledgeOp{
		Op: knowledgeOpTopic, ID: name, Topic: name, Title: desc,
		At: time.Now().Unix(), Seq: events.LatestSeq(),
	}
	return commitKnowledgeOp(op, "topic "+name)
}

// knowledgePromote opens the export lifecycle on a live entry: the mechanical
// form of "FLAG it for a seed/spec update" (hq-promotion-exit). The commit path
// writes the brief via renderPromotions.
func knowledgePromote(args []string) error {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		return err
	}
	if len(f.positional) != 1 || strings.TrimSpace(f.why) == "" {
		return fmt.Errorf("promote needs <id> and --why (the promotion case, which survives into the brief)")
	}
	id := f.positional[0]
	live, err := liveKnowledge()
	if err != nil {
		return err
	}
	entry, ok := findLive(live, id)
	if !ok {
		return fmt.Errorf("no live entry %q (gtmux knowledge list)", id)
	}
	if promotionPending(entry) {
		return fmt.Errorf("%s is already promoted and pending; land it (`gtmux knowledge land %s`) or `withdraw` it before promoting again", id, id)
	}
	// The audience replaces the free-text target (D4): "who must know" is a choice from
	// four, and each has an exit a person can actually take. A free-text target is
	// refused, and so is a missing --for: it used to be tolerated until phase 5, which has
	// shipped (%12, 2026-10-06). A new promotion must choose the audience that decides how
	// it lands; one recorded without an audience can still be landed by hand with --ref,
	// or withdrawn and promoted again, and nothing rewrites it.
	if f.target != "" {
		return fmt.Errorf("--target is gone: say who must know it with --for <%s|repo:<path>> (the brief carries the exit for each)",
			strings.Join([]string{AudienceHQ, AudienceMachine, AudienceEveryone}, "|"))
	}
	if f.audience == "" {
		return fmt.Errorf("promote needs --for <%s|repo:<path>>: who must know it decides the exit the brief carries",
			strings.Join([]string{AudienceHQ, AudienceMachine, AudienceEveryone}, "|"))
	}
	if entry.Sensitive && f.audience != "" && f.audience != AudienceHQ {
		return fmt.Errorf("%s is sensitive, so it stays on this machine (--for hq only; `gtmux knowledge sensitive %s --off --confirmed …` first if the commander says it may travel)", id, id)
	}
	op := knowledgeOp{
		Op: knowledgeOpPromote, ID: id, Topic: entry.Topic,
		At: time.Now().Unix(), Seq: events.LatestSeq(),
		Why: f.why, Audience: f.audience, AudienceRepo: f.audienceRepo,
	}
	note := "promote " + id + " --for " + f.audience
	if f.audienceRepo != "" {
		note += ":" + f.audienceRepo
	}
	return commitKnowledgeOp(op, note)
}

// knowledgeLand closes a pending promotion with the repo reference; the commit
// path's promotion sweep removes the brief.
// knowledgeLand closes a promotion. With --ref, the person carried it and says where.
// Without, gtmux carries it for the audiences it can reach (hq → LOCAL.md, machine → the
// canonical file and every agent's block, repo → that repository's instruction file,
// uncommitted) and the ref is where it wrote. `everyone` always needs the ref: the issue
// a person opened.
func knowledgeLand(args []string) error {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		return err
	}
	if len(f.positional) != 1 {
		return fmt.Errorf("land needs <id> [--ref <where it landed> --revision <read revision>]")
	}
	id := f.positional[0]
	if f.refGiven { // an explicit ref is a person's receipt, never an automatic carry
		return KnowledgeLand(id, f.ref, f.revision)
	}
	if f.revision != "" {
		return fmt.Errorf("--revision requires --ref; automatic land binds its own read")
	}
	_, err = carryKnowledge(id, f.force)
	return err
}

// carryEntry writes a pending entry where its audience reads and returns the ref to land
// with. Shared by the CLI's `land` and the surfaces' KnowledgeCarry. The caller must
// hold the ledger lock through publication and receipt append.
func carryEntry(entry knowledgeOp, force bool) (string, error) {
	id := entry.ID
	if HasEncryptedContent(entry) {
		return "", fmt.Errorf("%s is encrypted in the vault and cannot be materialized as plaintext into a rule file", id)
	}
	if entry.Status == StatusHypothesis && (entry.Audience == AudienceMachine || entry.Audience == AudienceRepo) {
		return "", fmt.Errorf("%s is still a hypothesis; confirm it before writing into shared agent rules", id)
	}
	switch entry.Audience {
	case AudienceHQ:
		path, err := carryIntoLocal(entry)
		if err != nil {
			return "", err
		}
		i18n.Say("✓ written into "+path, "✓ 已写进 "+path)
		return "LOCAL.md", nil
	case AudienceMachine:
		rep, err := syncMachineLocked(force)
		if err != nil {
			return "", err
		}
		sayRefused(rep)
		i18n.Say(fmt.Sprintf("✓ %s rendered · blocks written: %s · kept: %s", MachinePath(), orNone(rep.Written), orNone(rep.Kept)),
			fmt.Sprintf("✓ 已渲染 %s · 写入：%s · 已一致：%s", MachinePath(), orNone(rep.Written), orNone(rep.Kept)))
		return MachinePath(), nil
	case AudienceRepo:
		path, refused, err := syncRepoLocked(entry.AudienceRepo, force)
		if err != nil {
			return "", err
		}
		if refused {
			return "", fmt.Errorf("%s: gtmux's block was hand-edited; review it, then `land --force`", path)
		}
		i18n.Say("✓ written into "+path+", and not committed; committing is yours to do", "✓ 已写进 "+path+"，未提交，提交由你来")
		return path, nil
	case AudienceEveryone:
		return "", fmt.Errorf("everyone: open the issue first (%s), then `land %s --ref <issue url> --revision %s`", IssueURL(entry), id, entryRevision(entry))
	default:
		return "", fmt.Errorf("%s has no audience; `withdraw %s` then `promote %s --why … --for <hq|machine|repo:<path>|everyone>`, or land it yourself with --ref", id, id, id)
	}
}

func sayRefused(rep SyncReport) {
	if len(rep.Refused) > 0 {
		i18n.Sae("⚠ hand-edited, left alone (use --force to overwrite): "+strings.Join(rep.Refused, ", "),
			"⚠ 被手改过，没有动（--force 可覆盖）: "+strings.Join(rep.Refused, ", "))
	}
}

// knowledgeWithdraw returns a promoted entry to live: `gtmux knowledge withdraw <id> --why`.
func knowledgeWithdraw(args []string) error {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		return err
	}
	if len(f.positional) != 1 || strings.TrimSpace(f.why) == "" {
		return fmt.Errorf("withdraw needs <id> and --why (why this is not worth carrying; it survives in the journal)")
	}
	id := f.positional[0]
	live, err := liveKnowledge()
	if err != nil {
		return err
	}
	entry, ok := findLive(live, id)
	if !ok {
		return fmt.Errorf("no live entry %q (gtmux knowledge list)", id)
	}
	if !promotionPending(entry) {
		return fmt.Errorf("%s is not pending, so there is nothing to withdraw", id)
	}
	if err := validateKnowledgeContent("", "", f.why); err != nil {
		return err
	}
	op := knowledgeOp{Op: knowledgeOpWithdraw, ID: id, At: time.Now().Unix(), Seq: events.LatestSeq(), Why: f.why}
	return commitKnowledgeOp(op, "withdraw "+id+": "+f.why)
}

// knowledgeSync refreshes every carrier: `gtmux knowledge sync [--force] [--repo <path>]`.
// It runs from anywhere — the carriers are the user's files, not the supervisor's.
func knowledgeSync(args []string) int {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		i18n.Sae("gtmux knowledge sync: "+err.Error(), "gtmux knowledge sync: "+err.Error())
		return 2
	}
	if f.repo != "" {
		path, refused, err := SyncRepo(f.repo, f.force)
		if err != nil {
			i18n.Sae("gtmux knowledge sync: "+err.Error(), "gtmux knowledge sync: "+err.Error())
			return 1
		}
		if refused {
			i18n.Sae("⚠ "+path+": hand-edited, left alone (--force to overwrite)", "⚠ "+path+"：被手改过，没有动（--force 可覆盖）")
			return 1
		}
		i18n.Say("✓ "+path+", not committed", "✓ "+path+"，未提交")
		return 0
	}
	rep, err := SyncMachine(f.force)
	if err != nil {
		i18n.Sae("gtmux knowledge sync: "+err.Error(), "gtmux knowledge sync: "+err.Error())
		return 1
	}
	if f.jsonOut {
		b, _ := json.Marshal(rep)
		fmt.Println(string(b))
		return 0
	}
	sayRefused(rep)
	i18n.Say(fmt.Sprintf("✓ %s · written: %s · in sync: %s", MachinePath(), orNone(rep.Written), orNone(rep.Kept)),
		fmt.Sprintf("✓ %s · 写入：%s · 已一致：%s", MachinePath(), orNone(rep.Written), orNone(rep.Kept)))
	if len(rep.Refused) > 0 {
		return 1
	}
	return 0
}

func orNone(s []string) string {
	if len(s) == 0 {
		return "—"
	}
	return strings.Join(s, ",")
}

// knowledgeCarriers lists the carriers and their state: `gtmux knowledge carriers [--json]`.
func knowledgeCarriers(args []string) int {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		i18n.Sae("gtmux knowledge carriers: "+err.Error(), "gtmux knowledge carriers: "+err.Error())
		return 2
	}
	sts, err := CarrierStatuses()
	if err != nil {
		i18n.Sae("gtmux knowledge carriers: "+err.Error(), "gtmux knowledge carriers: "+err.Error())
		return 1
	}
	if f.jsonOut {
		if sts == nil {
			sts = []CarrierStatus{}
		}
		b, _ := json.Marshal(sts)
		fmt.Println(string(b))
		return 0
	}
	for _, s := range sts {
		fmt.Printf("  %-10s %-13s %s\n", s.Agent, s.State, s.Path)
	}
	return 0
}

// parseAudience reads a --for value: hq | machine | everyone | repo:<path>.
func parseAudience(v string) (audience, repo string, err error) {
	if strings.HasPrefix(v, AudienceRepo+":") {
		p := strings.TrimPrefix(v, AudienceRepo+":")
		if p == "" {
			return "", "", fmt.Errorf("--for repo:<path> needs the repository path")
		}
		return AudienceRepo, cleanRepo(p), nil
	}
	if v == AudienceRepo {
		return "", "", fmt.Errorf("--for repo needs the path: --for repo:<path>")
	}
	if !validAudience(v) {
		return "", "", fmt.Errorf("unknown audience %q (want hq | machine | repo:<path> | everyone)", v)
	}
	return v, "", nil
}

// knowledgePromotions lists the pending export queue — read-only, open to
// anyone, HEADED by the count and the oldest age so rot is visible at a glance
// (the instrument a local flags file never had).
func knowledgePromotions(args []string) int {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		i18n.Sae("gtmux knowledge: "+err.Error(), "gtmux knowledge: "+err.Error())
		return 2
	}
	live, err := liveKnowledge()
	if err != nil {
		i18n.Sae("gtmux knowledge: "+err.Error(), "gtmux knowledge: "+err.Error())
		return 1
	}
	pending, oldestAt := pendingPromotions(live)
	if f.jsonOut {
		if pending == nil {
			pending = []knowledgeOp{}
		}
		b, _ := json.Marshal(readEntries(pending))
		fmt.Println(string(b))
		return 0
	}
	if len(pending) == 0 {
		i18n.Say("no pending promotions; the exit queue is clear", "无待落地晋升，出口队列已清空")
		return 0
	}
	now := time.Now().Unix()
	i18n.Say(fmt.Sprintf("%d pending promotion(s), oldest %s ago:",
		len(pending), humanize.AgeShort(now-oldestAt)),
		fmt.Sprintf("%d 条待落地晋升，最久 %s 前：", len(pending), humanize.AgeShort(now-oldestAt)))
	for _, op := range pending {
		aud := op.Audience
		if aud == "" {
			aud = "?"
		}
		if op.AudienceRepo != "" {
			aud += ":" + op.AudienceRepo
		}
		fmt.Printf("  %-40s  %-4s  for %-9s  (%s)\n", op.ID, humanize.AgeShort(now-op.PromotedAt), aud, promotionBriefPath(op))
	}
	return 0
}

// knowledgeDismiss commits a settlement with original evidence and a reason;
// the live-entry fold ignores it.
func knowledgeDismiss(args []string) error {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		return err
	}
	if len(f.captures) == 0 || strings.TrimSpace(f.why) == "" {
		return fmt.Errorf("dismiss needs --capture <key> and --why")
	}
	op := knowledgeOp{Op: knowledgeOpDismiss, At: time.Now().Unix(), Seq: events.LatestSeq(), Why: f.why}
	return commitKnowledgeWithSources(op, f.captures, "dismiss "+strings.Join(f.captures, ","))
}

func commitKnowledgeOp(op knowledgeOp, auditNote string) error {
	return commitKnowledgeWithSources(op, nil, auditNote)
}

func knowledgeRender(args []string) error {
	check := false
	for _, a := range args {
		switch a {
		case "--check":
			check = true
		default:
			return fmt.Errorf("unknown option '%s'", a)
		}
	}
	return withKnowledgeLock(func() error {
		live, custom, err := readKnowledgeState()
		if err != nil {
			return err
		}
		if check {
			drifted := knowledgeDrift(live, custom)
			if len(drifted) == 0 {
				return nil
			}
			for _, p := range drifted {
				i18n.Sae("drift: "+p+" no longer matches its render; hand edits go through `gtmux knowledge`; `gtmux knowledge render` to restore",
					"drift: "+p+" 与生成结果不一致，手改请走 `gtmux knowledge`；`gtmux knowledge render` 可恢复")
			}
			return fmt.Errorf("%d rendered file(s) drifted", len(drifted))
		}
		if err := renderAllTopics(live, custom, time.Now().Unix()); err != nil {
			return err
		}
		return renderPromotions(live)
	})
}

func knowledgeList(args []string) int {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		i18n.Sae("gtmux knowledge: "+err.Error(), "gtmux knowledge: "+err.Error())
		return 2
	}
	live, err := liveKnowledge()
	if err != nil {
		i18n.Sae("gtmux knowledge: "+err.Error(), "gtmux knowledge: "+err.Error())
		return 1
	}
	var out []knowledgeOp
	for _, op := range live {
		if (f.topic == "" || op.Topic == f.topic) && (f.kind == "" || op.Kind == f.kind) {
			out = append(out, op)
		}
	}
	if f.jsonOut {
		var rows []entryRead
		if f.summaryOnly {
			rows = readEntrySummaries(out)
		} else {
			rows = readEntries(out)
		}
		b, _ := json.Marshal(rows)
		fmt.Println(string(b))
		return 0
	}
	if len(out) == 0 {
		i18n.Say("no live entries", "暂无有效条目")
		return 0
	}
	lang := readerLang(f.lang)
	for _, op := range out {
		title, _, tag := pick(op, lang)
		if tag != "" {
			title += " [" + tag + "]"
		}
		fmt.Printf("%-40s  %s\n", op.ID, title)
	}
	return 0
}

func knowledgeShow(args []string) int {
	f, err := parseKnowledgeFlags(args)
	if err != nil || len(f.positional) != 1 {
		i18n.Sae("usage: gtmux knowledge show <id> [--lang zh|en] [--reveal] [--json]", "用法：gtmux knowledge show <id> [--lang zh|en] [--reveal] [--json]")
		return 2
	}
	args = f.positional
	live, err := liveKnowledge()
	if err != nil {
		i18n.Sae("gtmux knowledge: "+err.Error(), "gtmux knowledge: "+err.Error())
		return 1
	}
	op, ok := findLive(live, args[0])
	if !ok {
		// A superseded or retired entry is not live, but its text is not gone: the
		// ledger keeps it, and `show` returns it with what became of it. (ACE's
		// brevity-bias defence: a merge that shortened a lesson never destroys the
		// longer text.)
		old, fate, found := historyOf(args[0])
		if !found {
			i18n.Sae("gtmux knowledge: no entry '"+args[0]+"'", "gtmux knowledge: 找不到条目 '"+args[0]+"'")
			return 1
		}
		i18n.Sae("("+fate+")", "（"+fate+"）")
		op = old
	}
	storedRev := entryRevision(op)
	encrypted := HasEncryptedContent(op)
	if encrypted && f.reveal {
		revealed, decErr := revealEntry(op)
		if decErr != nil {
			i18n.Sae("gtmux knowledge show: cannot decrypt "+op.ID+": "+decErr.Error(),
				"gtmux knowledge show: 无法解密 "+op.ID+"："+decErr.Error())
			return 1
		}
		op = revealed
	}
	if f.jsonOut {
		if err := json.NewEncoder(os.Stdout).Encode(entryRead{knowledgeOp: op, Revision: storedRev}); err != nil {
			i18n.Sae(err.Error(), err.Error())
			return 1
		}
		return 0
	}
	lang := readerLang(f.lang)
	title, body, tag := pick(op, lang)
	if tag != "" {
		// The reader asked for a language this entry does not have; say so, once.
		i18n.Sae("(written in "+tag+"; no "+lang+" half yet; write it with `gtmux knowledge alt "+op.ID+" --lang "+lang+" --title …`)",
			"（原文是 "+tag+"，还没有 "+lang+" 的那一半，可用 `gtmux knowledge alt "+op.ID+" --lang "+lang+" --title …`）")
	}
	fmt.Println("# " + title)
	if encrypted && !f.reveal {
		fmt.Println("\n" + encryptedPlaceholder(op.ID, lang))
	} else if strings.TrimSpace(body) != "" {
		fmt.Println("\n" + body)
	}
	fmt.Println("\n· " + provenanceFooter(op))
	return 0
}

func knowledgeUsage() int {
	i18n.Say(`usage: gtmux knowledge <verb>
  add       --topic <t> --title "<one line>" [--body-file <path|->] [--capture <key>[,<key>…]] [--seq-range a..b]
  supersede <id> --title "<one line>" [--body-file <path|->] [--why "<reason>"]
  retire    <id> --why "<reason>"
  dismiss   --capture <key>[,<key>…] --why "<reason>"
  receipts  [--capture <key>] [--json]                       # committed candidate decisions and sources
  topic     <name> --desc "<what belongs here>"            # declare your own topic
            add/supersede also take --kind <facts|howto|pitfalls|judgment|decisions>
            and the other language's half: --lang <zh|en> --alt-lang <en|zh> --alt-title … [--alt-body-file -]
            [--tags a,b] [--provenance <correction|recurrence|mined|capture|self>] [--hypothesis]
            [--scope <local|project|hq|global>] [--project <path>] [--summary "<one line>"] [--actions a,b]
            [--sensitive --confirmed "<the commander's words>"]   # their own detail: stays on this machine, recorded after asking
  kind      <id> <kind>                                    # confirm or correct an entry's kind
  sensitive <id> [--off] --confirmed "<their words>"       # mark (or unmark) an entry as the commander's own detail
  alt       <id> --lang <zh|en> --title … [--body-file -]  # write or replace the other language's half
  hit       <id> [--n N] [--why "<where>"]                 # the lesson was hit again
  confirm   <id>                                           # a hypothesis held up
  promote   <id> --why "<case>" --for <hq|machine|repo:<path>|everyone>   # who must know it
  land      <id> [--ref "<where>" --revision <revision>] [--force]   # no --ref: gtmux writes it (LOCAL.md / machine blocks / repo file)
  withdraw  <id> --why "<reason>"              # the entry was right, the promotion was not
  sync      [--force] [--repo <path>] [--json] # refresh every agent's knowledge block (or one repo's)
  carriers  [--json]                           # each agent's instruction file and whether it is in sync
  lint      [--detail] [--json]                # issues, escalation-due & review candidates (backlog summarized unless --detail)
  style     [--json]                           # how an entry should read: every rule with a before and an after
  search    "<text>" [--topic t] [--kind k] [--json]   # ask the base a question in words
  consult   --query "task" [--action action] [--repo path] [--budget 1200] # scoped, bounded cards + tools; read-only
  review    export|diff <vault> | check|apply <proposal.json> # Markdown review with revision checks
  revise    <id> --revision <rev> --title "<t>" [--body-file <path|->] [--why "<why>"] [--json] # CAS in-place revision
  history   <id> [--reveal] [--json]                          # read-only revision lineage for one entry
  usage     record <receipt.json> | summary # explicit self-reported stages; never increments hit
  dream     plan <request.json>             # bounded review packet for HQ; no model call or token spending
  vault     status|init|export-key|import-key|encrypt          # cross-OS age encryption for --sensitive entries
  compact                                                      # prune already-settled candidates from .pending-distill.jsonl
  neighbours <id> | --capture <key> | --text "…"   # the closest live entries (kind, then keyword overlap)
  promotions [--json]                                      # the pending export queue
  mine      [--dry-run] [--since <Nd>|all] [--status]      # mine session logs into the spool
  list      [--topic <t>] [--kind <k>] [--lang zh|en] [--summary] [--json]     show <id> [--lang zh|en] [--reveal] [--json]     render [--check]
  The knowledge base's authority is an append-only ledger; topic .md files are
  rendered from it, entries carry provenance (seq/pane/task/capture), and every
  mutation is journaled. A charter-level lesson exits through promote → a brief
  under knowledge/promotions/ → land. Mutations run from the HQ home only;
  workers use `+"`gtmux capture`"+`.

  This ledger is one of three places a rule can live: gtmux's shipped charter
  (AGENTS.md, reaches every machine through a version bump), the operator's own
  LOCAL.md (never overwritten, in context every turn), and this ledger, which is this
  machine's, surfaced at dispatch rather than always present. If a lesson goes in the
  wrong one, the people who need it never read it. docs/design/knowledge-layers.md.`,
		`用法：gtmux knowledge <子命令>
  add       --topic <主题> --title "<一句话>" [--body-file <路径|->] [--capture <键>[,<键>…]] [--seq-range a..b]
  supersede <id> --title "<一句话>" [--body-file <路径|->] [--why "<原因>"]
  retire    <id> --why "<原因>"
  dismiss   --capture <键>[,<键>…] --why "<原因>"
  receipts  [--capture <键>] [--json]                       # 已提交的处理结果与来源
  topic     <名称> --desc "<主题说明>"               # 登记自定义主题
            add 和 supersede 支持 --kind <facts|howto|pitfalls|judgment|decisions>
            另一语言版本使用：--lang <zh|en> --alt-lang <en|zh> --alt-title … [--alt-body-file -]
            [--tags a,b] [--provenance <correction|recurrence|mined|capture|self>] [--hypothesis]
            [--scope <local|project|hq|global>] [--project <路径>] [--summary "<一句话>"] [--actions a,b]
            [--sensitive --confirmed "<用户原话>"]   # 用户的个人敏感信息仅保存在本机，须事先确认
  kind      <id> <种类>                               # 确认或修改条目分类
  sensitive <id> [--off] --confirmed "<原话>"         # 标记或取消个人敏感信息标记
  alt       <id> --lang <zh|en> --title … [--body-file -]  # 新增或替换另一语言版本
  hit       <id> [--n N] [--why "<场景>"]             # 记录再次遇到的同类问题
  confirm   <id>                                      # 确认条目中的假设
  promote   <id> --why "<理由>" --for <hq|machine|repo:<路径>|everyone>   # 设置条目的分发范围
  land      <id> [--ref "<分发位置>" --revision <版本>] [--force]   # 记录分发结果；未指定 --ref 时直接写入对应引导文件
  withdraw  <id> --why "<原因>"                 # 撤回分发，保留知识条目
  sync      [--force] [--repo <路径>] [--json]  # 同步各助手或指定仓库的知识引导
  carriers  [--json]                            # 查看各助手的引导文件及同步状态
  lint      [--detail] [--json]                 # 检查问题、待晋升项与重复；默认折叠长尾统计，--detail 展开全部
  style     [--json]                            # 查看写作规范和修改示例
  search    "<要找什么>" [--topic 主题] [--kind 种类] [--json]  # 检索知识条目
  consult   --query "任务" [--action 动作] [--repo 路径] [--budget 1200] # 按范围与预算取卡片和自建工具；只读
  review    export|diff <vault> | check|apply <proposal.json> # Markdown 审阅与版本校验
  revise    <id> --revision <版本> --title "<标题>" [--body-file <路径|->] [--why "<原因>"] [--json] # 基于版本校验的就地修订
  history   <id> [--reveal] [--json]                          # 查看单条知识的只读修订历史
  usage     record <receipt.json> | summary # 明确自报的使用阶段；不增加 hit
  dream     plan <request.json>             # 给 HQ 的有界审阅包；不调用模型、不花费 token
  vault     status|init|export-key|import-key|encrypt          # 敏感条目的跨系统 age 加密密钥管理
  compact                                                      # 清理 .pending-distill.jsonl 中已处理的候选记录
  neighbours <id> | --capture <键> | --text "…"    # 查找相似条目（按分类和关键词匹配）
  promotions [--json]                                 # 查看待分发条目
  mine      [--dry-run] [--since <N>d|all] [--status] # 从会话记录提取待整理的经验候选
  list      [--topic <主题>] [--kind <种类>] [--lang zh|en] [--summary] [--json]     show <id> [--lang zh|en] [--reveal] [--json]     render [--check]
  知识库以只追加的台账为准，主题 .md 文件由台账生成。条目保留来源
  （seq/pane/task/capture），变更操作记入事件流。
  需要分发的条目先用 promote 设置范围，再用 land 写入或登记分发结果。
  分发简报保存在 knowledge/promotions/。写入操作仅可在 HQ 目录执行；
  其他执行者可用 `+"`gtmux capture`"+` 提交经验。

  规则按用途分为三层：AGENTS.md 随 gtmux 版本发布到各机器；LOCAL.md
  保存用户本机规则，供每轮加载，不自动覆盖；本机知识库按任务需要提供。
  详见 docs/design/knowledge-layers.zh.md。`)
	return 0
}

// entryID builds an entry's id from its topic and title, refusing a title that carries no
// ASCII word to slug.
//
// The old fallback was the string "untagged", which failed twice over: every
// Chinese-titled entry landed on the SAME id, and once that id was live the next one
// failed with `id <topic>/untagged is a live entry` — an error about a collision, which
// sends the reader looking for a duplicate that does not exist. Four reproductions on this
// machine, each one a detour.
//
// The convention that works is already in the base (`hq-send-destroys-drafts`,
// `edit-markdown-table-old-string-new`): an ascii slug for the machine, a sentence for the
// human. So say that, at the moment it is needed, instead of inventing an id nobody asked
// for.
func entryID(topic, title string) (string, error) {
	sl := Slug(title)
	if sl == untaggedSlug {
		return "", fmt.Errorf(i18n.Tr(
			"a title with no ASCII word cannot become an id; write it as `<ascii-slug>: %s`",
			"标题里没有 ASCII 词，生成不出 id，请写成 `<ascii-slug>: %s`"), title)
	}
	return topic + "/" + sl, nil
}

// splitKeys reads one --capture value: a key, or several joined by commas.
func splitKeys(v string) []string {
	var out []string
	for _, k := range strings.Split(v, ",") {
		if k = strings.TrimSpace(k); k != "" {
			out = append(out, k)
		}
	}
	return out
}

// knowledgeKind confirms or corrects a live entry's kind: `gtmux knowledge kind <id> <kind>`.
func knowledgeKind(args []string) error {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		return err
	}
	if len(f.positional) != 2 {
		return fmt.Errorf("kind needs <id> <kind> (%s)", strings.Join(Kinds, " | "))
	}
	id, kind := f.positional[0], f.positional[1]
	if !validKind(kind) {
		return fmt.Errorf("unknown kind %q (want %s)", kind, strings.Join(Kinds, " | "))
	}
	live, err := liveKnowledge()
	if err != nil {
		return err
	}
	if _, ok := findLive(live, id); !ok {
		return fmt.Errorf("no live entry %q (gtmux knowledge list)", id)
	}
	op := knowledgeOp{Op: knowledgeOpKind, ID: id, Kind: kind, At: time.Now().Unix(), Seq: events.LatestSeq()}
	return commitKnowledgeOp(op, "kind "+id+" = "+kind)
}

// setSensitive applies --sensitive to a new entry. The mark needs the commander's
// confirmation, verbatim: HQ shows them the exact title and body first and records what
// they said. That is the charter's rule made mechanical — the ledger cannot know a person
// said yes, but it can refuse a sensitive write that carries no record of asking.
func setSensitive(op *knowledgeOp, f knowledgeFlags) error {
	if !f.sensitive {
		return nil
	}
	if strings.TrimSpace(f.confirmed) == "" {
		return fmt.Errorf("a sensitive entry needs --confirmed \"<the commander's own words>\": show them the exact title and body, and record what they said")
	}
	op.Sensitive, op.Confirmed = true, strings.TrimSpace(f.confirmed)
	return nil
}

// setMemoryRule populates op.Memory when any structured consult flag (--scope,
// --project, --summary, --actions) is passed on add or supersede. On supersede,
// omitted fields inherit from pred.Memory so updating a summary or action keeps
// the entry's scope and evidence intact.
func setMemoryRule(op *knowledgeOp, f knowledgeFlags, pred *knowledgeOp) error {
	anySet := f.scope != "" || f.project != "" || f.summaryText != "" || len(f.actions) > 0
	if !anySet {
		return nil
	}
	var m MemoryRule
	if pred != nil && pred.Memory != nil {
		m = *pred.Memory
		m.Actions = append([]string(nil), pred.Memory.Actions...)
		m.Exceptions = append([]string(nil), pred.Memory.Exceptions...)
		m.Evidence = append([]string(nil), pred.Memory.Evidence...)
	}
	if f.scope != "" {
		m.Scope = strings.TrimSpace(f.scope)
		if m.Scope != "project" {
			m.Project = ""
		}
	}
	if f.project != "" {
		m.Project = cleanRepo(f.project)
	}
	if f.summaryText != "" {
		m.Summary = strings.TrimSpace(f.summaryText)
	}
	if len(f.actions) > 0 {
		m.Actions = append([]string(nil), f.actions...)
	}
	if m.Scope == "" {
		return fmt.Errorf("--scope <local|project|hq|global> is required when setting --project, --summary, or --actions")
	}
	if m.Scope == "project" && m.Project == "" {
		return fmt.Errorf("--scope project requires --project <path>")
	}
	if strings.TrimSpace(m.Summary) == "" {
		m.Summary = op.Title
	}
	if len(m.Actions) == 0 {
		m.Actions = []string{"general"}
	}
	if m.Confidence == "" {
		m.Confidence = "reported"
	}
	if len(m.Evidence) == 0 {
		m.Evidence = []string{"cli:" + op.ID}
	}
	if err := validateMemory(&m); err != nil {
		return err
	}
	op.Memory = &m
	return nil
}

// knowledgeSensitive marks a live entry as sensitive, or unmarks it with --off. Both
// need the commander's confirmation: marking because the detail now stays here, unmarking
// because it may then travel.
func knowledgeSensitive(args []string) error {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		return err
	}
	if len(f.positional) != 1 {
		return fmt.Errorf("sensitive needs <id> [--off] --confirmed \"<the commander's own words>\"")
	}
	if strings.TrimSpace(f.confirmed) == "" {
		return fmt.Errorf("sensitive needs --confirmed \"<the commander's own words>\" — ask first, then record what they said")
	}
	id := f.positional[0]
	live, err := liveKnowledge()
	if err != nil {
		return err
	}
	cur, ok := findLive(live, id)
	if !ok {
		return fmt.Errorf("no live entry %q (gtmux knowledge list)", id)
	}
	if !f.off && cur.Audience != "" && cur.Audience != AudienceHQ {
		return fmt.Errorf("%s has audience %s; run `gtmux knowledge withdraw %s --why …` first, because a sensitive entry does not travel", id, cur.Audience, id)
	}
	op := knowledgeOp{Op: knowledgeOpSensitive, ID: id, Sensitive: !f.off, Confirmed: strings.TrimSpace(f.confirmed),
		At: time.Now().Unix(), Seq: events.LatestSeq()}
	if !f.off {
		hadPlain := false
		if cur.Body != "" {
			enc, err := encryptVaultString(cur.Body)
			if err != nil {
				return err
			}
			op.BodyEnc = enc
			hadPlain = true
		}
		if cur.Alt != nil && cur.Alt.Body != "" {
			enc, err := encryptVaultString(cur.Alt.Body)
			if err != nil {
				return err
			}
			alt := *cur.Alt
			alt.Body = ""
			alt.BodyEnc = enc
			op.Alt = &alt
			hadPlain = true
		}
		if hadPlain {
			i18n.Sae("  note: historical plaintext lines remain in .ledger.jsonl until you run `gtmux knowledge vault encrypt`",
				"  提示：历史明文记录仍在 .ledger.jsonl 中，运行 `gtmux knowledge vault encrypt` 可就地清理")
		}
	} else {
		if cur.BodyEnc != "" {
			plain, err := decryptVaultString(cur.BodyEnc)
			if err != nil {
				return fmt.Errorf("cannot decrypt %s while unmarking sensitive: %w", id, err)
			}
			op.Body = plain
		}
		if cur.Alt != nil && cur.Alt.BodyEnc != "" {
			plain, err := decryptVaultString(cur.Alt.BodyEnc)
			if err != nil {
				return fmt.Errorf("cannot decrypt %s alt while unmarking sensitive: %w", id, err)
			}
			alt := *cur.Alt
			alt.Body = plain
			alt.BodyEnc = ""
			op.Alt = &alt
		}
	}
	note := "sensitive " + id
	if f.off {
		note += " --off"
	}
	return commitKnowledgeOp(op, note)
}

// knowledgeAlt sets or replaces a live entry's other-language half (kb-bilingual):
// `gtmux knowledge alt <id> --lang <zh|en> --title … [--body-file -]`. The half is
// written by HQ for that language's readers, not translated; a stated `--lang` on an
// entry whose own language was inferred also corrects the inference.
func knowledgeAlt(args []string) error {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		return err
	}
	if len(f.positional) != 1 || f.lang == "" || f.title == "" {
		return fmt.Errorf("alt needs <id> --lang <%s> --title … [--body-file -]", strings.Join(Langs, "|"))
	}
	id := f.positional[0]
	live, err := liveKnowledge()
	if err != nil {
		return err
	}
	cur, ok := findLive(live, id)
	if !ok {
		return fmt.Errorf("no live entry %q (gtmux knowledge list)", id)
	}
	body, err := readBody(f.bodyFile)
	if err != nil {
		return err
	}
	op := knowledgeOp{
		Op: knowledgeOpAlt, ID: id, At: time.Now().Unix(), Seq: events.LatestSeq(),
		Lang: cur.Lang, Alt: &altHalf{Lang: f.lang, Title: f.title, Body: body},
	}
	if err := validateAxes(op); err != nil {
		return err
	}
	if cur.Sensitive && op.Alt != nil && op.Alt.Body != "" {
		enc, err := encryptVaultString(op.Alt.Body)
		if err != nil {
			return err
		}
		op.Alt.BodyEnc = enc
		op.Alt.Body = ""
	}
	return commitKnowledgeOp(op, "alt "+id+" ("+f.lang+")")
}

// setLanguage fills an add/supersede op's language from the flags: `--lang` states it,
// else it is inferred from the text (and NOT marked assumed — the writer had the chance to
// say). `--alt-lang` + `--alt-title` [+ `--alt-body-file`] attach the other half.
func setLanguage(op *knowledgeOp, f knowledgeFlags) error {
	op.Lang = f.lang
	if op.Lang == "" {
		op.Lang = inferLang(op.Title, op.Body)
	}
	if f.altLang != "" || f.altTitle != "" || f.altBodyFile != "" {
		if f.altLang == "" || f.altTitle == "" {
			return fmt.Errorf("the alternate half needs both --alt-lang and --alt-title (--alt-body-file optional)")
		}
		body, err := readBody(f.altBodyFile)
		if err != nil {
			return err
		}
		op.Alt = &altHalf{Lang: f.altLang, Title: f.altTitle, Body: body}
	}
	return validateAxes(*op)
}

// knowledgeHit records a filed lesson being hit again: `gtmux knowledge hit <id> [--n N]
// [--why "<where>"]`. This is the recurrence counter on the entry — the signal that the
// carrier failed, not the memory.
func knowledgeHit(args []string) error {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		return err
	}
	if len(f.positional) != 1 {
		return fmt.Errorf("hit needs <id>")
	}
	n := f.n
	if n <= 0 {
		n = 1
	}
	id := f.positional[0]
	live, err := liveKnowledge()
	if err != nil {
		return err
	}
	if _, ok := findLive(live, id); !ok {
		return fmt.Errorf("no live entry %q (gtmux knowledge list)", id)
	}
	op := knowledgeOp{Op: knowledgeOpHit, ID: id, Hits: n, At: time.Now().Unix(), Seq: events.LatestSeq(), Why: f.why}
	return commitKnowledgeOp(op, fmt.Sprintf("hit %s ×%d", id, n))
}

// knowledgeConfirm turns a hypothesis into a live entry: `gtmux knowledge confirm <id>`.
func knowledgeConfirm(args []string) error {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		return err
	}
	if len(f.positional) != 1 {
		return fmt.Errorf("confirm needs <id>")
	}
	id := f.positional[0]
	live, err := liveKnowledge()
	if err != nil {
		return err
	}
	e, ok := findLive(live, id)
	if !ok {
		return fmt.Errorf("no live entry %q (gtmux knowledge list)", id)
	}
	if e.Status != StatusHypothesis {
		return fmt.Errorf("%s is not a hypothesis", id)
	}
	op := knowledgeOp{Op: knowledgeOpConfirm, ID: id, At: time.Now().Unix(), Seq: events.LatestSeq()}
	return commitKnowledgeOp(op, "confirm "+id)
}

func knowledgeReviseCmd(args []string) error {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		return err
	}
	if len(f.positional) != 1 {
		return fmt.Errorf("revise needs <id> --revision <base_rev> --title <title> [--body-file <path|->]")
	}
	id := f.positional[0]
	var body string
	if f.bodyFile != "" {
		body, err = readBody(f.bodyFile)
		if err != nil {
			return err
		}
	} else {
		// Preserve existing body when --body-file is omitted so title/alt-only edits
		// never silently wipe the entry's prose or encrypted secret.
		live, lerr := liveKnowledge()
		if lerr != nil {
			return lerr
		}
		cur, ok := findLive(live, id)
		if !ok {
			return fmt.Errorf("no live entry %q", id)
		}
		if HasEncryptedContent(cur) {
			dec, derr := revealEntry(cur)
			if derr != nil {
				return fmt.Errorf("cannot preserve encrypted body for %s while vault key is unavailable: %w", id, derr)
			}
			body = dec.Body
		} else {
			body = cur.Body
		}
	}
	var altBody string
	if f.altBodyFile != "" {
		altBody, err = readBody(f.altBodyFile)
		if err != nil {
			return err
		}
	}
	title := f.title
	if strings.TrimSpace(title) == "" {
		live, lerr := liveKnowledge()
		if lerr == nil {
			if cur, ok := findLive(live, id); ok {
				title = cur.Title
			}
		}
	}
	res, err := KnowledgeRevise(KnowledgeReviseRequest{
		ID:           id,
		BaseRevision: f.revision,
		Title:        title,
		Body:         body,
		AltLang:      f.altLang,
		AltTitle:     f.altTitle,
		AltBody:      altBody,
		Why:          f.why,
	})
	if err != nil {
		return err
	}
	if f.jsonOut {
		b, _ := json.Marshal(res)
		fmt.Println(string(b))
		return nil
	}
	i18n.Say("✓ revised "+id, "✓ 已修订 "+id)
	return nil
}

func knowledgeHistoryCmd(args []string) int {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		i18n.Sae("gtmux knowledge history: "+err.Error(), "gtmux knowledge history: "+err.Error())
		return 2
	}
	if len(f.positional) != 1 {
		i18n.Sae("gtmux knowledge history: needs <id>", "gtmux knowledge history: 需要 <id>")
		return 2
	}
	payload, err := KnowledgeHistory(f.positional[0], f.reveal)
	if err != nil {
		i18n.Sae("gtmux knowledge history: "+err.Error(), "gtmux knowledge history: "+err.Error())
		return 1
	}
	if f.jsonOut {
		b, _ := json.Marshal(payload)
		fmt.Println(string(b))
		return 0
	}
	for _, r := range payload.Revisions {
		revShort := r.Revision
		if len(revShort) > 8 {
			revShort = revShort[:8]
		}
		line := fmt.Sprintf("%s  %s  %s  %s", revShort, time.Unix(r.At, 0).UTC().Format("2006-01-02 15:04"), r.Op, r.Title)
		if r.Why != "" {
			line += " — " + r.Why
		}
		fmt.Println(line)
	}
	return 0
}

// historyOf returns the last text an id carried and what became of it, for an id that is
// no longer live: "superseded by <id>" or "retired: <why>".
func historyOf(id string) (op knowledgeOp, fate string, found bool) {
	ops, err := readKnowledgeOps()
	if err != nil {
		return op, "", false
	}
	for _, o := range ops {
		switch {
		case (o.Op == knowledgeOpAdd || o.Op == knowledgeOpSupersede) && o.ID == id:
			op, found = o, true
			applyMigration(&op)
		case o.Op == knowledgeOpSupersede && o.Supersedes == id && found:
			fate = "superseded by " + o.ID
		case o.Op == knowledgeOpRetire && o.ID == id && found:
			fate = "retired: " + o.Why
		}
	}
	return op, fate, found
}

// knowledgeLint implements `gtmux knowledge lint [--detail] [--json]`. It never edits.
func knowledgeLint(args []string) int {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		i18n.Sae("gtmux knowledge lint: "+err.Error(), "gtmux knowledge lint: "+err.Error())
		return 2
	}
	rep, err := Lint(time.Now().Unix())
	if err != nil {
		i18n.Sae("gtmux knowledge lint: "+err.Error(), "gtmux knowledge lint: "+err.Error())
		return 1
	}
	if f.jsonOut {
		if rep.Findings == nil {
			rep.Findings = []Finding{}
		}
		b, _ := json.Marshal(rep)
		fmt.Println(string(b))
		return 0
	}
	if len(rep.Findings) == 0 {
		i18n.Say(fmt.Sprintf("clean: %d entries, nothing to report", rep.Entries), fmt.Sprintf("干净：%d 条，没有发现", rep.Entries))
		return 0
	}
	fmt.Println(rep.Summary())
	backlogChecks := map[string]bool{"orphan": true, "monolingual": true, "assumed-kind": true}
	var suppressed []string
	for _, x := range rep.Findings {
		if !f.detail && backlogChecks[x.Check] {
			continue
		}
		fmt.Printf("  %-18s %-8s %-50s %s\n", x.Check, "["+x.Severity+"]", x.ID, x.Detail)
	}
	if !f.detail {
		for _, k := range []string{"orphan", "monolingual", "assumed-kind"} {
			if n := rep.Counts[k]; n > 0 {
				suppressed = append(suppressed, fmt.Sprintf("%d %s", n, k))
			}
		}
		if len(suppressed) > 0 {
			i18n.Say("  + backlog summarized: "+strings.Join(suppressed, ", ")+" — pass --detail to list all",
				"  + 已折叠长尾统计："+strings.Join(suppressed, "、")+" — 加 --detail 可展开全部")
		}
	}
	return 0
}

func knowledgeCompact(args []string) error {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		return err
	}
	if len(f.positional) != 0 {
		return fmt.Errorf("compact takes no positional arguments")
	}
	kept, removed, err := CompactCandidates()
	if err != nil {
		return err
	}
	i18n.Say(fmt.Sprintf("✓ spool compacted: %d pending kept, %d settled removed", kept, removed),
		fmt.Sprintf("✓ 候选池已压缩：保留 %d 条待处理，清理 %d 条已处理", kept, removed))
	return nil
}

// knowledgeStyle implements `gtmux knowledge style [--json]`: the writing rules, printed.
// It reads nothing — the table is in the binary — so it answers from any directory, which
// is the point: an agent about to write an entry should not have to be in the HQ home to
// find out how.
func knowledgeStyle(args []string) int {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		i18n.Sae("gtmux knowledge style: "+err.Error(), "gtmux knowledge style: "+err.Error())
		return 2
	}
	if f.jsonOut {
		b, _ := json.Marshal(RulesJSON())
		fmt.Println(string(b))
		return 0
	}
	fmt.Print(StyleText(i18n.Lang() == "zh"))
	return 0
}

// knowledgeNeighbours implements `gtmux knowledge neighbours <id> | --capture <key> |
// --text "…" [--json]`: the closest live entries to an entry, a pool candidate, or text.
// knowledgeSearch implements `gtmux knowledge search "<text>" [--topic t] [--kind k] [--json]`:
// ask the base a question in words. `neighbours <id>` answers a different question — what
// is near THIS entry — and both go through the same retrieval (retrieve.go).
func knowledgeSearch(args []string) int {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		i18n.Sae("gtmux knowledge search: "+err.Error(), "gtmux knowledge search: "+err.Error())
		return 2
	}
	text := strings.TrimSpace(strings.Join(f.positional, " "))
	if text == "" {
		text = f.text
	}
	if text == "" {
		i18n.Sae("usage: gtmux knowledge search \"<text>\" [--topic <t>] [--kind <k>] [--json]",
			"用法：gtmux knowledge search \"<要找什么>\" [--topic <主题>] [--kind <种类>] [--json]")
		return 2
	}
	live, err := liveKnowledge()
	if err != nil {
		i18n.Sae("gtmux knowledge search: "+err.Error(), "gtmux knowledge search: "+err.Error())
		return 1
	}
	q := Query{Text: text, Kind: f.kind}
	if f.topic != "" {
		q.Topics = []string{f.topic}
	}
	hits := search(live, q)
	if f.jsonOut {
		if hits == nil {
			hits = []Neighbour{}
		}
		b, _ := json.Marshal(hits)
		fmt.Println(string(b))
		return 0
	}
	if len(hits) == 0 {
		i18n.Say("nothing in the base matches that", "知识库里没有对得上的条目")
		return 0
	}
	for _, n := range hits {
		fmt.Printf("  %.2f  %-46s %s\n", n.Score, n.ID, n.Title)
	}
	return 0
}

func knowledgeNeighbours(args []string) int {
	f, err := parseKnowledgeFlags(args)
	if err != nil {
		i18n.Sae("gtmux knowledge neighbours: "+err.Error(), "gtmux knowledge neighbours: "+err.Error())
		return 2
	}
	live, err := liveKnowledge()
	if err != nil {
		i18n.Sae("gtmux knowledge neighbours: "+err.Error(), "gtmux knowledge neighbours: "+err.Error())
		return 1
	}
	var text, kind, exclude string
	switch {
	case len(f.positional) == 1:
		op, ok := findLive(live, f.positional[0])
		if !ok {
			i18n.Sae("gtmux knowledge neighbours: no live entry '"+f.positional[0]+"'", "gtmux knowledge neighbours: 找不到有效条目 '"+f.positional[0]+"'")
			return 1
		}
		text, kind, exclude = entryText(op), op.Kind, op.ID
	case len(f.captures) == 1:
		cands, _ := readCandidates()
		for _, c := range cands {
			if c.Key == f.captures[0] {
				text, kind = c.Lesson+" "+c.Context, kindForTopic(c.Topic)
			}
		}
		if text == "" {
			i18n.Sae("gtmux knowledge neighbours: no pending candidate '"+f.captures[0]+"'", "gtmux knowledge neighbours: 没有这条候选 '"+f.captures[0]+"'")
			return 1
		}
	case f.text != "":
		text = f.text
	default:
		i18n.Sae("usage: gtmux knowledge neighbours <id> | --capture <key> | --text \"…\" [--json]",
			"用法：gtmux knowledge neighbours <id> | --capture <键> | --text \"…\" [--json]")
		return 2
	}
	near := neighboursOf(live, text, kind, exclude, 0)
	if f.jsonOut {
		if near == nil {
			near = []Neighbour{}
		}
		b, _ := json.Marshal(near)
		fmt.Println(string(b))
		return 0
	}
	if len(near) == 0 {
		i18n.Say("no close entry", "没有相近的条目")
		return 0
	}
	for _, n := range near {
		fmt.Printf("  %.2f  %-50s %s\n", n.Score, n.ID, n.Title)
	}
	return 0
}
