package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/dispatch"
	"github.com/chenchaoyi/gtmux/internal/server"
)

func TestSFR001PhoneRefusalNeedsExplicitNativeQuestion(t *testing.T) {
	for _, tc := range []struct {
		name, evidence string
		code           dispatch.InputFailureCode
		boundary       dispatch.Submission
		want           string
		question       bool
		native         bool
	}{
		{"verified question", "input-awaiting-confirmation", dispatch.InputQuestion, dispatch.SubmissionNotSubmitted, server.SendInputQuestion, true, true},
		{"unknown wins", "input-awaiting-confirmation", dispatch.InputQuestion, dispatch.SubmissionUnknown, server.SendOutcomeUnconfirmed, false, true},
		{"evidence substring is not proof", "future:input-awaiting-confirmation", dispatch.InputUnavailable, dispatch.SubmissionNotSubmitted, server.SendInputUnavailable, false, false},
		{"association", "codex-frontend-unavailable", dispatch.InputAssociationMissing, dispatch.SubmissionNotSubmitted, server.SendConversationUnavailable, false, false},
		{"screen menu", dispatch.EvidenceMenuOpen, dispatch.InputQuestion, dispatch.SubmissionNotSubmitted, server.SendInputUnavailable, false, false},
		{"not loaded", "private transport details", dispatch.InputSessionNotLoaded, dispatch.SubmissionNotSubmitted, server.SendSessionNotLoaded, false, false},
		{"draft", "private transport details", dispatch.InputDraftPresent, dispatch.SubmissionNotSubmitted, server.SendDraftPresent, false, false},
		{"fragment", "private transport details", dispatch.InputUnconfirmed, dispatch.SubmissionNotSubmitted, server.SendInputUnconfirmed, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := phoneSendFailure(dispatch.Result{State: dispatch.StateFailed, Evidence: tc.evidence, FailureCode: tc.code, Submission: tc.boundary, NativeQuestion: tc.native})
			var got *server.SendError
			if !errors.As(err, &got) || got.Code != tc.want || got.Submission != string(tc.boundary) {
				t.Fatal("wrong refusal", err, got)
			}
			if strings.Contains(err.Error(), "is asking something") != tc.question || strings.Contains(err.Error(), "private transport details") {
				t.Fatal("unsafe or inaccurate diagnostic", err)
			}
		})
	}
}

func TestC2GC002PhoneSendFailureSurfacesOnlyValueFreeReason(t *testing.T) {
	safeErr := phoneSendFailure(dispatch.Result{
		State:       dispatch.StateFailed,
		FailureCode: dispatch.InputOutcomeUnconfirmed,
		Submission:  dispatch.SubmissionUnknown,
		Evidence:    "codex-input-uncertain:acceptance-unconfirmed",
	})
	var se *server.SendError
	if !errors.As(safeErr, &se) {
		t.Fatalf("expected *server.SendError, got %T", safeErr)
	}
	if se.Code != string(dispatch.InputOutcomeUnconfirmed) || se.Submission != string(dispatch.SubmissionUnknown) {
		t.Fatalf("unexpected SendError fields: %+v", se)
	}
	if se.Reason != "codex-input-uncertain:acceptance-unconfirmed" {
		t.Fatalf("expected safe reason tag, got %q", se.Reason)
	}

	for _, unsafeEvidence := range []string{
		"codex-input-retry-held: open /Users/alice/secret: permission denied",
		"prompt text with spaces",
		"line1\nline2",
		"UPPERCASE_PROMPT",
	} {
		err := phoneSendFailure(dispatch.Result{
			State:       dispatch.StateFailed,
			FailureCode: dispatch.InputUnavailable,
			Submission:  dispatch.SubmissionNotSubmitted,
			Evidence:    unsafeEvidence,
		})
		var got *server.SendError
		if !errors.As(err, &got) {
			t.Fatalf("expected *server.SendError, got %T", err)
		}
		if got.Reason != "" {
			t.Fatalf("unsafe evidence %q leaked into SendError.Reason=%q", unsafeEvidence, got.Reason)
		}
	}
}
