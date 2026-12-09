package knowledge

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cardFixture(id, scope string) knowledgeOp {
	return knowledgeOp{Op: knowledgeOpAdd, ID: "pitfalls/" + id, Topic: "pitfalls", Title: "Preserve release access policy", Body: "Release evidence", Memory: &MemoryRule{Actions: []string{"release"}, Summary: "Check the current access policy before publication.", Exceptions: []string{"Change audience only with explicit user instruction."}, Scope: scope, Confidence: "supported", Evidence: []string{"synthetic:test"}, ReviewAfter: 200}}
}

func TestConsultScopeVersionAndEvidenceBoundaries(t *testing.T) {
	cases := []struct {
		name   string
		change func(*knowledgeOp)
		req    ConsultRequest
		want   int
	}{
		{"local", func(e *knowledgeOp) {}, ConsultRequest{Action: "release"}, 1},
		{"global", func(e *knowledgeOp) { e.Memory.Scope = "global" }, ConsultRequest{Action: "release"}, 1},
		{"reported", func(e *knowledgeOp) { e.Memory.Confidence = "reported" }, ConsultRequest{Action: "release"}, 1},
		{"contested", func(e *knowledgeOp) { e.Memory.Confidence = "contested" }, ConsultRequest{Action: "release"}, 0},
		{"unknown scope", func(e *knowledgeOp) { e.Memory.Scope = "magic" }, ConsultRequest{Action: "release"}, 0},
		{"HQ match", func(e *knowledgeOp) { e.Memory.Scope = "hq" }, ConsultRequest{Action: "release", Role: "hq"}, 1},
		{"legacy unscoped", func(e *knowledgeOp) { e.Memory = nil }, ConsultRequest{Action: "release"}, 0},
		{"legacy machine", func(e *knowledgeOp) { e.Memory = nil; e.Audience = AudienceMachine }, ConsultRequest{Query: "preserve release access policy"}, 1},
		{"accounts", func(e *knowledgeOp) { e.Topic = "accounts" }, ConsultRequest{Action: "release"}, 0},
		{"version changed", func(e *knowledgeOp) { e.Memory.ToolVersions = map[string]string{"tool": "2"} }, ConsultRequest{Action: "release", Tools: map[string]string{"tool": "3"}}, 0},
		{"private", func(e *knowledgeOp) { e.Sensitive = true }, ConsultRequest{Action: "release"}, 0},
		{"hypothesis", func(e *knowledgeOp) { e.Status = StatusHypothesis }, ConsultRequest{Action: "release"}, 0},
		{"unknown confidence", func(e *knowledgeOp) { e.Memory.Confidence = "magic" }, ConsultRequest{Action: "release"}, 0},
		{"tentative", func(e *knowledgeOp) { e.Memory.Confidence = "tentative" }, ConsultRequest{Action: "release"}, 0},
		{"review due", func(e *knowledgeOp) { e.Memory.ReviewAfter = 100 }, ConsultRequest{Action: "release"}, 0},
		{"project mismatch", func(e *knowledgeOp) { e.Memory.Scope = "project"; e.Memory.Project = "/project/a" }, ConsultRequest{Action: "release", Project: "/project/b"}, 0},
		{"project match", func(e *knowledgeOp) { e.Memory.Scope = "project"; e.Memory.Project = "/project/a" }, ConsultRequest{Action: "release", Project: "/project/a"}, 1},
		{"HQ only", func(e *knowledgeOp) { e.Memory.Scope = "hq" }, ConsultRequest{Action: "release", Role: "worker"}, 0},
		{"version missing", func(e *knowledgeOp) { e.Memory.ToolVersions = map[string]string{"tool": "2"} }, ConsultRequest{Action: "release"}, 0},
		{"version match", func(e *knowledgeOp) { e.Memory.ToolVersions = map[string]string{"tool": "2"} }, ConsultRequest{Action: "release", Tools: map[string]string{"tool": "2"}}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := cardFixture("release", "local")
			tc.change(&e)
			before, _ := json.Marshal(e)
			r, err := consultEntries([]knowledgeOp{e}, tc.req, 100)
			if err != nil || len(r.Items) != tc.want {
				t.Fatalf("got %+v %v", r, err)
			}
			after, _ := json.Marshal(e)
			if !bytes.Equal(before, after) {
				t.Fatal("consult changed entry")
			}
		})
	}
}

func TestConsultWholeCardsProtectedOverflowAndNegativeQuery(t *testing.T) {
	e := cardFixture("release", "local")
	e.Memory.ProtectedReason = "user access correction"
	r, err := consultEntries([]knowledgeOp{e}, ConsultRequest{Action: "release", TokenBudget: 1}, 100)
	if err != nil || len(r.Items) != 0 || len(r.MissingRequired) != 1 {
		t.Fatalf("silent truncation: %+v %v", r, err)
	}
	r, err = consultEntries([]knowledgeOp{e}, ConsultRequest{Action: "release"}, 100)
	if err != nil || len(r.Items) != 1 || !strings.Contains(r.Items[0].Card, "explicit user instruction") {
		t.Fatalf("exception lost: %+v %v", r, err)
	}
	r, err = consultEntries([]knowledgeOp{e}, ConsultRequest{Query: "write a birthday poem"}, 100)
	if err != nil || len(r.Items) != 0 {
		t.Fatalf("irrelevant injection: %+v %v", r, err)
	}
	e.Memory.ReviewAfter = 50
	r, err = consultEntries([]knowledgeOp{e}, ConsultRequest{Action: "release"}, 100)
	if err != nil || len(r.Items) != 0 || len(r.MissingRequired) != 1 {
		t.Fatalf("silently lost stale protected rule: %+v %v", r, err)
	}
	e.Memory = nil
	e.Provenance = ProvCorrection
	e.Audience = AudienceMachine
	r, err = consultEntries([]knowledgeOp{e}, ConsultRequest{Query: "preserve release access policy", TokenBudget: 1}, 100)
	if err != nil || len(r.MissingRequired) != 1 {
		t.Fatalf("legacy protection disappeared under budget: %+v %v", r, err)
	}
}

func TestConsultCompactLegacyCardsPreserveStructuredExceptions(t *testing.T) {
	longBody := strings.Repeat("详细排障背景和长日志细节说明，包含大量历史上下文。", 150) // > 3,000 runes
	legacy := knowledgeOp{
		Op:       knowledgeOpAdd,
		ID:       "pitfalls/long-legacy-release",
		Topic:    "pitfalls",
		Title:    "Legacy release access rule",
		Body:     longBody,
		Audience: AudienceMachine,
	}
	r, err := consultEntries([]knowledgeOp{legacy}, ConsultRequest{Query: "legacy release access rule"}, 100)
	if err != nil {
		t.Fatalf("consult error: %v", err)
	}
	if len(r.Items) != 1 {
		t.Fatalf("long legacy entry should fit within default 1200 budget, got %+v", r)
	}
	if !strings.Contains(r.Items[0].Card, "gtmux knowledge show pitfalls/long-legacy-release") {
		t.Fatalf("compact legacy card must point to gtmux knowledge show: %s", r.Items[0].Card)
	}
	if r.Items[0].EstimatedTokens > 400 {
		t.Fatalf("compact legacy card should stay compact, got %d tokens", r.Items[0].EstimatedTokens)
	}

	// Structured MemoryRule cards with exceptions must remain untruncated.
	structured := cardFixture("structured-release", "local")
	structured.Memory.Exceptions = []string{"Exception A: explicit commander override with ticket ID."}
	r2, err := consultEntries([]knowledgeOp{structured}, ConsultRequest{Action: "release"}, 100)
	if err != nil || len(r2.Items) != 1 {
		t.Fatalf("structured consult failed: %+v %v", r2, err)
	}
	if !strings.Contains(r2.Items[0].Card, "Exception A: explicit commander override with ticket ID.") {
		t.Fatalf("structured exception was truncated or dropped: %s", r2.Items[0].Card)
	}
}

func TestConsultSurfacesSelfBuiltToolsAndBoostsHowto(t *testing.T) {
	toolHowto := knowledgeOp{
		Op:    knowledgeOpAdd,
		ID:    "workflows/disk-triage-tool",
		Topic: "workflows",
		Kind:  KindHowto,
		Title: "Run disk triage script before reclaiming space",
		Body:  "Before cleaning caches, run tools/sys-disk-triage.sh to inspect disk pressure.",
		Lang:  "en",
	}
	genericNote := knowledgeOp{
		Op:       knowledgeOpAdd,
		ID:       "pitfalls/disk-triage-note",
		Topic:    "pitfalls",
		Kind:     KindPitfalls,
		Title:    "Disk triage pressure warning",
		Body:     "Disk pressure grows when caches accumulate during builds.",
		Audience: AudienceMachine,
		Lang:     "en",
	}
	res, err := consultEntries([]knowledgeOp{genericNote, toolHowto}, ConsultRequest{
		Query:  "diagnose disk triage pressure script",
		Action: "diagnose",
		Role:   "hq",
	}, 100)
	if err != nil {
		t.Fatalf("consult error: %v", err)
	}
	if len(res.Items) == 0 || res.Items[0].ID != toolHowto.ID {
		t.Fatalf("tool-linked howto should rank first for diagnostic query, got %+v", res.Items)
	}
	if len(res.Items[0].Tools) != 1 || res.Items[0].Tools[0] != "knowledge/tools/sys-disk-triage.sh" {
		t.Fatalf("ConsultItem.Tools = %+v, want [knowledge/tools/sys-disk-triage.sh]", res.Items[0].Tools)
	}
	if !strings.Contains(res.Items[0].Card, "tools/sys-disk-triage.sh") {
		t.Fatalf("card should reference tool path: %s", res.Items[0].Card)
	}
}

func TestConsultForSpawnCapsCardsAndExcludesPrivate(t *testing.T) {
	asHQ(t)
	project := cleanRepo("/tmp/demo-app")
	for _, n := range []string{"rule-one", "rule-two", "rule-three", "rule-four"} {
		if err := knowledgeAdd([]string{
			"--topic", "workflows",
			"--title", "dispatch " + n + " check",
			"--scope", "project",
			"--project", project,
			"--summary", "Verify " + n + " before dispatch in demo-app.",
			"--actions", "dispatch",
		}); err != nil {
			t.Fatal(err)
		}
	}
	bodyFile := filepath.Join(t.TempDir(), "s.txt")
	if err := os.WriteFile(bodyFile, []byte("secret-token=abcdef123456"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := knowledgeAdd([]string{
		"--topic", "accounts",
		"--title", "dispatch secret token",
		"--body-file", bodyFile,
		"--sensitive", "--confirmed", "yes",
	}); err != nil {
		t.Fatal(err)
	}
	if err := knowledgeAdd([]string{
		"--topic", "pitfalls",
		"--title", "dispatch hypothesis rumor",
		"--scope", "project",
		"--project", project,
		"--actions", "dispatch",
		"--hypothesis",
	}); err != nil {
		t.Fatal(err)
	}

	res, preflight := ConsultForSpawn(project, "dispatch demo-app check", 300)
	if len(res.Items) == 0 || len(res.Items) > SpawnConsultMaxItems {
		t.Fatalf("ConsultForSpawn returned %d items, want 1..%d: %+v", len(res.Items), SpawnConsultMaxItems, res.Items)
	}
	if res.EstimatedTokens > 300 {
		t.Fatalf("ConsultForSpawn exceeded 300 token budget: %d", res.EstimatedTokens)
	}
	for _, it := range res.Items {
		if strings.Contains(it.ID, "secret") || strings.Contains(it.ID, "hypothesis") {
			t.Fatalf("ConsultForSpawn leaked excluded entry: %+v", it)
		}
	}
	if !strings.Contains(preflight, "KB consult for this dispatch") {
		t.Fatalf("unexpected preflight output:\n%s", preflight)
	}
}

func TestPHQ001_PreferenceConsultForHQAndWorkerIsolation(t *testing.T) {
	asHQ(t)
	ops := []knowledgeOp{
		{
			V: 2, Op: knowledgeOpAdd, ID: "best-practices/brief-table-style",
			Topic: "best-practices", Title: "Prefer compact tables in status brief report",
			Body: "Use compact tables instead of long prose for a status report or brief.",
			Kind: KindPreference, Provenance: ProvSelf, At: 1000, Seq: 1,
		},
		{
			V: 2, Op: knowledgeOpAdd, ID: "best-practices/hq-escalation-taste",
			Topic: "best-practices", Title: "Escalate only material forks with a clear recommendation",
			Body: "Hold low-risk updates for the next breakpoint brief; escalate only material forks.",
			Kind: KindPreference, Audience: AudienceHQ, Provenance: ProvCorrection, At: 1001, Seq: 2,
			Memory: &MemoryRule{
				Actions:    []string{"escalate", "communicate"},
				Summary:    "Hold low-risk updates for breakpoint briefs; escalate only material forks with a recommendation.",
				Scope:      "hq",
				Confidence: "supported",
			},
		},
	}

	hqRes, err := consultEntries(ops, ConsultRequest{
		Query:       "status report brief style",
		Action:      "communicate",
		Role:        "hq",
		TokenBudget: 1200,
	}, 2000)
	if err != nil {
		t.Fatal(err)
	}
	if len(hqRes.Items) != 2 {
		t.Fatalf("HQ communicate consult returned %d items, want 2: %+v", len(hqRes.Items), hqRes.Items)
	}

	workerRes, err := consultEntries(ops, ConsultRequest{
		Query:       "status report brief style escalate",
		Action:      "communicate",
		Role:        "worker",
		TokenBudget: 1200,
	}, 2000)
	if err != nil {
		t.Fatal(err)
	}
	if len(workerRes.Items) != 0 {
		t.Fatalf("worker consult leaked HQ preference entries: %+v", workerRes.Items)
	}
}
