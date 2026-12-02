package hq

import (
	"reflect"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/agents"
)

func TestHQAD001DeepSeekHarnessLaunchResolution(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m, ok := agents.For("dsh")
	if !ok {
		t.Fatal("registry missing dsh")
	}
	if got := hqLaunchBinary(m); got != "dst" {
		t.Fatalf("hqLaunchBinary(dsh) = %q, want dst", got)
	}
	// detectHQAgents offers DeepSeek Harness when dst is installed on PATH.
	got := candCmds(detectHQAgents(fakeLookPath("dst")))
	if want := []string{"dst"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("detectHQAgents(dst) = %v, want %v", got, want)
	}
	// Bare dsh, deepseek-harness, and dst expand to the interactive dst launcher recipe.
	for _, in := range []string{"dsh", "deepseek-harness", "dst"} {
		expanded := hqLaunchOptions(in)
		for _, needle := range []string{"DSH_HOME=", "DSH_TUI_NO_LAUNCHPAD=1", "--backend", "'dsh'"} {
			if !strings.Contains(expanded, needle) {
				t.Fatalf("hqLaunchOptions(%q) = %q, missing %q", in, expanded, needle)
			}
		}
	}
	// Explicit custom arguments remain untouched.
	custom := "dst --backend dsh --resume sess-1"
	if got := hqLaunchOptions(custom); got != custom {
		t.Fatalf("hqLaunchOptions(%q) = %q, want verbatim", custom, got)
	}
}
