package hqnudge

import (
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/agentclient"
	"github.com/chenchaoyi/gtmux/internal/dispatch"
)

func TestHQAD003DSHNativeWakeAndFrameNormalization(t *testing.T) {
	// 1. agentclient.NormalizeFrame turns dst chrome into empty / draft composer lines.
	emptyDST := "  ╭──────╮\n  \x1b[2m⌸ \x1b[22m❯  \x1b[2m⛶\x1b[22m\n  ╰──────╯\n"
	normEmpty := agentclient.NormalizeFrame(emptyDST, true)
	draft, structured := dispatch.DraftOfColored(normEmpty)
	if !structured || strings.TrimSpace(draft) != "" {
		t.Fatalf("NormalizeFrame empty dst: draft=%q structured=%v, want empty & structured", draft, structured)
	}

	draftDST := "  ╭──────╮\n  \x1b[2m⌸ \x1b[22m❯ INSERT half typed \x1b[2m⛶\x1b[22m\n  ╰──────╯\n"
	normDraft := agentclient.NormalizeFrame(draftDST, true)
	draft2, structured2 := dispatch.DraftOfColored(normDraft)
	if !structured2 || strings.TrimSpace(draft2) != "half typed" {
		t.Fatalf("NormalizeFrame drafted dst: draft=%q structured=%v, want 'half typed'", draft2, structured2)
	}

	// 2. prepareNativeWakeFor accepts WrapIO (io.Accepted != nil) for dsh and delivers via dispatch.Deliver.
	origIO := nativeWakeIO
	origTarget := nativeWakeTarget
	origIdentity := nativeWakeIdentity
	t.Cleanup(func() {
		nativeWakeIO = origIO
		nativeWakeTarget = origTarget
		nativeWakeIdentity = origIdentity
	})

	nativeWakeTarget = func() string { return "%20" }
	nativeWakeIdentity = func(string) string { return "0123456789abcdef0123456789abcdef" }

	var gotDeliveryID, pasted string
	accepted := false
	nativeWakeIO = func(pane string, agentCmd ...string) dispatch.IO {
		return dispatch.IO{
			Begin: func(opts dispatch.Opts, text string) {
				gotDeliveryID = opts.DeliveryID
			},
			Capture:      func() string { return "❯ " + pasted },
			CaptureColor: func() string { return "❯ " + pasted },
			Paste:        func(text string) error { pasted = text; return nil },
			Enter:        func() error { accepted = true; pasted = ""; return nil },
			Accepted:     func() bool { return accepted },
			Events: func(since int64) []dispatch.Ev {
				if !accepted {
					return nil
				}
				return []dispatch.Ev{{Kind: dispatch.EvSubmit, Head: dispatch.NormalizeNeedle("» gtmux·tick │ ok · #a1b2c3"), Ts: since}}
			},
			Now:   func() int64 { return 1000 },
			Sleep: func() {},
		}
	}

	submit := prepareNativeWakeFor("%20", dispatch.Opts{}, nil)
	if submit == nil {
		t.Fatal("prepareNativeWakeFor returned nil for dsh WrapIO (io.Accepted != nil)")
	}
	res, managed := submit("» gtmux·tick │ ok · #a1b2c3", "#a1b2c3")
	if !managed || !res.Delivered || res.State != dispatch.StateLanded {
		t.Fatalf("dsh native wake result = (%+v, managed=%v), want delivered StateLanded", res, managed)
	}
	if gotDeliveryID != "hq-wake-#a1b2c3" {
		t.Fatalf("DeliveryID = %q, want hq-wake-#a1b2c3", gotDeliveryID)
	}
}
