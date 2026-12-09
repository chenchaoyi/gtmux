package hq

import (
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/mine"
)

func TestPHP4001_SpoolFromMinedRoutesApprovalToBestPractices(t *testing.T) {
	approval := mine.Candidate{
		Kind:    mine.KindApproval,
		ID:      "abc123def456",
		At:      1_760_000_000,
		Session: "sess-1",
		Project: "gtmux",
		Agent:   "claude",
		Line:    "Always keep PR notes concise and factual",
		Context: "Formatted PR notes into three bullets",
	}
	cc := spoolFromMined(approval, 1_760_000_010, 42)
	if cc.Topic != "best-practices" {
		t.Fatalf("expected Topic best-practices, got %q", cc.Topic)
	}
	if cc.Key != "best-practices/pref-mined-abc123def456" {
		t.Fatalf("unexpected Key: %q", cc.Key)
	}
	if cc.ID != "mine-abc123def456" || cc.Speaker != "user" {
		t.Fatalf("unexpected ID/Speaker: id=%q speaker=%q", cc.ID, cc.Speaker)
	}
	if !strings.HasPrefix(cc.Lesson, "[preference-lead] ") {
		t.Fatalf("expected preference-lead prefix in Lesson, got %q", cc.Lesson)
	}
	rendered := renderMined(approval)
	if !strings.HasPrefix(rendered, "[preference] ") {
		t.Fatalf("expected [preference] render prefix, got %q", rendered)
	}
}
