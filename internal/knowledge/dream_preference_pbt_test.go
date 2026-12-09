package knowledge

import (
	"fmt"
	"reflect"
	"testing"

	"pgregory.net/rapid"
)

func TestPBT027_PreferenceDriftPermutationInvarianceAndPrivacy(t *testing.T) {
	now := int64(1_760_000_000)
	day := int64(86400)
	repos := []string{"", "gtmux", "GTMUX", "other"}
	tagPool := []string{"release", "style", "alerts", "testing"}
	titles := []string{
		"Concise bullet summaries for releases",
		"Bullet summaries for mobile alerts",
		"Keep markdown tables compact",
		"Verify build before pushing commits",
	}

	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(1, 14).Draw(t, "n")
		live := make([]knowledgeOp, n)
		for i := range live {
			isSensitive := rapid.Bool().Draw(t, fmt.Sprintf("sens-%d", i))
			isPref := rapid.Bool().Draw(t, fmt.Sprintf("pref-%d", i))
			kind := KindPitfalls
			if isPref {
				kind = KindPreference
			}
			topic := "best-practices"
			if rapid.IntRange(0, 5).Draw(t, fmt.Sprintf("acct-%d", i)) == 0 {
				topic = "accounts"
			}
			var tags []string
			if rapid.Bool().Draw(t, fmt.Sprintf("hastag-%d", i)) {
				tags = []string{rapid.SampledFrom(tagPool).Draw(t, fmt.Sprintf("tag-%d", i))}
			}
			ageDays := rapid.IntRange(0, 180).Draw(t, fmt.Sprintf("age-%d", i))
			hits := rapid.IntRange(0, 3).Draw(t, fmt.Sprintf("hits-%d", i))
			live[i] = knowledgeOp{
				V:            1,
				Op:           "add",
				ID:           fmt.Sprintf("best-practices/e-%d", i),
				Topic:        topic,
				Kind:         kind,
				AudienceRepo: rapid.SampledFrom(repos).Draw(t, fmt.Sprintf("repo-%d", i)),
				Tags:         tags,
				Title:        rapid.SampledFrom(titles).Draw(t, fmt.Sprintf("title-%d", i)),
				At:           now - int64(ageDays)*day,
				Hits:         hits,
				Sensitive:    isSensitive,
			}
		}

		orig := preferenceDriftSignals(live, now)

		// Property 1: Sensitive, accounts, and non-preference entries are NEVER flagged.
		for _, e := range live {
			if e.Sensitive || e.Topic == "accounts" || e.Kind != KindPreference {
				if sig, ok := orig[e.ID]; ok {
					t.Fatalf("entry %q (sens=%v topic=%q kind=%q) must never be flagged: %+v", e.ID, e.Sensitive, e.Topic, e.Kind, sig)
				}
			}
		}

		// Property 2: Strict permutation invariance.
		perm := append([]knowledgeOp(nil), live...)
		for i := len(perm) - 1; i > 0; i-- {
			j := rapid.IntRange(0, i).Draw(t, fmt.Sprintf("swap-%d", i))
			perm[i], perm[j] = perm[j], perm[i]
		}
		gotPerm := preferenceDriftSignals(perm, now)
		if !reflect.DeepEqual(orig, gotPerm) {
			t.Fatalf("preferenceDriftSignals is not permutation-invariant:\norig=%+v\nperm=%+v", orig, gotPerm)
		}
	})
}
