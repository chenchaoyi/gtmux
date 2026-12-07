package knowledge

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Lint (hq-knowledge-engine D8): the ledger audited as a whole, the way every mature
// practice in the survey audits its base (Karpathy's wiki lint, obsidian-mind's vault
// audit). It REPORTS and never edits — the verbs are the only writers — and it runs by
// hand (`gtmux knowledge lint`) and inside self-check, whose brief carries the summary.
//
// Findings, each with the id it is about:
//
//	orphan         a live entry with no [[link]] in or out — a valid standalone entry
//	broken-link    a [[link]] that names no live entry, topic, or memory-style slug
//	ambiguous-link a bare [[link]] that matches multiple entries; use a full id
//	outdated-link  a [[link]] to a superseded entry — resolvable, but stale
//	near-duplicate two live entries with overlapping text — a comparison candidate
//	stale          a hypothesis past its floor; a pending promotion past its floor
//	               (audience everyone exempt); a promotion with no audience
//	assumed-kind   a migrated entry whose kind is the table's guess, not a judgement
//	orphan-tool    a script under knowledge/tools/ that no live entry names — a tool
//	               nobody will find (kb-tools-in-knowledge: the ledger is the only index)
//	broken-tool    an entry naming a tools/<script> that is not on disk
//	unmarked-sensitive  an entry that looks like it carries a credential (a token, a
//	               password=, a private key) without the sensitive mark — written without
//	               asking (kb-sensitive-entries)
//	ai-voice       an entry that reads like a machine wrote it — the mechanical half of
//	               the 2026-09-16 plain-language pass, held (the rules are in plainlang.go)
//	title-unreadable  a title that repeats the id's slug, or names the implementation where
//	               it had one line to say what happens

// Finding is one lint result.
type Finding struct {
	Check    string `json:"check"`
	ID       string `json:"id"`
	Detail   string `json:"detail"`
	Severity string `json:"severity"` // issue, review, or info; advisory counts are not defects
}

// LintReport is the whole audit with its counts.
type LintReport struct {
	Entries  int            `json:"entries"`
	Findings []Finding      `json:"findings"`
	Counts   map[string]int `json:"counts"`
}

const (
	hypothesisFloorSec = 30 * 24 * 3600
	promotionFloorSec  = 14 * 24 * 3600
	// duplicateFloor is on the whole text, not the title: on the design machine's
	// ledger sibling entries share no title words at all (linked pairs p90 0.09), and
	// two entries more alike than typical siblings (overlap p90 0.26) merit a
	// human comparison of their facts and scope.
	duplicateFloor = 0.35
)

var linkRe = regexp.MustCompile(`\[\[([^\]\n]{1,120})\]\]`)

// links returns the [[link]] targets in a body that look like references (no spaces,
// no shell characters — `[[ $- == *i* ]]` in a bash snippet is not a link).
func links(body string) []string {
	var out []string
	for _, m := range linkRe.FindAllStringSubmatch(body, -1) {
		t := strings.TrimSpace(m[1])
		// Examples in prose and bracketed prompt-injection samples are not wiki links.
		if t == "" || t == "..." || t == "…" || t == "链接" || t == "links" || strings.ContainsAny(t, " $=*|\"'[]") {
			continue
		}
		out = append(out, t)
	}
	return out
}

// slugOf is the part of an id after the topic, with the numeric suffix a retitled
// supersede appends stripped: entries link to each other by slug, and a slug that grew
// a `-8` when its title was reworded still names the same lesson.
var numSuffixRe = regexp.MustCompile(`-\d+$`)

func slugOf(id string) string {
	if i := strings.Index(id, "/"); i >= 0 {
		id = id[i+1:]
	}
	return numSuffixRe.ReplaceAllString(id, "")
}

type slugTarget struct {
	id        string
	ambiguous bool
}

type linkIndex struct {
	liveByID   map[string]bool
	liveBySlug map[string]slugTarget
	deadBySlug map[string]slugTarget
	topics     map[string]bool
	successor  map[string]string
}

func newLinkIndex(live []knowledgeOp, topics map[string]bool, successor map[string]string) linkIndex {
	idx := linkIndex{
		liveByID:   make(map[string]bool, len(live)),
		liveBySlug: make(map[string]slugTarget, len(live)),
		deadBySlug: make(map[string]slugTarget, len(successor)),
		topics:     topics,
		successor:  successor,
	}
	for _, op := range live {
		idx.liveByID[op.ID] = true
		slug := slugOf(op.ID)
		prev, exists := idx.liveBySlug[slug]
		if !exists {
			idx.liveBySlug[slug] = slugTarget{id: op.ID}
		} else if prev.id != op.ID {
			idx.liveBySlug[slug] = slugTarget{ambiguous: true}
		}
	}
	follow := func(next string) (string, bool) {
		for hops := 0; hops < 32; hops++ {
			if n, found := successor[next]; found {
				next = n
			} else {
				break
			}
		}
		if idx.liveByID[next] {
			return next, true
		}
		return "", false
	}
	for dead, next := range successor {
		cand, ok := follow(next)
		if !ok {
			continue
		}
		slug := slugOf(dead)
		prev, exists := idx.deadBySlug[slug]
		if !exists {
			idx.deadBySlug[slug] = slugTarget{id: cand}
		} else if prev.id != cand {
			idx.deadBySlug[slug] = slugTarget{ambiguous: true}
		}
	}
	return idx
}

func (idx linkIndex) resolve(target string) (id string, outdated, ambiguous, ok bool) {
	if idx.liveByID[target] {
		return target, false, false, true
	}
	if idx.topics[target] {
		return "", false, false, true
	}
	if next, found := idx.successor[target]; found {
		for hops := 0; hops < 32; hops++ {
			if n, more := idx.successor[next]; more {
				next = n
			} else {
				break
			}
		}
		if idx.liveByID[next] {
			return next, true, false, true
		}
	}
	want := slugOf(target)
	if st, found := idx.liveBySlug[want]; found {
		if st.ambiguous {
			return "", false, true, false
		}
		return st.id, false, false, true
	}
	if st, found := idx.deadBySlug[want]; found {
		if st.ambiguous {
			return "", false, true, false
		}
		return st.id, true, false, true
	}
	return "", false, false, false
}

// resolve keeps the single-call helper used by unit tests backed by the indexed resolver.
func resolve(target string, live []knowledgeOp, topics map[string]bool, successor map[string]string) (id string, outdated, ambiguous, ok bool) {
	return newLinkIndex(live, topics, successor).resolve(target)
}

type lintCacheEntry struct {
	ledger  fileStamp
	tools   fileStamp
	local   fileStamp
	machine fileStamp
	day     int64
	report  LintReport
}

var (
	lintCacheMu sync.Mutex
	lintCache   *lintCacheEntry
)

func cloneLintReport(r LintReport) LintReport {
	out := LintReport{
		Entries:  r.Entries,
		Findings: append([]Finding(nil), r.Findings...),
		Counts:   make(map[string]int, len(r.Counts)),
	}
	for k, v := range r.Counts {
		out.Counts[k] = v
	}
	return out
}

// Lint audits the folded base at now, including on-disk carrier size budgets.
func Lint(now int64) (LintReport, error) {
	ls := stampOf(knowledgeLedgerPath())
	ts := stampOf(ToolsDir())
	locs := stampOf(LocalPath())
	ms := stampOf(MachinePath())
	day := now / 86400
	lintCacheMu.Lock()
	if lintCache != nil && lintCache.ledger == ls && lintCache.tools == ts && lintCache.local == locs && lintCache.machine == ms && lintCache.day == day {
		rep := cloneLintReport(lintCache.report)
		lintCacheMu.Unlock()
		return rep, nil
	}
	lintCacheMu.Unlock()

	ops, err := readKnowledgeOps()
	if err != nil {
		return LintReport{}, err
	}
	rep := lintWith(ops, now, toolsOnDisk())
	appendCarrierBudgetFindings(&rep, CarrierBudgetStatus())
	if stampOf(knowledgeLedgerPath()) == ls && stampOf(ToolsDir()) == ts && stampOf(LocalPath()) == locs && stampOf(MachinePath()) == ms {
		lintCacheMu.Lock()
		lintCache = &lintCacheEntry{
			ledger:  ls,
			tools:   ts,
			local:   locs,
			machine: ms,
			day:     day,
			report:  cloneLintReport(rep),
		}
		lintCacheMu.Unlock()
	}
	return rep, nil
}

func appendCarrierBudgetFindings(rep *LintReport, rows []CarrierBudgetRow) {
	added := false
	for _, row := range rows {
		if !row.Exists || !row.OverBudget {
			continue
		}
		detail := fmt.Sprintf("%.1f KiB (%d lines) exceeds the %d KiB always-loaded budget — prune superseded or verbose sections back into scoped KB entries",
			float64(row.Bytes)/1024, row.Lines, row.Budget/1024)
		rep.Findings = append(rep.Findings, Finding{
			Check:    "carrier-budget",
			ID:       row.Name,
			Detail:   detail,
			Severity: "review",
		})
		rep.Counts["carrier-budget"]++
		added = true
	}
	if added {
		sort.SliceStable(rep.Findings, func(a, b int) bool {
			if rep.Findings[a].Check != rep.Findings[b].Check {
				return rep.Findings[a].Check < rep.Findings[b].Check
			}
			return rep.Findings[a].ID < rep.Findings[b].ID
		})
	}
}

// ToolsDir is where HQ's own scripts live (kb-tools-in-knowledge): inside the ledger's
// folder, because a script is executable know-how and the ledger is the ONLY index of
// what HQ can do — a top-level tools/ with its own README was a second index, and the
// one nobody read before dispatching.
func ToolsDir() string { return filepath.Join(Dir(), "tools") }

// toolsOnDisk lists the scripts under ToolsDir by name. A README is not a tool.
func toolsOnDisk() []string {
	entries, err := os.ReadDir(ToolsDir())
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(strings.ToLower(e.Name()), "readme") {
			continue
		}
		out = append(out, e.Name())
	}
	return out
}

// toolRefRe finds `tools/<script>` in an entry — with or without the knowledge/ prefix, in
// backticks or bare — the way HQ writes "run tools/sys-disk-triage.sh first".
var toolRefRe = regexp.MustCompile(`(?:^|[^A-Za-z0-9_./-])(?:knowledge/)?tools/([A-Za-z0-9][A-Za-z0-9._-]*)`)

// toolRefs returns the script names an entry names.
func toolRefs(text string) []string {
	var out []string
	for _, m := range toolRefRe.FindAllStringSubmatch(text, -1) {
		out = append(out, strings.TrimRight(m[1], "."))
	}
	return out
}

func lint(ops []knowledgeOp, now int64) LintReport { return lintWith(ops, now, nil) }

// credentialRe is deliberately narrow: the shapes that are a secret and nothing else —
// a bearer token, a `password=`/`token=` assignment with a value, a PEM key, the common
// vendor key prefixes. A mention of the WORD password is not a credential.
var credentialRe = regexp.MustCompile(`(?i)(?:\bbearer\s+[A-Za-z0-9._~+/-]{16,}|\b(?:password|passwd|secret|token|api[_-]?key)\s*[:=]\s*["']?[A-Za-z0-9._~+/-]{6,}|-----BEGIN [A-Z ]*PRIVATE KEY-----|\b(?:sk-[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{30,}|xox[abp]-[A-Za-z0-9-]{20,}))`)

func looksLikeCredential(text string) bool { return credentialRe.MatchString(text) }

// lintWith is lint with the scripts on disk supplied, so the tool checks are testable
// without a filesystem. nil tools = no tool checks at all (a base with no tools folder).
func lintWith(ops []knowledgeOp, now int64, tools []string) LintReport {
	live, custom := foldKnowledge(ops), customTopics(ops)
	successor := map[string]string{}
	for _, op := range ops {
		if op.Op == knowledgeOpSupersede && op.Supersedes != "" && op.Supersedes != op.ID {
			successor[op.Supersedes] = op.ID
		}
	}
	rep := LintReport{Entries: len(live), Counts: map[string]int{}}
	add := func(check, id, detail string) {
		severity := "issue"
		switch check {
		case "orphan":
			severity = "info"
		case "near-duplicate", "ai-voice", "title-unreadable", "monolingual", "assumed-kind", "unmarked-sensitive", "outdated-link", "escalation-due":
			severity = "review"
		}
		rep.Findings = append(rep.Findings, Finding{Check: check, ID: id, Detail: detail, Severity: severity})
		rep.Counts[check]++
	}
	topics := map[string]bool{}
	for _, t := range BuiltinTopics {
		topics[t] = true
	}
	for _, t := range custom {
		topics[t.ID] = true
	}
	lidx := newLinkIndex(live, topics, successor)
	linked := map[string]bool{} // ids that either language links TO
	for _, op := range live {
		parts := []struct{ body, label string }{{op.Body, ""}}
		if op.Alt != nil {
			parts = append(parts, struct{ body, label string }{op.Alt.Body, "[" + op.Alt.Lang + "] "})
		}
		for _, part := range parts {
			for _, l := range links(part.body) {
				id, outdated, ambiguous, ok := lidx.resolve(l)
				ref := part.label + "[[" + l + "]]"
				switch {
				case ambiguous:
					add("ambiguous-link", op.ID, ref+" matches multiple entries; use a full topic/id")
					continue
				case !ok:
					add("broken-link", op.ID, ref+" names nothing live")
					continue
				case outdated:
					add("outdated-link", op.ID, ref+" was superseded — now "+id)
				}
				if id != "" {
					linked[id] = true
				}
			}
		}
	}
	// Tools: every script has an entry that names it, every named script exists.
	onDisk := map[string]bool{}
	for _, t := range tools {
		onDisk[t] = true
	}
	named := map[string]bool{}
	for _, op := range live {
		for _, t := range toolRefs(op.Title + "\n" + op.Body + "\n" + altText(op)) {
			named[t] = true
			if tools != nil && !onDisk[t] {
				add("broken-tool", op.ID, "names tools/"+t+", which is not in knowledge/tools/")
			}
		}
	}
	for _, t := range tools {
		if !named[t] {
			add("orphan-tool", "tools/"+t, "no entry names it — `gtmux knowledge add --kind howto` one that says when to run it")
		}
	}
	for _, op := range live {
		for _, f := range mechanicalFindings(proseOf(op)) {
			add(f.check, op.ID, f.detail)
		}
		if !op.Sensitive && looksLikeCredential(op.Title+"\n"+op.Body+"\n"+altText(op)) {
			add("unmarked-sensitive", op.ID, "reads like a credential and carries no sensitive mark — `gtmux knowledge sensitive "+op.ID+" --confirmed …` after the commander says so")
		}
		altLinks := 0
		if op.Alt != nil {
			altLinks = len(links(op.Alt.Body))
		}
		if len(links(op.Body))+altLinks == 0 && !linked[op.ID] {
			add("orphan", op.ID, "standalone entry with no [[link]] in or out; links are optional, and this is not a defect")
		}
		if op.KindAssumed {
			add("assumed-kind", op.ID, "kind "+op.Kind+" is the migration table's guess — `gtmux knowledge kind "+op.ID+" <kind>` to confirm")
		}
		// kb-bilingual: an entry with no other-language half. Never auto-fixed — the half
		// is prose HQ writes — but counted, so the backfill has a number to work down.
		// Personal accounts and sensitive entries stay machine-local and do not need translation.
		if op.Alt == nil && !op.Sensitive && op.Topic != "accounts" {
			other := "en"
			if op.Lang == "en" {
				other = "zh"
			}
			add("monolingual", op.ID, "no "+other+" half — `gtmux knowledge alt "+op.ID+" --lang "+other+" --title …`")
		}
		if !op.Sensitive && op.Status != StatusHypothesis {
			switch {
			case op.Hits >= 3 && op.Audience == "":
				add("escalation-due", op.ID, fmt.Sprintf("hit ×%d without promotion — promote with `gtmux knowledge promote %s --for <hq|machine|repo:<path>|everyone> --why …` or add --scope so it surfaces before work starts", op.Hits, op.ID))
			case op.Hits >= 6 && op.Audience != "":
				add("escalation-due", op.ID, fmt.Sprintf("hit ×%d despite audience %s — the carrier or rule wording is not preventing recurrence; review and tighten it", op.Hits, op.Audience))
			}
		}
		if op.Status == StatusHypothesis && now-op.At >= hypothesisFloorSec {
			add("stale", op.ID, fmt.Sprintf("hypothesis for %dd — confirm, supersede or retire", (now-op.At)/86400))
		}
		if promotionPending(op) {
			switch {
			case op.Audience == "":
				add("stale", op.ID, "promoted with no audience — withdraw, then promote --for")
			case op.Audience != AudienceEveryone && now-op.PromotedAt >= promotionFloorSec:
				add("stale", op.ID, fmt.Sprintf("promotion pending %dd — `gtmux knowledge land %s`", (now-op.PromotedAt)/86400, op.ID))
			}
		}
	}
	// Near-duplicates: pairwise on the whole text, same kind only — a howto and a
	// pitfall with overlapping words are the two sides of one lesson, not a duplicate.
	// Use an inverted posting list per kind to avoid O(N²) full-set comparisons for
	// disjoint pairs while preserving exact mathematical equivalence with overlap().
	byKind := map[string][]int{}
	toks := make([]map[string]bool, len(live))
	for i, op := range live {
		toks[i] = tokens(entryText(op))
		if len(toks[i]) > 0 {
			byKind[op.Kind] = append(byKind[op.Kind], i)
		}
	}
	kindKeys := make([]string, 0, len(byKind))
	for k := range byKind {
		kindKeys = append(kindKeys, k)
	}
	sort.Strings(kindKeys)
	for _, k := range kindKeys {
		idxs := byKind[k]
		if len(idxs) < 2 {
			continue
		}
		postings := map[string][]int{}
		for pos, idx := range idxs {
			for tok := range toks[idx] {
				postings[tok] = append(postings[tok], pos)
			}
		}
		sharedCounts := make([]int, len(idxs))
		touched := make([]int, 0, 64)
		for posA, i := range idxs {
			touched = touched[:0]
			for tok := range toks[i] {
				list := postings[tok]
				// Binary search first position > posA in sorted posting list.
				k := sort.SearchInts(list, posA+1)
				for ; k < len(list); k++ {
					posB := list[k]
					if sharedCounts[posB] == 0 {
						touched = append(touched, posB)
					}
					sharedCounts[posB]++
				}
			}
			sort.Ints(touched)
			for _, posB := range touched {
				c := sharedCounts[posB]
				sharedCounts[posB] = 0
				j := idxs[posB]
				minLen := len(toks[i])
				if len(toks[j]) < minLen {
					minLen = len(toks[j])
				}
				if c < int(math.Ceil(duplicateFloor*float64(minLen))) {
					continue
				}
				s := float64(c) / float64(minLen)
				if s >= duplicateFloor {
					add("near-duplicate", live[i].ID, fmt.Sprintf("similar to %s (%.2f) — candidate only; compare facts, provenance and scope before linking or superseding", live[j].ID, s))
				}
			}
		}
	}
	sort.SliceStable(rep.Findings, func(a, b int) bool {
		if rep.Findings[a].Check != rep.Findings[b].Check {
			return rep.Findings[a].Check < rep.Findings[b].Check
		}
		return rep.Findings[a].ID < rep.Findings[b].ID
	})
	return rep
}

// Summary is the one-line form for a self-check brief. It names advisory counts
// as such so an unlinked but valid lesson is not presented as a repair queue.
func (r LintReport) Summary() string {
	if len(r.Findings) == 0 {
		return ""
	}
	keys := make([]string, 0, len(r.Counts))
	for k := range r.Counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		label := k
		switch k {
		case "orphan":
			label = "standalone entries (info)"
		case "near-duplicate":
			label = "similar pairs (review)"
		case "escalation-due":
			label = "escalation-due (review)"
		}
		parts = append(parts, fmt.Sprintf("%d %s", r.Counts[k], label))
	}
	return fmt.Sprintf("lint: %d entries · %s", r.Entries, strings.Join(parts, " · "))
}
