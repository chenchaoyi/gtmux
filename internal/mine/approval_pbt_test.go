package mine

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestPBT027_ApprovalLexiconSafetyAndCorrectionPrecedence(t *testing.T) {
	genericAcks := []string{
		"ok", "OK", "okay", "sure", "yes", "yep", "thanks", "thank you",
		"nice", "great", "good", "done", "lgtm", "sounds good", "go ahead",
		"好的", "好", "可以", "收到", "行", "谢谢", "不错", "挺好", "继续", "没问题",
	}

	rapid.Check(t, func(t *rapid.T) {
		// Property 1: Generic short acknowledgments with arbitrary whitespace/punctuation
		// NEVER match isApprovalShaped.
		ack := rapid.SampledFrom(genericAcks).Draw(t, "ack")
		pad := rapid.SampledFrom([]string{"", " ", "  ", "\t"}).Draw(t, "pad")
		punct := rapid.SampledFrom([]string{"", ".", "。", "~", ","}).Draw(t, "punct")
		line := pad + ack + punct + pad
		if isApprovalShaped(line) {
			t.Fatalf("generic acknowledgment %q falsely matched isApprovalShaped", line)
		}

		// Property 2: Mixed correction + approval lines ALWAYS keep KindCorrection precedence
		// when processed by convo.human.
		corrCue := rapid.SampledFrom(append(append([]string(nil), zhCorrection...), enCorrection...)).Draw(t, "corrCue")
		apprCue := rapid.SampledFrom(append(append([]string(nil), zhApproval...), enApproval...)).Draw(t, "apprCue")
		mixed := rapid.SampledFrom([]string{
			corrCue + ", " + apprCue,
			apprCue + " — " + corrCue,
		}).Draw(t, "mixed")

		c := newConvo(readOpts{sinceUnix: 1}, func(string) bool { return false })
		c.meta("s1", "/repo/demo")
		c.assistant("previous assistant response")
		c.human(mixed, 100, "u1")
		res := c.finish()
		if len(res.corrections) != 1 {
			t.Fatalf("expected 1 candidate for mixed line %q, got %d", mixed, len(res.corrections))
		}
		if res.corrections[0].Kind != KindCorrection {
			t.Fatalf("mixed line %q lost correction precedence: got %q", mixed, res.corrections[0].Kind)
		}

		// Property 3: Pure approval line without a preceding assistant turn NEVER emits a candidate.
		if !isCorrectionShaped(apprCue) && !strings.Contains(apprCue, "!!") {
			c2 := newConvo(readOpts{sinceUnix: 1}, func(string) bool { return false })
			c2.meta("s2", "/repo/demo")
			c2.human(apprCue+" for reports", 100, "u2")
			if len(c2.finish().corrections) != 0 {
				t.Fatalf("approval cue %q without prior assistant turn must not emit candidate", apprCue)
			}
		}
	})
}
