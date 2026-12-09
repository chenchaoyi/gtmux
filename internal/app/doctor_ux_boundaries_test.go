package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/hq"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestDUX001DoctorFixSummaryAndPushCopyConcise(t *testing.T) {
	prev := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(prev) })

	for _, lang := range []string{"en", "zh"} {
		i18n.SetLang(lang)
		for _, applied := range []int{0, 1} {
			s := &fixState{}
			out := captureStdout(t, func() {
				if rc := s.finish(applied, []dsection{{"tmux", []dcheck{{stRec, "history-limit", "2000", "raise to ~50000"}}}}); rc != 0 {
					t.Fatalf("finish rc = %d, want 0", rc)
				}
			})
			for _, banned := range []string{
				"steps may have been skipped",
				"need a separate action",
				"可能跳过了修复步骤",
				"也可能需要另行处理",
			} {
				if strings.Contains(out, banned) {
					t.Errorf("lang=%s applied=%d summary still contains roundabout phrase %q:\n%s", lang, applied, banned, out)
				}
			}
			if !strings.Contains(out, "1 ") && !strings.Contains(out, "1 项") {
				t.Errorf("lang=%s applied=%d summary should report remaining count: %q", lang, applied, out)
			}
		}

		// Active push failure guidance must omit implementation jargon like "(non-dead errors)".
		now := int64(1700001000)
		chk := evalLiveActivityHealth(liveActivityHealth{
			registered:        1,
			lastPush:          now - 60,
			actFails:          3,
			actLastFail:       now - 10,
			actConsecFails:    3,
			hasActConsecFails: true,
			now:               now,
		})
		if chk.status != stRec {
			t.Fatalf("lang=%s active failure status = %v, want stRec", lang, chk.status)
		}
		for _, jargon := range []string{"non-dead", "非失效 token"} {
			if strings.Contains(chk.note, jargon) {
				t.Errorf("lang=%s push warning leaked implementation jargon %q: %q", lang, jargon, chk.note)
			}
		}
	}
}

func TestDUX002LiveActivityRecoverySilencesDoctorWarning(t *testing.T) {
	prev := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(prev) })
	now := int64(1700002000)

	for _, lang := range []string{"en", "zh"} {
		i18n.SetLang(lang)

		// 1. Consecutive failures reset to 0 after recovery: stOK, no failure count in value, calm note.
		recovered := evalLiveActivityHealth(liveActivityHealth{
			registered:         1,
			lastPush:           now - 5,
			actLastSuccess:     now - 5,
			actFails:           24,
			actLastFail:        now - 29*60,
			actConsecFails:     0,
			hasActConsecFails:  true,
			pushFails:          2,
			pushLastFail:       now - 40*60,
			pushConsecFails:    0,
			hasPushConsecFails: true,
			now:                now,
		})
		if recovered.status != stOK {
			t.Fatalf("lang=%s recovered push should be stOK, got %+v", lang, recovered)
		}
		if strings.Contains(recovered.value, "24") || strings.Contains(recovered.value, "fail") || strings.Contains(recovered.value, "失败") {
			t.Errorf("lang=%s recovered value should not show historical failure count: %q", lang, recovered.value)
		}
		if !strings.Contains(recovered.note, "26") {
			t.Errorf("lang=%s recovered note should calmly preserve recovery context: %q", lang, recovered.note)
		}

		// 2. Older serve without consecutive fields still silences warning when lastPush > actLastFail.
		legacyRecovered := evalLiveActivityCheck(1, now-5, 24, now-29*60, 0, 0, 0, now)
		if legacyRecovered.status != stOK {
			t.Fatalf("lang=%s legacy recovered check should be stOK, got %+v", lang, legacyRecovered)
		}

		// 3. Push-to-Start idle state with recovered historical failures stays stOK.
		ptsRecovered := evalLiveActivityHealth(liveActivityHealth{
			registered:         0,
			startTokens:        1,
			actFails:           5,
			actConsecFails:     0,
			hasActConsecFails:  true,
			pushFails:          1,
			pushConsecFails:    0,
			hasPushConsecFails: true,
			now:                now,
		})
		if ptsRecovered.status != stOK {
			t.Fatalf("lang=%s Push-to-Start recovered should be stOK, got %+v", lang, ptsRecovered)
		}

		// 4. Ongoing consecutive failure warns clearly.
		stillFailing := evalLiveActivityHealth(liveActivityHealth{
			registered:         1,
			lastPush:           now - 300,
			actFails:           24,
			actLastFail:        now - 10,
			actConsecFails:     3,
			hasActConsecFails:  true,
			pushConsecFails:    0,
			hasPushConsecFails: true,
			now:                now,
		})
		if stillFailing.status != stRec || !strings.Contains(stillFailing.value, "3") {
			t.Fatalf("lang=%s active consecutive failures must warn with active count, got %+v", lang, stillFailing)
		}
	}
}

func TestDUX003DoctorBoardIgnoresSingleOversizeCellsWarnsOnCorruptOrOverall(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GTMUX_LANG", "zh")
	now := time.Now().Unix()

	boardPath := hq.BoardPath()
	if err := os.MkdirAll(filepath.Dir(boardPath), 0o700); err != nil {
		t.Fatal(err)
	}

	// 1. Single entries over BoardCellBudget (400 chars), whole board well within 32 KiB / 250 lines -> stOK (HQ self-check owns trimming).
	longLine := "| %14 | " + strings.Repeat("态", hq.BoardCellBudget+300) + " |\n"
	if err := os.WriteFile(boardPath, []byte("# 态势板\n\n"+longLine), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, _ := hq.OversizeBoardCells(); n != 1 {
		t.Fatalf("setup expected 1 oversize board cell, got %d", n)
	}
	row := rowHQBoard(now)
	if row.status != stOK {
		t.Fatalf("single oversize board cell should be handled by HQ self-check, not warn user in doctor: %+v", row)
	}

	// 2. Corrupted (non-UTF-8) board file still warns user in doctor.
	if err := os.WriteFile(boardPath, []byte{0xff, 0xfe, 0xfd}, 0o600); err != nil {
		t.Fatal(err)
	}
	corruptRow := rowHQBoard(now)
	if corruptRow.status != stRec {
		t.Fatalf("corrupted board file must warn in doctor, got %+v", corruptRow)
	}

	// 3. Whole board exceeding overall budget (>250 lines) still warns user in doctor.
	oversize := strings.Repeat("- handoff item\n", hq.BoardLineBudget+10)
	if err := os.WriteFile(boardPath, []byte(oversize), 0o600); err != nil {
		t.Fatal(err)
	}
	overRow := rowHQBoard(now)
	if overRow.status != stRec {
		t.Fatalf("overall oversize board must warn in doctor, got %+v", overRow)
	}
	_ = state.HQHome()
}

func TestDUX004DoctorSessionHealthAlignsWithAutoRotate(t *testing.T) {
	prev := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(prev) })

	for _, lang := range []string{"en", "zh"} {
		i18n.SetLang(lang)

		// 1. Auto-rotation enabled at normal 79% >= 75% threshold -> stOK (do not nag user to manually run --rotate).
		autoNormal := hqSessionHealthCheckFor(hq.SessionHealthRow{
			CtxFrac: 0.79, AgeSec: 23 * 60, Turns: 26,
			Over: "ctx 79% ≥ 75%", State: hq.MaintenanceSlipped,
			CanRotate: true, AutoRotate: true, Stuck: false,
		})
		if autoNormal.status != stOK {
			t.Fatalf("lang=%s auto-rotate at 79%% must be stOK, got %+v", lang, autoNormal)
		}
		if strings.Contains(autoNormal.note, "gtmux hq --rotate") {
			t.Errorf("lang=%s normal auto-rotate note should not nag user to run --rotate: %q", lang, autoNormal.note)
		}

		// 2. Auto-rotation enabled but stuck (e.g. ctx >= 90% or stalled knock) -> stRec with manual guidance.
		autoStuck := hqSessionHealthCheckFor(hq.SessionHealthRow{
			CtxFrac: 0.92, AgeSec: 3 * 3600, Turns: 120,
			Over: "ctx 92% ≥ 75%", State: hq.MaintenanceSlipped,
			CanRotate: true, AutoRotate: true, Stuck: true,
		})
		if autoStuck.status != stRec || !strings.Contains(autoStuck.note, "gtmux hq --rotate") {
			t.Fatalf("lang=%s stuck auto-rotate must warn with --rotate guidance, got %+v", lang, autoStuck)
		}

		// 3. Auto-rotation disabled -> stRec with manual guidance.
		disabled := hqSessionHealthCheckFor(hq.SessionHealthRow{
			CtxFrac: 0.79, AgeSec: 23 * 60, Turns: 26,
			Over: "ctx 79% ≥ 75%", State: hq.MaintenanceSlipped,
			CanRotate: true, AutoRotate: false, Stuck: false,
		})
		if disabled.status != stRec || !strings.Contains(disabled.note, "gtmux hq --rotate") {
			t.Fatalf("lang=%s disabled auto-rotate must warn with --rotate guidance, got %+v", lang, disabled)
		}

		// 4. Unsupported HQ agent -> stRec with manual new conversation guidance.
		unsupported := hqSessionHealthCheckFor(hq.SessionHealthRow{
			CtxFrac: 0.79, AgeSec: 23 * 60, Turns: 26,
			Over: "ctx 79% ≥ 75%", State: hq.MaintenanceSlipped,
			CanRotate: false, AutoRotate: false, Stuck: false,
		})
		if unsupported.status != stRec || strings.Contains(unsupported.note, "gtmux hq --rotate") {
			t.Fatalf("lang=%s unsupported agent must warn without --rotate, got %+v", lang, unsupported)
		}
	}
}
