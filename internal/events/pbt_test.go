package events

import (
	"maps"
	"math/rand"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"pgregory.net/rapid"
)

// TestPBT003_AuthorOfPermutationBijectionAndTies verifies that AuthorOf is
// permutation-invariant, enforces a 1-to-1 bijection over landed ok sends, ignores
// refused/failed sends, and abstains on exact symmetric ties (Wave 1 PBT-003).
func TestPBT003_AuthorOfPermutationBijectionAndTies(t *testing.T) {
	t.Run("permutation_invariance_and_bijection", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			panes := []string{"%1", "%2", "%3"}
			actors := []string{"hq", "phone:1", "web", "cli"}
			words := []string{
				"continue",
				"fix the unit tests in internal/events",
				"run make check and report status",
				"deploy v1.0.236 after merge",
			}

			nRecs := rapid.IntRange(1, 24).Draw(rt, "nRecs")
			recs := make([]Record, 0, nRecs)
			landedOKCount := 0
			baseTs := int64(1_700_000_000)

			for i := 0; i < nRecs; i++ {
				seq := int64(i + 1)
				pane := rapid.SampledFrom(panes).Draw(rt, "pane")
				ts := baseTs + rapid.Int64Range(0, 120).Draw(rt, "dt")
				text := rapid.SampledFrom(words).Draw(rt, "text")
				isSend := rapid.Bool().Draw(rt, "isSend")

				if !isSend {
					recs = append(recs, Record{
						Seq:     seq,
						Ts:      ts,
						Event:   "UserPromptSubmit",
						Pane:    pane,
						Summary: text,
					})
					continue
				}

				actor := rapid.SampledFrom(actors).Draw(rt, "actor")
				state := rapid.SampledFrom([]string{"verified", "submitted", "refused-draft", "failed"}).Draw(rt, "state")
				r := Record{
					Seq:     seq,
					Ts:      ts,
					Event:   AuditEventSend,
					Pane:    pane,
					Actor:   actor,
					Summary: state + ": " + text,
				}
				if Outcome(state) == diag.OK {
					landedOKCount++
				}
				recs = append(recs, r)
			}

			baseline := AuthorOf(recs)
			// Cardinality cannot exceed the number of landed ok sends.
			if len(baseline) > landedOKCount {
				rt.Fatalf("attributed %d prompts with only %d landed ok sends", len(baseline), landedOKCount)
			}

			// Every permutation of recs must yield the exact same attribution map.
			seed := rapid.Int64().Draw(rt, "permSeed")
			shuffled := append([]Record(nil), recs...)
			rng := rand.New(rand.NewSource(seed))
			rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })

			got := AuthorOf(shuffled)
			if !maps.Equal(baseline, got) {
				rt.Fatalf("AuthorOf is not permutation-invariant: baseline=%v shuffled=%v", baseline, got)
			}
		})
	})

	t.Run("refused_or_failed_sends_never_claim_prompts", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			pane := rapid.SampledFrom([]string{"%10", "%20"}).Draw(rt, "pane")
			text := rapid.StringOfN(rapid.RuneFrom([]rune("abcdefghijklmnopqrstuvwxyz ")), 6, 40, 40).Draw(rt, "text")
			badState := rapid.SampledFrom([]string{"refused-draft", "refused-waiting", "failed", "refused"}).Draw(rt, "badState")
			ts := int64(1_700_000_500)

			recs := []Record{
				{Seq: 1, Ts: ts, Event: "UserPromptSubmit", Pane: pane, Summary: text},
				{Seq: 2, Ts: ts + 1, Event: AuditEventSend, Pane: pane, Actor: "hq", Summary: badState + ": " + text},
			}
			if got := AuthorOf(recs); len(got) != 0 {
				rt.Fatalf("non-ok send state %q claimed prompt: %v", badState, got)
			}
		})
	})

	t.Run("exact_symmetric_ties_abstain", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			pane := "%42"
			text := rapid.StringOfN(rapid.RuneFrom([]rune("abcdefghijklmnopqrstuvwxyz")), 12, 30, 30).Draw(rt, "text")
			ts := int64(1_700_001_000)

			// Two distinct senders with identical text and identical timestamp for one prompt.
			twoSends := []Record{
				{Seq: 1, Ts: ts, Event: "UserPromptSubmit", Pane: pane, Summary: text},
				{Seq: 2, Ts: ts, Event: AuditEventSend, Pane: pane, Actor: "hq", Summary: "verified: " + text},
				{Seq: 3, Ts: ts, Event: AuditEventSend, Pane: pane, Actor: "phone:1", Summary: "verified: " + text},
			}
			if got := AuthorOf(twoSends); len(got) != 0 {
				rt.Fatalf("expected exact two-sender tie to abstain, got %v", got)
			}

			// One send tied symmetrically between two identical prompts at identical timestamps.
			twoPrompts := []Record{
				{Seq: 1, Ts: ts, Event: "UserPromptSubmit", Pane: pane, Summary: text},
				{Seq: 2, Ts: ts, Event: "UserPromptSubmit", Pane: pane, Summary: text},
				{Seq: 3, Ts: ts, Event: AuditEventSend, Pane: pane, Actor: "hq", Summary: "verified: " + text},
			}
			if got := AuthorOf(twoPrompts); len(got) != 0 {
				rt.Fatalf("expected exact two-prompt tie to abstain, got %v", got)
			}
		})
	})
}
