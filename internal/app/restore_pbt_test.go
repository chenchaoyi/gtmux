package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

type synthLayoutNode struct {
	kind     string // "p", "h", "v"
	w, h     int
	x, y     int
	paneNum  int
	children []synthLayoutNode
}

func drawSynthLayout(t *rapid.T, depth, x, y, w, h int, nextPane *int) synthLayoutNode {
	if depth == 0 || (w < 6 && h < 6) || rapid.IntRange(0, 2).Draw(t, fmt.Sprintf("leaf_%d_%d", depth, *nextPane)) == 0 {
		id := *nextPane
		*nextPane++
		return synthLayoutNode{kind: "p", w: w, h: h, x: x, y: y, paneNum: id}
	}
	kind := "h"
	if w < 6 || (h >= 6 && rapid.Bool().Draw(t, fmt.Sprintf("split_%d_%d", depth, *nextPane))) {
		kind = "v"
	}
	if kind == "h" {
		w1 := rapid.IntRange(2, w-3).Draw(t, fmt.Sprintf("w1_%d_%d", depth, *nextPane))
		w2 := w - w1 - 1
		c1 := drawSynthLayout(t, depth-1, x, y, w1, h, nextPane)
		c2 := drawSynthLayout(t, depth-1, x+w1+1, y, w2, h, nextPane)
		return synthLayoutNode{kind: "h", w: w, h: h, x: x, y: y, children: []synthLayoutNode{c1, c2}}
	}
	h1 := rapid.IntRange(2, h-3).Draw(t, fmt.Sprintf("h1_%d_%d", depth, *nextPane))
	h2 := h - h1 - 1
	c1 := drawSynthLayout(t, depth-1, x, y, w, h1, nextPane)
	c2 := drawSynthLayout(t, depth-1, x, y+h1+1, w, h2, nextPane)
	return synthLayoutNode{kind: "v", w: w, h: h, x: x, y: y, children: []synthLayoutNode{c1, c2}}
}

func encodeLegacy37(n synthLayoutNode) string {
	geom := fmt.Sprintf("%dx%d,%d,%d", n.w, n.h, n.x, n.y)
	if n.kind == "p" {
		return fmt.Sprintf("%s,%d", geom, n.paneNum)
	}
	parts := make([]string, len(n.children))
	for i, c := range n.children {
		parts[i] = encodeLegacy37(c)
	}
	if n.kind == "h" {
		return geom + "{" + strings.Join(parts, ",") + "}"
	}
	return geom + "[" + strings.Join(parts, ",") + "]"
}

func toJSONNode38(n synthLayoutNode, idOffset int) tmuxLayoutNode {
	out := tmuxLayoutNode{T: n.kind, W: n.w, H: n.h, X: n.x, Y: n.y}
	if n.kind == "p" {
		out.I = fmt.Sprintf("%%%d", n.paneNum+idOffset)
		return out
	}
	out.C = make([]tmuxLayoutNode, len(n.children))
	for i, c := range n.children {
		out.C[i] = toJSONNode38(c, idOffset)
	}
	return out
}

func TestPBT022_TmuxLayoutIsomorphismAndResurrectShellSafety(t *testing.T) {
	t.Run("tmux 3.7 legacy and 3.8 JSON encodings normalize identically with zero false drift", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			nextPane := 0
			w := rapid.IntRange(40, 240).Draw(t, "w")
			h := rapid.IntRange(20, 80).Draw(t, "h")
			tree := drawSynthLayout(t, 3, 0, 0, w, h, &nextPane)

			legacy := "a1b2," + encodeLegacy37(tree)
			idOffset := rapid.IntRange(1, 500).Draw(t, "idOffset")
			jRoot := toJSONNode38(tree, idOffset)
			jb, err := json.Marshal(tmuxLayoutJSON{V: 2, L: &jRoot})
			if err != nil {
				t.Fatal(err)
			}
			v2 := string(jb)

			norm37 := normalizeLayout(legacy)
			norm38 := normalizeLayout(v2)
			if norm37 == "" || norm37 != norm38 {
				t.Fatalf("cross-version normalization diverged:\n3.7: %s -> %q\n3.8: %s -> %q", legacy, norm37, v2, norm38)
			}
			if !isLayoutField(legacy) || !isLayoutField(v2) {
				t.Fatalf("isLayoutField failed: legacy=%t v2=%t", isLayoutField(legacy), isLayoutField(v2))
			}

			if normalizeLayout(norm37) != norm37 || normalizeLayout(norm38) != norm38 {
				t.Fatalf("normalizeLayout not idempotent: norm37=%q -> %q", norm37, normalizeLayout(norm37))
			}
			saved := []windowShape{{Session: "work", Index: "0", Layout: norm37, Panes: nextPane}}
			live := []windowShape{{Session: "work", Index: "0", Layout: norm38, Panes: nextPane}}
			if drift := layoutDrift(saved, live); len(drift) != 0 {
				t.Fatalf("unexpected layout drift across 3.7/3.8 identical geometry: %v", drift)
			}
		})
	})

	t.Run("unshifted colon-prefixed title with truncated trailing field never misclassifies as shifted unclear pane", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			sess := rapid.StringMatching(`[a-z]{2,8}`).Draw(t, "sess")
			title := ":" + rapid.StringMatching(`[a-zA-Z0-9_-]{2,12}`).Draw(t, "title")
			dir := ":/Users/test/" + rapid.StringMatching(`[a-z]{2,8}`).Draw(t, "dir")
			shell := rapid.SampledFrom([]string{"zsh", "bash", "fish", "-zsh"}).Draw(t, "shell")

			// Normal 10-field idle shell with colon-prefixed title -> must parse as unshifted shell.
			normalLine := strings.Join([]string{"pane", sess, "0", "1", ":*", "0", title, dir, "1", shell}, "\t")
			sp, ok := parseSavedPaneLine(normalLine)
			if !ok || sp.Shifted || sp.Cmd != shell || sp.evidence().allowsResume() {
				t.Fatalf("normal colon-titled shell misparsed: ok=%t sp=%+v", ok, sp)
			}

			// Truncated 9-field line (f[7] is dir, NOT "0"/"1") must be rejected rather than misparsed as shifted.
			truncLine := strings.Join([]string{"pane", sess, "0", "1", ":*", "0", title, dir, "1"}, "\t")
			if sp2, ok2 := parseSavedPaneLine(truncLine); ok2 {
				t.Fatalf("truncated colon-titled line misparsed as shifted: %+v", sp2)
			}

			// Genuine shifted line (f[6] is :dir, f[7] is "0" or "1", f[8] is shell) must parse as shifted shell and refuse resume.
			active := rapid.SampledFrom([]string{"0", "1"}).Draw(t, "active")
			shiftedLine := strings.Join([]string{"pane", sess, "0", "1", ":*", "0", dir, active, shell}, "\t")
			sp3, ok3 := parseSavedPaneLine(shiftedLine)
			if !ok3 || !sp3.Shifted || sp3.Cmd != shell || sp3.evidence().allowsResume() {
				t.Fatalf("genuine shifted shell misparsed: ok=%t sp=%+v", ok3, sp3)
			}
		})
	})
}
