package knowledge

import (
	"slices"
	"strings"
	"testing"
)

func TestPHP4003_DreamPlanFlagsPreferenceDriftAndPreservesNonPreferenceID(t *testing.T) {
	now := int64(1_760_000_000)
	day := int64(86400)

	// 1. Overlapping same-scope preferences + stale unreinforced preference + active distinct preference + sensitive preference.
	ops := []knowledgeOp{
		{
			V: 1, Op: "add", ID: "best-practices/pref-old", Topic: "best-practices",
			Kind: KindPreference, AudienceRepo: "gtmux", Tags: []string{"release-notes"},
			Title: "Release notes format concise bullets", Body: "Prefer bullets",
			At: now - 40*day, Hits: 2, HitLast: now - 10*day,
			Memory: &MemoryRule{Summary: "Use concise bullets", Scope: "project", Confidence: "confirmed", Evidence: []string{"ev:1"}, Actions: []string{"communicate"}},
		},
		{
			V: 1, Op: "add", ID: "best-practices/pref-new", Topic: "best-practices",
			Kind: KindPreference, AudienceRepo: "gtmux", Tags: []string{"release-notes"},
			Title: "Release notes style user-facing", Body: "User facing without implementation details",
			At: now - 2*day, Hits: 1, HitLast: now - 1*day,
			Memory: &MemoryRule{Summary: "User facing release notes", Scope: "project", Confidence: "confirmed", Evidence: []string{"ev:2"}, Actions: []string{"communicate"}},
		},
		{
			V: 1, Op: "add", ID: "best-practices/pref-stale", Topic: "best-practices",
			Kind: KindPreference, AudienceRepo: "other-repo", Tags: []string{"formatting"},
			Title: "Legacy markdown indentation rule", Body: "Use 4 spaces",
			At: now - 120*day, Hits: 0,
			Memory: &MemoryRule{Summary: "4 spaces", Scope: "project", Confidence: "confirmed", Evidence: []string{"ev:3"}, Actions: []string{"communicate"}},
		},
		{
			V: 1, Op: "add", ID: "best-practices/pref-active", Topic: "best-practices",
			Kind: KindPreference, AudienceRepo: "other-repo", Tags: []string{"testing"},
			Title: "Run race detector before release", Body: "go test -race",
			At: now - 15*day, Hits: 3, HitLast: now - 3*day,
			Memory: &MemoryRule{Summary: "Run race tests", Scope: "project", Confidence: "confirmed", Evidence: []string{"ev:4"}, Actions: []string{"dispatch"}},
		},
		{
			V: 1, Op: "add", ID: "best-practices/pref-secret", Topic: "best-practices",
			Kind: KindPreference, AudienceRepo: "gtmux", Tags: []string{"release-notes"},
			Title: "Release notes secret credential", Body: "secret", Sensitive: true,
			At: now - 200*day, Hits: 0,
		},
	}

	plan, err := dreamPlan(ops, DreamRequest{Mode: "routine", UsageKnown: true}, now)
	if err != nil {
		t.Fatalf("dreamPlan: %v", err)
	}
	byID := map[string]DreamItem{}
	for _, it := range plan.Items {
		byID[it.ID] = it
	}
	if it, ok := byID["best-practices/pref-old"]; !ok || !slices.Contains(it.Reasons, reasonPrefOverlap) {
		t.Fatalf("expected pref-old flagged for overlap, got %+v", it)
	}
	if it, ok := byID["best-practices/pref-new"]; !ok || !slices.Contains(it.Reasons, reasonPrefOverlap) {
		t.Fatalf("expected pref-new flagged for overlap, got %+v", it)
	}
	if it, ok := byID["best-practices/pref-stale"]; !ok || !slices.Contains(it.Reasons, reasonPrefStale) {
		t.Fatalf("expected pref-stale flagged for staleness, got %+v", it)
	}
	if _, ok := byID["best-practices/pref-active"]; ok {
		t.Fatalf("active non-overlapping preference should not be flagged for drift")
	}
	if _, ok := byID["best-practices/pref-secret"]; ok {
		t.Fatalf("sensitive preference must stay excluded from dream plan")
	}
	// Older overlapping preference should sort ahead of newer overlapping preference.
	if len(plan.Items) < 2 || plan.Items[0].ID != "best-practices/pref-old" {
		t.Fatalf("expected older conflicting preference prioritized first, got order: %+v", plan.Items)
	}
	hasDriftInstruction := false
	for _, inst := range plan.Instructions {
		if strings.Contains(inst, "preference-drift") {
			hasDriftInstruction = true
			break
		}
	}
	if !hasDriftInstruction {
		t.Fatalf("expected temporal-supersession instruction when drift items present")
	}

	// 2. Non-preference packet must omit preference-drift instruction.
	plainOps := []knowledgeOp{
		{V: 1, Op: "add", ID: "pitfalls/plain-1", Topic: "pitfalls", Kind: KindPitfalls, Title: "Plain pitfall", Body: "Body", At: now - 10*day},
	}
	plainPlan, err := dreamPlan(plainOps, DreamRequest{Mode: "pilot", UsageKnown: true}, now)
	if err != nil {
		t.Fatalf("plain dreamPlan: %v", err)
	}
	for _, inst := range plainPlan.Instructions {
		if strings.Contains(inst, "preference-drift") {
			t.Fatalf("non-preference packet must not append preference-drift instruction")
		}
	}
}
