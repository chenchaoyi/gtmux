package knowledge

// The knowledge base, as an API for callers that are not the CLI (hq-knowledge-on-phone).
//
// Two doors, one ledger. The CLI's verbs are gated on the HQ home by cwd, which keeps
// WORKERS out of the quality gate — the right rule for the machine's other sessions. The
// commander is a different caller: they outrank the supervisor, and `land` in particular
// is a fact only they hold, since only the person who carried a lesson into a runbook or a
// PR knows it landed. So serve gets its own door, authorized by owner scope rather than by
// cwd, and both doors run the SAME verbs below and journal the same audit record.
//
// The read side is split index/detail on a size judgment: this machine's base is 330
// entries, whose bodies together are megabytes and whose identities are tens of kilobytes.
// A phone polls the index and asks for a body when a finger lands on one.

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/events"
)

// KnowledgeEntryRow is one live entry WITHOUT its body — the index unit.
type KnowledgeEntryRow struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
	Topic    string `json:"topic"`
	Title    string `json:"title"`
	At       int64  `json:"at"`
	Seq      int64  `json:"seq,omitempty"`
	// Provenance of a consumed capture candidate, when this entry folded one in.
	Pane    string `json:"pane,omitempty"`
	Task    string `json:"task,omitempty"`
	Capture string `json:"capture,omitempty"`
	Legacy  bool   `json:"legacy,omitempty"`
	// Promotion lifecycle. Pending is PromotedAt > 0 with LandedAt == 0.
	PromotedAt    int64  `json:"promoted_at,omitempty"`
	PromoteWhy    string `json:"promote_why,omitempty"`
	PromoteTarget string `json:"promote_target,omitempty"`
	LandedAt      int64  `json:"landed_at,omitempty"`
	LandedRef     string `json:"landed_ref,omitempty"`
	// The three axes (hq-knowledge-engine); KindAssumed says the kind is the migration
	// table's guess and awaits confirmation.
	Kind         string   `json:"kind,omitempty"`
	KindAssumed  bool     `json:"kind_assumed,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	Provenance   string   `json:"provenance,omitempty"`
	Hits         int      `json:"hits,omitempty"`
	HitLast      int64    `json:"hit_last,omitempty"`
	Audience     string   `json:"audience,omitempty"`
	AudienceRepo string   `json:"audience_repo,omitempty"`
	Status       string   `json:"status,omitempty"`
	IssueURL     string   `json:"issue_url,omitempty"`
	// Language (kb-bilingual): the entry's own, whether it was inferred, and the other
	// language's title when HQ wrote one. Clients resolve with the three-step rule
	// (own language → alternate → source with a tag); the body's alternate rides the
	// detail read.
	Lang        string `json:"lang,omitempty"`
	LangAssumed bool   `json:"lang_assumed,omitempty"`
	AltLang     string `json:"alt_lang,omitempty"`
	AltTitle    string `json:"alt_title,omitempty"`
	// Sensitive (kb-sensitive-entries): the commander's own detail, kept on this machine.
	// Surfaces show a lock; nothing else changes for a reader on their own device.
	Sensitive bool `json:"sensitive,omitempty"`
	Encrypted bool `json:"encrypted,omitempty"`
	// Plaintext one-line preview and live graph count for scannable KMS lists.
	// Sensitive/encrypted entries always keep Snippet and AltSnippet empty.
	Snippet       string `json:"snippet,omitempty"`
	AltSnippet    string `json:"alt_snippet,omitempty"`
	BacklinkCount int    `json:"backlink_count,omitempty"`
	HasTool       bool   `json:"has_tool,omitempty"`
}

// KnowledgeBacklink describes one live knowledge link target or incoming referrer.
type KnowledgeBacklink struct {
	Ref      string `json:"ref,omitempty"`
	ID       string `json:"id"`
	Topic    string `json:"topic"`
	Title    string `json:"title"`
	AltLang  string `json:"alt_lang,omitempty"`
	AltTitle string `json:"alt_title,omitempty"`
}

// KnowledgeEntryFull is one entry WITH its body, for the detail read.
type KnowledgeEntryFull struct {
	KnowledgeEntryRow
	Body        string              `json:"body"`
	AltBody     string              `json:"alt_body,omitempty"`
	VaultLocked bool                `json:"vault_locked,omitempty"`
	Sources     []Candidate         `json:"sources,omitempty"`
	Memory      *MemoryRule         `json:"memory,omitempty"`
	Backlinks   []KnowledgeBacklink `json:"backlinks,omitempty"`
	Links       []KnowledgeBacklink `json:"links,omitempty"`
}

// KnowledgeBudgets reports always-loaded rule carrier footprints against CarrierBudgetBytes.
type KnowledgeBudgets struct {
	LocalMDBytes   int64              `json:"local_md_bytes"`
	MachineMDBytes int64              `json:"machine_md_bytes"`
	LimitBytes     int64              `json:"limit_bytes"`
	Rows           []CarrierBudgetRow `json:"rows"`
}

// KnowledgeEscalationRow summarizes one recurring lesson ready to consider promoting.
type KnowledgeEscalationRow struct {
	ID       string `json:"id"`
	Topic    string `json:"topic"`
	Title    string `json:"title"`
	AltLang  string `json:"alt_lang,omitempty"`
	AltTitle string `json:"alt_title,omitempty"`
	Hits     int    `json:"hits"`
	Audience string `json:"audience,omitempty"`
}

// KnowledgeLintHealth summarizes actionable lint counts and top escalation suggestions.
type KnowledgeLintHealth struct {
	Counts        map[string]int           `json:"counts"`
	EscalationDue []KnowledgeEscalationRow `json:"escalation_due,omitempty"`
}

// KnowledgeHealthPayload is the owner-only KMS health summary served by GET /api/hq/knowledge/health.
type KnowledgeHealthPayload struct {
	Carriers []CarrierStatus     `json:"carriers"`
	Budgets  KnowledgeBudgets    `json:"budgets"`
	Lint     KnowledgeLintHealth `json:"lint"`
	Vault    VaultStatusReport   `json:"vault"`
}

// KnowledgeTopicRow is one topic in the vocabulary, with what it holds.
type KnowledgeTopicRow struct {
	Name    string `json:"name"`
	Count   int    `json:"count"`
	Desc    string `json:"desc,omitempty"`
	Builtin bool   `json:"builtin"`
}

// KnowledgeQueue is a maintenance figure: how much is outstanding and how old the
// oldest of it is. Used for both the promotion queue and the candidate spool, because
// the question ("is this being kept up with?") is the same for both.
type KnowledgeQueue struct {
	Pending   int   `json:"pending"`
	OldestSec int64 `json:"oldest_sec,omitempty"`
}

// KnowledgeCandidateRow is one pending capture/mined note waiting for HQ to write up.
type KnowledgeCandidateRow struct {
	Key    string `json:"key"`
	Topic  string `json:"topic"`
	Lesson string `json:"lesson"`
	Source string `json:"source,omitempty"`
	Pane   string `json:"pane,omitempty"`
	At     int64  `json:"at"`
}

// KnowledgeIndexPayload is the whole index: entries newest first, the vocabulary, and
// the two maintenance figures.
type KnowledgeIndexPayload struct {
	Entries        []KnowledgeEntryRow     `json:"entries"`
	Topics         []KnowledgeTopicRow     `json:"topics"`
	Promotions     KnowledgeQueue          `json:"promotions"`
	Candidates     KnowledgeQueue          `json:"candidates"`
	CandidateItems []KnowledgeCandidateRow `json:"candidate_items,omitempty"`
}

var (
	snippetLinkRe = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	snippetWikiRe = regexp.MustCompile(`\[\[([^\]\n]+)\]\]`)
)

// extractSnippet returns a clean single-line prose preview (<=140 runes) for scannable
// lists. Callers MUST skip sensitive or encrypted entries so secret text never leaks.
func extractSnippet(body string) string {
	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") || strings.HasPrefix(line, "---") || strings.HasPrefix(line, "|") {
			continue
		}
		line = strings.TrimLeft(line, "-*•> \t")
		line = snippetLinkRe.ReplaceAllString(line, "$1")
		line = snippetWikiRe.ReplaceAllString(line, "$1")
		line = strings.ReplaceAll(line, "**", "")
		line = strings.ReplaceAll(line, "`", "")
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			continue
		}
		return clip(line, 140)
	}
	return ""
}

type knowledgeGraph struct {
	backlinks map[string][]KnowledgeBacklink
	outgoing  map[string][]KnowledgeBacklink
}

// computeKnowledgeGraph resolves [[wikilinks]] across non-sensitive live entries using the
// same exact-id, superseded-chain, and unique-bare-slug rules as Lint.
func computeKnowledgeGraph(ops []knowledgeOp, live []knowledgeOp, custom []knowledgeOp) knowledgeGraph {
	g := knowledgeGraph{
		backlinks: make(map[string][]KnowledgeBacklink),
		outgoing:  make(map[string][]KnowledgeBacklink),
	}
	if len(live) == 0 {
		return g
	}
	topics := map[string]bool{}
	for _, t := range BuiltinTopics {
		topics[t] = true
	}
	for _, c := range custom {
		topics[c.ID] = true
	}
	liveByID := make(map[string]knowledgeOp, len(live))
	for _, op := range live {
		liveByID[op.ID] = op
	}
	idx := newLinkIndex(live, topics, successorChain(ops))
	backSeen := map[string]map[string]bool{}
	for _, src := range live {
		if src.Sensitive || HasEncryptedContent(src) {
			continue
		}
		text := src.Body
		if src.Alt != nil && src.Alt.Body != "" {
			text += "\n" + src.Alt.Body
		}
		refs := links(text)
		if len(refs) == 0 {
			continue
		}
		outSeen := map[string]bool{}
		for _, ref := range refs {
			targetID, _, _, ok := idx.resolve(ref)
			if !ok || targetID == "" || targetID == src.ID {
				continue
			}
			dst, exists := liveByID[targetID]
			if !exists {
				continue
			}
			if !outSeen[ref+"->"+targetID] {
				outSeen[ref+"->"+targetID] = true
				bl := KnowledgeBacklink{Ref: ref, ID: dst.ID, Topic: dst.Topic, Title: dst.Title}
				if dst.Alt != nil {
					bl.AltLang, bl.AltTitle = dst.Alt.Lang, dst.Alt.Title
				}
				g.outgoing[src.ID] = append(g.outgoing[src.ID], bl)
			}
			if backSeen[targetID] == nil {
				backSeen[targetID] = map[string]bool{}
			}
			if !backSeen[targetID][src.ID] {
				backSeen[targetID][src.ID] = true
				bl := KnowledgeBacklink{ID: src.ID, Topic: src.Topic, Title: src.Title}
				if src.Alt != nil {
					bl.AltLang, bl.AltTitle = src.Alt.Lang, src.Alt.Title
				}
				g.backlinks[targetID] = append(g.backlinks[targetID], bl)
			}
		}
	}
	for id, list := range g.backlinks {
		sort.Slice(list, func(i, j int) bool {
			ai, aj := liveByID[list[i].ID].At, liveByID[list[j].ID].At
			if ai != aj {
				return ai > aj
			}
			return list[i].ID < list[j].ID
		})
		g.backlinks[id] = list
	}
	return g
}

// rowOf projects a folded live op onto the index row.
func rowOf(op knowledgeOp) KnowledgeEntryRow {
	row := KnowledgeEntryRow{
		ID: op.ID, Revision: entryRevision(op), Topic: op.Topic, Title: op.Title, At: op.At, Seq: op.Seq,
		Pane: op.Pane, Task: op.Task, Capture: op.Capture, Legacy: op.Legacy,
		PromotedAt: op.PromotedAt, PromoteWhy: op.PromoteWhy, PromoteTarget: op.PromoteTarget,
		LandedAt: op.LandedAt, LandedRef: op.LandedRef,
		Kind: op.Kind, KindAssumed: op.KindAssumed, Tags: op.Tags, Provenance: op.Provenance,
		Hits: op.Hits, HitLast: op.HitLast, Audience: op.Audience, AudienceRepo: op.AudienceRepo, Status: op.Status,
		IssueURL: op.IssueURL, Lang: op.Lang, LangAssumed: op.LangAssumed,
		Sensitive: op.Sensitive, Encrypted: HasEncryptedContent(op),
	}
	if !op.Sensitive && !row.Encrypted {
		row.Snippet = extractSnippet(op.Body)
		row.HasTool = len(entryToolPaths(op)) > 0
	}
	if op.Alt != nil {
		row.AltLang, row.AltTitle = op.Alt.Lang, op.Alt.Title
		if !op.Sensitive && !row.Encrypted {
			row.AltSnippet = extractSnippet(op.Alt.Body)
		}
	}
	return row
}

// KnowledgeCarry lets gtmux carry a pending promotion for the audiences it can reach
// (hq / machine / repo) and lands it with the path it wrote to. For `everyone` it
// refuses: the exit is an issue a person opens. The surfaces' "write it in" button.
func KnowledgeCarry(id string) (ref string, err error) {
	return carryKnowledge(id, false)
}

func carryKnowledge(id string, force bool) (ref string, err error) {
	live, err := liveKnowledge()
	if err != nil {
		return "", err
	}
	entry, ok := findLive(live, id)
	if !ok {
		return "", fmt.Errorf("no live entry %q", id)
	}
	if !promotionPending(entry) {
		return "", fmt.Errorf("%s is not pending, so there is nothing to carry", id)
	}
	op := knowledgeOp{Op: knowledgeOpLand, ID: id, Topic: entry.Topic,
		At: time.Now().Unix(), Seq: events.LatestSeq(), ExpectedRevision: entryRevision(entry)}
	err = commitKnowledge(op, nil, "land "+id, func(current knowledgeOp) (string, error) {
		ref, err = carryEntry(current, force)
		return ref, err
	})
	return ref, err
}

type fileStamp struct {
	path   string
	exists bool
	size   int64
	modNS  int64
}

func stampOf(path string) fileStamp {
	st, err := os.Stat(path)
	if err != nil {
		return fileStamp{path: path}
	}
	return fileStamp{path: path, exists: true, size: st.Size(), modNS: st.ModTime().UnixNano()}
}

type indexCacheEntry struct {
	ledger    fileStamp
	pending   fileStamp
	entries   []KnowledgeEntryRow
	topics    []KnowledgeTopicRow
	promN     int
	promOld   int64
	candN     int
	candOld   int64
	candItems []KnowledgeCandidateRow
}

var (
	indexCacheMu sync.Mutex
	indexCache   *indexCacheEntry
)

func invalidateIndexCache() {
	indexCacheMu.Lock()
	indexCache = nil
	indexCacheMu.Unlock()
	lintCacheMu.Lock()
	lintCache = nil
	lintCacheMu.Unlock()
}

func loadIndexCache() (*indexCacheEntry, bool) {
	ls := stampOf(knowledgeLedgerPath())
	ps := stampOf(pendingDistillPath())
	indexCacheMu.Lock()
	if indexCache != nil && indexCache.ledger == ls && indexCache.pending == ps {
		c := indexCache
		indexCacheMu.Unlock()
		return c, true
	}
	indexCacheMu.Unlock()

	ops, err := readKnowledgeOps()
	if err != nil {
		return nil, false
	}
	live, custom := foldKnowledge(ops), customTopics(ops)
	graph := computeKnowledgeGraph(ops, live, custom)
	counts := map[string]int{}
	entries := make([]KnowledgeEntryRow, 0, len(live))
	for _, op := range live {
		row := rowOf(op)
		row.BacklinkCount = len(graph.backlinks[op.ID])
		entries = append(entries, row)
		counts[op.Topic]++
	}
	// Newest first: the review question on a phone is "what did it just learn", and the
	// ledger's own order is the order it was written.
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}
	descs := map[string]string{}
	for _, t := range custom {
		descs[t.ID] = t.Title
	}
	topics := make([]KnowledgeTopicRow, 0, len(BuiltinTopics)+len(custom))
	for _, name := range BuiltinTopics {
		topics = append(topics, KnowledgeTopicRow{Name: name, Count: counts[name], Builtin: true})
	}
	for _, t := range custom {
		topics = append(topics, KnowledgeTopicRow{Name: t.ID, Count: counts[t.ID], Desc: descs[t.ID]})
	}
	pending, oldestAt := pendingPromotions(live)
	candN := 0
	var candOld int64
	var candItems []KnowledgeCandidateRow
	if cands, err := readCandidates(); err == nil && len(cands) > 0 {
		candN = len(cands)
		candOld = cands[0].At
		for _, c := range cands[1:] {
			if c.At < candOld {
				candOld = c.At
			}
		}
		// Keep up to 20 newest pending candidates for remote inspection.
		const maxCandidateItems = 20
		for i := len(cands) - 1; i >= 0 && len(candItems) < maxCandidateItems; i-- {
			cd := cands[i]
			candItems = append(candItems, KnowledgeCandidateRow{
				Key: cd.Key, Topic: cd.Topic, Lesson: cd.Lesson,
				Source: cd.Source, Pane: cd.Pane, At: cd.At,
			})
		}
	}
	c := &indexCacheEntry{
		ledger:    ls,
		pending:   ps,
		entries:   entries,
		topics:    topics,
		promN:     len(pending),
		promOld:   oldestAt,
		candN:     candN,
		candOld:   candOld,
		candItems: candItems,
	}
	// Only populate the cache if neither backing file changed while we read it.
	if stampOf(knowledgeLedgerPath()) == ls && stampOf(pendingDistillPath()) == ps {
		indexCacheMu.Lock()
		indexCache = c
		indexCacheMu.Unlock()
	}
	return c, true
}

// KnowledgeIndex reports the base without bodies.
//
// An unreadable or absent ledger is an EMPTY base, not an error: a Mac with no HQ home is
// an ordinary machine, and a client that has to tell "no knowledge" apart from "the read
// failed" would render the same thing for both anyway.
func KnowledgeIndex(now int64) KnowledgeIndexPayload {
	out := KnowledgeIndexPayload{Entries: []KnowledgeEntryRow{}, Topics: []KnowledgeTopicRow{}}
	c, ok := loadIndexCache()
	if !ok {
		return out
	}
	out.Entries = append(out.Entries, c.entries...)
	out.Topics = append(out.Topics, c.topics...)
	out.Promotions = KnowledgeQueue{Pending: c.promN}
	if c.promN > 0 && c.promOld > 0 {
		out.Promotions.OldestSec = now - c.promOld
	}
	out.Candidates = KnowledgeQueue{Pending: c.candN}
	if c.candN > 0 && c.candOld > 0 {
		out.Candidates.OldestSec = now - c.candOld
	}
	if len(c.candItems) > 0 {
		out.CandidateItems = append([]KnowledgeCandidateRow(nil), c.candItems...)
	}
	return out
}

// KnowledgeBodyMatchIDs returns live entry IDs whose plaintext body (or alt body)
// contains every whitespace-separated case-insensitive term in q. Encrypted entries
// are skipped without invoking vault decryption.
func KnowledgeBodyMatchIDs(q string) (map[string]bool, error) {
	terms := strings.Fields(strings.ToLower(strings.TrimSpace(q)))
	if len(terms) == 0 {
		return nil, nil
	}
	live, err := liveKnowledge()
	if err != nil {
		return nil, err
	}
	matches := map[string]bool{}
	for _, op := range live {
		if op.Sensitive || HasEncryptedContent(op) {
			continue
		}
		hay := strings.ToLower(op.Body)
		if op.Alt != nil && op.Alt.Body != "" {
			hay += "\n" + strings.ToLower(op.Alt.Body)
		}
		if hay == "" {
			continue
		}
		ok := true
		for _, term := range terms {
			if !strings.Contains(hay, term) {
				ok = false
				break
			}
		}
		if ok {
			matches[op.ID] = true
		}
	}
	return matches, nil
}

// KnowledgeIndexJSON is KnowledgeIndex marshaled, for the serve dep.
func KnowledgeIndexJSON(now int64) ([]byte, error) { return json.Marshal(KnowledgeIndex(now)) }

// KnowledgeEntry returns one live entry with its body, decrypting sensitive entries on demand.
func KnowledgeEntry(id string) (KnowledgeEntryFull, bool) {
	return KnowledgeEntryWithReveal(id, true)
}

// KnowledgeEntryWithReveal returns one live entry with its body, backlinks, outgoing links,
// and structured memory metadata. When reveal is false and the entry is sensitive or encrypted,
// Body and AltBody are returned empty without touching the vault private key.
func KnowledgeEntryWithReveal(id string, reveal bool) (KnowledgeEntryFull, bool) {
	ops, err := readKnowledgeOps()
	if err != nil {
		return KnowledgeEntryFull{}, false
	}
	live, custom := foldKnowledge(ops), customTopics(ops)
	op, ok := findLive(live, id)
	if !ok {
		return KnowledgeEntryFull{}, false
	}
	graph := computeKnowledgeGraph(ops, live, custom)
	row := rowOf(op)
	row.BacklinkCount = len(graph.backlinks[op.ID])
	body := op.Body
	altBody := ""
	vaultLocked := false
	if op.Alt != nil {
		altBody = op.Alt.Body
	}
	sources := op.Sources
	memory := op.Memory
	if !reveal && (op.Sensitive || HasEncryptedContent(op)) {
		body = ""
		altBody = ""
		sources = nil
		memory = nil
	} else if HasEncryptedContent(op) {
		if revealed, decErr := revealEntry(op); decErr == nil {
			body = revealed.Body
			if revealed.Alt != nil {
				altBody = revealed.Alt.Body
			}
		} else {
			// Signal vault_locked so clients disable editing and never treat the
			// placeholder notice as editable prose.
			body = vaultUnavailablePlaceholder(op.ID, op.Lang)
			if op.Alt != nil && op.Alt.BodyEnc != "" {
				altBody = vaultUnavailablePlaceholder(op.ID, op.Alt.Lang)
			}
			vaultLocked = true
		}
	}
	return KnowledgeEntryFull{
		KnowledgeEntryRow: row,
		Body:              body,
		AltBody:           altBody,
		VaultLocked:       vaultLocked,
		Sources:           sources,
		Memory:            memory,
		Backlinks:         graph.backlinks[op.ID],
		Links:             graph.outgoing[op.ID],
	}, true
}

// KnowledgeEntryJSON is KnowledgeEntry marshaled, for the serve dep.
func KnowledgeEntryJSON(id string) ([]byte, bool, error) {
	return KnowledgeEntryWithRevealJSON(id, true)
}

// KnowledgeEntryWithRevealJSON marshals KnowledgeEntryWithReveal for the serve dep.
func KnowledgeEntryWithRevealJSON(id string, reveal bool) ([]byte, bool, error) {
	e, ok := KnowledgeEntryWithReveal(id, reveal)
	if !ok {
		return nil, false, nil
	}
	b, err := json.Marshal(e)
	return b, true, err
}

// KnowledgeHealth aggregates read-only KMS governance health (carriers, rule budgets,
// lint counts + escalation suggestions, and vault custody status).
func KnowledgeHealth(now int64) KnowledgeHealthPayload {
	out := KnowledgeHealthPayload{
		Carriers: []CarrierStatus{},
		Budgets:  KnowledgeBudgets{LimitBytes: CarrierBudgetBytes},
		Lint:     KnowledgeLintHealth{Counts: map[string]int{}},
		Vault:    VaultStatus(),
	}
	if carriers, err := CarrierStatuses(); err == nil && carriers != nil {
		out.Carriers = carriers
	}
	rows := CarrierBudgetStatus()
	out.Budgets.Rows = rows
	for _, r := range rows {
		switch r.Name {
		case "LOCAL.md":
			out.Budgets.LocalMDBytes = r.Bytes
		case "machine.md":
			out.Budgets.MachineMDBytes = r.Bytes
		}
	}
	if rep, err := Lint(now); err == nil {
		if rep.Counts != nil {
			out.Lint.Counts = rep.Counts
		}
		if live, lerr := liveKnowledge(); lerr == nil {
			liveByID := make(map[string]knowledgeOp, len(live))
			for _, op := range live {
				liveByID[op.ID] = op
			}
			var esc []KnowledgeEscalationRow
			seen := map[string]bool{}
			for _, f := range rep.Findings {
				if f.Check != "escalation-due" || seen[f.ID] {
					continue
				}
				seen[f.ID] = true
				op, ok := liveByID[f.ID]
				if !ok {
					continue
				}
				row := KnowledgeEscalationRow{
					ID: op.ID, Topic: op.Topic, Title: op.Title, Hits: op.Hits, Audience: op.Audience,
				}
				if op.Alt != nil {
					row.AltLang, row.AltTitle = op.Alt.Lang, op.Alt.Title
				}
				esc = append(esc, row)
			}
			sort.Slice(esc, func(i, j int) bool {
				if esc[i].Hits != esc[j].Hits {
					return esc[i].Hits > esc[j].Hits
				}
				return esc[i].ID < esc[j].ID
			})
			if len(esc) > 20 {
				esc = esc[:20]
			}
			out.Lint.EscalationDue = esc
		}
	}
	return out
}

// KnowledgeHealthJSON marshals KnowledgeHealth for the serve dep.
func KnowledgeHealthJSON(now int64) ([]byte, error) {
	return json.Marshal(KnowledgeHealth(now))
}

// KnowledgeLand closes a pending promotion: the lesson reached somewhere durable, and
// `ref` names where. The brief is removed and the ledger keeps the whole lifecycle.
//
// This is the verb that most needed a second door. HQ can decide a lesson is
// charter-level, but it cannot know it was carried — only the person who carried it can,
// and they are not always at the Mac.
func KnowledgeLand(id, ref, revision string) error {
	// A blank ref or reason is no ref or reason: the ledger keeps it as the record of why,
	// and withdraw already refused whitespace while these took it (2026-10-06).
	if id == "" || strings.TrimSpace(ref) == "" {
		return fmt.Errorf("land needs <id> and a ref (where it landed: a PR, a spec, a runbook)")
	}
	live, err := liveKnowledge()
	if err != nil {
		return err
	}
	entry, ok := findLive(live, id)
	if !ok {
		return fmt.Errorf("no live entry %q (gtmux knowledge list)", id)
	}
	if !promotionPending(entry) {
		return fmt.Errorf("%s has no pending promotion to land (gtmux knowledge promotions)", id)
	}
	op := knowledgeOp{
		Op: knowledgeOpLand, ID: id, Topic: entry.Topic,
		At: time.Now().Unix(), Seq: events.LatestSeq(), Ref: ref, ExpectedRevision: revision,
	}
	return commitKnowledgeOp(op, "land "+id+" → "+ref)
}

// KnowledgeRetire removes a live entry, with a reason that survives in the ledger.
//
// The reason is required for the same purpose everywhere else in this subsystem: an entry
// that was wrong enough to remove is worth knowing about later, and "why did this go away"
// is unanswerable from an absence.
func KnowledgeRetire(id, why string) error {
	if id == "" || strings.TrimSpace(why) == "" {
		return fmt.Errorf("retire needs <id> and a reason (it survives; make it worth reading)")
	}
	live, err := liveKnowledge()
	if err != nil {
		return err
	}
	entry, ok := findLive(live, id)
	if !ok {
		return fmt.Errorf("no live entry %q (gtmux knowledge list)", id)
	}
	op := knowledgeOp{
		Op: knowledgeOpRetire, ID: id, Topic: entry.Topic,
		At: time.Now().Unix(), Seq: events.LatestSeq(), Why: why,
	}
	return commitKnowledgeOp(op, "retire "+id+": "+why)
}

// KnowledgeWithdraw returns a promoted entry to live, for a surface acting as the
// commander: the entry was right, the promotion was not. Journaled like every mutation.
func KnowledgeWithdraw(id, why string) error {
	if strings.TrimSpace(why) == "" {
		return fmt.Errorf("withdraw needs a reason")
	}
	live, err := liveKnowledge()
	if err != nil {
		return err
	}
	entry, ok := findLive(live, id)
	if !ok {
		return fmt.Errorf("no live entry %q", id)
	}
	if !promotionPending(entry) {
		return fmt.Errorf("%s is not pending", id)
	}
	if err := validateKnowledgeContent("", "", why); err != nil {
		return err
	}
	op := knowledgeOp{Op: knowledgeOpWithdraw, ID: id, At: time.Now().Unix(), Seq: events.LatestSeq(), Why: why}
	return commitKnowledgeOp(op, "withdraw "+id+": "+why)
}

// KnowledgeCapture validates a topic and one-line lesson and appends it to the
// pending-distill spool for HQ review.
func KnowledgeCapture(topic, lesson string) (Candidate, error) {
	topic = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(topic), "@"))
	lesson = strings.TrimSpace(lesson)
	if topic == "" || lesson == "" {
		return Candidate{}, fmt.Errorf("capture needs a topic and a lesson")
	}
	if len(lesson) > 4096 {
		return Candidate{}, fmt.Errorf("lesson is too long (max 4096 bytes)")
	}
	_, custom, err := readKnowledgeState()
	if err != nil {
		return Candidate{}, err
	}
	if !validKnowledgeTopic(topic, custom) {
		return Candidate{}, fmt.Errorf("unknown topic %q", topic)
	}
	c := Candidate{
		At:     time.Now().Unix(),
		Topic:  topic,
		Key:    topic + "/" + Slug(lesson),
		Lesson: lesson,
		Source: "user",
		Seq:    events.LatestSeq(),
	}
	if err := AppendCandidate(c); err != nil {
		return Candidate{}, err
	}
	diag.Did("act.capture", c.Topic, diag.OK, "queued a lesson from remote knowledge surface", "bytes", len(lesson))
	return c, nil
}

// RecordPreference persists a confirmed commander preference entry (KindPreference)
// in the knowledge ledger so HQ consults it automatically on communicate/prioritize/
// propose/escalate actions. When an entry with the derived ID already exists, it
// supersedes it cleanly.
func RecordPreference(slugHint, title, body string, tags []string, now int64) (string, error) {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if title == "" || body == "" {
		return "", fmt.Errorf("preference requires title and body")
	}
	if err := validateKnowledgeContent(title, body, ""); err != nil {
		return "", err
	}
	if now <= 0 {
		now = time.Now().Unix()
	}
	slug := Slug(slugHint)
	if slug == "" || slug == "entry" {
		slug = Slug(title)
	}
	id := "best-practices/pref-" + slug
	live, err := liveKnowledge()
	if err != nil {
		return "", err
	}
	var cleanTags []string
	seenTag := map[string]bool{}
	for _, t := range tags {
		s := strings.ToLower(strings.TrimSpace(t))
		if s != "" && !seenTag[s] {
			seenTag[s] = true
			cleanTags = append(cleanTags, s)
		}
	}
	op := knowledgeOp{
		V:          knowledgeSchemaV,
		Op:         knowledgeOpAdd,
		ID:         id,
		Topic:      "best-practices",
		Title:      title,
		Body:       body,
		At:         now,
		Seq:        events.LatestSeq(),
		Kind:       KindPreference,
		Tags:       cleanTags,
		Provenance: ProvSelf,
		Audience:   AudienceHQ,
		Hits:       1,
	}
	if _, exists := findLive(live, id); exists {
		op.Op = knowledgeOpSupersede
		op.Supersedes = id
		op.Why = "updated commander preference"
	}
	if err := commitKnowledgeSilent(op, "record preference "+id); err != nil {
		return "", err
	}
	return id, nil
}

// KnowledgePromote promotes a live entry for the requested audience (hq, machine,
// repo, everyone) and optionally carries it immediately into the target carrier file
// when carryNow is true (non-everyone audiences). Sensitive entries stay confined to hq.
func KnowledgePromote(id, audience, repo, why string, carryNow bool) (ref string, err error) {
	id = strings.TrimSpace(id)
	audience = strings.TrimSpace(audience)
	repo = strings.TrimSpace(repo)
	why = strings.TrimSpace(why)
	if id == "" || why == "" {
		return "", fmt.Errorf("promote needs id and why")
	}
	rawAudience := audience
	if audience == AudienceRepo && repo != "" {
		rawAudience = AudienceRepo + ":" + repo
	}
	aud, audRepo, err := parseAudience(rawAudience)
	if err != nil {
		return "", err
	}
	if err := validateKnowledgeContent("", "", why); err != nil {
		return "", err
	}
	live, err := liveKnowledge()
	if err != nil {
		return "", err
	}
	entry, ok := findLive(live, id)
	if !ok {
		return "", fmt.Errorf("no live entry %q", id)
	}
	if promotionPending(entry) {
		return "", fmt.Errorf("%s is already promoted and pending", id)
	}
	if entry.Status == StatusHypothesis {
		return "", fmt.Errorf("%s is still a hypothesis; confirm it before promoting to a standing rule", id)
	}
	if entry.Sensitive && aud != AudienceHQ {
		return "", fmt.Errorf("%s is sensitive and may only be promoted to hq", id)
	}
	if aud == AudienceRepo {
		if st, serr := os.Stat(audRepo); serr != nil || !st.IsDir() {
			return "", fmt.Errorf("repository directory does not exist: %s", audRepo)
		}
	}
	if carryNow && aud != AudienceEveryone && HasEncryptedContent(entry) {
		return "", fmt.Errorf("%s is encrypted in the vault and cannot be materialized as plaintext into LOCAL.md", id)
	}
	op := knowledgeOp{
		Op: knowledgeOpPromote, ID: id, Topic: entry.Topic,
		At: time.Now().Unix(), Seq: events.LatestSeq(),
		Why: why, Audience: aud, AudienceRepo: audRepo,
	}
	note := "promote " + id + " --for " + aud
	if audRepo != "" {
		note += ":" + audRepo
	}
	if err := commitKnowledgeOp(op, note); err != nil {
		return "", err
	}
	if carryNow && aud != AudienceEveryone {
		return carryKnowledge(id, false)
	}
	return "", nil
}

// KnowledgeDismiss settles a pending captured candidate with an audit reason.
func KnowledgeDismiss(key, why string) error {
	key = strings.TrimSpace(key)
	why = strings.TrimSpace(why)
	if key == "" || why == "" {
		return fmt.Errorf("dismiss needs candidate key and why")
	}
	if err := validateKnowledgeContent("", "", why); err != nil {
		return err
	}
	op := knowledgeOp{Op: knowledgeOpDismiss, At: time.Now().Unix(), Seq: events.LatestSeq(), Why: why}
	return commitKnowledgeWithSources(op, []string{key}, "dismiss "+key)
}

// KnowledgeConfirm promotes a hypothesis entry into a confirmed live entry.
func KnowledgeConfirm(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("confirm needs id")
	}
	live, err := liveKnowledge()
	if err != nil {
		return err
	}
	e, ok := findLive(live, id)
	if !ok {
		return fmt.Errorf("no live entry %q", id)
	}
	if e.Status != StatusHypothesis {
		return fmt.Errorf("%s is not a hypothesis", id)
	}
	op := knowledgeOp{Op: knowledgeOpConfirm, ID: id, At: time.Now().Unix(), Seq: events.LatestSeq()}
	return commitKnowledgeOp(op, "confirm "+id)
}

// KnowledgeSync synchronizes all local machine agent instruction carriers.
func KnowledgeSync() (SyncReport, error) {
	return SyncMachine(false)
}

// KnowledgeReviseRequest carries an in-place optimistic CAS edit submitted by an owner surface.
type KnowledgeReviseRequest struct {
	ID           string   `json:"id"`
	BaseRevision string   `json:"base_revision"`
	Title        string   `json:"title"`
	Body         string   `json:"body"`
	AltLang      string   `json:"alt_lang,omitempty"`
	AltTitle     string   `json:"alt_title,omitempty"`
	AltBody      string   `json:"alt_body,omitempty"`
	Why          string   `json:"why,omitempty"`
	Evidence     []string `json:"evidence,omitempty"`
}

// KnowledgeRevise applies an optimistic CAS revision to one live entry through ApplyReview.
func KnowledgeRevise(req KnowledgeReviseRequest) (ReviewResult, error) {
	id := strings.TrimSpace(req.ID)
	baseRev := strings.TrimSpace(req.BaseRevision)
	title := strings.TrimSpace(req.Title)
	if id == "" || baseRev == "" {
		return ReviewResult{}, fmt.Errorf("revise needs id and base_revision")
	}
	if title == "" {
		return ReviewResult{}, fmt.Errorf("revise needs a non-empty title")
	}
	why := strings.TrimSpace(req.Why)
	if why == "" {
		why = "user edit"
	}
	evidence := req.Evidence
	if len(evidence) == 0 {
		evidence = []string{"user-edit"}
	}
	var alt *altHalf
	if strings.TrimSpace(req.AltLang) != "" || strings.TrimSpace(req.AltTitle) != "" || strings.TrimSpace(req.AltBody) != "" {
		alt = &altHalf{
			Lang:  strings.TrimSpace(req.AltLang),
			Title: strings.TrimSpace(req.AltTitle),
			Body:  req.AltBody,
		}
	}
	p := ReviewProposal{
		Version: 1,
		Origin:  "external-editor",
		Changes: []ReviewChange{{
			ID:           id,
			BaseRevision: baseRev,
			Operation:    "revise",
			Title:        title,
			Body:         req.Body,
			Alt:          alt,
			Why:          why,
			Evidence:     evidence,
		}},
	}
	p.ID = proposalDigest(p)
	return ApplyReview(p, false)
}

// KnowledgeRevisionRow describes one historical add/supersede record along an entry's lineage.
type KnowledgeRevisionRow struct {
	Revision  string `json:"revision"`
	ID        string `json:"id"`
	At        int64  `json:"at"`
	Op        string `json:"op"`
	Title     string `json:"title"`
	Body      string `json:"body,omitempty"`
	Why       string `json:"why,omitempty"`
	Origin    string `json:"origin,omitempty"`
	Sensitive bool   `json:"sensitive,omitempty"`
	Encrypted bool   `json:"encrypted,omitempty"`
	Current   bool   `json:"current,omitempty"`
}

// KnowledgeHistoryPayload is the read-only revision lineage returned by GET /api/hq/knowledge/history.
type KnowledgeHistoryPayload struct {
	ID        string                 `json:"id"`
	Revisions []KnowledgeRevisionRow `json:"revisions"`
}

// KnowledgeHistory returns newest-first read-only revision rows for an entry's add/supersede chain.
// Encrypted or sensitive historical bodies stay empty unless reveal is true.
func KnowledgeHistory(id string, reveal bool) (KnowledgeHistoryPayload, error) {
	id = strings.TrimSpace(id)
	out := KnowledgeHistoryPayload{ID: id, Revisions: []KnowledgeRevisionRow{}}
	if id == "" {
		return out, fmt.Errorf("history needs id")
	}
	ops, err := readKnowledgeOps()
	if err != nil {
		return out, err
	}
	// Collect all IDs in this entry's predecessor lineage so renames stay connected.
	lineageIDs := map[string]bool{id: true}
	changed := true
	for changed {
		changed = false
		for _, op := range ops {
			if op.Op == knowledgeOpSupersede && lineageIDs[op.ID] && op.Supersedes != "" && !lineageIDs[op.Supersedes] {
				lineageIDs[op.Supersedes] = true
				changed = true
			}
		}
	}
	// Check whether any op along this lineage (including post-hoc `sensitive` marks)
	// or any live successor ever marked the entry sensitive so retired secrets stay masked.
	lineageSensitive := false
	for _, op := range ops {
		if lineageIDs[op.ID] && (op.Sensitive || HasEncryptedContent(op) || (op.Op == knowledgeOpSensitive && op.Sensitive)) {
			lineageSensitive = true
		}
	}
	live := foldKnowledge(ops)
	liveCur, isLive := findLive(live, id)
	if isLive && (liveCur.Sensitive || HasEncryptedContent(liveCur)) {
		lineageSensitive = true
	}
	// Replay ops incrementally in a single linear pass so each revision row carries its
	// folded entryRevision (matching entry.revision for the current live row) without
	// O(N^2) prefix re-folding.
	type histSnap struct {
		raw    knowledgeOp
		folded knowledgeOp
	}
	folder := newKnowledgeFolder()
	var snaps []histSnap
	for _, op := range ops {
		folder.apply(op)
		if (op.Op == knowledgeOpAdd || op.Op == knowledgeOpSupersede) && lineageIDs[op.ID] {
			fop, ok := folder.snapshotEntry(op.ID)
			if !ok {
				fop = op
			}
			snaps = append(snaps, histSnap{raw: op, folded: fop})
		}
	}
	if len(snaps) == 0 {
		return out, nil
	}
	const maxRevisions = 30
	rows := make([]KnowledgeRevisionRow, 0, min(len(snaps), maxRevisions))
	for i := len(snaps) - 1; i >= 0 && len(rows) < maxRevisions; i-- {
		op := snaps[i].raw
		foldedOp := snaps[i].folded
		isCurrent := isLive && i == len(snaps)-1
		if isCurrent {
			foldedOp = liveCur
		}
		enc := HasEncryptedContent(op) || HasEncryptedContent(foldedOp)
		sens := op.Sensitive || enc || lineageSensitive
		body := op.Body
		if sens {
			if reveal {
				if HasEncryptedContent(op) {
					if dec, derr := revealEntry(op); derr == nil {
						body = dec.Body
					} else {
						body = ""
					}
				}
			} else {
				body = ""
			}
		}
		rows = append(rows, KnowledgeRevisionRow{
			Revision:  entryRevision(foldedOp),
			ID:        op.ID,
			At:        op.At,
			Op:        op.Op,
			Title:     op.Title,
			Body:      body,
			Why:       op.Why,
			Origin:    op.ReviewOrigin,
			Sensitive: sens,
			Encrypted: enc,
			Current:   isCurrent,
		})
	}
	out.Revisions = rows
	return out, nil
}

// entryRead preserves the CLI's existing fields and adds the CAS token. Keeping
// this projection separate avoids making a revision hash include itself.
type entryRead struct {
	knowledgeOp
	Revision string `json:"revision"`
}

func readEntry(op knowledgeOp) entryRead { return entryRead{op, entryRevision(op)} }
func readEntrySummary(op knowledgeOp) entryRead {
	rev := entryRevision(op)
	op.Body = ""
	op.BodyEnc = ""
	op.Sources = nil
	if op.Alt != nil {
		alt := *op.Alt
		alt.Body = ""
		alt.BodyEnc = ""
		op.Alt = &alt
	}
	return entryRead{op, rev}
}
func readEntries(ops []knowledgeOp) []entryRead {
	var out []entryRead
	if ops != nil {
		out = make([]entryRead, 0, len(ops))
	}
	for _, op := range ops {
		out = append(out, readEntry(op))
	}
	return out
}
func readEntrySummaries(ops []knowledgeOp) []entryRead {
	out := make([]entryRead, 0, len(ops))
	for _, op := range ops {
		out = append(out, readEntrySummary(op))
	}
	return out
}
