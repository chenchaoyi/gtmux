package codexrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// TestPBT033_WireFrameStreamingAndOversizeBound verifies that codexrpc wire
// reading drains arbitrary interleaved >64 notifications, string-ID server
// requests, and multi-megabyte multi-frame streams without prematurely aborting
// before the target integer response arrives, while rejecting any single frame
// larger than maxWireFrameBytes (PBT-033).
func TestPBT033_WireFrameStreamingAndOversizeBound(t *testing.T) {
	largePayloadFrame := `{"method":"item/output","params":{"chunk":"` + strings.Repeat("a", 256*1024) + `"}}` + "\n"
	oversizeBody := strings.Repeat("z", maxWireFrameBytes+32)

	t.Run("InterleavedNotificationsStringIDsAndMultiMiB", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			targetID := rapid.IntRange(2, 500).Draw(rt, "targetID")
			// Weight counts both below and well above the legacy 64-frame cliff.
			prefixCount := rapid.OneOf(
				rapid.IntRange(0, 10),
				rapid.IntRange(65, 140),
			).Draw(rt, "prefixCount")
			largeFrames := rapid.OneOf(
				rapid.Just(0),
				rapid.IntRange(1, 2),
				rapid.Just(9), // 9 * 256 KiB = 2.25 MiB > maxWireFrameBytes
			).Draw(rt, "largeFrames")

			readers := make([]io.Reader, 0, prefixCount+largeFrames+1)
			for i := 0; i < prefixCount; i++ {
				kind := rapid.IntRange(0, 2).Draw(rt, fmt.Sprintf("kind_%d", i))
				switch kind {
				case 0:
					readers = append(readers, strings.NewReader(fmt.Sprintf(`{"method":"notify/%d","params":{"n":%d}}`+"\n", i, i)))
				case 1:
					strID := rapid.StringOfN(rapid.RuneFrom([]rune("abcdefghijklmnopqrstuvwxyz0123456789-_")), 1, 16, 16).Draw(rt, fmt.Sprintf("strID_%d", i))
					readers = append(readers, strings.NewReader(fmt.Sprintf(`{"id":%q,"method":"server/request","params":{}}`+"\n", strID)))
				default:
					otherID := targetID + 1 + rapid.IntRange(0, 50).Draw(rt, fmt.Sprintf("otherID_%d", i))
					readers = append(readers, strings.NewReader(fmt.Sprintf(`{"id":%d,"result":{"ignored":true}}`+"\n", otherID)))
				}
			}
			for i := 0; i < largeFrames; i++ {
				readers = append(readers, strings.NewReader(largePayloadFrame))
			}
			wantTag := rapid.StringOfN(rapid.RuneFrom([]rune("abcdef0123456789")), 4, 16, 16).Draw(rt, "wantTag")
			readers = append(readers, strings.NewReader(fmt.Sprintf(`{"id":%d,"result":{"tag":%q}}`+"\n", targetID, wantTag)))

			w := newWire(connection{reader: io.MultiReader(readers...), writer: &bytes.Buffer{}})
			got, err := w.read(context.Background(), targetID)
			if err != nil {
				rt.Fatalf("wire.read failed across %d prefix frames + %d large frames: %v", prefixCount, largeFrames, err)
			}
			var res struct {
				Tag string `json:"tag"`
			}
			if err := json.Unmarshal(got.Result, &res); err != nil || res.Tag != wantTag {
				rt.Fatalf("wire.read returned wrong result %s (want tag=%q): %v", string(got.Result), wantTag, err)
			}
		})
	})

	t.Run("OversizeSingleFrameRejected", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			targetID := rapid.IntRange(2, 100).Draw(rt, "targetID")
			validPrefix := rapid.IntRange(0, 5).Draw(rt, "validPrefix")
			readers := make([]io.Reader, 0, validPrefix+2)
			for i := 0; i < validPrefix; i++ {
				readers = append(readers, strings.NewReader(`{"method":"ok","params":{}}`+"\n"))
			}
			readers = append(readers,
				strings.NewReader(`{"method":"oversize","params":"`),
				strings.NewReader(oversizeBody),
				strings.NewReader(`"}`+"\n"),
				strings.NewReader(fmt.Sprintf(`{"id":%d,"result":{"ok":true}}`+"\n", targetID)),
			)
			w := newWire(connection{reader: io.MultiReader(readers...), writer: &bytes.Buffer{}})
			if got, err := w.read(context.Background(), targetID); err == nil {
				rt.Fatalf("oversize single frame was not rejected; got %+v", got)
			}
		})
	})
}
