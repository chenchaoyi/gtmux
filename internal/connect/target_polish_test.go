package connect

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/i18n"
)

func ucpCaptureConnectIO(t *testing.T, fn func() int) (rc int, stdout, stderr string) {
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
func TestUCP001ParseTargetEmptyAndAttachFlagValidation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	oldLang := i18n.Lang()
	t.Cleanup(func() { i18n.SetLang(oldLang) })

	i18n.SetLang("en")
	if _, err := ParseTarget("", ""); err == nil || !strings.Contains(err.Error(), "pair link") || strings.Contains(err.Error(), "share link") {
		t.Fatalf("en ParseTarget empty err = %v", err)
	}
	i18n.SetLang("zh")
	if _, err := ParseTarget("", ""); err == nil || !strings.Contains(err.Error(), "配对链接") || !strings.Contains(err.Error(), "gtmux pair") {
		t.Fatalf("zh ParseTarget empty err = %v", err)
	}

	for _, lang := range []string{"en", "zh"} {
		i18n.SetLang(lang)
		rc, out, errOut := ucpCaptureConnectIO(t, func() int { return Run([]string{"--help"}) })
		if rc != 0 || out == "" || errOut != "" || !strings.Contains(out, "--predict") {
			t.Fatalf("%s: attach --help rc=%d stdout=%q stderr=%q", lang, rc, out, errOut)
		}
		if lang == "en" && !strings.Contains(out, "predictive echo") {
			t.Fatalf("en attach --help missing --predict description:\n%s", out)
		}

		for _, bad := range [][]string{
			{"example.com", "--token"},
			{"example.com", "--token="},
			{"example.com", "--code"},
			{"example.com", "--code="},
		} {
			rc, _, errOut := ucpCaptureConnectIO(t, func() int { return Run(bad) })
			if rc != 2 || errOut == "" {
				t.Fatalf("%s: Run(%v) rc=%d stderr=%q, want 2", lang, bad, rc, errOut)
			}
		}
	}

	// Verify Chinese attaching status grammar uses natural word order instead of literal EN order.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/health":
			w.WriteHeader(http.StatusOK)
		case "/api/share":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"all":true}`))
		default:
			http.Error(w, "no websocket in test", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	i18n.SetLang("zh")
	_, _, errOut := ucpCaptureConnectIO(t, func() int {
		return Run([]string{srv.URL, "%3", "--token", "tok", "-r"})
	})
	if !strings.Contains(errOut, "正在以本人身份附着 %3 · 只读") {
		t.Fatalf("unexpected zh attaching line in stderr:\n%s", errOut)
	}
}
