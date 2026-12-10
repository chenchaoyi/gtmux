// The knowledge LEDGER (hq-knowledge-ledger): the knowledge base's authority is an
// append-only operation log, and the topic markdown files are deterministic renders
// of its live entries. This is what gives a lesson PROVENANCE — the capture
// candidate's pane/seq/task stop evaporating at merge time — and gives the
// charter's "update-over-append / prune" discipline a mechanical form (supersede /
// retire operations whose history survives).
//
// This file is the substrate: the op record, append/read, validation, and the
// live-set fold. The renders live in knowledgerender.go, the verbs in
// knowledgecmd.go.
package knowledge

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/state"
)

// knowledgeSchemaV is the ledger's record schema version, stamped on every op.
const knowledgeSchemaV = 3 // 3: source snapshots and candidate settlements

// Ledger op names.
const (
	knowledgeOpAdd       = "add"
	knowledgeOpSupersede = "supersede"
	knowledgeOpRetire    = "retire"
	// knowledgeOpPromote marks a live entry CHARTER-LEVEL and opens the export
	// lifecycle; knowledgeOpLand closes it with the repo reference. The pair is
	// the mechanical form of "FLAG it for a seed/spec update" (hq-promotion-exit).
	knowledgeOpPromote = "promote"
	knowledgeOpLand    = "land"
	// knowledgeOpTopic DECLARES a custom topic (hq-open-topics): id = the topic
	// name, title = its one-line description. Add-only; the vocabulary becomes
	// built-ins plus every declared topic, judged by ONE validation from every
	// entrance (capture included), so the two can never drift again.
	knowledgeOpTopic = "topic"
	// knowledgeOpKind sets a live entry's kind (confirming a migrated guess or correcting
	// it); knowledgeOpHit records the lesson being hit again (Hits = the increment);
	// knowledgeOpConfirm turns a hypothesis into a live entry.
	// knowledgeOpWithdraw closes a promotion WITHOUT landing it: the entry was right, the
	// promotion was not (neither retire nor a fake land says that).
	knowledgeOpWithdraw = "withdraw"
	knowledgeOpKind     = "kind"
	knowledgeOpHit      = "hit"
	knowledgeOpConfirm  = "confirm"
	// knowledgeOpAlt sets or replaces a live entry's other-language half (kb-bilingual).
	knowledgeOpAlt = "alt"
	// knowledgeOpSensitive marks or unmarks a live entry as sensitive (kb-sensitive-entries):
	// the commander's own detail, kept on this machine only, recorded after they confirmed.
	knowledgeOpSensitive = "sensitive"
	knowledgeOpDismiss   = "dismiss" // settlement only, never a live entry
)

// Content bounds. They refuse LOUDLY at write time — knowledge is curated
// content, and a silent truncation would corrupt exactly the thing the ledger
// exists to keep trustworthy.
const (
	knowledgeTitleMax  = 200
	knowledgeBodyMax   = 8 << 10
	knowledgeWhyMax    = 300
	knowledgeTargetMax = 200
	knowledgeRefMax    = 200
	// knowledgeTopicNameMax bounds a declared topic's name (a slug, not prose).
	knowledgeTopicNameMax = 40
)

// knowledgeOp is one ledger line. Adds and supersedes carry content; retires
// carry a reason. Provenance fields are optional individually, but the write
// path always stamps Seq (the event high-water mark) so every entry can at least
// be placed on the stream.
type knowledgeOp struct {
	V       int    `json:"v"`
	Op      string `json:"op"`
	ID      string `json:"id"`
	OpID    string `json:"op_id,omitempty"` // joins this mutation to event and diagnostic receipts
	Topic   string `json:"topic"`
	Title   string `json:"title,omitempty"`
	Body    string `json:"body,omitempty"`
	BodyEnc string `json:"body_enc,omitempty"`
	At      int64  `json:"at"`
	// Provenance: where this lesson came from.
	Seq             int64       `json:"seq"`                        // event high-water mark at write
	SeqRange        string      `json:"seq_range,omitempty"`        // the distill delta, "a..b"
	Seqs            []int64     `json:"seqs,omitempty"`             // consumed candidates' seqs
	Pane            string      `json:"pane,omitempty"`             // consumed candidate's pane
	Task            string      `json:"task,omitempty"`             // consumed candidate's task
	Capture         string      `json:"capture,omitempty"`          // consumed candidate key
	Legacy          bool        `json:"legacy,omitempty"`           // migrated from a legacy file
	Sources         []Candidate `json:"sources,omitempty"`          // evidence stays out of carriers
	Migration       string      `json:"migration,omitempty"`        // source archive digest for imported history
	CandidateResult string      `json:"candidate_result,omitempty"` // accepted | dismissed
	// Supersedes names the predecessor for op=supersede; Why the reason for
	// op=retire (and optionally colors a supersede) and the promotion case for
	// op=promote. Target suggests the repo landing spot (op=promote); Ref names
	// where it landed (op=land).
	Supersedes string `json:"supersedes,omitempty"`
	Why        string `json:"why,omitempty"`
	Target     string `json:"target,omitempty"`
	Ref        string `json:"ref,omitempty"`
	// New landing receipts bind the read revision; historical receipts remain readable.
	ExpectedRevision string `json:"expected_revision,omitempty"`
	// Folded promotion state — set by foldKnowledge on the LIVE entry, never
	// written to disk by an append (ops carry why/target/ref natively). Pending
	// means PromotedAt > 0 with LandedAt == 0; a later promote re-opens a landed
	// entry by clearing the landed pair.
	PromotedAt    int64  `json:"promotedAt,omitempty"`
	PromoteWhy    string `json:"promoteWhy,omitempty"`
	PromoteTarget string `json:"promoteTarget,omitempty"`
	LandedAt      int64  `json:"landedAt,omitempty"`
	LandedRef     string `json:"landedRef,omitempty"`
	// The three axes (hq-knowledge-engine). Kind is what the entry is; Provenance where it
	// came from, with Hits the number of times it was observed (an add counts the
	// candidates it consumed; a `hit` op adds); Audience who must know it, set by promote;
	// Status is "" (live) or hypothesis. Tags are the free vocabulary beside Topic.
	Kind         string   `json:"kind,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	Provenance   string   `json:"provenance,omitempty"`
	Hits         int      `json:"hits,omitempty"`
	HitLast      int64    `json:"hitLast,omitempty"`
	Audience     string   `json:"audience,omitempty"`
	AudienceRepo string   `json:"audienceRepo,omitempty"`
	Status       string   `json:"status,omitempty"`
	// Usually computed at fold. Reviewed revisions also persist distribution
	// intent, so older schema-3 readers reopen it without claiming the old landing.
	// KindAssumed says the record predates the kind axis and its kind is the migration
	// table's guess; IssueURL is the everyone audience's exit, for a pending promotion.
	// Both ride `list --json`, which is what the menu-bar window reads.
	KindAssumed bool   `json:"kindAssumed,omitempty"`
	IssueURL    string `json:"issueUrl,omitempty"`
	// Language (kb-bilingual): Lang is what the entry was written in; Alt the other
	// language's half, when HQ wrote one. LangAssumed is computed at fold for a record
	// that predates the field (its language was inferred from the text).
	Lang        string   `json:"lang,omitempty"`
	Alt         *altHalf `json:"alt,omitempty"`
	LangAssumed bool     `json:"langAssumed,omitempty"`
	// Sensitive (kb-sensitive-entries): the commander's own detail — an account, a
	// personal fact, a credential they chose to keep here. It stays on this machine: never
	// promoted past `hq`, never in machine.md, the agents' blocks or an issue. Confirmed is
	// the commander's own words agreeing to this entry, verbatim — the record that HQ asked.
	Sensitive bool        `json:"sensitive,omitempty"`
	Confirmed string      `json:"confirmed,omitempty"`
	Memory    *MemoryRule `json:"memory,omitempty"`
	// Reviewed revisions keep the distribution intent, but reopen landing:
	// an old receipt must never claim that the new content reached its carrier.
	Reviewed       bool     `json:"reviewed,omitempty"`
	ReviewEvidence []string `json:"review_evidence,omitempty"`
	ReviewOrigin   string   `json:"review_origin,omitempty"`
}

// promotionPending reports whether a folded live entry has an open promotion.
func promotionPending(op knowledgeOp) bool { return op.PromotedAt > 0 && op.LandedAt == 0 }

// Dir is the knowledge base's directory inside the HQ home.
func Dir() string { return filepath.Join(state.HQHome(), "knowledge") }

// knowledgeLedgerPath is the append-only authority, dot-prefixed like the
// pending-distill spool so it stays out of the curated topic listing.
func knowledgeLedgerPath() string { return filepath.Join(Dir(), ".ledger.jsonl") }

// BuiltinTopics is the seeded vocabulary. `environment` is a full member since
// hq-open-topics (capture and knowledge judge topics identically now); README is
// an index, never a topic.
var BuiltinTopics = []string{"accounts", "workflows", "best-practices", "pitfalls", "corrections", "environment"}

// reservedTopicNames are directory names the knowledge layout owns — a topic
// with one of these names would collide with a non-topic file or dir.
var reservedTopicNames = []string{"README", "legacy", "promotions"}

// knowledgeTopics is the CURRENT vocabulary: built-ins plus every declared
// custom, in declaration order.
func knowledgeTopics(custom []knowledgeOp) []string {
	out := append([]string{}, BuiltinTopics...)
	for _, t := range custom {
		out = append(out, t.ID)
	}
	return out
}

// validKnowledgeTopic is the ONE topic judgment every entrance (capture and the
// knowledge verbs) calls — the seam that must never drift.
func validKnowledgeTopic(topic string, custom []knowledgeOp) bool {
	for _, t := range knowledgeTopics(custom) {
		if t == topic {
			return true
		}
	}
	return false
}

// validateTopicName bounds a declaration, loudly: slug charset, length, and no
// collision with a built-in, an existing custom, or a reserved directory name.
func validateTopicName(name string, custom []knowledgeOp) error {
	if name == "" || len(name) > knowledgeTopicNameMax {
		return fmt.Errorf("a topic name is a slug of 1–%d bytes, got %d", knowledgeTopicNameMax, len(name))
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return fmt.Errorf("a topic name is lowercase letters, digits and dashes; %q is not", name)
		}
	}
	for _, t := range reservedTopicNames {
		if t == name {
			return fmt.Errorf("%q is reserved by the knowledge directory layout", name)
		}
	}
	if validKnowledgeTopic(name, custom) {
		return fmt.Errorf("%q is already a topic", name)
	}
	return nil
}

// customTopics returns the declared-topic operations in ledger order (first
// declaration wins — the write path refuses a duplicate, this is the read
// side's defensive twin).
func customTopics(ops []knowledgeOp) []knowledgeOp {
	seen := map[string]bool{}
	var out []knowledgeOp
	for _, op := range ops {
		if op.Op == knowledgeOpTopic && !seen[op.ID] {
			seen[op.ID] = true
			out = append(out, op)
		}
	}
	return out
}

// validateKnowledgeContent enforces the bounds, loudly. An empty title is the
// caller's error to have prevented (add/supersede require one).
func validateKnowledgeContent(title, body, why string) error {
	if strings.ContainsAny(title, "\n\r") {
		return fmt.Errorf("title must be a single line")
	}
	if len(title) > knowledgeTitleMax {
		return fmt.Errorf("title is %d bytes and the limit is %d; move the detail into the body", len(title), knowledgeTitleMax)
	}
	if len(body) > knowledgeBodyMax {
		return fmt.Errorf("body is %d bytes and the limit is %d; trim it, the knowledge base is curated", len(body), knowledgeBodyMax)
	}
	if len(why) > knowledgeWhyMax {
		return fmt.Errorf("--why is %d bytes and the limit is %d", len(why), knowledgeWhyMax)
	}
	return nil
}

// validatePromotionFields bounds the promote/land vocabulary, loudly.
func validatePromotionFields(target, ref string) error {
	if len(target) > knowledgeTargetMax {
		return fmt.Errorf("--target is %d bytes and the limit is %d", len(target), knowledgeTargetMax)
	}
	if len(ref) > knowledgeRefMax {
		return fmt.Errorf("--ref is %d bytes and the limit is %d", len(ref), knowledgeRefMax)
	}
	return nil
}

// appendKnowledgeOp serializes durable writes without changing existing history.
func appendKnowledgeOp(op knowledgeOp) error {
	return withKnowledgeLock(func() error { _, err := appendKnowledgeOpLocked(op); return err })
}

func appendKnowledgeOpLocked(op knowledgeOp) (bool, error) {
	if op.OpID == "" {
		op.OpID = diag.NewOpID()
	}
	if op.V == 0 {
		op.V = knowledgeSchemaV
	}
	if err := validateKnowledgeContent(op.Title, op.Body, op.Why); err != nil {
		return false, err
	}
	if err := validatePromotionFields(op.Target, op.Ref); err != nil {
		return false, err
	}
	if err := validateAxes(op); err != nil {
		return false, err
	}
	if err := state.MkdirAll(Dir(), 0o755); err != nil {
		return false, err
	}
	if op.V >= 2 {
		if err := ledgerBackupOnce(); err != nil {
			return false, err
		}
	}
	b, err := json.Marshal(op)
	if err != nil {
		return false, err
	}
	return atomicAppend(knowledgeLedgerPath(), append(b, '\n'))
}

// readKnowledgeOps loads the ledger (empty when absent). A malformed line is
// skipped, never fatal — one bad write must not take the whole base hostage.
func readKnowledgeOps() ([]knowledgeOp, error) {
	return readKnowledgeOpsFrom(knowledgeLedgerPath())
}

func readKnowledgeOpsFrom(path string) ([]knowledgeOp, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []knowledgeOp
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var op knowledgeOp
		if json.Unmarshal([]byte(line), &op) == nil && op.Op != "" && op.ID != "" {
			out = append(out, op)
		}
	}
	return out, sc.Err()
}

// inheritSourceOrigins keeps omitted origin references distinct from the new
// mutation's event watermark and receipt. Only a live predecessor may supply
// them; explicit successor references win. Sources merge separately by ID.
func inheritSourceOrigins(op *knowledgeOp, pred knowledgeOp) {
	if op.SeqRange == "" {
		op.SeqRange = pred.SeqRange
	}
	if len(op.Seqs) == 0 {
		op.Seqs = append([]int64(nil), pred.Seqs...)
	}
	if op.Capture == "" {
		op.Capture = pred.Capture
	}
	if op.Pane == "" {
		op.Pane = pred.Pane
	}
	if op.Task == "" {
		op.Task = pred.Task
	}
	if op.Migration == "" {
		op.Migration = pred.Migration
	}
	op.Legacy = op.Legacy || pred.Legacy
}

// foldKnowledge replays the ledger into the LIVE entry set, in ledger order.
// knowledgeFolder folds ledger ops incrementally so callers that need intermediate
// snapshots (such as KnowledgeHistory) can advance in O(1) per op instead of re-folding
// every prefix in O(N^2).
type knowledgeFolder struct {
	index map[string]int // id -> position in out; -1 = dead
	out   []knowledgeOp
	next  map[string]string // superseded id -> successor id
}

func newKnowledgeFolder() *knowledgeFolder {
	return &knowledgeFolder{
		index: map[string]int{},
		next:  map[string]string{},
	}
}

func (f *knowledgeFolder) place(op knowledgeOp) {
	if i, ok := f.index[op.ID]; ok && i >= 0 {
		f.out[i] = op // last-wins on the same id, keeping the original position
		return
	}
	f.index[op.ID] = len(f.out)
	f.out = append(f.out, op)
}

func (f *knowledgeFolder) kill(id string) {
	if i, ok := f.index[id]; ok && i >= 0 {
		f.out[i].Op = "" // tombstone in place; compacted on live snapshot
		f.index[id] = -1
	}
}

func (f *knowledgeFolder) mark(id string, fn func(*knowledgeOp)) {
	if i, ok := f.index[id]; ok && i >= 0 {
		fn(&f.out[i])
	}
}

func (f *knowledgeFolder) apply(op knowledgeOp) {
	if op.Op == knowledgeOpSupersede && op.Supersedes != "" && op.Supersedes != op.ID {
		f.next[op.Supersedes] = op.ID
	}
	switch op.Op {
	case knowledgeOpAdd:
		applyMigration(&op)
		f.place(op)
	case knowledgeOpSupersede:
		// Ordinary supersede re-judges distribution. Reviewed same-ID revisions
		// retain the intent but reopen landing; no old receipt proves new content.
		// The axes DO transfer when the successor does not restate them: a
		// rewording is the same lesson, and its recurrence history stays with it.
		if i, ok := f.index[op.Supersedes]; ok && i >= 0 {
			pred := f.out[i]
			if op.Memory == nil {
				if pred.Memory != nil {
					m := *pred.Memory
					m.Confidence, m.VerifiedAt = "tentative", 0
					op.Memory = &m
				}
			}
			if op.Reviewed {
				// Historical reviewed omissions intentionally reset translations.
				// New preparation records retained Alt explicitly; only clone it.
				op.Alt = reviewAlternate(op.Alt, nil)
				op.Status = pred.Status
				op.PromotedAt, op.PromoteWhy, op.PromoteTarget = pred.PromotedAt, pred.PromoteWhy, pred.PromoteTarget
				op.Audience, op.AudienceRepo = pred.Audience, pred.AudienceRepo
			}
			inheritSourceOrigins(&op, pred)
			op.Sources = mergeSources(pred.Sources, op.Sources)
			if op.Kind == "" {
				op.Kind, op.KindAssumed = pred.Kind, pred.KindAssumed
			}
			if op.Provenance == "" {
				op.Provenance = pred.Provenance
			}
			if op.Hits == 0 {
				op.Hits, op.HitLast = pred.Hits, pred.HitLast
			} else if op.CandidateResult == "accepted" {
				op.Hits += pred.Hits
				op.HitLast = max(op.At, pred.HitLast)
			}
			if len(op.Tags) == 0 {
				op.Tags = pred.Tags
			}
			// A sensitive lesson rewritten is still sensitive: the mark and the
			// confirmation carry over unless the successor states its own.
			if !op.Sensitive && pred.Sensitive {
				op.Sensitive, op.Confirmed = true, pred.Confirmed
			}
			// Ordinary supersede and historical reviewed omissions reset Alt.
			// New reviewed revisions retain text by explicitly recording it.
		}
		f.kill(op.Supersedes)
		applyMigration(&op)
		f.place(op)
	case knowledgeOpKind:
		o := op
		f.mark(op.ID, func(e *knowledgeOp) { e.Kind, e.KindAssumed = o.Kind, false })
	case knowledgeOpSensitive:
		o := op
		f.mark(op.ID, func(e *knowledgeOp) {
			e.Sensitive, e.Confirmed = o.Sensitive, o.Confirmed
			if o.Sensitive {
				if o.BodyEnc != "" {
					e.Body = ""
					e.BodyEnc = o.BodyEnc
				}
				if o.Alt != nil && o.Alt.BodyEnc != "" && e.Alt != nil {
					alt := *e.Alt
					alt.Body = ""
					alt.BodyEnc = o.Alt.BodyEnc
					e.Alt = &alt
				}
			} else {
				if o.Body != "" {
					e.Body = o.Body
					e.BodyEnc = ""
				}
				if o.Alt != nil && o.Alt.Body != "" && e.Alt != nil {
					alt := *e.Alt
					alt.Body = o.Alt.Body
					alt.BodyEnc = ""
					e.Alt = &alt
				}
			}
		})
	case knowledgeOpAlt:
		o := op
		f.mark(op.ID, func(e *knowledgeOp) {
			if o.Lang != "" { // a stated source language corrects an inferred one
				e.Lang, e.LangAssumed = o.Lang, false
			}
			e.Alt = o.Alt
		})
	case knowledgeOpHit:
		o := op
		f.mark(op.ID, func(e *knowledgeOp) {
			e.Hits += o.Hits
			if o.At > e.HitLast {
				e.HitLast = o.At
			}
			if e.Provenance == ProvSelf || e.Provenance == ProvCapture {
				e.Provenance = ProvRecurrence
			}
		})
	case knowledgeOpConfirm:
		f.mark(op.ID, func(e *knowledgeOp) { e.Status = "" })
	case knowledgeOpRetire:
		f.kill(op.ID)
	case knowledgeOpPromote:
		o := op
		f.mark(op.ID, func(e *knowledgeOp) {
			e.PromotedAt, e.PromoteWhy, e.PromoteTarget = o.At, o.Why, o.Target
			e.Audience, e.AudienceRepo = o.Audience, o.AudienceRepo
			e.LandedAt, e.LandedRef = 0, "" // a re-promote re-opens a landed entry
		})
	case knowledgeOpWithdraw:
		f.mark(op.ID, func(e *knowledgeOp) {
			e.PromotedAt, e.PromoteWhy, e.PromoteTarget = 0, "", ""
			e.LandedAt, e.LandedRef = 0, ""
			e.Audience, e.AudienceRepo = "", ""
		})
	case knowledgeOpLand:
		o := op
		f.mark(op.ID, func(e *knowledgeOp) { e.LandedAt, e.LandedRef = o.At, o.Ref })
	}
}

// snapshotEntry returns the finalized folded state of a single live entry at the current
// fold point, matching foldKnowledge(ops[:idx+1]) without compacting unrelated entries.
func (f *knowledgeFolder) snapshotEntry(id string) (knowledgeOp, bool) {
	i, ok := f.index[id]
	if !ok || i < 0 {
		return knowledgeOp{}, false
	}
	op := f.out[i]
	if op.Op == "" {
		return knowledgeOp{}, false
	}
	if promotionPending(op) && op.Audience == AudienceEveryone {
		op.IssueURL = IssueURL(op)
	}
	if len(f.next) > 0 && strings.Contains(op.Body, "[[") {
		single := followSupersededWithLive([]knowledgeOp{op}, f.liveIDs(), f.next)
		op = single[0]
	}
	return op, true
}

func (f *knowledgeFolder) liveIDs() map[string]bool {
	liveID := make(map[string]bool, len(f.index))
	for id, idx := range f.index {
		if idx >= 0 {
			liveID[id] = true
		}
	}
	return liveID
}

func (f *knowledgeFolder) finish() []knowledgeOp {
	live := make([]knowledgeOp, 0, len(f.out))
	for _, op := range f.out {
		if op.Op != "" {
			if promotionPending(op) && op.Audience == AudienceEveryone {
				op.IssueURL = IssueURL(op)
			}
			live = append(live, op)
		}
	}
	return followSuperseded(live, f.next)
}

// add → live; supersede → predecessor dead, successor live; retire → dead.
// Robustness over ceremony: a same-id re-add is last-wins here (the WRITE path
// refuses the collision; the fold must still read a ledger that has one).
func foldKnowledge(ops []knowledgeOp) []knowledgeOp {
	f := newKnowledgeFolder()
	for _, op := range ops {
		f.apply(op)
	}
	return f.finish()
}

// successorChain maps each superseded id to the id that replaced it, straight from the
// ledger: every supersede op records the pair. Nothing is inferred.
func successorChain(ops []knowledgeOp) map[string]string {
	next := map[string]string{}
	for _, op := range ops {
		if op.Op == knowledgeOpSupersede && op.Supersedes != "" && op.Supersedes != op.ID {
			next[op.Supersedes] = op.ID
		}
	}
	return next
}

// bareName is an id without its topic — the name a body writes when it links by name.
//
// NOT slugOf, which is the MATCHING normalizer: it also strips a trailing number, so
// using it here turned `disk-reclaim-inventory-09-07-50` into `…-09-07`, which slugOf
// then stripped again on the way back in and matched nothing. A link that had been merely
// stale became broken. Measured on the real base, where it was the one entry of 525 with
// a numeric tail that this could bite.
func bareName(id string) string {
	if i := strings.LastIndex(id, "/"); i >= 0 {
		return id[i+1:]
	}
	return id
}

// followSuperseded points every [[link]] at the entry that is actually there.
//
// `supersede` gives the rewritten lesson a NEW id, and the bodies that linked to the old
// one keep saying the old one. Nothing complains: following such a link returns nothing,
// quietly, and the reader takes the silence for "I have already read this". On this
// machine 38 of 525 entries carried one, and one lesson was referenced by six entries and
// reachable from none of them until somebody noticed it was missing from the base.
//
// The successor was never lost — every supersede records it and the linter has been
// computing it all along to SAY the link is stale. The only thing missing was using it.
//
// MATCHED BY SLUG, which is the whole reason the first version of this did nothing at all.
// Bodies in a real base write the bare name — `[[date-12-fabricated-clock-feeds-arithmetic]]`
// — while the ledger records the full `pitfalls/date-12-…`, so an exact-string lookup
// matched none of the 38. `resolve` has always compared slugs; this compares them the same
// way, and a link that already names a LIVE entry is left alone whatever the chain says.
//
// Chains are followed to the end (A→B→C reads C), and a cycle stops rather than spins. A
// link to a name nothing replaced is left exactly as written: an unknown name is a
// placeholder for an entry not yet written, which is a legitimate thing to write.
func followSuperseded(live []knowledgeOp, next map[string]string) []knowledgeOp {
	if len(next) == 0 {
		return live
	}
	liveID := make(map[string]bool, len(live))
	for _, e := range live {
		liveID[e.ID] = true
	}
	return followSupersededWithLive(live, liveID, next)
}

func followSupersededWithLive(live []knowledgeOp, liveID map[string]bool, next map[string]string) []knowledgeOp {
	if len(next) == 0 {
		return live
	}
	liveSlug := make(map[string]bool, len(liveID))
	for id := range liveID {
		liveSlug[slugOf(id)] = true
	}
	// A DEAD id → the live id that ends its chain.
	final := map[string]string{}
	for dead, successor := range next {
		if liveID[dead] {
			continue // not dead after all
		}
		id := successor
		for hops := 0; hops < 32; hops++ {
			n, ok := next[id]
			if !ok {
				break
			}
			id = n
		}
		if liveID[id] {
			final[dead] = id
		}
	}
	if len(final) == 0 {
		return live
	}
	// The looser names a body may use for a dead entry. A slug drops the topic AND a
	// trailing number, so two dead entries can share one (`pitfalls/disk-reclaim-50`,
	// `judgment/disk-reclaim-51`); when they lead to different successors that name is
	// AMBIGUOUS and resolves nothing. Keeping one successor per slug, as this did, made the
	// choice by Go's map order, so a base could render differently from fold to fold.
	const ambiguous = "\x00"
	byBare, bySlug := map[string]string{}, map[string]string{}
	claim := func(names map[string]string, name, id string) {
		if prev, ok := names[name]; ok && prev != id {
			names[name] = ambiguous
			return
		}
		names[name] = id
	}
	for dead, id := range final {
		claim(byBare, bareName(dead), id)
		claim(bySlug, slugOf(dead), id)
	}
	// Most exact first: the full id, then the bare name, then the slug lint matches by.
	lookup := func(target string) (string, bool) {
		if id, ok := final[target]; ok {
			return id, true
		}
		if id, ok := byBare[bareName(target)]; ok {
			return id, id != ambiguous
		}
		if id, ok := bySlug[slugOf(target)]; ok {
			return id, id != ambiguous
		}
		return "", false
	}
	for i := range live {
		body := live[i].Body
		if body == "" || !strings.Contains(body, "[[") {
			continue
		}
		live[i].Body = linkRe.ReplaceAllStringFunc(body, func(m string) string {
			target := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(m, "[["), "]]"))
			// A link that already reaches something live is not stale, whatever a chain
			// says about a name that happens to share its slug.
			if liveID[target] || liveSlug[slugOf(target)] {
				return m
			}
			id, ok := lookup(target)
			if !ok {
				return m
			}
			// KEEP THE FORM the author wrote. A base writes bare names, and swapping one
			// for a full `topic/slug` would not only read as someone else's hand — it puts
			// the topic word into the body, and the checks that read an entry's prose
			// (near-duplicate, ai-voice) read that body. A rewrite meant to fix a link
			// should not change what those checks see beyond the name itself.
			if !strings.Contains(target, "/") {
				id = bareName(id)
			}
			return "[[" + id + "]]"
		})
	}
	return live
}

// liveKnowledge reads and folds in one step.
func liveKnowledge() ([]knowledgeOp, error) {
	live, _, err := readKnowledgeState()
	return live, err
}

// readKnowledgeState is the one-read loader every verb uses: the live entry set
// and the declared custom topics, from a single pass over the ledger.
func readKnowledgeState() (live, custom []knowledgeOp, err error) {
	ops, err := readKnowledgeOps()
	if err != nil {
		return nil, nil, err
	}
	return foldKnowledge(ops), customTopics(ops), nil
}

// pendingPromotions returns the live entries whose promotion is open, in ledger
// order, plus the oldest pending promotion's timestamp (0 when none).
func pendingPromotions(live []knowledgeOp) (pending []knowledgeOp, oldestAt int64) {
	for _, op := range live {
		if !promotionPending(op) {
			continue
		}
		pending = append(pending, op)
		if oldestAt == 0 || op.PromotedAt < oldestAt {
			oldestAt = op.PromotedAt
		}
	}
	return pending, oldestAt
}

// PendingPromotionsSummary is the export queue as a number: open promotions and the
// age of the oldest (0 when none). An unreadable ledger reads as empty — a health probe
// must never fire on its own I/O error. The verdict (OK / slipped) is hq's to make.
func PendingPromotionsSummary(now int64) (count int, oldestSec int64) {
	live, err := liveKnowledge()
	if err != nil {
		return 0, 0
	}
	pending, _ := pendingPromotions(live)
	if len(pending) == 0 {
		return 0, 0
	}
	// The overdue floor is a person's debt. A brief for EVERYONE is the product's
	// (D6): it is counted, but its age never makes the queue read as slipped.
	var oldestAt int64
	for _, op := range pending {
		if op.Audience == AudienceEveryone {
			continue
		}
		if oldestAt == 0 || op.PromotedAt < oldestAt {
			oldestAt = op.PromotedAt
		}
	}
	if oldestAt == 0 {
		return len(pending), 0
	}
	return len(pending), now - oldestAt
}

// findLive returns the live entry with id, if any.
func findLive(live []knowledgeOp, id string) (knowledgeOp, bool) {
	for _, op := range live {
		if op.ID == id {
			return op, true
		}
	}
	return knowledgeOp{}, false
}
