package hqworkspace

import "testing"

func TestMatterBriefingDeterministicHealthAndStaleness(t *testing.T) {
	now := int64(2_000_000)
	worker := Conversation{Agent: "codex", HomeID: "home-a", SessionID: "sid-1", Name: "worker-1", Pane: "%57"}
	otherSamePane := Conversation{Agent: "codex", HomeID: "home-a", SessionID: "sid-other", Name: "reused-pane", Pane: "%57"}

	t.Run("stale open matter with 7d silence and zero active sessions", func(t *testing.T) {
		s := New(t.TempDir())
		createdAt := now - 7*86400
		if _, err := s.Register("stale-goal", "Fix all 12 findings", "All 10 code fixes merged; D11 waiting on review.", "open", Origin{Kind: "conversation", Ref: "events:104422"}, createdAt); err != nil {
			t.Fatal(err)
		}
		d, err := s.Read()
		if err != nil {
			t.Fatal(err)
		}
		m := d.Matters["stale-goal"]
		// A metadata-only rename at `now` must not erase the 7-day activity staleness.
		if err := s.Update("stale-goal", "Fix all 12 findings (renamed)", "", "", m.Revision, now); err != nil {
			t.Fatal(err)
		}
		d, err = s.Read()
		if err != nil {
			t.Fatal(err)
		}
		proj := ProjectMatterWithSessions(d, d.Matters["stale-goal"], now, []LiveSession{{Conversation: otherSamePane, Status: "working"}}, true)
		if proj.Briefing == nil {
			t.Fatal("missing briefing")
		}
		b := proj.Briefing
		if b.Health != "stale" || !b.Stale || !b.HumanActionNeeded {
			t.Fatalf("got health=%q stale=%v human=%v; want stale/true/true", b.Health, b.Stale, b.HumanActionNeeded)
		}
		if b.ActiveSessionCount != 0 || b.WorkingSessionCount != 0 || !b.LiveSessionsKnown {
			t.Fatalf("unexpected session counts: %+v", b)
		}
		if b.LastActivityAt != createdAt || b.IdleSeconds != 7*86400 {
			t.Fatalf("rename corrupted staleness clock: last=%d idle=%d want %d/%d", b.LastActivityAt, b.IdleSeconds, createdAt, 7*86400)
		}
		if b.Summary != "All 10 code fixes merged; D11 waiting on review." || b.SummaryKind != "assessment" {
			t.Fatalf("unexpected summary: %+v", b)
		}
	})

	t.Run("active open matter with exact live working session", func(t *testing.T) {
		s := New(t.TempDir())
		recentAt := now - 120
		if _, err := s.Register("active-goal", "Refactor briefing", "Implementation underway.", "open", Origin{Kind: "board", Ref: "notes/board.md#active"}, recentAt); err != nil {
			t.Fatal(err)
		}
		d, _ := s.Read()
		m := d.Matters["active-goal"]
		if err := s.Associate("active-goal", Association{ID: "assoc-1", Conversation: worker, Role: "execution", From: recentAt}, m.Revision, recentAt); err != nil {
			t.Fatal(err)
		}
		d, _ = s.Read()
		proj := ProjectMatterWithSessions(d, d.Matters["active-goal"], now, []LiveSession{
			{Conversation: worker, Status: "working"},
			{Conversation: otherSamePane, Status: "working"},
		}, true)
		b := proj.Briefing
		if b == nil || b.Health != "active" || b.Stale || b.HumanActionNeeded {
			t.Fatalf("unexpected active briefing: %+v", b)
		}
		if b.ActiveSessionCount != 1 || b.WorkingSessionCount != 1 || b.IdleSeconds != 120 {
			t.Fatalf("unexpected active counts: %+v", b)
		}
	})

	t.Run("held matter is not falsely stale and exposes hold condition", func(t *testing.T) {
		d := Empty()
		d.Matters["held-goal"] = Matter{
			ID: "held-goal", Title: "Await App Store review", State: "open",
			Assessment: "Submitted build waiting on Apple review.", CreatedAt: now - 5*86400, UpdatedAt: now - 5*86400, Revision: 2,
			Responsibility: &Responsibility{
				StepID: "step-review", Action: "Check review status", AuthorityRef: "events:1",
				Hold: &GoalHold{Kind: "external", SourceRef: "asc:1", Condition: "Waiting for Apple review", NextCheck: now + 3600},
			},
		}
		proj := ProjectMatterWithSessions(d, d.Matters["held-goal"], now, nil, true)
		b := proj.Briefing
		if b == nil || b.Health != "held" || b.Stale || b.HumanActionNeeded {
			t.Fatalf("held matter falsely flagged: %+v", b)
		}
		if b.NextStep != "Waiting for Apple review" {
			t.Fatalf("next_step = %q", b.NextStep)
		}
		// AssessmentAt was 0; SummaryAt must remain 0 rather than fabricating UpdatedAt.
		if b.SummaryAt != 0 {
			t.Fatalf("fabricated summary_at = %d", b.SummaryAt)
		}
	})

	t.Run("needs-input and terminal and future clock clamping", func(t *testing.T) {
		d := Empty()
		d.Matters["ask-goal"] = Matter{
			ID: "ask-goal", Title: "Approve release", State: "needs-input",
			CreatedAt: now + 500, UpdatedAt: now + 500, Revision: 1,
			UserInput: &UserInput{ID: "q-1", Kind: "decision", Prompt: "Ship v1.0.221?", Why: "Ready", Impact: "Public release", At: now + 500},
		}
		d.Matters["done-goal"] = Matter{
			ID: "done-goal", Title: "Shipped", State: "completed",
			Assessment: "Verified.", AssessmentAt: now - 10*86400, CreatedAt: now - 10*86400, UpdatedAt: now - 10*86400, Revision: 3,
		}
		askProj := ProjectMatter(d, d.Matters["ask-goal"], now)
		if askProj.Briefing.Health != "needs-input" || !askProj.Briefing.HumanActionNeeded || askProj.Briefing.IdleSeconds != 0 || askProj.Briefing.NextStep != "Ship v1.0.221?" {
			t.Fatalf("unexpected needs-input briefing: %+v", askProj.Briefing)
		}
		doneProj := ProjectMatter(d, d.Matters["done-goal"], now)
		if doneProj.Briefing.Health != "terminal" || doneProj.Briefing.Stale || doneProj.Briefing.HumanActionNeeded {
			t.Fatalf("unexpected terminal briefing: %+v", doneProj.Briefing)
		}
	})
}

func TestAnnotateMessageDecisionsLifecycle(t *testing.T) {
	s := New(t.TempDir())
	if _, err := s.Create("dec-goal", "Decision lifecycle", 100); err != nil {
		t.Fatal(err)
	}
	d, _ := s.Read()
	rev := d.Matters["dec-goal"].Revision

	// 1. Decision requested and then withdrawn by HQ (no user answer).
	q1 := UserInput{ID: "dec-withdrawn", Kind: "decision", Prompt: "Run extra diagnostic CI?", Why: "Need logs", Impact: "Draft branch only", Choices: []string{"Allow once", "Keep local"}}
	if err := s.RequestInput("dec-goal", q1, rev, 200); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Read()
	if meta := AnnotateMessageDecisions(d, "dec-goal")["dec-withdrawn"]; meta.Status != "active" {
		t.Fatalf("active decision got %+v", meta)
	}
	if err := s.ClearInput("dec-goal", "dec-withdrawn", "hq-withdraw-1", "HQ withdrew diagnostic CI question.", d.Matters["dec-goal"].Revision, 300); err != nil {
		t.Fatal(err)
	}

	// 2. Decision requested, user answered, then HQ cleared it.
	d, _ = s.Read()
	q2 := UserInput{ID: "dec-answered", Kind: "decision", Prompt: "Use canary rollout?", Why: "Lower risk", Impact: "Phased deploy", Choices: []string{"Canary", "Full"}}
	if err := s.RequestInput("dec-goal", q2, d.Matters["dec-goal"].Revision, 400); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Read()
	if _, err := s.SubmitReplyVersion("user-ans-2", "dec-goal", "Canary", "dec-answered", d.Matters["dec-goal"].UserInput.Revision, 450); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Read()
	if meta := AnnotateMessageDecisions(d, "dec-goal")["dec-answered"]; meta.Status != "answered" || meta.ResolvedBy != "user-ans-2" || meta.ResolvedAt != 450 {
		t.Fatalf("pending-clear answered decision got %+v", meta)
	}
	if err := s.ClearInput("dec-goal", "dec-answered", "hq-clear-2", "Confirmed canary rollout.", d.Matters["dec-goal"].Revision, 500); err != nil {
		t.Fatal(err)
	}

	// 3. Decision with a cancelled user reply followed by HQ withdrawal must classify as withdrawn.
	d, _ = s.Read()
	q3 := UserInput{ID: "dec-cancel-withdraw", Kind: "decision", Prompt: "Retry publish?", Why: "Flaky", Impact: "Upload", Choices: []string{"Yes", "No"}}
	if err := s.RequestInput("dec-goal", q3, d.Matters["dec-goal"].Revision, 600); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Read()
	if _, err := s.SubmitReplyVersion("user-cancelled-3", "dec-goal", "Yes", "dec-cancel-withdraw", d.Matters["dec-goal"].UserInput.Revision, 620); err != nil {
		t.Fatal(err)
	}
	if err := s.Cancel("user-cancelled-3", 630); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Read()
	if err := s.ClearInput("dec-goal", "dec-cancel-withdraw", "hq-clear-3", "Superseded by automated recovery.", d.Matters["dec-goal"].Revision, 650); err != nil {
		t.Fatal(err)
	}

	// 4. Legacy unstructured HQ decision without ClearInput reply_to becomes superseded once inactive.
	if _, err := s.Publish("dec-legacy", "dec-goal", "", "decision", "Old unstructured choice", "", 700); err != nil {
		t.Fatal(err)
	}

	d, _ = s.Read()
	all := AnnotateMessageDecisions(d, "dec-goal")
	if got := all["dec-withdrawn"]; got.Status != "withdrawn" || got.ResolvedBy != "hq-withdraw-1" || got.ResolvedAt != 300 {
		t.Fatalf("withdrawn meta = %+v", got)
	}
	if got := all["dec-answered"]; got.Status != "answered" || got.ResolvedBy != "user-ans-2" || got.ResolvedAt != 450 {
		t.Fatalf("answered meta = %+v", got)
	}
	if got := all["dec-cancel-withdraw"]; got.Status != "withdrawn" || got.ResolvedBy != "hq-clear-3" || got.ResolvedAt != 650 {
		t.Fatalf("cancel+withdraw meta = %+v", got)
	}
	if got := all["dec-legacy"]; got.Status != "superseded" {
		t.Fatalf("legacy meta = %+v", got)
	}
	if _, exists := all["hq-withdraw-1"]; exists {
		t.Fatal("non-decision message should not receive decision metadata")
	}
}
