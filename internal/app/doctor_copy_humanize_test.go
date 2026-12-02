package app

import (
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/hq"
	"github.com/chenchaoyi/gtmux/internal/i18n"
)

func TestDCH001DoctorStorageAndHQCopyOmitsZeroClutterAndTranslationese(t *testing.T) {
	old := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(old) })

	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			i18n.SetLang(lang)

			// OffMachineHint and rowHQMemory omit zero legacy archives and literal translationese.
			seedHQ(t)
			memRow := rowHQMemory()
			for _, banned := range []string{"带离这块盘", "carries it off this disk", "0 份旧档案", "0 legacy archives"} {
				if strings.Contains(memRow.note, banned) {
					t.Errorf("rowHQMemory leaked awkward/zero phrase %q in %q", banned, memRow.note)
				}
			}

			// Process materials omit zero-byte categories when only raw exports are present.
			pm := hqProcessMaterialsRow(hq.ProcessMaterialState{
				Files:      2,
				Bytes:      369,
				RelayBytes: 369,
			})
			if strings.Contains(pm.note, "0 B") {
				t.Errorf("hqProcessMaterialsRow should omit 0 B categories: %q", pm.note)
			}
			for _, banned := range []string{"保持保护", "另行核实归属与恢复价值"} {
				if strings.Contains(pm.note, banned) {
					t.Errorf("hqProcessMaterialsRow leaked translationese %q in %q", banned, pm.note)
				}
			}

			// Wake queue shows empty label cleanly rather than six zero counters.
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			wake := rowWakeStorage()
			if wake.value != i18n.Tr("queue empty", "队列为空") {
				t.Errorf("empty wake queue should render concisely, got %q", wake.value)
			}
		})
	}
}
