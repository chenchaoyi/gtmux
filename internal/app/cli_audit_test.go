package app

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/hq"
	"github.com/chenchaoyi/gtmux/internal/i18n"
	"github.com/chenchaoyi/gtmux/internal/knowledge"
	"github.com/chenchaoyi/gtmux/internal/radar"
)

func TestCLIAUD001ExploratoryAuditFixes(t *testing.T) {
	// 1. agentsTable picks the first non-empty PaneID for the jump hint and never emits "gtmux focus )".
	oldLang := i18n.Lang()
	defer i18n.SetLang(oldLang)
	i18n.SetLang("en")

	table := agentsTable([]radar.Pane{
		{Agent: "DeepSeek Harness", Status: "waiting"},
		{Agent: "Claude Code", Status: "idle", PaneID: "%12", Loc: "work:0.0"},
	})
	if !strings.Contains(table, "gtmux focus %12") {
		t.Fatalf("expected jump hint to skip empty native PaneID and pick %%12, got:\n%s", table)
	}
	if strings.Contains(table, "gtmux focus )") {
		t.Fatalf("agentsTable produced broken empty jump hint:\n%s", table)
	}
	nativeOnly := agentsTable([]radar.Pane{
		{Agent: "DeepSeek Harness", Status: "idle"},
	})
	if strings.Contains(nativeOnly, "gtmux focus") {
		t.Fatalf("expected native-only agentsTable to omit jump hint, got:\n%s", nativeOnly)
	}

	// 2. doctor distinguishes app > cli from app < cli and populates vault/charter descriptions.
	if got := appVersionMismatchNote("1.0.224", "1.0.223"); !strings.Contains(got, "newer than the CLI") {
		t.Fatalf("expected newer-app note, got %q", got)
	}
	if got := appVersionMismatchNote("1.0.222", "1.0.223"); !strings.Contains(got, "behind the CLI") {
		t.Fatalf("expected behind-app note, got %q", got)
	}
	for _, label := range []string{"HQ sensitive vault", "HQ local charter"} {
		_, purpose := doctorReportCopy(label)
		if purpose == "" {
			t.Fatalf("doctorReportCopy(%q) returned empty purpose", label)
		}
	}

	// 3. ZH activity month ruler tracks display columns so 26-week ruler never overflows past 54 display columns.
	i18n.SetLang("zh")
	start := time.Date(2026, 6, 8, 0, 0, 0, 0, time.UTC)
	ruler := formatActivityMonthRuler(start, 26)
	if w := i18n.DispWidth(ruler); w > 54 {
		t.Fatalf("ZH month ruler drifted right (width=%d > 54): %q", w, ruler)
	}
	if !strings.Contains(ruler, "11月") {
		t.Fatalf("expected 11月 in ZH ruler, got %q", ruler)
	}

	// 4. helpCommands fixes --scope syntax; hq --help-all has unique headings.
	i18n.SetLang("en")
	var foundKnowledge bool
	for _, c := range helpCommands {
		if c.Name == "knowledge" {
			foundKnowledge = true
			for _, f := range c.Flags {
				if strings.Contains(f.Name, "<s|project") {
					t.Fatalf("stray typo s| still present in knowledge --scope flag: %q", f.Name)
				}
			}
		}
	}
	if !foundKnowledge {
		t.Fatalf("missing knowledge entry in helpCommands")
	}
	hqHelp := hq.HelpText(100, true)
	if strings.Count(hqHelp, "\nHQ maintenance\n") != 1 || !strings.Contains(hqHelp, "\nHQ internal maintenance\n") {
		t.Fatalf("expected distinct HQ maintenance / HQ internal maintenance headings, got:\n%s", hqHelp)
	}

	// 5. knowledge vault --help reaches vault usage and returns 0.
	origStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	code := knowledge.CmdKnowledge([]string{"vault", "--help"})
	_ = w.Close()
	os.Stdout = origStdout
	var out bytes.Buffer
	_, _ = out.ReadFrom(r)
	_ = r.Close()
	if code != 0 {
		t.Fatalf("expected knowledge vault --help exit 0, got %d", code)
	}
	if !strings.Contains(out.String(), "gtmux knowledge vault <subcommand>") {
		t.Fatalf("expected vault subcommand usage, got:\n%s", out.String())
	}
}
