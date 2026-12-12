package codexrpc

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestC2GC003WireDrainsManyNotificationsStringIDsAndMultiMiBStreams(t *testing.T) {
	var b strings.Builder
	// 1. Over 64 notifications (100 frames) plus string-ID server requests.
	for i := 0; i < 80; i++ {
		fmt.Fprintf(&b, `{"method":"item/agentMessage/delta","params":{"seq":%d}}`+"\n", i)
	}
	b.WriteString(`{"id":"srv-req-1","method":"item/commandExecution/requestApproval","params":{}}` + "\n")
	b.WriteString(`{"id":"srv-req-2","method":"account/chatgptAuthTokens/refresh","params":{}}` + "\n")
	// 2. Multi-megabyte total notification stream (> 2.5 MiB across frames, each < 2 MiB).
	chunk := strings.Repeat("a", 256*1024)
	for i := 0; i < 10; i++ {
		fmt.Fprintf(&b, `{"method":"codex/event/output","params":{"seq":%d,"data":"%s"}}`+"\n", i, chunk)
	}
	// 3. Target response arrives after >90 frames and >2.5 MiB total bytes.
	b.WriteString(`{"id":2,"result":{"queuedSubmission":{"id":"q-after-burst","clientUserMessageId":"msg-1"}}}` + "\n")

	peer(t, false, b.String())
	got := QueueInputs(context.Background(), testTarget(), "msg-1", []Input{{Type: "text", Text: "hello"}}, nil)
	if !got.Accepted || !got.Attempted || got.QueueID != "q-after-burst" {
		t.Fatalf("expected queue acceptance after burst stream, got %+v", got)
	}
}

func TestC2GC003WireRejectsSingleOversizeFrame(t *testing.T) {
	oversize := `{"method":"huge","params":"` + strings.Repeat("x", maxWireFrameBytes+64) + `"}` + "\n" +
		`{"id":2,"result":{"queuedSubmission":{"id":"q-never","clientUserMessageId":"msg-oversize"}}}` + "\n"
	peer(t, false, oversize)
	got := QueueInputs(context.Background(), testTarget(), "msg-oversize", []Input{{Type: "text", Text: "hello"}}, nil)
	if got.Accepted || !got.Attempted {
		t.Fatalf("oversize single frame must abort cleanly as unconfirmed, got %+v", got)
	}
}

func TestC2GC003StaleTurnSteerRejectionIsCleanNotSubmitted(t *testing.T) {
	for _, tc := range []struct {
		name, errJSON string
		wantAttempted bool
	}{
		{
			name:          "expectedTurnId mismatch",
			errJSON:       `{"id":4,"error":{"code":-32600,"message":"expectedTurnId does not match active turn"}}`,
			wantAttempted: false,
		},
		{
			name:          "inactive turn",
			errJSON:       `{"id":4,"error":{"code":-32001,"message":"no active turn in progress"}}`,
			wantAttempted: false,
		},
		{
			name:          "turn completed data",
			errJSON:       `{"id":4,"error":{"code":-32000,"message":"cannot steer","data":{"reason":"turn_mismatch"}}}`,
			wantAttempted: false,
		},
		{
			name:          "generic server error stays uncertain",
			errJSON:       `{"id":4,"error":{"code":-32603,"message":"internal server error"}}`,
			wantAttempted: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			peer(t, false, activeMetadata+activeTurn+tc.errJSON+"\n")
			got := UserInputs(context.Background(), testTarget(), "msg-steer", []Input{{Type: "text", Text: "follow up"}}, func() bool { return true })
			if got.Accepted || got.Attempted != tc.wantAttempted {
				t.Fatalf("got %+v, want Accepted=false Attempted=%t", got, tc.wantAttempted)
			}
			if !tc.wantAttempted && got.Reason != "input-turn-changed" {
				t.Fatalf("expected input-turn-changed reason, got %+v", got)
			}
		})
	}
}
