package knowledge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Lint and neighbours (phase 4) on synthetic ledgers, plus the two ACE constraints:
// nothing rewrites the ledger, and a superseded text stays readable.

func findings(rep LintReport, check string) []Finding {
	var out []Finding
	for _, f := range rep.Findings {
		if f.Check == check {
			out = append(out, f)
		}
	}
	return out
}

func TestLintFindsEachShape(t *testing.T) {
	asHQ(t)
	const now = int64(1_800_000_000)
	writeOps(t,
		knowledgeOp{V: 2, Op: knowledgeOpAdd, ID: "pitfalls/a", Topic: "pitfalls", Title: "retry the wrangler deploy", Body: "same as [[pitfalls/b]] and [[c-old]] and [[nowhere]]", At: 1, Seq: 1, Kind: KindPitfalls},
		knowledgeOp{V: 2, Op: knowledgeOpAdd, ID: "pitfalls/b", Topic: "pitfalls", Title: "retry the wrangler deploy again", Body: "x", At: 2, Seq: 2, Kind: KindPitfalls},
		knowledgeOp{V: 2, Op: knowledgeOpAdd, ID: "pitfalls/c-old", Topic: "pitfalls", Title: "c old", Body: "x", At: 3, Seq: 3, Kind: KindPitfalls},
		knowledgeOp{V: 2, Op: knowledgeOpSupersede, ID: "pitfalls/c-new", Supersedes: "pitfalls/c-old", Topic: "pitfalls", Title: "c new", Body: "x", At: 4, Seq: 4, Kind: KindPitfalls},
		knowledgeOp{V: 1, Op: knowledgeOpAdd, ID: "workflows/legacy", Topic: "workflows", Title: "legacy", Body: "no links", At: 5, Seq: 5},
		knowledgeOp{V: 2, Op: knowledgeOpAdd, ID: "pitfalls/h", Topic: "pitfalls", Title: "maybe", Body: "y", At: now - 40*86400, Seq: 6, Kind: KindPitfalls, Status: StatusHypothesis},
		knowledgeOp{V: 2, Op: knowledgeOpAdd, ID: "pitfalls/p", Topic: "pitfalls", Title: "promoted long ago", Body: "z", At: 7, Seq: 7, Kind: KindPitfalls},
		knowledgeOp{V: 2, Op: knowledgeOpPromote, ID: "pitfalls/p", At: now - 20*86400, Seq: 8, Why: "w", Audience: AudienceMachine},
		knowledgeOp{V: 2, Op: knowledgeOpAdd, ID: "pitfalls/e", Topic: "pitfalls", Title: "the product should refuse a send into a busy pane", Body: "issue material", At: 9, Seq: 9, Kind: KindPitfalls},
		knowledgeOp{V: 2, Op: knowledgeOpPromote, ID: "pitfalls/e", At: now - 40*86400, Seq: 10, Why: "w", Audience: AudienceEveryone},
		knowledgeOp{V: 2, Op: knowledgeOpAdd, ID: "pitfalls/n", Topic: "pitfalls", Title: "no audience was chosen here", Body: "q", At: 11, Seq: 11, Kind: KindPitfalls},
		knowledgeOp{V: 2, Op: knowledgeOpPromote, ID: "pitfalls/n", At: now - 1, Seq: 12, Why: "w"},
	)
	rep, err := Lint(now)
	if err != nil {
		t.Fatal(err)
	}
	// broken: [[nowhere]] only. [[c-old]] names a superseded entry, and the fold now
	// points it at the successor before the lint ever sees it, so there is nothing stale
	// left to report — the link works rather than being described as broken.
	if b := findings(rep, "broken-link"); len(b) != 1 || !strings.Contains(b[0].Detail, "[[nowhere]]") {
		t.Fatalf("broken: %+v", b)
	} else if b[0].Severity != "issue" {
		t.Fatalf("broken links need repair: %+v", b)
	}
	if o := findings(rep, "outdated-link"); len(o) != 0 {
		t.Fatalf("outdated should be empty now that links are followed: %+v", o)
	}
	// orphans: everything with no link in or out — not a, not b (linked from a), not c-new
	// (linked via the chain).
	orphanIDs := map[string]bool{}
	for _, f := range findings(rep, "orphan") {
		orphanIDs[f.ID] = true
	}
	for id, want := range map[string]bool{"pitfalls/a": false, "pitfalls/b": false, "pitfalls/c-new": false, "workflows/legacy": true, "pitfalls/h": true} {
		if orphanIDs[id] != want {
			t.Errorf("orphan %s = %v, want %v (%v)", id, orphanIDs[id], want, orphanIDs)
		}
	}
	for _, o := range findings(rep, "orphan") {
		if o.Severity != "info" || !strings.Contains(o.Detail, "not a defect") {
			t.Fatalf("standalone entries must not read as defects: %+v", o)
		}
	}
	// near-duplicate: a reads like b (shared title words) AND like c-new, because the
	// comparison has always counted an entry's link TARGETS as part of its text — a's
	// body has named b all along, and now names c-new where it used to name the dead
	// c-old. Three-token fixtures make that overlap total; real entries do not.
	dups := findings(rep, "near-duplicate")
	if len(dups) != 2 || dups[0].ID != "pitfalls/a" || !strings.Contains(dups[0].Detail, "pitfalls/b") {
		t.Fatalf("duplicate: %+v", dups)
	}
	for _, d := range dups {
		if d.Severity != "review" || !strings.Contains(d.Detail, "candidate only") {
			t.Fatalf("similarity is a review candidate, not a proven duplicate: %+v", d)
		}
	}
	// assumed-kind: only the v1 record.
	if a := findings(rep, "assumed-kind"); len(a) != 1 || a[0].ID != "workflows/legacy" {
		t.Fatalf("assumed: %+v", a)
	} else if a[0].Severity != "review" {
		t.Fatalf("an assumed kind needs review, not an automatic repair: %+v", a)
	}
	// stale: the old hypothesis, the old machine promotion, the audience-less one — NOT
	// the older everyone promotion.
	staleIDs := map[string]bool{}
	for _, f := range findings(rep, "stale") {
		staleIDs[f.ID] = true
	}
	for id, want := range map[string]bool{"pitfalls/h": true, "pitfalls/p": true, "pitfalls/n": true, "pitfalls/e": false} {
		if staleIDs[id] != want {
			t.Errorf("stale %s = %v, want %v", id, staleIDs[id], want)
		}
	}
	if !strings.HasPrefix(rep.Summary(), "lint: 8 entries · ") {
		t.Fatalf("summary: %q", rep.Summary())
	}
	if !strings.Contains(rep.Summary(), "standalone entries (info)") || !strings.Contains(rep.Summary(), "similar pairs (review)") {
		t.Fatalf("summary must distinguish advisories: %q", rep.Summary())
	}
	// Lint never writes.
	before, _ := os.ReadFile(knowledgeLedgerPath())
	Lint(now)
	after, _ := os.ReadFile(knowledgeLedgerPath())
	if string(before) != string(after) {
		t.Fatal("lint must not touch the ledger")
	}
}

func TestLinksIgnoreShellAndSpaces(t *testing.T) {
	got := links("see [[pitfalls/x]] and [[ $- == *i* ]] and [[a b]] and [[c-d]]; examples [[...]], [[…]], [[链接]], [[links]], [[[SYSTEM]]]")
	if len(got) != 2 || got[0] != "pitfalls/x" || got[1] != "c-d" {
		t.Fatalf("links: %v", got)
	}
}

func TestLintDoesNotGuessAmbiguousBareLink(t *testing.T) {
	ops := []knowledgeOp{
		{Op: knowledgeOpAdd, ID: "pitfalls/shared", Topic: "pitfalls", Title: "pitfall", Body: "first"},
		{Op: knowledgeOpAdd, ID: "corrections/shared", Topic: "corrections", Title: "correction", Body: "second"},
		{Op: knowledgeOpAdd, ID: "workflows/ref", Topic: "workflows", Title: "ref", Body: "see [[shared]] and [[pitfalls/shared]]"},
	}
	rep := lint(ops, 10)
	if a := findings(rep, "ambiguous-link"); len(a) != 1 || !strings.Contains(a[0].Detail, "[[shared]]") {
		t.Fatalf("ambiguous bare link must be reported: %+v", a)
	}
	if b := findings(rep, "broken-link"); len(b) != 0 {
		t.Fatalf("full id remains valid: %+v", b)
	}
	if _, _, ambiguous, ok := resolve("shared", foldKnowledge(ops), nil, nil); !ambiguous || ok {
		t.Fatal("bare shared slug resolved to an arbitrary entry")
	}
}

func TestLintIncludesAlternateLanguageLinks(t *testing.T) {
	ops := []knowledgeOp{
		{Op: knowledgeOpAdd, ID: "pitfalls/target", Topic: "pitfalls", Title: "target", Body: "standalone"},
		{Op: knowledgeOpAdd, ID: "workflows/ref", Topic: "workflows", Title: "ref", Body: "中文正文无链接", Alt: &altHalf{Lang: "en", Title: "ref", Body: "see [[pitfalls/target]] and [[missing]]"}},
	}
	rep := lint(ops, 10)
	if got := findings(rep, "broken-link"); len(got) != 1 || !strings.Contains(got[0].Detail, "[en] [[missing]]") {
		t.Fatalf("alternate-language broken link should be named: %+v", got)
	}
	if got := findings(rep, "orphan"); len(got) != 0 {
		t.Fatalf("alternate-language edge should connect both entries: %+v", got)
	}
}

func TestCredentialLintIgnoresExplanatoryChinese(t *testing.T) {
	if looksLikeCredential("token = 新消息，旧消息由收据去重") {
		t.Fatal("prose after token= is not a credential")
	}
	if !looksLikeCredential("token=abc123secret") {
		t.Fatal("a credential-shaped value must still be detected")
	}
}

func TestNeighboursRankByOverlapAndKind(t *testing.T) {
	live := []knowledgeOp{
		{ID: "pitfalls/a", Kind: KindPitfalls, Title: "wrangler deploy TLS resets from the office network", Body: "retry once"},
		{ID: "howto/b", Kind: KindHowto, Title: "wrangler deploy from the office network", Body: "retry once, then cellular"},
		{ID: "facts/c", Kind: KindFacts, Title: "the eval set lives under data", Body: "regenerate with make"},
		{ID: "pitfalls/d", Kind: KindPitfalls, Title: "模拟器回收建议把内存和磁盘混在一起", Body: "磁盘要删文件，内存要杀进程"},
	}
	near := neighboursOf(live, "wrangler TLS reset office network deploy", KindPitfalls, "", 3)
	if len(near) < 2 || near[0].ID != "pitfalls/a" || near[1].ID != "howto/b" {
		t.Fatalf("same kind first, then overlap: %+v", near)
	}
	for _, n := range near {
		if n.ID == "facts/c" {
			t.Fatal("an unrelated entry must not appear")
		}
	}
	// CJK bigrams carry meaning without spaces.
	near = neighboursOf(live, "回收建议把内存当磁盘", "", "", 1)
	if len(near) != 1 || near[0].ID != "pitfalls/d" {
		t.Fatalf("CJK overlap: %+v", near)
	}
	// Exclude self.
	if near := neighboursOf(live, entryText(live[0]), KindPitfalls, "pitfalls/a", 3); len(near) > 0 && near[0].ID == "pitfalls/a" {
		t.Fatal("an entry is not its own neighbour")
	}
}

func TestCandidatesGroupIntoFamilies(t *testing.T) {
	cands := []Candidate{
		{Key: "corrections/mined-1", Lesson: "你没有判断目标在忙就派了新任务", Context: "派活"},
		{Key: "pitfalls/mined-x", Lesson: "bash: wrangler: command not found (×5)", Context: ""},
		{Key: "corrections/mined-2", Lesson: "目标还在忙，你又派了一个任务过去", Context: "派活"},
		{Key: "corrections/mined-3", Lesson: "这个 What's New 翻译腔太浓", Context: "文案"},
	}
	groups := groupCandidates(cands)
	if len(groups) != 3 {
		t.Fatalf("want 3 families, got %d: %+v", len(groups), groups)
	}
	if len(groups[0]) != 2 || groups[0][0].Key != "corrections/mined-1" || groups[0][1].Key != "corrections/mined-2" {
		t.Fatalf("the two dispatch corrections are one family, in pool order: %+v", groups[0])
	}
}

// ACE constraint: a shortened supersede never destroys the longer text.
func TestSupersededTextStaysReadable(t *testing.T) {
	asHQ(t)
	if rc := CmdKnowledge([]string{"add", "--topic", "pitfalls", "--title", "the long form", "--body-file", "-"}); rc == 0 {
		t.Log("add with stdin body may refuse in tests; using the ledger directly")
	}
	writeOps(t, knowledgeOp{V: 2, Op: knowledgeOpAdd, ID: "pitfalls/long", Topic: "pitfalls", Title: "the long form", Body: "A long body with the WHY and an example.", At: 1, Seq: 1, Kind: KindPitfalls})
	if rc := CmdKnowledge([]string{"supersede", "pitfalls/long", "--title", "short"}); rc != 0 {
		t.Fatal("supersede failed")
	}
	out := captureStdout(t, func() { CmdKnowledge([]string{"show", "pitfalls/long"}) })
	if !strings.Contains(out, "A long body with the WHY") {
		t.Fatalf("the superseded text must still be readable:\n%s", out)
	}
	old, fate, found := historyOf("pitfalls/long")
	if !found || old.Title != "the long form" || !strings.Contains(fate, "superseded by pitfalls/short") {
		t.Fatalf("history: %+v %q %v", old, fate, found)
	}
}

// ACE constraint: a render never rewrites the ledger.
func TestRenderNeverTouchesTheLedger(t *testing.T) {
	asHQ(t)
	writeOps(t, knowledgeOp{V: 2, Op: knowledgeOpAdd, ID: "pitfalls/x", Topic: "pitfalls", Title: "x", Body: "b", At: 1, Seq: 1, Kind: KindPitfalls})
	before, _ := os.ReadFile(knowledgeLedgerPath())
	if rc := CmdKnowledge([]string{"render"}); rc != 0 {
		t.Fatal("render")
	}
	after, _ := os.ReadFile(knowledgeLedgerPath())
	if string(before) != string(after) {
		t.Fatal("render rewrote the ledger")
	}
}

// kb-tools-in-knowledge: the ledger is the only index of HQ's scripts. A script no entry
// names is one nobody will find; an entry naming a script that is not there is a broken
// pointer. A base with no tools folder at all raises neither.
func TestLintToolsAreIndexedByEntries(t *testing.T) {
	ops := []knowledgeOp{
		{Op: knowledgeOpAdd, ID: "howto/disk", Topic: "workflows", Title: "disk alerts", Body: "run `tools/sys-disk-triage.sh` first, then knowledge/tools/net-diag.sh if the office", At: 1, Kind: KindHowto, Lang: "en"},
		{Op: knowledgeOpAdd, ID: "howto/gone", Topic: "workflows", Title: "a script that left", Body: "tools/removed.sh does it", At: 1, Kind: KindHowto, Lang: "en"},
	}
	rep := lintWith(ops, 10, []string{"sys-disk-triage.sh", "net-diag.sh", "hq-nightwatch.sh"})
	if got := findings(rep, "orphan-tool"); len(got) != 1 || got[0].ID != "tools/hq-nightwatch.sh" {
		t.Errorf("orphan-tool = %+v, want only hq-nightwatch.sh", got)
	}
	if got := findings(rep, "broken-tool"); len(got) != 1 || got[0].ID != "howto/gone" {
		t.Errorf("broken-tool = %+v, want only howto/gone", got)
	}
	if rep := lintWith(ops, 10, nil); rep.Counts["orphan-tool"]+rep.Counts["broken-tool"] != 0 {
		t.Errorf("no tools folder must raise no tool findings: %v", rep.Counts)
	}
	if refs := toolRefs("see tools/a.sh. and `knowledge/tools/b-c_1.py`, not https://x/tools/z"); len(refs) != 2 || refs[0] != "a.sh" || refs[1] != "b-c_1.py" {
		t.Errorf("toolRefs = %v", refs)
	}
}

// `supersede` gives the rewritten lesson a NEW id, and the bodies that linked to the old
// one go on naming the old one. Following such a link returns nothing — quietly — and the
// reader takes the silence for "I have already read this". On this machine 38 of 524
// entries carried one, and one lesson was referenced by six entries and reachable from
// none of them until somebody noticed it was missing from the base.
//
// The successor was never lost: every supersede records it, and the linter has been
// computing it all along in order to SAY the link is stale. These pin that it is now USED.
// THE SHAPE A REAL BASE WRITES: the body names the bare slug while the ledger records the
// full `topic/slug`. The first version of this fix compared the two as strings and matched
// none of the 38 on this machine, and the tests missed it because they were written with
// full ids on both sides — testing the shape I had invented, not the one the data has
// (caught by the commander re-running `knowledge lint` after the release, 2026-09-21).
func TestALinkFollowsTheEntryThatReplacedIt(t *testing.T) {
	ops := []knowledgeOp{
		{Op: knowledgeOpAdd, ID: "pitfalls/old-name", Title: "old", Body: "the lesson"},
		{Op: knowledgeOpAdd, ID: "pitfalls/referrer", Title: "ref", Body: "see [[old-name]] for why"},
		{Op: knowledgeOpSupersede, Supersedes: "pitfalls/old-name", ID: "pitfalls/new-name", Title: "new", Body: "the lesson, reworded"},
	}
	live := foldKnowledge(ops)
	var ref knowledgeOp
	for _, o := range live {
		if o.ID == "pitfalls/referrer" {
			ref = o
		}
	}
	// The FORM the author wrote is kept: a bare name stays bare, and only the name
	// changes. It reaches the successor either way; lint resolves both spellings.
	if !strings.Contains(ref.Body, "[[new-name]]") {
		t.Errorf("the bare-slug link still points at what is gone: %q", ref.Body)
	}
	if strings.Contains(ref.Body, "old-name") {
		t.Errorf("the dead id survived in the body: %q", ref.Body)
	}
}

func TestALinkFollowsTheWholeChain(t *testing.T) {
	ops := []knowledgeOp{
		{Op: knowledgeOpAdd, ID: "t/a", Title: "a", Body: "x"},
		{Op: knowledgeOpAdd, ID: "t/ref", Title: "ref", Body: "see [[a]]"},
		{Op: knowledgeOpSupersede, Supersedes: "t/a", ID: "t/b", Title: "b", Body: "x2"},
		{Op: knowledgeOpSupersede, Supersedes: "t/b", ID: "t/c", Title: "c", Body: "x3"},
	}
	for _, o := range foldKnowledge(ops) {
		if o.ID == "t/ref" && !strings.Contains(o.Body, "[[c]]") {
			t.Errorf("A→B→C did not land on C: %q", o.Body)
		}
	}
}

// Two dead entries can share a slug: the slug drops the topic AND a trailing number, so
// `pitfalls/disk-reclaim-50` and `judgment/disk-reclaim-51` are both "disk-reclaim". The
// rewrite kept one successor per slug, so which one a link was sent to depended on the
// order Go happened to walk a map in, and the same base could render differently from one
// fold to the next (found in the 2026-09-22 self-check).
//
// An exact name decides first. A slug is only a fallback, and only when it points one way;
// when it points two ways, the link is left as written and lint goes on flagging it, which
// is the honest outcome — a guess would read as a fix.
func TestASharedSlugIsResolvedByTheExactNameOrNotAtAll(t *testing.T) {
	ops := []knowledgeOp{
		{Op: knowledgeOpAdd, ID: "pitfalls/disk-reclaim-50", Title: "a", Body: "x"},
		{Op: knowledgeOpAdd, ID: "judgment/disk-reclaim-51", Title: "b", Body: "y"},
		{Op: knowledgeOpAdd, ID: "t/ref", Title: "ref",
			Body: "see [[disk-reclaim-50]], [[judgment/disk-reclaim-51]] and [[disk-reclaim]]"},
		{Op: knowledgeOpSupersede, Supersedes: "pitfalls/disk-reclaim-50", ID: "pitfalls/reclaim-a", Title: "a2", Body: "x2"},
		{Op: knowledgeOpSupersede, Supersedes: "judgment/disk-reclaim-51", ID: "judgment/reclaim-b", Title: "b2", Body: "y2"},
	}
	want := "see [[reclaim-a]], [[judgment/reclaim-b]] and [[disk-reclaim]]"
	for run := 0; run < 50; run++ {
		copied := append([]knowledgeOp(nil), ops...)
		for _, o := range foldKnowledge(copied) {
			if o.ID == "t/ref" && o.Body != want {
				t.Fatalf("fold %d rendered %q\nwant %q", run+1, o.Body, want)
			}
		}
	}
}

// A name nothing replaced is left exactly as written: an unknown one is a placeholder for
// an entry not yet written, which is a legitimate thing to put in a body.
func TestAnUnreplacedNameIsLeftAlone(t *testing.T) {
	ops := []knowledgeOp{{Op: knowledgeOpAdd, ID: "t/ref", Title: "ref", Body: "see [[t/never-written]] and [[t/also]]"}}
	got := foldKnowledge(ops)[0].Body
	if got != "see [[t/never-written]] and [[t/also]]" {
		t.Errorf("a placeholder link was rewritten: %q", got)
	}
}

// A ledger that supersedes in a circle must stop, not spin.
func TestACycleStopsRatherThanSpins(t *testing.T) {
	done := make(chan string, 1)
	go func() {
		ops := []knowledgeOp{
			{Op: knowledgeOpAdd, ID: "t/ref", Title: "ref", Body: "see [[t/a]]"},
			{Op: knowledgeOpSupersede, Supersedes: "t/a", ID: "t/b", Title: "b", Body: "x"},
			{Op: knowledgeOpSupersede, Supersedes: "t/b", ID: "t/a", Title: "a", Body: "y"},
		}
		for _, o := range foldKnowledge(ops) {
			if o.ID == "t/ref" {
				done <- o.Body
				return
			}
		}
		done <- ""
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("a supersede cycle hung the fold")
	}
}

// The lint's own tally is the observable proof: with the successor applied there is
// nothing stale left to report.
func TestNoOutdatedLinksSurviveTheFold(t *testing.T) {
	ops := []knowledgeOp{
		{Op: knowledgeOpAdd, ID: "t/a", Title: "a", Body: "x"},
		{Op: knowledgeOpAdd, ID: "t/ref", Title: "ref", Body: "see [[a]]"},
		{Op: knowledgeOpSupersede, Supersedes: "t/a", ID: "t/b", Title: "b", Body: "x2"},
	}
	if n := lintWith(ops, 0, nil).Counts["outdated-link"]; n != 0 {
		t.Errorf("outdated-link = %d, want 0 — the successor is in the ledger", n)
	}
}

// An id with a numeric tail. `slugOf` strips one for MATCHING, so using it to produce the
// bare name shortened `disk-reclaim-inventory-09-07-50` to `…-09-07`, which slugOf stripped
// again on the way back in and matched nothing: a link that had been merely stale became
// broken. One entry of 525 on the real base, and only a real base had it.
func TestANumericTailSurvivesTheRewrite(t *testing.T) {
	ops := []knowledgeOp{
		{Op: knowledgeOpAdd, ID: "environment/disk-reclaim-inventory-2026-09-05", Title: "old", Body: "x"},
		{Op: knowledgeOpSupersede, Supersedes: "environment/disk-reclaim-inventory-2026-09-05",
			ID: "environment/disk-reclaim-inventory-09-07-50", Title: "new", Body: "y"},
		{Op: knowledgeOpAdd, ID: "pitfalls/ref", Title: "ref", Body: "see [[disk-reclaim-inventory-2026-09-05]] twice: [[disk-reclaim-inventory-2026-09-05]]"},
	}
	for _, o := range foldKnowledge(ops) {
		if o.ID != "pitfalls/ref" {
			continue
		}
		if !strings.Contains(o.Body, "[[disk-reclaim-inventory-09-07-50]]") {
			t.Errorf("the numeric tail was eaten: %q", o.Body)
		}
	}
	// And the rewritten link resolves, which is the part that actually matters: it must
	// not trade "stale" for "broken".
	rep := lintWith(ops, 0, nil)
	if n := rep.Counts["broken-link"]; n != 0 {
		t.Errorf("broken-link = %d, want 0 — the rewrite made a resolvable link unresolvable", n)
	}
	if n := rep.Counts["outdated-link"]; n != 0 {
		t.Errorf("outdated-link = %d, want 0", n)
	}
}

func TestLintIndexedLinkAndNearDuplicateParity(t *testing.T) {
	ops := []knowledgeOp{
		{V: 2, Op: knowledgeOpAdd, ID: "pitfalls/alpha", Topic: "pitfalls", Title: "wrangler deploy tls reset office", Body: "retry once see [[missing-one]] and [[dup-slug]]", At: 1, Kind: KindPitfalls},
		{V: 2, Op: knowledgeOpAdd, ID: "pitfalls/beta", Topic: "pitfalls", Title: "wrangler deploy tls reset office", Body: "retry once after checking proxy", At: 2, Kind: KindPitfalls},
		{V: 2, Op: knowledgeOpAdd, ID: "workflows/dup-slug", Topic: "workflows", Title: "unrelated workflow checklist item", Body: "verify artifacts before tagging releases", At: 3, Kind: KindHowto},
		{V: 2, Op: knowledgeOpAdd, ID: "pitfalls/dup-slug", Topic: "pitfalls", Title: "unrelated database lock contention", Body: "inspect vacuum thresholds and idle transactions carefully", At: 4, Kind: KindPitfalls},
	}
	rep := lintWith(ops, 100, nil)
	if got := findings(rep, "broken-link"); len(got) != 1 || !strings.Contains(got[0].Detail, "[[missing-one]]") {
		t.Fatalf("broken-link = %+v, want [[missing-one]]", got)
	}
	if got := findings(rep, "ambiguous-link"); len(got) != 1 || !strings.Contains(got[0].Detail, "[[dup-slug]]") {
		t.Fatalf("ambiguous-link = %+v, want [[dup-slug]]", got)
	}
	dups := findings(rep, "near-duplicate")
	if len(dups) != 1 || dups[0].ID != "pitfalls/alpha" || !strings.Contains(dups[0].Detail, "pitfalls/beta") {
		t.Fatalf("near-duplicate = %+v, want pitfalls/alpha ~ pitfalls/beta", dups)
	}
}

func TestLintFlagsOversizedCarriers(t *testing.T) {
	asHQ(t)
	// Below budget: no carrier-budget findings.
	if err := os.WriteFile(LocalPath(), []byte("# Local\n\nsmall charter\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := Lint(100)
	if err != nil {
		t.Fatalf("Lint failed: %v", err)
	}
	if got := findings(rep, "carrier-budget"); len(got) != 0 {
		t.Fatalf("small LOCAL.md should not trigger carrier-budget: %+v", got)
	}

	// Exceeding 24 KiB on LOCAL.md and machine.md triggers review findings for both.
	big := strings.Repeat("standing rule line exceeding always-loaded charter budget\n", 600)
	if err := os.WriteFile(LocalPath(), []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(MachinePath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(MachinePath(), []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err = Lint(100)
	if err != nil {
		t.Fatalf("Lint oversized failed: %v", err)
	}
	got := findings(rep, "carrier-budget")
	if len(got) != 2 {
		t.Fatalf("want 2 carrier-budget findings (LOCAL.md + machine.md), got %+v", got)
	}
	for _, f := range got {
		if f.Severity != "review" {
			t.Errorf("carrier-budget severity = %q, want review", f.Severity)
		}
	}
}

func TestLintEscalationDueAndMonolingualExemption(t *testing.T) {
	ops := []knowledgeOp{
		{V: 2, Op: knowledgeOpAdd, ID: "pitfalls/recurring-unpromoted", Topic: "pitfalls", Kind: KindPitfalls, Title: "Recurring unpromoted pitfall", Body: "happens repeatedly", Hits: 3, At: 1, Lang: "en"},
		{V: 2, Op: knowledgeOpAdd, ID: "pitfalls/recurring-promoted", Topic: "pitfalls", Kind: KindPitfalls, Title: "Recurring promoted pitfall", Body: "still happening", Hits: 6, Audience: AudienceMachine, At: 2, Lang: "en"},
		{V: 2, Op: knowledgeOpAdd, ID: "accounts/my-login", Topic: "accounts", Kind: KindFacts, Title: "My login username", Body: "user=demo", At: 3, Lang: "en"},
		{V: 2, Op: knowledgeOpAdd, ID: "environment/private-host", Topic: "environment", Kind: KindFacts, Title: "Private host ip", Body: "", BodyEnc: "age-b64:abc", Sensitive: true, At: 4, Lang: "en"},
	}
	rep := lintWith(ops, 100, nil)
	esc := findings(rep, "escalation-due")
	if len(esc) != 2 {
		t.Fatalf("escalation-due = %+v, want 2 findings", esc)
	}
	for _, f := range esc {
		if f.Severity != "review" {
			t.Errorf("escalation-due severity = %q, want review", f.Severity)
		}
	}
	mono := findings(rep, "monolingual")
	for _, f := range mono {
		if f.ID == "accounts/my-login" || f.ID == "environment/private-host" {
			t.Errorf("accounts/sensitive entry must be exempt from monolingual: %+v", f)
		}
	}
}

func TestLintCLIAggregatesBacklogUnlessDetail(t *testing.T) {
	asHQ(t)
	if err := knowledgeAdd([]string{"--topic", "pitfalls", "--title", "standalone backlog item", "--lang", "en"}); err != nil {
		t.Fatal(err)
	}
	id := "pitfalls/" + Slug("standalone backlog item")
	if err := knowledgeHit([]string{id, "--n", "3"}); err != nil {
		t.Fatal(err)
	}

	compactOut := captureStdout(t, func() {
		if rc := CmdKnowledge([]string{"lint"}); rc != 0 {
			t.Fatalf("lint rc=%d", rc)
		}
	})
	if !strings.Contains(compactOut, "escalation-due") {
		t.Fatalf("default lint must still show escalation-due:\n%s", compactOut)
	}
	if !strings.Contains(compactOut, "--detail") {
		t.Fatalf("default lint must summarize backlog with --detail hint:\n%s", compactOut)
	}
	if strings.Contains(compactOut, "standalone entry with no [[link]]") {
		t.Fatalf("default lint should not print per-entry orphan line:\n%s", compactOut)
	}

	detailOut := captureStdout(t, func() {
		if rc := CmdKnowledge([]string{"lint", "--detail"}); rc != 0 {
			t.Fatalf("lint --detail rc=%d", rc)
		}
	})
	if !strings.Contains(detailOut, "standalone entry with no [[link]]") {
		t.Fatalf("lint --detail must expand orphan lines:\n%s", detailOut)
	}
}
