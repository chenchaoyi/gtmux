package knowledge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/events"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func knowledgeAudits(t *testing.T) []string {
	t.Helper()
	recs, _ := events.ReadSince(0)
	var out []string
	for _, r := range recs {
		if r.Event == events.AuditEventKnowledge {
			out = append(out, r.Summary)
		}
	}
	return out
}

// The role gate: a worker's directory cannot write knowledge; the read side is open.
func TestKnowledgeMutationsRefusedOutsideHQHome(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	if rc := CmdKnowledge([]string{"add", "--topic", "pitfalls", "--title", "x"}); rc == 0 {
		t.Fatal("add outside the HQ home must refuse")
	}
	if _, err := os.Stat(knowledgeLedgerPath()); !os.IsNotExist(err) {
		t.Fatal("a refused mutation must write nothing")
	}
	if rc := CmdKnowledge([]string{"list"}); rc != 0 {
		t.Fatal("list is read-only and open to anyone")
	}
}

// The full verb chain: add → supersede → retire, each journaled, the render kept current.
func TestKnowledgeVerbChain(t *testing.T) {
	asHQ(t)
	if rc := CmdKnowledge([]string{"add", "--topic", "pitfalls",
		"--title", "wrangler TLS-resets from the office"}); rc != 0 {
		t.Fatal("add failed")
	}
	// The render exists, is marked, and carries the entry.
	b, err := os.ReadFile(topicPath("pitfalls"))
	if err != nil || !strings.HasPrefix(string(b), knowledgeRenderMarker) ||
		!strings.Contains(string(b), "wrangler TLS-resets") {
		t.Fatalf("render missing or wrong after add: %v\n%s", err, b)
	}
	// A same-title re-add collides loudly and appends nothing.
	before, _ := readKnowledgeOps()
	if rc := CmdKnowledge([]string{"add", "--topic", "pitfalls",
		"--title", "wrangler TLS-resets from the office"}); rc == 0 {
		t.Fatal("an id collision must refuse")
	}
	if after, _ := readKnowledgeOps(); len(after) != len(before) {
		t.Fatal("a refused add appended to the ledger")
	}

	id := "pitfalls/" + Slug("wrangler TLS-resets from the office")
	if rc := CmdKnowledge([]string{"supersede", id, "--title", "office TLS resets: always retry wrangler"}); rc != 0 {
		t.Fatal("supersede failed")
	}
	newID := "pitfalls/" + Slug("office TLS resets: always retry wrangler")
	live, _ := liveKnowledge()
	if _, ok := findLive(live, id); ok {
		t.Fatal("the superseded predecessor must be dead")
	}
	if _, ok := findLive(live, newID); !ok {
		t.Fatal("the successor must be live")
	}

	// retire needs --why; with it, the entry dies and the render empties.
	if rc := CmdKnowledge([]string{"retire", newID}); rc == 0 {
		t.Fatal("retire without --why must refuse")
	}
	if rc := CmdKnowledge([]string{"retire", newID, "--why", "the office network was fixed"}); rc != 0 {
		t.Fatal("retire failed")
	}
	b, _ = os.ReadFile(topicPath("pitfalls"))
	if strings.Contains(string(b), "TLS") {
		t.Fatalf("a retired entry must leave the render:\n%s", b)
	}

	audits := knowledgeAudits(t)
	if len(audits) != 3 {
		t.Fatalf("three mutations, %d audit records: %v", len(audits), audits)
	}
	for i, want := range []string{"add " + id, "supersede " + id, "retire " + newID} {
		if !strings.Contains(audits[i], want) {
			t.Errorf("audit[%d] = %q, want ~%q", i, audits[i], want)
		}
	}
}

// --capture consumes every same-key candidate into ONE entry that inherits their
// provenance; unrelated candidates stay pending.
func TestKnowledgeAddConsumesCaptureWithProvenance(t *testing.T) {
	asHQ(t)
	key := "pitfalls/" + Slug("wrangler needs a retry")
	for i, c := range []Candidate{
		{At: 100, Topic: "pitfalls", Key: key, Lesson: "wrangler needs a retry", Pane: "%21", Seq: 6650},
		{At: 200, Topic: "pitfalls", Key: key, Lesson: "wrangler needs a retry (again)", Pane: "%30", Seq: 6800, Task: "t-9"},
		{At: 300, Topic: "workflows", Key: "workflows/other", Lesson: "unrelated", Seq: 6900},
	} {
		if err := AppendCandidate(c); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}
	if rc := CmdKnowledge([]string{"add", "--topic", "pitfalls",
		"--title", "wrangler needs a retry", "--capture", key}); rc != 0 {
		t.Fatal("add --capture failed")
	}
	live, _ := liveKnowledge()
	entry, ok := findLive(live, "pitfalls/"+Slug("wrangler needs a retry"))
	if !ok {
		t.Fatal("entry missing")
	}
	if len(entry.Seqs) != 2 || entry.Seqs[0] != 6650 || entry.Seqs[1] != 6800 {
		t.Errorf("both candidates' seqs must survive: %v", entry.Seqs)
	}
	if entry.Pane != "%30" || entry.Task != "t-9" || entry.Capture != key {
		t.Errorf("newest candidate's pane/task and the key must survive: %+v", entry)
	}
	remaining, _ := readCandidates()
	if len(remaining) != 1 || remaining[0].Key != "workflows/other" {
		t.Fatalf("unrelated candidates must stay pending: %+v", remaining)
	}
	// The render's provenance footer shows the evidence.
	b, _ := os.ReadFile(topicPath("pitfalls"))
	if !strings.Contains(string(b), "seq 6650,6800") || !strings.Contains(string(b), "capture "+key) {
		t.Fatalf("provenance must reach the render:\n%s", b)
	}
}

// dismiss retains a non-content settlement, original evidence and its reason.
func TestKnowledgeDismissLeavesATrace(t *testing.T) {
	asHQ(t)
	key := "pitfalls/noise"
	if err := AppendCandidate(Candidate{At: 100, Topic: "pitfalls", Key: key,
		Lesson: "noise", Seq: 10}); err != nil {
		t.Fatal(err)
	}
	if rc := CmdKnowledge([]string{"dismiss", "--capture", key, "--why", "one-off, not cross-cutting"}); rc != 0 {
		t.Fatal("dismiss failed")
	}
	if n := PendingCandidateCount(); n != 0 {
		t.Fatalf("candidate still pending: %d", n)
	}
	if ops, _ := readKnowledgeOps(); len(ops) != 1 || ops[0].Op != knowledgeOpDismiss || len(foldKnowledge(ops)) != 0 {
		t.Fatal("a dismissal must retain a settlement without creating live knowledge")
	}
	audits := knowledgeAudits(t)
	if len(audits) != 1 || !strings.Contains(audits[0], "dismiss "+key) ||
		!strings.Contains(audits[0], "one-off") {
		t.Fatalf("the rejection must be journaled with its reason: %v", audits)
	}
	// An unknown key errors rather than silently succeeding.
	if rc := CmdKnowledge([]string{"dismiss", "--capture", "pitfalls/nope", "--why", "x"}); rc == 0 {
		t.Fatal("dismissing an unknown key must refuse")
	}
}

// render --check is the drift gate's CLI face.
func TestKnowledgeRenderCheckCLI(t *testing.T) {
	asHQ(t)
	if rc := CmdKnowledge([]string{"add", "--topic", "workflows", "--title", "release flow"}); rc != 0 {
		t.Fatal("add failed")
	}
	if rc := CmdKnowledge([]string{"render", "--check"}); rc != 0 {
		t.Fatal("a clean tree must pass --check")
	}
	f, _ := os.OpenFile(topicPath("workflows"), os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString("- hand edit\n")
	_ = f.Close()
	if rc := CmdKnowledge([]string{"render", "--check"}); rc == 0 {
		t.Fatal("--check must fail on a hand-edited render")
	}
	if rc := CmdKnowledge([]string{"render"}); rc != 0 {
		t.Fatal("render must restore")
	}
	if rc := CmdKnowledge([]string{"render", "--check"}); rc != 0 {
		t.Fatal("restored tree must pass again")
	}
}

// The export lifecycle end to end: promote writes the brief, promotions lists it,
// land removes it and closes the loop — with every refusal on the way.
func TestKnowledgePromotionVerbChain(t *testing.T) {
	asHQ(t)
	if rc := CmdKnowledge([]string{"add", "--topic", "pitfalls",
		"--title", "goal text must ride a file, never argv"}); rc != 0 {
		t.Fatal("add failed")
	}
	id := "pitfalls/" + Slug("goal text must ride a file, never argv")

	// promote needs --why; land refuses before any promotion exists.
	if rc := CmdKnowledge([]string{"promote", id}); rc == 0 {
		t.Fatal("promote without --why must refuse")
	}
	if rc := CmdKnowledge([]string{"land", id, "--ref", "#812"}); rc == 0 {
		t.Fatal("landing a never-promoted entry must refuse")
	}

	if rc := CmdKnowledge([]string{"promote", id,
		"--why", "holds on any machine and belongs in the dispatch spec",
		"--for", "everyone"}); rc != 0 {
		t.Fatal("promote failed")
	}
	// The brief exists and carries the case + provenance + the audience's exit.
	brief, err := os.ReadFile(promotionBriefPath(knowledgeOp{ID: id}))
	if err != nil {
		t.Fatalf("brief missing: %v", err)
	}
	for _, want := range []string{"goal text must ride a file", "belongs in the dispatch spec",
		"for: everyone", "issues/new?title=", "gtmux knowledge land " + id} {
		if !strings.Contains(string(brief), want) {
			t.Errorf("brief missing %q:\n%s", want, brief)
		}
	}
	// The topic render badges the pending state.
	topic, _ := os.ReadFile(topicPath("pitfalls"))
	if !strings.Contains(string(topic), "⚑ promoted (pending)") {
		t.Errorf("topic render must badge a pending promotion:\n%s", topic)
	}
	// A second promote while pending refuses.
	if rc := CmdKnowledge([]string{"promote", id, "--why", "again"}); rc == 0 {
		t.Fatal("promoting an already-pending entry must refuse")
	}

	if rc := CmdKnowledge([]string{"land", id}); rc == 0 {
		t.Fatal("land without --ref must refuse")
	}
	e, _ := KnowledgeEntry(id)
	if rc := CmdKnowledge([]string{"land", id, "--ref", "gtmux#812", "--revision", e.Revision}); rc != 0 {
		t.Fatal("land failed")
	}
	// The brief is gone, the badge flips, the queue is clear.
	if _, err := os.Stat(promotionBriefPath(knowledgeOp{ID: id})); !os.IsNotExist(err) {
		t.Fatal("a landed promotion's brief must be removed")
	}
	topic, _ = os.ReadFile(topicPath("pitfalls"))
	if !strings.Contains(string(topic), "→ landed gtmux#812") ||
		strings.Contains(string(topic), "⚑") {
		t.Errorf("topic render must badge the landed state:\n%s", topic)
	}
	if rc := CmdKnowledge([]string{"land", id, "--ref", "again"}); rc == 0 {
		t.Fatal("landing twice must refuse — nothing is pending")
	}

	audits := knowledgeAudits(t)
	joined := strings.Join(audits, " | ")
	if !strings.Contains(joined, "promote "+id) || !strings.Contains(joined, "land "+id+" → gtmux#812") {
		t.Fatalf("both lifecycle ops must be journaled: %v", audits)
	}
}

// A pending brief is regenerated by every mutation's render pass — deleting it by
// hand cannot lose the hand-off while the promotion is still open.
func TestPromotionBriefRegeneratesOnUnrelatedMutation(t *testing.T) {
	asHQ(t)
	if rc := CmdKnowledge([]string{"add", "--topic", "pitfalls", "--title", "charter lesson"}); rc != 0 {
		t.Fatal("add failed")
	}
	id := "pitfalls/" + Slug("charter lesson")
	if rc := CmdKnowledge([]string{"promote", id, "--why", "w", "--for", AudienceHQ}); rc != 0 {
		t.Fatal("promote failed")
	}
	brief := promotionBriefPath(knowledgeOp{ID: id})
	if err := os.Remove(brief); err != nil {
		t.Fatal(err)
	}
	// An UNRELATED mutation re-renders the outbox and the brief comes back.
	if rc := CmdKnowledge([]string{"add", "--topic", "workflows", "--title", "unrelated"}); rc != 0 {
		t.Fatal("unrelated add failed")
	}
	if _, err := os.Stat(brief); err != nil {
		t.Fatalf("the pending brief must regenerate on the next render pass: %v", err)
	}
}

// The whole loop for a user's own domain (hq-open-topics): declare → capture from
// a worker cwd → accept with provenance → render with the description → echo at
// dispatch. This is the "anyone learns personalized knowledge" path, end to end.
func TestCustomTopicWholeLoop(t *testing.T) {
	asHQ(t)
	// Declaration refusals first: bad names and duplicates are loud.
	if rc := CmdKnowledge([]string{"topic", "datasets"}); rc == 0 {
		t.Fatal("topic without --desc must refuse")
	}
	if rc := CmdKnowledge([]string{"topic", "Datasets!", "--desc", "d"}); rc == 0 {
		t.Fatal("a non-slug name must refuse")
	}
	if rc := CmdKnowledge([]string{"topic", "legacy", "--desc", "d"}); rc == 0 {
		t.Fatal("a reserved name must refuse")
	}
	if rc := CmdKnowledge([]string{"topic", "datasets", "--desc", "warehouse quirks and dataset contracts"}); rc != 0 {
		t.Fatal("declaring a custom topic failed")
	}
	if rc := CmdKnowledge([]string{"topic", "datasets", "--desc", "again"}); rc == 0 {
		t.Fatal("re-declaring must refuse")
	}
	// The declaration renders immediately, with the description as the intro.
	b, err := os.ReadFile(topicPath("datasets"))
	if err != nil || !strings.Contains(string(b), "> warehouse quirks and dataset contracts") {
		t.Fatalf("a declared topic must render with its description: %v\n%s", err, b)
	}

	// A worker (any cwd) captures under the custom topic — the shared validation.
	hqHome := state.HQHome()
	t.Chdir(t.TempDir())
	if rc := CmdCapture([]string{"the etl-pipeline repo needs schema pinning", "@datasets"}, noHeader); rc != 0 {
		t.Fatal("capture under a declared topic must be accepted")
	}
	if rc := CmdCapture([]string{"whatever", "@undeclared"}, noHeader); rc == 0 {
		t.Fatal("capture under an undeclared topic must refuse")
	}
	// Capture accepts environment now too (the 5-vs-6 drift is closed).
	if rc := CmdCapture([]string{"the office network needs the proxy", "@environment"}, noHeader); rc != 0 {
		t.Fatal("capture must accept environment")
	}

	// HQ accepts the candidate; the entry lands under datasets with provenance.
	t.Chdir(hqHome)
	key := "datasets/" + Slug("the etl-pipeline repo needs schema pinning")
	if rc := CmdKnowledge([]string{"add", "--topic", "datasets",
		"--title", "the etl-pipeline repo needs schema pinning", "--capture", key}); rc != 0 {
		t.Fatal("add --capture under the custom topic failed")
	}
	b, _ = os.ReadFile(topicPath("datasets"))
	if !strings.Contains(string(b), "schema pinning") || !strings.Contains(string(b), "capture "+key) {
		t.Fatalf("the entry and its provenance must render:\n%s", b)
	}

	// The dispatch echo surfaces the custom topic by repo name.
	echo := MatchKnowledge("/Users/x/etl-pipeline", "")
	if !strings.Contains(echo, "[datasets]") || !strings.Contains(echo, "schema pinning") {
		t.Fatalf("a custom-topic lesson must echo at dispatch:\n%s", echo)
	}
	// The built-in exclusions stand: a corrections entry does not echo.
	if rc := CmdKnowledge([]string{"add", "--topic", "corrections",
		"--title", "etl-pipeline correction that must not echo"}); rc != 0 {
		t.Fatal("corrections add failed")
	}
	if echo := MatchKnowledge("/Users/x/etl-pipeline", ""); strings.Contains(echo, "must not echo") {
		t.Fatalf("corrections must stay out of the dispatch echo:\n%s", echo)
	}
}

// The brief's closing instruction is the user's destination (hq-promote-anywhere):
// a target names it; no target lists the carriers instead of mandating gtmux's repo.
// The brief closes with the AUDIENCE's exit — the one thing a person can actually do —
// and a promotion recorded with no audience (before --for was required) says so instead
// of pretending to have one.
func TestPromotionBriefClosesWithTheAudienceExit(t *testing.T) {
	asHQ(t)
	repo := t.TempDir()
	if rc := CmdKnowledge([]string{"add", "--topic", "workflows", "--title", "targeted lesson"}); rc != 0 {
		t.Fatal("add failed")
	}
	id := "workflows/" + Slug("targeted lesson")
	if rc := CmdKnowledge([]string{"promote", id, "--why", "w", "--for", "repo:" + repo}); rc != 0 {
		t.Fatal("promote failed")
	}
	b, _ := os.ReadFile(promotionBriefPath(knowledgeOp{ID: id}))
	if !strings.Contains(string(b), "for: repo:"+repo) || !strings.Contains(string(b), "Exit: gtmux writes it into "+filepath.Join(repo, "AGENTS.md")) {
		t.Fatalf("a repo brief must name the file gtmux will write:\n%s", b)
	}
	if strings.Contains(string(b), "Land it in the gtmux repo") {
		t.Fatalf("the hardcoded repo mandate must be gone:\n%s", b)
	}

	if rc := CmdKnowledge([]string{"add", "--topic", "workflows", "--title", "untargeted lesson"}); rc != 0 {
		t.Fatal("add 2 failed")
	}
	id2 := "workflows/" + Slug("untargeted lesson")
	// The CLI no longer records one (TestPromoteRefusesAMissingAudience); a ledger written
	// before it may still hold one.
	if err := commitKnowledgeOp(knowledgeOp{Op: knowledgeOpPromote, ID: id2, Topic: "workflows", At: 1, Why: "w"}, "promote "+id2); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(promotionBriefPath(knowledgeOp{ID: id2}))
	for _, want := range []string{"No audience was chosen", "withdraw " + id2, "gtmux knowledge land " + id2} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the audience-less brief must say so and still close: %q missing\n%s", want, b)
		}
	}
}

// A title with no ASCII word used to slug to the string "untagged", which failed twice
// over: every Chinese-titled entry landed on the SAME id, and once that id was live the
// next one failed with `id <topic>/untagged is a live entry` — an error about a collision,
// which sends the reader hunting for a duplicate that does not exist. Four reproductions.
func TestEntryIDRefusesATitleWithNoASCII(t *testing.T) {
	if _, err := entryID("pitfalls", "图把并行画成了顺序"); err == nil {
		t.Fatal("a Chinese-only title still produced an id")
	} else {
		// The message has to carry the convention, at the moment it is needed.
		if !strings.Contains(err.Error(), "ascii-slug") {
			t.Errorf("the error does not say what to write instead: %v", err)
		}
		if !strings.Contains(err.Error(), "图把并行画成了顺序") {
			t.Errorf("the error does not echo the title back: %v", err)
		}
	}
	// The shape the base already uses works.
	got, err := entryID("pitfalls", "parallel-rendered-as-sequential: 图把并行画成了顺序")
	if err != nil {
		t.Fatalf("the conventional shape was refused: %v", err)
	}
	if got != "pitfalls/parallel-rendered-as-sequential" {
		t.Errorf("id = %q", got)
	}
}

// East of UTC, everything filed between local midnight and 08:00 was stamped with
// YESTERDAY, silently — and the stamp is what a reader consults to tell two entries apart
// in time, so it is a live criterion answering wrong, not a cosmetic slip.
func TestEntryStampIsLocalNotUTC(t *testing.T) {
	// 02:19 local on 2026-09-01 in a zone 8 hours east of UTC: 18:19 UTC on 08-31.
	east := time.FixedZone("CST", 8*3600)
	local := time.Date(2026, 9, 1, 2, 19, 0, 0, east)
	if got := local.UTC().Format("2006-01-02"); got != "2026-08-31" {
		t.Fatalf("precondition: UTC renders %s", got)
	}
	// stampDate uses the host zone; assert the property that matters rather than a
	// literal, so this test is not itself timezone-dependent.
	if got := stampDate(local.Unix()); got != local.In(time.Local).Format("2006-01-02") {
		t.Errorf("stampDate = %s, want the local date %s", got, local.In(time.Local).Format("2006-01-02"))
	}
}

// Same-family candidates are ONE lesson: --capture takes several keys (repeated or
// comma-separated) so the entry inherits every provenance, instead of one accepted
// and ten dismissed with their provenance scattered across dismissal records (HQ's
// own measurement on the first mined batch, 2026-09-12: 11 keys, 5 projects).
func TestKnowledgeAddConsumesSeveralKeysAsOneLesson(t *testing.T) {
	asHQ(t)
	for i, c := range []Candidate{
		{At: 100, Topic: "corrections", Key: "corrections/mined-a1", Lesson: "check before you claim", Seq: 10, Source: "transcript", Project: "p1"},
		{At: 200, Topic: "corrections", Key: "corrections/mined-b2", Lesson: "you said done, it was not", Seq: 20, Source: "transcript", Project: "p2"},
		{At: 300, Topic: "corrections", Key: "corrections/mined-c3", Lesson: "did you even run it", Seq: 30, Source: "transcript", Project: "p3"},
		{At: 400, Topic: "workflows", Key: "workflows/other", Lesson: "unrelated", Seq: 40},
	} {
		if err := AppendCandidate(c); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}
	// A typo in ANY key fails before anything is consumed.
	if rc := CmdKnowledge([]string{"add", "--topic", "corrections", "--title", "verify before claiming done",
		"--capture", "corrections/mined-a1,corrections/mined-zz"}); rc == 0 {
		t.Fatal("an unknown key must fail the whole call")
	}
	if n := PendingCandidateCount(); n != 4 {
		t.Fatalf("a failed call must consume nothing, %d left", n)
	}
	if rc := CmdKnowledge([]string{"add", "--topic", "corrections", "--title", "verify before claiming done",
		"--capture", "corrections/mined-a1,corrections/mined-b2", "--capture", "corrections/mined-c3"}); rc != 0 {
		t.Fatal("add with several keys failed")
	}
	live, _ := liveKnowledge()
	entry, ok := findLive(live, "corrections/"+Slug("verify before claiming done"))
	if !ok {
		t.Fatal("entry missing")
	}
	if len(entry.Seqs) != 3 || entry.Capture != "corrections/mined-a1,corrections/mined-b2,corrections/mined-c3" {
		t.Fatalf("all three provenances must land on the one entry: %+v", entry)
	}
	remaining, _ := readCandidates()
	if len(remaining) != 1 || remaining[0].Key != "workflows/other" {
		t.Fatalf("unrelated candidates must stay pending: %+v", remaining)
	}
	// dismiss takes several keys the same way.
	for _, k := range []string{"pitfalls/n1", "pitfalls/n2"} {
		_ = AppendCandidate(Candidate{At: 500, Topic: "pitfalls", Key: k, Lesson: k, Seq: 50})
	}
	if rc := CmdKnowledge([]string{"dismiss", "--capture", "pitfalls/n1,pitfalls/n2", "--why", "echoes of one line"}); rc != 0 {
		t.Fatal("dismiss with several keys failed")
	}
	if n := PendingCandidateCount(); n != 1 {
		t.Fatalf("both dismissed, %d left", n)
	}
}

// The error for a verb that does not exist names the ones that do — the list in the
// message must therefore stay level with the switch that dispatches them.
func TestTheErrorNamesEveryVerb(t *testing.T) {
	src, err := os.ReadFile("knowledgecmd.go")
	if err != nil {
		t.Fatalf("read knowledgecmd.go: %v", err)
	}
	s := string(src)
	i := strings.Index(s, "\tverb, rest := args[0], args[1:]")
	if i < 0 {
		t.Fatal("CmdKnowledge no longer has the dispatch this test reads")
	}
	body := s[i:]
	if j := strings.Index(body, "\n\t}\n"); j > 0 {
		body = body[:j]
	}
	listed := map[string]bool{}
	for _, v := range knowledgeVerbs {
		listed[v] = true
	}
	// Aliases and the help flags are not verbs anyone needs listed.
	skip := map[string]bool{"-h": true, "--help": true, "neighbors": true}
	for _, m := range regexp.MustCompile(`case "([a-z-]+)"(?:, "([a-z-]+)")?:`).FindAllStringSubmatch(body, -1) {
		for _, v := range m[1:] {
			if v == "" || skip[v] {
				continue
			}
			if !listed[v] {
				t.Errorf("`gtmux knowledge %s` runs but the unknown-verb error never names it", v)
			}
		}
	}
}

// %12, 2026-10-06: `promote` without --for succeeded and wrote a brief with no exit, though
// the spec requires --for and phase 5 has shipped. It is refused before anything is
// written; the free-text --target stays refused too, and a proper --for still works.
func TestPromoteRefusesAMissingAudience(t *testing.T) {
	asHQ(t)
	if rc := CmdKnowledge([]string{"add", "--topic", "workflows", "--title", "audience lesson"}); rc != 0 {
		t.Fatal("add failed")
	}
	id := "workflows/" + Slug("audience lesson")
	before, err := os.ReadFile(knowledgeLedgerPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"promote", id, "--why", "w"},
		{"promote", id, "--why", "w", "--target", "AGENTS.md"},
	} {
		if rc := CmdKnowledge(args); rc == 0 {
			t.Errorf("%v succeeded", args)
		}
		if after, _ := os.ReadFile(knowledgeLedgerPath()); string(after) != string(before) {
			t.Fatalf("%v changed the ledger", args)
		}
		if _, err := os.Stat(promotionBriefPath(knowledgeOp{ID: id})); !os.IsNotExist(err) {
			t.Fatalf("%v wrote a brief", args)
		}
	}
	if rc := CmdKnowledge([]string{"promote", id, "--why", "w", "--for", AudienceHQ}); rc != 0 {
		t.Fatal("promote --for hq failed")
	}
	if _, err := os.Stat(promotionBriefPath(knowledgeOp{ID: id})); err != nil {
		t.Fatalf("promote --for hq wrote no brief: %v", err)
	}
}

// A reason or a ref of only whitespace is none. withdraw refused one; promote, retire,
// land and dismiss took it and wrote it to the ledger as the record of why. The HTTP door
// calls KnowledgeLand / KnowledgeRetire directly, so they refuse it too. Each refusal is
// checked on its own, against its own before-and-after ledger, so a control against the
// old code reports every one of them.
func TestABlankReasonIsNoReason(t *testing.T) {
	asHQ(t)
	for _, title := range []string{"blank reason lesson", "blank ref lesson"} {
		if rc := CmdKnowledge([]string{"add", "--topic", "workflows", "--title", title}); rc != 0 {
			t.Fatal("add failed")
		}
	}
	id := "workflows/" + Slug("blank reason lesson")
	pending := "workflows/" + Slug("blank ref lesson")
	if rc := CmdKnowledge([]string{"promote", pending, "--why", "w", "--for", AudienceHQ}); rc != 0 {
		t.Fatal("promote failed")
	}
	key := "pitfalls/blank-reason"
	if err := AppendCandidate(Candidate{At: 100, Topic: "pitfalls", Key: key, Lesson: "noise", Seq: 10}); err != nil {
		t.Fatal(err)
	}
	ledger := func() string { b, _ := os.ReadFile(knowledgeLedgerPath()); return string(b) }
	refused := func(what string, took func() bool) {
		t.Helper()
		before := ledger()
		if took() {
			t.Errorf("%s: a blank value was taken", what)
		}
		if ledger() != before {
			t.Errorf("%s changed the ledger", what)
		}
	}
	refused("promote --why blank", func() bool {
		return CmdKnowledge([]string{"promote", id, "--why", "   ", "--for", AudienceHQ}) == 0
	})
	// The HTTP door's own calls first, while the entries are still in the state they need.
	refused("KnowledgeRetire blank", func() bool { return KnowledgeRetire(id, "  ") == nil })
	refused("KnowledgeLand blank", func() bool { return KnowledgeLand(pending, " \t", "") == nil })
	refused("retire --why blank", func() bool { return CmdKnowledge([]string{"retire", id, "--why", "\t"}) == 0 })
	refused("dismiss --why blank", func() bool {
		return CmdKnowledge([]string{"dismiss", "--capture", key, "--why", " "}) == 0
	})
	// A blank --ref is refused, not treated as absent: absent would carry the entry into
	// LOCAL.md, which is not what someone typing --ref asked for.
	refused("land --ref blank", func() bool { return CmdKnowledge([]string{"land", pending, "--ref", "  "}) == 0 })
	// An EMPTY --ref too, in both spellings: it used to read as no --ref at all and carry
	// the entry into LOCAL.md (%12, review of 6655742d).
	refused("land --ref empty", func() bool { return CmdKnowledge([]string{"land", pending, "--ref", ""}) == 0 })
	refused("land --ref= empty", func() bool { return CmdKnowledge([]string{"land", pending, "--ref="}) == 0 })
	refused("withdraw --why blank", func() bool {
		return CmdKnowledge([]string{"withdraw", pending, "--why", " "}) == 0
	})
	if PendingCandidateCount() != 1 {
		t.Error("a blank dismiss consumed the candidate")
	}
	if _, err := os.Stat(promotionBriefPath(knowledgeOp{ID: pending})); err != nil {
		t.Errorf("the pending brief went away: %v", err)
	}
	if b, err := os.ReadFile(LocalPath()); err == nil && strings.Contains(string(b), "blank ref lesson") {
		t.Error("a blank or empty --ref carried the entry into LOCAL.md")
	}
}

func TestKnowledgeAddAndSupersedeScopedMemoryRule(t *testing.T) {
	asHQ(t)
	if err := knowledgeAdd([]string{
		"--topic", "pitfalls",
		"--title", "scoped release guard",
		"--scope", "project",
		"--project", "/repo/alpha",
		"--summary", "Always preserve regional access policy.",
		"--actions", "release,deploy",
	}); err != nil {
		t.Fatalf("scoped add failed: %v", err)
	}
	id := "pitfalls/" + Slug("scoped release guard")
	resA, err := Consult(ConsultRequest{Action: "release", Project: "/repo/alpha"})
	if err != nil || len(resA.Items) != 1 || resA.Items[0].ID != id {
		t.Fatalf("expected scoped rule for /repo/alpha, got %+v %v", resA, err)
	}
	resB, err := Consult(ConsultRequest{Action: "release", Project: "/repo/beta"})
	if err != nil || len(resB.Items) != 0 {
		t.Fatalf("scoped rule must not match /repo/beta, got %+v %v", resB, err)
	}
	// Supersede inherits project scope when --scope is omitted and updates summary/actions.
	if err := knowledgeSupersede([]string{
		id,
		"--title", "scoped release guard v2",
		"--summary", "Check regional rules and tag before publish.",
		"--actions", "release",
	}); err != nil {
		t.Fatalf("scoped supersede failed: %v", err)
	}
	id2 := "pitfalls/" + Slug("scoped release guard v2")
	resA2, err := Consult(ConsultRequest{Action: "release", Project: "/repo/alpha"})
	if err != nil || len(resA2.Items) != 1 || resA2.Items[0].ID != id2 {
		t.Fatalf("superseded rule should retain /repo/alpha scope, got %+v %v", resA2, err)
	}
	if !strings.Contains(resA2.Items[0].Card, "Check regional rules and tag before publish.") {
		t.Fatalf("updated summary missing from card: %s", resA2.Items[0].Card)
	}
}

func TestKnowledgeMutationsAcceptHQSubtree(t *testing.T) {
	asHQ(t)
	notesDir := filepath.Join(state.HQHome(), "notes")
	if err := os.MkdirAll(notesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(notesDir)
	if rc := CmdKnowledge([]string{"add", "--topic", "pitfalls", "--title", "written from hq notes"}); rc != 0 {
		t.Fatalf("write from HQ subdirectory should succeed, got rc=%d", rc)
	}
	// Writing from outside HQ must still be refused.
	t.Chdir(t.TempDir())
	if rc := CmdKnowledge([]string{"add", "--topic", "pitfalls", "--title", "written from outside hq"}); rc == 0 {
		t.Fatal("write from outside HQ home must still be refused")
	}
}

func TestKnowledgeListSummaryOmitsBodiesPreservesRevision(t *testing.T) {
	asHQ(t)
	writeOps(t, knowledgeOp{
		V:     2,
		Op:    knowledgeOpAdd,
		ID:    "pitfalls/summary-check",
		Topic: "pitfalls",
		Title: "summary check entry",
		Body:  "this full body must not appear in summary mode",
		Alt:   &altHalf{Lang: "zh", Title: "摘要检查条目", Body: "完整中文正文不应出现在摘要模式"},
		Sources: []Candidate{{
			ID:     "cand-1",
			Key:    "pitfalls/summary-check",
			Lesson: "captured evidence",
		}},
		At:   100,
		Seq:  1,
		Kind: KindPitfalls,
		Lang: "en",
	})
	full, ok := KnowledgeEntry("pitfalls/summary-check")
	if !ok {
		t.Fatal("full entry missing")
	}
	out := captureStdout(t, func() {
		if rc := CmdKnowledge([]string{"list", "--summary", "--json"}); rc != 0 {
			t.Fatalf("list --summary --json failed with rc=%d", rc)
		}
	})
	if strings.Contains(out, "this full body must not appear") || strings.Contains(out, "完整中文正文") || strings.Contains(out, `"sources"`) {
		t.Fatalf("summary output leaked body or sources: %s", out)
	}
	var rows []entryRead
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("decode summary json: %v\n%s", err, out)
	}
	if len(rows) != 1 || rows[0].ID != "pitfalls/summary-check" {
		t.Fatalf("unexpected rows: %+v", rows)
	}
	if rows[0].Revision != full.Revision {
		t.Fatalf("summary revision = %q, want full revision %q", rows[0].Revision, full.Revision)
	}
	if rows[0].Alt == nil || rows[0].Alt.Title != "摘要检查条目" || rows[0].Alt.Body != "" {
		t.Fatalf("summary alt should keep title and omit body: %+v", rows[0].Alt)
	}
}

func TestKnowledgeCompactPrunesSettledCandidates(t *testing.T) {
	asHQ(t)
	if err := AppendCandidate(Candidate{At: 100, Topic: "pitfalls", Key: "pitfalls/settled-one", Lesson: "settled lesson", Seq: 10}); err != nil {
		t.Fatal(err)
	}
	if err := AppendCandidate(Candidate{At: 101, Topic: "pitfalls", Key: "pitfalls/pending-one", Lesson: "pending lesson", Seq: 11}); err != nil {
		t.Fatal(err)
	}
	if rc := CmdKnowledge([]string{"dismiss", "--capture", "pitfalls/settled-one", "--why", "already covered"}); rc != 0 {
		t.Fatalf("dismiss rc=%d", rc)
	}
	before, _ := readCandidateSources()
	if len(before) != 2 {
		t.Fatalf("before compact raw spool = %d, want 2", len(before))
	}
	if rc := CmdKnowledge([]string{"compact"}); rc != 0 {
		t.Fatalf("compact rc=%d", rc)
	}
	after, _ := readCandidateSources()
	if len(after) != 1 || after[0].Key != "pitfalls/pending-one" {
		t.Fatalf("after compact raw spool = %+v, want only pending-one", after)
	}
	pending, _ := readCandidates()
	if len(pending) != 1 || pending[0].Key != "pitfalls/pending-one" {
		t.Fatalf("after compact pending view = %+v, want only pending-one", pending)
	}
}
