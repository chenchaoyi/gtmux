package app

import (
	"testing"

	"github.com/chenchaoyi/gtmux/internal/agentclient"
	"github.com/chenchaoyi/gtmux/internal/dsh"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/resume"
)

func TestHQAD004WorkspaceConversationResolvesLiveDSHAndEnforcesHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DSH_HOME", home+"/.dsh")
	wantHome := dsh.HomeID()

	pane := radar.Pane{
		PaneID: "%20",
		Loc:    "Gtmux HQ:0.0",
		Agent:  "DeepSeek Harness",
		Task:   "gtmux HQ",
	}
	noResume := func(string) (resume.Record, bool) { return resume.Record{}, false }
	sameLoc := func(string) string { return "Gtmux HQ:0.0" }

	// Matching dsh.HomeID resolves immediately from verified attachment without a resume file.
	conv, ok := workspaceConversationFor(pane, func(string) (agentclient.Attachment, bool) {
		return agentclient.Attachment{
			Agent: "dsh", HomeID: wantHome, SessionID: "dsh-hq-1", Pane: "%20",
		}, true
	}, noResume, sameLoc)
	if !ok || conv.Agent != "dsh" || conv.HomeID != wantHome || conv.SessionID != "dsh-hq-1" {
		t.Fatalf("matching dsh attachment: got (%+v, %v)", conv, ok)
	}

	// Foreign dsh HomeID is rejected even if attachment exists.
	if _, ok := workspaceConversationFor(pane, func(string) (agentclient.Attachment, bool) {
		return agentclient.Attachment{
			Agent: "dsh", HomeID: "foreign-home", SessionID: "dsh-hq-2", Pane: "%20",
		}, true
	}, noResume, sameLoc); ok {
		t.Fatal("foreign dsh attachment must be rejected")
	}
}
