package app

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/i18n"
)

func idShape(name, raw string, count int) windowShape {
	return windowShape{Session: name, Index: "0", Panes: count, Layout: normalizeLayout(raw), PaneIDs: layoutPaneIDs(raw)}
}

func TestRestorePaneIDReceiptFollowsLayoutPositionNotNumericIDOrder(t *testing.T) {
	saved := idShape("example", "37e9,189x48,0,0{94x48,0,0,44,94x48,95,0,12}", 2)
	live := idShape("example", "b81c,189x48,0,0{94x48,0,0,7,94x48,95,0,81}", 2)
	if !reflect.DeepEqual(saved.PaneIDs, []string{"%44", "%12"}) {
		t.Fatal(saved.PaneIDs)
	}
	out := renderRestorePaneIDs([]windowShape{saved}, []windowShape{live}, 80)
	for _, want := range []string{"example:0", "%44 → %7", "%12 → %81"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q: %s", want, out)
		}
	}
	if strings.Contains(out, "%12 → %7") {
		t.Fatal("receipt sorted IDs instead of matching spatial positions")
	}
}

func TestRestoreReconciliationActuallyPrintsPaneIDReceipt(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("RESTORE_TEST_WINDOWS", "example\t0\t2\tb81c,189x48,0,0{94x48,0,0,7,94x48,95,0,81}\n")
	useDoctorTmuxStub(t, "[ \"$1\" = -u ] || exit 8\n[ \"$2\" = list-windows ] || exit 9\nprintf '%s' \"$RESTORE_TEST_WINDOWS\"\n")
	save := writeShapeSave(t,
		shapeWin("example", "0", "37e9,189x48,0,0{94x48,0,0,44,94x48,95,0,12}"),
		shapePane("example", "0", "0"), shapePane("example", "0", "1"))
	out := captureStdout(t, func() { reportLayoutDrift(save) })
	for _, want := range []string{"example:0", "%44 → %7", "%12 → %81"} {
		if !strings.Contains(out, want) {
			t.Fatalf("restore path omitted %q: %s", want, out)
		}
	}
	t.Logf("Synthetic ID receipt:\n%s", out)
}

func TestRestorePaneIDReceiptDoesNotGuessAcrossLayoutDrift(t *testing.T) {
	saved := idShape("example", "37e9,189x48,0,0{94x48,0,0,44,94x48,95,0,12}", 2)
	for _, live := range []windowShape{
		idShape("example", "b81c,189x48,0,0[189x24,0,0,7,189x23,0,25,81]", 2),
		idShape("example", "b81c,189x48,0,0{62x48,0,0,7,62x48,63,0,81,63x48,126,0,90}", 3),
	} {
		if correspondingPaneIDs(saved, live) {
			t.Fatal("different layout was treated as certain correspondence")
		}
		out := renderRestorePaneIDs([]windowShape{saved}, []windowShape{live}, 80)
		for _, id := range append(saved.PaneIDs, live.PaneIDs...) {
			if !strings.Contains(out, id) {
				t.Fatalf("receipt omitted %s: %s", id, out)
			}
		}
		if strings.Contains(out, "%44 → %7") {
			t.Fatal("guessed an individual match")
		}
	}
	// A single pane has no ambiguity even when the terminal was resized.
	if !correspondingPaneIDs(idShape("one", "1234,80x24,0,0,44", 1), idShape("one", "4321,120x40,0,0,7", 1)) {
		t.Fatal("single-pane window lost its unambiguous correspondence")
	}
}

func TestRestorePaneIDsHandleLegacyMissingAndDuplicateEvidence(t *testing.T) {
	if layoutPaneIDs("80x24,0,0,1") != nil {
		t.Fatal("accepted an unrecognized layout field")
	}
	if layoutPaneIDs("1234,80x24,0,0{40x24,0,0,1,39x24,41,0,1}") != nil {
		t.Fatal("accepted duplicate IDs")
	}
	saved := windowShape{Session: "legacy", Index: "0", Panes: 1}
	live := idShape("legacy", "1234,80x24,0,0,7", 1)
	if correspondingPaneIDs(saved, live) {
		t.Fatal("invented a saved ID")
	}
	out := renderRestorePaneIDs([]windowShape{saved}, []windowShape{live}, 80)
	if !strings.Contains(out, "%7") {
		t.Fatal("legacy backup hid the current ID")
	}
	missing := idShape("missing", "1234,80x24,0,0,44", 1)
	out = renderRestorePaneIDs([]windowShape{missing}, []windowShape{live}, 80)
	if !strings.Contains(out, "%44") || strings.Contains(out, "%7") {
		t.Fatal("missing window borrowed an unrelated live pane")
	}
	if renderRestorePaneIDs([]windowShape{missing}, nil, 80) != "" {
		t.Fatal("failed live read was treated as a missing window")
	}
}

func TestRestorePaneIDReceiptWrapsWithoutDroppingIDsOrTerminalControls(t *testing.T) {
	saved := idShape("example\n\x1b[31m\u009b", "37e9,189x48,0,0{94x48,0,0,44,94x48,95,0,12}", 2)
	live := saved
	live.PaneIDs = []string{"%7", "%81"}
	for _, lang := range []string{"en", "zh"} {
		old := i18n.Lang()
		i18n.SetLang(lang)
		out := renderRestorePaneIDs([]windowShape{saved}, []windowShape{live}, 20)
		i18n.SetLang(old)
		for _, id := range []string{"%44", "%12", "%7", "%81"} {
			if !strings.Contains(out, id) {
				t.Fatal(id, out)
			}
		}
		if strings.ContainsAny(out, "\x1b\u009b\r\t") {
			t.Fatal("terminal control characters escaped sanitation")
		}
		for _, line := range strings.Split(out, "\n") {
			if i18n.DispWidth(line) > 20 {
				t.Fatal("overflow", line)
			}
		}
	}
}

func TestRestoreWarningExplainsCountDifferenceAndGivesSafeNextStep(t *testing.T) {
	old := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(old) })
	for _, lang := range []string{"en", "zh"} {
		i18n.SetLang(lang)
		saved := idShape("example", "1234,80x24,0,0,44", 2)
		live := idShape("example", "4321,80x24,0,0,7", 3)
		out := renderLayoutDrift(19, layoutDrift([]windowShape{saved}, []windowShape{live}), 80)
		for _, want := range []string{i18n.Tr("saved 2, now 3", "备份 2 个，现在 3 个"), i18n.Tr("1 extra", "多了 1 个"), i18n.Tr("before closing", "确认不需要后再关闭"), "gtmux focus %7", restoreTraceHint} {
			if !strings.Contains(strings.Join(strings.Fields(out), ""), strings.Join(strings.Fields(want), "")) {
				t.Fatalf("missing %q: %s", want, out)
			}
		}
		if strings.Contains(out, "kill-pane") || strings.Contains(out, "default arrangement") {
			t.Fatal("unsafe or unsupported advice", out)
		}
		t.Logf("%s synthetic warning:\n%s", lang, out)
	}
}

func TestRestoreSaveAgeNoteUsesNaturalChineseUnits(t *testing.T) {
	old := i18n.Lang()
	i18n.SetLang("zh")
	t.Cleanup(func() { i18n.SetLang(old) })
	save := writeSaveWithAge(t, 6*time.Minute)
	out := saveAgeNote(save, time.Now())
	for _, want := range []string{"本次使用", "布局备份", "6 分钟前保存", "保存之后的改动不会恢复"} {
		if !strings.Contains(out, want) {
			t.Fatal(want, out)
		}
	}
	if strings.Contains(out, "6m") || strings.Contains(out, "不在里面") {
		t.Fatal(out)
	}
}

func TestRestorePaneIDsSupportTmux38JSONAndCrossVersionLegacy(t *testing.T) {
	v2Single := `{"V":2,"L":{"t":"p","w":210,"h":61,"x":0,"y":0,"a":true,"i":0,"I":"%1"}}`
	v2HorizSaved := `{"V":2,"L":{"t":"h","w":189,"h":48,"x":0,"y":0,"c":[{"t":"p","w":94,"h":48,"x":0,"y":0,"l":0,"i":0,"I":"%44"},{"t":"p","w":94,"h":48,"x":95,"y":0,"a":true,"i":1,"I":"%12"}]}}`
	v2HorizLive := `{"V":2,"L":{"t":"h","w":189,"h":48,"x":0,"y":0,"c":[{"t":"p","w":94,"h":48,"x":0,"y":0,"a":true,"i":0,"I":"%7"},{"t":"p","w":94,"h":48,"x":95,"y":0,"i":1,"I":"%81"}]}}`
	v2Nested := `{"V":2,"L":{"t":"v","w":100,"h":40,"x":0,"y":0,"c":[{"t":"p","w":100,"h":20,"x":0,"y":0,"l":1,"i":0,"I":"%0"},{"t":"h","w":100,"h":19,"x":0,"y":21,"c":[{"t":"p","w":50,"h":19,"x":0,"y":21,"l":0,"i":1,"I":"%1"},{"t":"p","w":49,"h":19,"x":51,"y":21,"a":true,"i":2,"I":"%2"}]}]}}`
	legacyHoriz := "37e9,189x48,0,0{94x48,0,0,44,94x48,95,0,12}"
	legacyNested := "abcd,100x40,0,0[100x20,0,0,10,100x19,0,21{50x19,0,21,11,49x19,51,21,12}]"

	if got := normalizeLayout(v2Single); got != "210x61,0,0" {
		t.Fatalf("v2Single normalize = %q", got)
	}
	if got := normalizeLayout(v2HorizSaved); got != normalizeLayout(legacyHoriz) {
		t.Fatalf("cross-version horizontal mismatch: v2=%q legacy=%q", got, normalizeLayout(legacyHoriz))
	}
	if got := normalizeLayout(v2Nested); got != normalizeLayout(legacyNested) {
		t.Fatalf("cross-version nested mismatch: v2=%q legacy=%q", got, normalizeLayout(legacyNested))
	}
	if got := layoutPaneIDs(v2Nested); !reflect.DeepEqual(got, []string{"%0", "%1", "%2"}) {
		t.Fatalf("nested pane IDs = %v", got)
	}

	// V2-to-V2 and legacy-to-V2 pairing must preserve spatial order and confirm correspondence.
	for _, tc := range []struct {
		name  string
		saved windowShape
		live  windowShape
	}{
		{"v2-to-v2", idShape("MP", v2HorizSaved, 2), idShape("MP", v2HorizLive, 2)},
		{"legacy-to-v2", idShape("MP", legacyHoriz, 2), idShape("MP", v2HorizLive, 2)},
		{"v2-to-legacy", idShape("MP", v2HorizSaved, 2), idShape("MP", "b81c,189x48,0,0{94x48,0,0,7,94x48,95,0,81}", 2)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !correspondingPaneIDs(tc.saved, tc.live) {
				t.Fatalf("expected confirmed correspondence: saved=%+v live=%+v", tc.saved, tc.live)
			}
			if drift := layoutDrift([]windowShape{tc.saved}, []windowShape{tc.live}); len(drift) != 0 {
				t.Fatalf("unexpected drift: %+v", drift)
			}
			out := renderRestorePaneIDs([]windowShape{tc.saved}, []windowShape{tc.live}, 80)
			for _, want := range []string{"MP:0", "%44 → %7", "%12 → %81"} {
				if !strings.Contains(out, want) {
					t.Fatalf("missing %q in receipt:\n%s", want, out)
				}
			}
		})
	}
}

func TestRestorePaneIDsRejectMalformedOrAmbiguousTmux38JSON(t *testing.T) {
	invalidLayouts := []string{
		`{"V":1,"L":{"t":"p","w":80,"h":24,"x":0,"y":0,"I":"%1"}}`,
		`{"V":2,"L":{"t":"x","w":80,"h":24,"x":0,"y":0,"I":"%1"}}`,
		`{"V":2,"L":{"t":"h","w":80,"h":24,"x":0,"y":0,"c":[]}}`,
		`{"V":2,"L":{"t":"p","w":0,"h":24,"x":0,"y":0,"I":"%1"}}`,
		`{"V":2,"L":null}`,
		`{not-json}`,
	}
	for _, raw := range invalidLayouts {
		if isLayoutField(raw) {
			t.Fatalf("accepted invalid JSON layout: %s", raw)
		}
		if ids := layoutPaneIDs(raw); ids != nil {
			t.Fatalf("extracted pane IDs from invalid JSON layout %s: %v", raw, ids)
		}
	}

	// Valid geometry but missing, malformed, or duplicate leaf pane IDs must fail closed on IDs.
	badIDLayouts := []string{
		`{"V":2,"L":{"t":"p","w":80,"h":24,"x":0,"y":0}}`,
		`{"V":2,"L":{"t":"p","w":80,"h":24,"x":0,"y":0,"I":"pane1"}}`,
		`{"V":2,"L":{"t":"h","w":80,"h":24,"x":0,"y":0,"c":[{"t":"p","w":40,"h":24,"x":0,"y":0,"I":"%1"},{"t":"p","w":39,"h":24,"x":41,"y":0,"I":"%1"}]}}`,
	}
	for _, raw := range badIDLayouts {
		if !isLayoutField(raw) {
			t.Fatalf("rejected structurally valid geometry: %s", raw)
		}
		if ids := layoutPaneIDs(raw); ids != nil {
			t.Fatalf("accepted missing/malformed/duplicate leaf pane IDs %s: %v", raw, ids)
		}
		saved := idShape("bad", raw, 1)
		live := idShape("bad", `{"V":2,"L":{"t":"p","w":80,"h":24,"x":0,"y":0,"I":"%9"}}`, 1)
		if correspondingPaneIDs(saved, live) {
			t.Fatalf("guessed correspondence for layout without valid IDs: %s", raw)
		}
	}
}

func TestRestorePaneIDsHighlightDriftedRowsAndCounts(t *testing.T) {
	old := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(old) })
	saved := []windowShape{
		idShape("alpha", "1234,80x24,0,0,1", 1),
		idShape("drift", "1234,80x24,0,0,2", 1),
	}
	live := []windowShape{
		idShape("alpha", "1234,80x24,0,0,10", 1),
		idShape("drift", "1234,80x24,0,0{40x24,0,0,20,39x24,41,0,21}", 2),
	}
	for _, tc := range []struct {
		lang, wantHeader string
	}{
		{"en", "(1 ok · 1 diff)"},
		{"zh", "（1 正常 · 1 差异）"},
	} {
		i18n.SetLang(tc.lang)
		out := renderRestorePaneIDs(saved, live, 80)
		if !strings.Contains(out, tc.wantHeader) || !strings.Contains(out, "⚠ drift:0") {
			t.Fatalf("%s: expected diff summary %q and highlighted row:\n%s", tc.lang, tc.wantHeader, out)
		}
		if strings.Contains(out, "⚠ alpha:0") {
			t.Fatalf("%s: matched row should not carry diff marker:\n%s", tc.lang, out)
		}
	}
}
