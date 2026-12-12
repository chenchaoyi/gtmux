package server

import "errors"

const (
	SendInputSpoolFull          = "input-spool-full"
	SendInputQuestion           = "input-awaiting-confirmation"
	SendInputUnavailable        = "input-state-unavailable"
	SendDraftPresent            = "draft-present"
	SendConversationUnavailable = "conversation-unavailable"
	SendTargetChanged           = "target-changed"
	SendSessionNotLoaded        = "session-not-loaded"
	SendOutcomeUnconfirmed      = "outcome-unconfirmed"
	SendInputUnconfirmed        = "input-unconfirmed"
)

// SendError adds optional recovery context without changing legacy error text.
// Reason carries an optional, value-free machine diagnostic tag (never prompt
// text or terminal capture) for structured act.send logs.
type SendError struct {
	Code, Message, Submission, Reason string
}

func (e *SendError) Error() string           { return e.Message }
func (e *SendError) SendFailureCode() string { return e.Code }

// sendFailureReason returns a validated, value-free machine diagnostic tag from
// err, or "" when absent or unsafe to log.
func sendFailureReason(err error) string {
	var se *SendError
	if !errors.As(err, &se) || !isSafeSendReason(se.Reason) {
		return ""
	}
	return se.Reason
}

func isSafeSendReason(reason string) bool {
	if reason == "" || len(reason) > 80 {
		return false
	}
	for _, r := range reason {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == ':') {
			return false
		}
	}
	return true
}

func sendFailureBody(err error, sendID string) map[string]string {
	body := errBody("send failed: " + err.Error())
	var coded interface{ SendFailureCode() string }
	if errors.As(err, &coded) {
		switch code := coded.SendFailureCode(); code {
		case SendInputSpoolFull, SendInputQuestion, SendInputUnavailable, SendDraftPresent,
			SendConversationUnavailable, SendTargetChanged, SendSessionNotLoaded,
			SendOutcomeUnconfirmed, SendInputUnconfirmed:
			body["code"] = code
		}
	}
	var result *SendError
	if errors.As(err, &result) {
		switch result.Submission {
		case "not-submitted", "unknown":
			body["submission"] = result.Submission
			if sendID != "" {
				body["send_id"] = sendID
			}
		}
	}
	return body
}
