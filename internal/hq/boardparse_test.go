package hq

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSBP001_ParseBoardBilingualAndLiveCorrelation(t *testing.T) {
	now := int64(1_760_000_000)
	updatedAt := now - 300

	zhBoard := `# 态势板

## ① 现状 — 在跑的 pane
| pane | loc | 在做什么 | 谁派的 | 状态 | 等你定 |
|---|---|---|---|---|---|
| %3 | Gtmux HQ:0.0 | 舰队中控 | gtmux hq --rotate | **值守中**：0 活跃执行者 | |
| %16 | gtmux:0.0 | 发布 v1.0.252 | 用户直派 | **已完成空闲**（events:493768 → completed）：全部通过 | |
| %14 | ccy-dev:0.0 | 新文章草稿 | 用户直派 | 等待拍板 | 等你定提 PR（#48） |
| %20 | gone-proj:0.0 | 旧任务 | HQ | 曾运行中 | |
| %2,%5,%8 | 既有工作区窗格 | 日常 shell / 工具窗格 | 既有窗格 | shell/工具（3 个） | |

### 已回收窗格（近 1 条）
| pane | loc | 在做什么 | 谁派的 | 状态 |
|---|---|---|---|---|
| 已回收 %23 | audit:0.0 | 磁盘只读盘点 | HQ | 已回收核消失 |

### 常备边界
- **本机与 HQ**：Mac CLI 与 App 均已就位，磁盘 12GB 告急。
- **常设授权**：CI 全绿按门禁合入。

### 还等你定的

**一句话就能定的**

11. 请提供三条 VPN 名称；我建议若暂不接真实监控就先暂缓。
    待办 ` + "`services-vpn-display-names`" + `。
44. 是否启用 L1+L2 自动控量？我推荐启用。
    待办 ` + "`host-proactive-storage-reclaim-467156`" + `。

## ② 交接记录 — 新的在最上面

### 2026-12-10 — 轮换接班与值守
- 02:52 **` + "`%16`" + ` 发版结案**：PR #2135 全绿合入，CLI 升至 1.0.252。
- 02:10 **` + "`%11`" + ` 扩库结案**：净增 +348 部。

### 2026-12-09 — 推进与交班
- 23:31 **` + "`%16`" + ` v1.0.251 发版**：全绿完成。
`

	live := &BoardLiveContext{
		Panes: []BoardLivePane{
			{PaneID: "%3", Loc: "Gtmux HQ:0.0", Agent: "codex", Status: "idle", Role: "supervisor", SinceSec: 120},
			{PaneID: "%16", Loc: "gtmux:0.0", Agent: "agy", Status: "working", SinceSec: 45},
			{PaneID: "%14", Loc: "ccy-dev:0.0", Agent: "claude", Status: "idle", SinceSec: 600},
			{PaneID: "%99", Loc: "new-repo:0.0", Agent: "codex", Status: "waiting", Task: "Approve migration", SinceSec: 15},
			{PaneID: "%2", Loc: "shell:0.0", Agent: "", Status: "running"},
		},
		ResourceTier:    "red",
		ResourceSummary: "disk 12 GB free",
		OpenProposals:   2,
		ActiveMatters:   3,
	}

	got := ParseBoard(zhBoard, updatedAt, now, live)
	if got == nil || got.Version != 1 {
		t.Fatalf("unexpected BoardStructured: %+v", got)
	}
	if got.Freshness.AgeSec != 300 || got.Freshness.Stale || got.Freshness.Oversize {
		t.Fatalf("unexpected freshness: %+v", got.Freshness)
	}
	if got.Fleet.ResourceTier != "red" || got.Fleet.ResourceSummary != "disk 12 GB free" {
		t.Fatalf("resource summary lost: %+v", got.Fleet)
	}
	if got.Fleet.Decisions != 2 || len(got.Decisions) != 2 {
		t.Fatalf("expected 2 decisions, got %+v", got.Decisions)
	}
	if got.Decisions[0].Number != 11 || !got.Decisions[0].HasSuggestion || got.Decisions[0].MatterID != "services-vpn-display-names" {
		t.Fatalf("unexpected decision[0]: %+v", got.Decisions[0])
	}
	if got.Decisions[0].Group != "一句话就能定的" {
		t.Fatalf("expected group 一句话就能定的, got %q", got.Decisions[0].Group)
	}

	// Verify operational priority ordering: attention (%14) -> active (%16) -> supervisor (%3) -> gone (%20) -> shell (%2,%5,%8).
	if len(got.Panes) != 5 {
		t.Fatalf("expected 5 non-reaped pane items, got %d: %+v", len(got.Panes), got.Panes)
	}
	wantOrder := []struct {
		pane string
		cat  string
	}{
		{"%14", "attention"},
		{"%16", "active"},
		{"%3", "supervisor"},
		{"%20", "gone"},
		{"", "shell"},
	}
	for i, w := range wantOrder {
		if got.Panes[i].PaneID != w.pane || got.Panes[i].Category != w.cat {
			t.Fatalf("pane[%d] = (%q, %q), want (%q, %q)", i, got.Panes[i].PaneID, got.Panes[i].Category, w.pane, w.cat)
		}
	}
	if len(got.Reaped) != 1 || got.Reaped[0].PaneID != "%23" {
		t.Fatalf("expected 1 reaped pane %%23, got %+v", got.Reaped)
	}
	if len(got.UntrackedPanes) != 1 || got.UntrackedPanes[0].PaneID != "%99" {
		t.Fatalf("expected 1 untracked live pane %%99, got %+v", got.UntrackedPanes)
	}
	if got.Fleet.DriftUntracked != 1 || got.Fleet.DriftGone != 1 {
		t.Fatalf("unexpected drift counts: untracked=%d gone=%d", got.Fleet.DriftUntracked, got.Fleet.DriftGone)
	}
	if len(got.Standing) != 2 || got.Standing[0].Label != "本机与 HQ" {
		t.Fatalf("unexpected standing items: %+v", got.Standing)
	}
	if len(got.Handoffs) != 2 || got.Handoffs[0].Date != "2026-12-10" || len(got.Handoffs[0].Entries) != 2 {
		t.Fatalf("unexpected handoffs: %+v", got.Handoffs)
	}
	if got.Handoffs[0].Entries[0].Time != "02:52" || len(got.Handoffs[0].Entries[0].Panes) != 1 || got.Handoffs[0].Entries[0].Panes[0] != "%16" {
		t.Fatalf("unexpected handoff entry[0]: %+v", got.Handoffs[0].Entries[0])
	}
	// Verify concise headline stripped noisy audit parenthetical while preserving full State.
	if strings.Contains(got.Panes[1].Headline, "events:493768") {
		t.Fatalf("expected headline to strip noisy events id, got %q", got.Panes[1].Headline)
	}
	if !strings.Contains(got.Panes[1].State, "events:493768") {
		t.Fatalf("expected full State to retain events id, got %q", got.Panes[1].State)
	}
}

func TestSBP001_ParseBoardCustomFallbackAndStableHandoffIDs(t *testing.T) {
	now := int64(1_760_000_000)
	// Custom unstructured board degrades cleanly into ExtraSections without panic.
	custom := "# Custom Notes\n\n## My Roadmap\n- Ship thing A\n- Ship thing B\n"
	gotCustom := ParseBoard(custom, now-30*3600, now, nil)
	if !gotCustom.Freshness.Stale {
		t.Fatalf("expected >24h board to be marked stale")
	}
	if len(gotCustom.ExtraSections) != 1 || gotCustom.ExtraSections[0].Title != "My Roadmap" {
		t.Fatalf("expected custom section preserved, got %+v", gotCustom.ExtraSections)
	}

	// Prepending a newer handoff group MUST preserve existing group IDs.
	before := "## ② Handoff log — newest first\n\n### 2026-12-09 — Shift A\n- 10:00 **Shipped A**: done\n"
	after := "## ② Handoff log — newest first\n\n### 2026-12-10 — Shift B\n- 09:00 **Shipped B**: done\n\n### 2026-12-09 — Shift A\n- 10:00 **Shipped A**: done\n"
	bRes := ParseBoard(before, now, now, nil)
	aRes := ParseBoard(after, now, now, nil)
	if len(bRes.Handoffs) != 1 || len(aRes.Handoffs) != 2 {
		t.Fatalf("unexpected handoff group counts: before=%d after=%d", len(bRes.Handoffs), len(aRes.Handoffs))
	}
	if bRes.Handoffs[0].ID != aRes.Handoffs[1].ID {
		t.Fatalf("handoff group ID shifted on prepend: before=%q after=%q", bRes.Handoffs[0].ID, aRes.Handoffs[1].ID)
	}
	if bRes.Handoffs[0].Entries[0].ID != aRes.Handoffs[1].Entries[0].ID {
		t.Fatalf("handoff entry ID shifted on prepend: before=%q after=%q", bRes.Handoffs[0].Entries[0].ID, aRes.Handoffs[1].Entries[0].ID)
	}
}

func TestHBNS001_ProseHandoffAndEmptyCollectionsMarshalNonNullArrays(t *testing.T) {
	now := int64(1_760_000_000)
	md := `# Situation Board

## ① Now — live panes
| pane | loc | doing | state |
|---|---|---|---|
| %16 | gtmux:0.0 | Fix talk crash | Working |

## ② Handoff log — newest first

### 2026-12-21 — Shift handoff
- 19:40 **Verified PR #2193**: CI green on %16.
- 19:40 **Verified PR #2193**: Follow-up note with identical timestamp and lead.

### 2026-12-20 — Historical archive summary
Older milestones were compacted into notes/board-archive.md after full verification.
`
	got := ParseBoard(md, now-60, now, nil)
	if len(got.Handoffs) != 2 {
		t.Fatalf("expected 2 handoff groups, got %d: %+v", len(got.Handoffs), got.Handoffs)
	}
	if len(got.Handoffs[0].Entries) != 2 || got.Handoffs[0].Entries[0].ID == got.Handoffs[0].Entries[1].ID {
		t.Fatalf("expected colliding handoff entry IDs to be disambiguated, got %+v", got.Handoffs[0].Entries)
	}
	if got.Handoffs[1].Entries == nil || len(got.Handoffs[1].Entries) != 0 {
		t.Fatalf("expected prose handoff group Entries to be non-nil empty slice, got %#v", got.Handoffs[1].Entries)
	}
	if !strings.Contains(got.Handoffs[1].Body, "board-archive.md") {
		t.Fatalf("expected prose handoff group Body preserved, got %q", got.Handoffs[1].Body)
	}

	payload := BoardPayload{
		Exists:     true,
		UpdatedAt:  now - 60,
		Text:       md,
		Structured: got,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	js := string(raw)
	if strings.Contains(js, ":null") {
		t.Fatalf("expected zero JSON null values in BoardPayload, got %s", js)
	}
	if !strings.Contains(js, `"decisions":[]`) || !strings.Contains(js, `"standing":[]`) || !strings.Contains(js, `"entries":[]`) {
		t.Fatalf("expected empty JSON arrays for decisions, standing, and prose handoff entries, got %s", js)
	}
}
