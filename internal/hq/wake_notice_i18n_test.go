package hq

import (
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/hqnudge"
	"github.com/chenchaoyi/gtmux/internal/i18n"
)

// HQW-003: Verify standalone submission-unknown does not spam desktop banners, actionable
// channel notices localize to Chinese under lang=zh, coalesce under channel/wake-delivery,
// and clear hq-channel.attention on recovery.
func TestHQW003_LocalizedCoalescedChannelNoticesAndUnknownSuppression(t *testing.T) {
	sent := captureAttention(t)
	oldLang := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(oldLang) })
	i18n.SetLang("zh")

	const now = 1_795_920_000

	// 1. Standalone submission-unknown must NOT emit a desktop banner.
	watchWakeHealth(now, hqnudge.Health{
		Queued:    0,
		Uncertain: 8,
		Issues: []hqnudge.WakeIssue{
			{Reason: "submission-unknown", FirstAt: now - 86400, LastAt: now},
		},
	})
	if len(*sent) != 0 {
		t.Fatalf("standalone submission-unknown emitted desktop banner: %#v", *sent)
	}
	requireAttentionSnapshot(t, "channel", "[]")

	// 2. Actionable channel issue emits Chinese title/body with stable AttentionID and
	//    updates hq-channel.attention.
	watchWakeHealth(now+10, hqnudge.Health{
		Queued:    12,
		Uncertain: 2,
		Issues: []hqnudge.WakeIssue{
			{Reason: "queue-pressure", FirstAt: now + 10, LastAt: now + 10},
		},
	})
	if len(*sent) != 1 {
		t.Fatalf("expected 1 Chinese channel banner, got %#v", *sent)
	}
	got := (*sent)[0]
	if got.Title != "HQ 唤醒投递需要处理" || got.AttentionID != "channel/wake-delivery" ||
		!strings.Contains(got.Message, "当前队列：12 待投递") || !strings.Contains(got.Message, "唤醒队列已达容量上限") {
		t.Fatalf("unexpected Chinese channel notice: %#v", got)
	}
	requireAttentionSnapshot(t, "channel", `["channel/wake-delivery"]`)

	// 3. Recovery clears hq-channel.attention without emitting another banner.
	watchWakeHealth(now+20, hqnudge.Health{})
	if len(*sent) != 1 {
		t.Fatalf("recovery emitted extra banner: %#v", *sent)
	}
	requireAttentionSnapshot(t, "channel", "[]")

	// 4. Workspace and Relay notices also localize cleanly in Chinese.
	WatchWorkspaceAttention(now+30, []WorkspaceAttention{{MatterID: "m-1", EvidenceID: "q-1", NeedsUser: true}})
	WatchRelayAttention(now+30, []RelayAttention{{ID: "rep-1", Since: now}})
	if len(*sent) != 3 || (*sent)[1].Title != "HQ 工作台需要处理" || (*sent)[2].Title != "HQ 汇报仍待处理" {
		t.Fatalf("workspace/relay Chinese localization failed: %#v", *sent)
	}
}
