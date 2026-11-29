package hq

import (
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/i18n"
)

// CLX-001: CmdEvents exits 0 on -h/--help and exits 2 with localized stderr on
// invalid or incomplete flags without writing usage walls to stdout.
func TestCLX001_EventsFlagValidationAndHelpExitCodes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	origLang := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(origLang) })

	for _, lang := range []string{"en", "zh"} {
		i18n.SetLang(lang)
		var rc int
		out, errOut := captureBoth(t, func() { rc = CmdEvents([]string{"--help"}) })
		if rc != 0 || out == "" || errOut != "" {
			t.Fatalf("%s: events --help rc=%d stdout=%q stderr=%q", lang, rc, out, errOut)
		}

		for _, bad := range [][]string{
			{"--since"},
			{"--since", "bogus"},
			{"--since=-5m"},
			{"--since-seq"},
			{"--since-seq", "abc"},
			{"--since-seq=-1"},
			{"--ack"},
			{"--ack", "xyz"},
			{"--ack=-2"},
			{"--severity"},
			{"--severity", "critical"},
			{"--severity=bogus"},
			{"--unknown"},
		} {
			out, errOut = captureBoth(t, func() { rc = CmdEvents(bad) })
			if rc != 2 {
				t.Fatalf("%s: CmdEvents(%v) rc=%d, want 2 (stdout=%q stderr=%q)", lang, bad, rc, out, errOut)
			}
			if out != "" || strings.TrimSpace(errOut) == "" {
				t.Fatalf("%s: CmdEvents(%v) expected empty stdout and non-empty stderr, got stdout=%q stderr=%q", lang, bad, out, errOut)
			}
		}
	}
}
