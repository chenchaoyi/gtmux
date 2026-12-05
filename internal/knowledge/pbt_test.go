package knowledge

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// TestPBT007_KnowledgeGraphDeterminismAndCycleTermination verifies that folding,
// supersede-chain resolution, rendering, and slug extraction terminate cleanly on
// cycles and remain deterministic regardless of input/map order (Wave 1 PBT-007).
func TestPBT007_KnowledgeGraphDeterminismAndCycleTermination(t *testing.T) {
	t.Run("fold_and_render_determinism_and_cycle_termination", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		rapid.Check(t, func(rt *rapid.T) {
			topics := []string{"pitfalls", "corrections", "decisions"}
			n := rapid.IntRange(2, 12).Draw(rt, "n")
			ids := make([]string, n)
			for i := 0; i < n; i++ {
				topic := rapid.SampledFrom(topics).Draw(rt, "topic")
				ids[i] = topic + "/entry-" + string(rune('a'+i))
			}

			var ops []knowledgeOp
			baseAt := int64(1_700_000_000)
			for i, id := range ids {
				topic, _, _ := strings.Cut(id, "/")
				title := "Lesson " + string(rune('A'+i))
				body := "Observe [[" + ids[(i+1)%n] + "]] and verify invariants."
				op := knowledgeOp{
					V:     3,
					Op:    "add",
					ID:    id,
					Topic: topic,
					Title: title,
					Body:  body,
					At:    baseAt + int64(i*10),
					Seq:   int64(i + 1),
					Kind:  "lesson",
				}
				// Chronological ledger supersede (references an earlier entry).
				if i > 0 && rapid.Bool().Draw(rt, "supersede") {
					target := ids[rapid.IntRange(0, i-1).Draw(rt, "supTarget")]
					op.Op = "supersede"
					op.Supersedes = target
				}
				ops = append(ops, op)
			}

			// Folding, following supersede chains, and rendering must terminate cleanly
			// and be byte-identical across repeated runs (zero map-iteration nondeterminism).
			live1 := foldKnowledge(ops)
			succ1 := successorChain(ops)
			resolved1 := followSuperseded(live1, succ1)

			live2 := foldKnowledge(ops)
			succ2 := successorChain(ops)
			resolved2 := followSuperseded(live2, succ2)

			// Deliberate cyclic successor maps must also terminate cleanly without hanging.
			cyclic := map[string]string{}
			for i := 0; i < n; i++ {
				cyclic[ids[i]] = ids[(i+1)%n]
			}
			_ = followSuperseded(live1, cyclic)

			// Running lint on arbitrary linked/superseded ops must terminate and never panic.
			_ = lint(ops, baseAt+5000)

			for _, topic := range topics {
				r1 := renderTopic(topic, "desc", resolved1)
				r2 := renderTopic(topic, "desc", resolved2)
				if r1 != r2 {
					rt.Fatalf("renderTopic(%q) is non-deterministic:\n--- r1 ---\n%s\n--- r2 ---\n%s", topic, r1, r2)
				}
			}

			// Folding a live folded snapshot again must be idempotent (zero drift).
			refolded := foldKnowledge(live1)
			for _, topic := range topics {
				if renderTopic(topic, "desc", live1) != renderTopic(topic, "desc", refolded) {
					rt.Fatalf("foldKnowledge is not idempotent for topic %q", topic)
				}
			}
		})
	})

	t.Run("slug_extraction_is_deterministic_and_non_empty", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			topic := rapid.SampledFrom([]string{"pitfalls", "corrections", "decisions"}).Draw(rt, "topic")
			// Valid entry slugs begin with a letter before any optional -N deduplication suffix
			// (numSuffixRe strips trailing -\d+ so a bare "-0" is not a valid entry slug).
			head := rapid.StringOfN(rapid.RuneFrom([]rune("abcdefghijklmnopqrstuvwxyz")), 1, 8, 8).Draw(rt, "head")
			rest := rapid.StringOfN(rapid.RuneFrom([]rune("abcdefghijklmnopqrstuvwxyz0123456789-_")), 0, 24, 24).Draw(rt, "rest")
			leaf := head + rest
			id := topic + "/" + leaf
			s1 := slugOf(id)
			s2 := slugOf(id)
			if s1 != s2 || s1 == "" {
				rt.Fatalf("slugOf(%q) unstable or empty: s1=%q s2=%q", id, s1, s2)
			}
			if strings.Contains(s1, "/") {
				rt.Fatalf("slugOf(%q) retained topic slash: %q", id, s1)
			}
		})
	})
}
