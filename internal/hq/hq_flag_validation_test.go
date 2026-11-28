package hq

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/i18n"
)

func ucpCaptureHQIO(t *testing.T, fn func() int) (rc int, stdout, stderr string) {
	t.Helper()
	rOut, wOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	rErr, wErr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = wOut, wErr
	defer func() {
		os.Stdout, os.Stderr = oldOut, oldErr
	}()

	var outBuf, errBuf bytes.Buffer
	doneOut := make(chan struct{})
	doneErr := make(chan struct{})
	go func() {
		_, _ = io.Copy(&outBuf, rOut)
		close(doneOut)
	}()
	go func() {
		_, _ = io.Copy(&errBuf, rErr)
		close(doneErr)
	}()

	rc = fn()
	_ = wOut.Close()
	_ = wErr.Close()
	<-doneOut
	<-doneErr
	_ = rOut.Close()
	_ = rErr.Close()
	return rc, outBuf.String(), errBuf.String()
}

// UCP-001
func TestUCP001HQRejectsEmptyEqualsFlags(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	oldLang := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(oldLang) })

	pairs := [][2][]string{
		{{"--pane"}, {"--pane="}},
		{{"--export"}, {"--export="}},
		{{"--import"}, {"--import="}},
		{{"--agent"}, {"--agent="}},
		{{"--lang"}, {"--lang="}},
		{{"--expect-archive"}, {"--expect-archive="}},
	}
	for _, lang := range []string{"en", "zh"} {
		i18n.SetLang(lang)
		for _, pair := range pairs {
			rcSpace, _, errSpace := ucpCaptureHQIO(t, func() int { return CmdHQ(pair[0]) })
			rcEq, _, errEq := ucpCaptureHQIO(t, func() int { return CmdHQ(pair[1]) })
			if rcSpace != 2 || rcEq != 2 {
				t.Fatalf("%s %v/%v: rc=%d/%d, want 2/2", lang, pair[0], pair[1], rcSpace, rcEq)
			}
			if errSpace == "" || errEq != errSpace {
				t.Fatalf("%s %v/%v: stderr mismatch: eq=%q want=%q", lang, pair[0], pair[1], errEq, errSpace)
			}
		}
	}
}

// UCP-001
func TestUCP001HQHelpWorkspaceAndLocalizedArchiveErrors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	oldLang := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(oldLang) })

	found := false
	for _, f := range HelpFlags() {
		if f.Name == "workspace --help" && f.EN != "" && f.ZH != "" {
			found = true
		}
	}
	if !found {
		t.Fatal("HelpFlags() missing workspace --help")
	}
	for _, lang := range []string{"en", "zh"} {
		i18n.SetLang(lang)
		txt := HelpText(80, false)
		if !strings.Contains(txt, "workspace --help") {
			t.Fatalf("%s: HelpText missing workspace --help:\n%s", lang, txt)
		}
	}

	// Short passphrase via env and stdin must localize in Chinese and English.
	t.Setenv("GTMUX_HQ_PASSPHRASE", "short")
	i18n.SetLang("zh")
	if _, err := askPassphrase(true, false); err == nil || !strings.Contains(err.Error(), "太短") {
		t.Fatalf("zh env short passphrase error = %v", err)
	}
	i18n.SetLang("en")
	if _, err := askPassphrase(true, false); err == nil || !strings.Contains(err.Error(), "GTMUX_HQ_PASSPHRASE is too short") {
		t.Fatalf("en env short passphrase error = %v", err)
	}
	t.Setenv("GTMUX_HQ_PASSPHRASE", "")

	withStdin := func(input string, fn func()) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.WriteString(input)
		_ = w.Close()
		old := os.Stdin
		os.Stdin = r
		defer func() {
			os.Stdin = old
			_ = r.Close()
		}()
		fn()
	}
	i18n.SetLang("zh")
	withStdin("abc\n", func() {
		if _, err := askPassphrase(true, true); err == nil || !strings.Contains(err.Error(), "口令太短") {
			t.Fatalf("zh stdin short passphrase error = %v", err)
		}
	})

	// Archive digest mismatch error must localize in Chinese.
	if _, err := seedHQHome("en"); err != nil {
		t.Fatal(err)
	}
	plainTar := filepath.Join(t.TempDir(), "hq.tar.gz")
	if rc, _, errOut := ucpCaptureHQIO(t, func() int { return CmdHQ([]string{"--export", plainTar, "--plain"}) }); rc != 0 {
		t.Fatalf("export plain rc=%d stderr=%s", rc, errOut)
	}
	i18n.SetLang("zh")
	rc, _, errOut := ucpCaptureHQIO(t, func() int {
		return CmdHQ([]string{"--import", plainTar, "--expect-archive", "deadbeef"})
	})
	if rc != 1 || !strings.Contains(errOut, "预览后档案已发生变化") {
		t.Fatalf("zh import digest mismatch rc=%d stderr=%q", rc, errOut)
	}

	// Knowledge lint and carriers reject unknown flags with exit code 2.
	if rc, _, _ := ucpCaptureHQIO(t, func() int { return CmdKnowledge([]string{"lint", "--unknown"}) }); rc != 2 {
		t.Fatalf("knowledge lint --unknown rc=%d, want 2", rc)
	}
	if rc, _, _ := ucpCaptureHQIO(t, func() int { return CmdKnowledge([]string{"carriers", "--unknown"}) }); rc != 2 {
		t.Fatalf("knowledge carriers --unknown rc=%d, want 2", rc)
	}
}
