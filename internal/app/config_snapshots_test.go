package app

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/hq"
)

func TestSnapshotSettingsPreserveOtherConfiguration(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := configPath()
	_ = os.MkdirAll(filepath.Dir(p), 0700)
	_ = os.WriteFile(p, []byte(`{"other":"synthetic-private-field"}`), 0600)
	if n := cmdConfig([]string{"snapshots", "off", "--keep", "5", "--max-mb", "32"}); n != 0 {
		t.Fatalf("config returned %d", n)
	}
	c, e := hq.SnapshotConfiguration()
	if e != nil || c.Enabled || c.Keep != 5 || c.MaxMB != 32 {
		t.Fatalf("policy %+v %v", c, e)
	}
	b, _ := os.ReadFile(p)
	var v map[string]any
	_ = json.Unmarshal(b, &v)
	if v["other"] != "synthetic-private-field" {
		t.Fatal("other config lost")
	}
	before := string(b)
	if cmdConfig([]string{"snapshots", "on", "--keep", "0"}) == 0 {
		t.Fatal("invalid policy accepted")
	}
	b, _ = os.ReadFile(p)
	if string(b) != before {
		t.Fatal("invalid update changed config")
	}
	_ = os.WriteFile(p, []byte(`{broken`), 0600)
	if cmdConfig([]string{"snapshots", "off"}) == 0 {
		t.Fatal("malformed config overwritten")
	}
	b, _ = os.ReadFile(p)
	if string(b) != `{broken` {
		t.Fatal("malformed config lost")
	}
}

func captureConfigStdout(t *testing.T, fn func() int) (int, string) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	code := fn()
	_ = w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return code, buf.String()
}

// SET-UX-002: Bare `gtmux config` and `gtmux config list` print grouped effective
// settings with the config.json path while preserving `--help` and subcommands.
func TestSETUX002ConfigOverviewAndList(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GTMUX_LANG", "en")
	t.Setenv("GTMUX_AGENT_PROXY", "")
	if n := cmdConfig([]string{"snapshots", "on", "--keep", "4", "--max-mb", "48"}); n != 0 {
		t.Fatalf("config snapshots failed: %d", n)
	}

	for _, args := range [][]string{nil, {"list"}, {"show"}} {
		code, out := captureConfigStdout(t, func() int { return cmdConfig(args) })
		if code != 0 {
			t.Fatalf("cmdConfig(%v) = %d, want 0", args, code)
		}
		for _, want := range []string{
			configPath(),
			"General",
			"lang",
			"agent-proxy",
			"Notifications & Alerts",
			"tab-alert",
			"Diagnostics & Snapshots",
			"debug",
			"snapshots",
			"keep 4, max 48 MB",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("cmdConfig(%v) output missing %q:\n%s", args, want, out)
			}
		}
	}

	// `--help` continues to print usage text.
	code, helpOut := captureConfigStdout(t, func() int { return cmdConfig([]string{"--help"}) })
	if code != 0 || !strings.Contains(helpOut, "usage: gtmux config") {
		t.Fatalf("cmdConfig(--help) = %d, out=%q", code, helpOut)
	}
}
