package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/knowledge"
	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestBuildSpawnKBInjectionBoundedAndNonSensitive(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GTMUX_KB_VAULT_BACKEND", "file")
	if err := os.MkdirAll(state.HQHome(), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(state.HQHome())

	repo := filepath.Join(t.TempDir(), "payment-svc")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}

	if rc := knowledge.CmdKnowledge([]string{
		"add", "--topic", "workflows",
		"--title", "payment-svc migration rule",
		"--scope", "project",
		"--project", repo,
		"--summary", "Run schema dry-run before deploying payment-svc migrations.",
		"--actions", "dispatch",
	}); rc != 0 {
		t.Fatalf("add scoped project rule failed: rc=%d", rc)
	}

	secFile := filepath.Join(t.TempDir(), "sec.txt")
	if err := os.WriteFile(secFile, []byte("db-password=super-secret-value"), 0o600); err != nil {
		t.Fatal(err)
	}
	if rc := knowledge.CmdKnowledge([]string{
		"add", "--topic", "accounts",
		"--title", "payment-svc migration db password",
		"--body-file", secFile,
		"--sensitive", "--confirmed", "yes",
	}); rc != 0 {
		t.Fatalf("add sensitive rule failed: rc=%d", rc)
	}
	if rc := knowledge.CmdKnowledge([]string{
		"add", "--topic", "pitfalls",
		"--title", "payment-svc migration hypothesis",
		"--scope", "project",
		"--project", repo,
		"--actions", "dispatch",
		"--hypothesis",
	}); rc != 0 {
		t.Fatalf("add hypothesis failed: rc=%d", rc)
	}

	res, block := buildSpawnKBInjection(repo, "deploy payment-svc migration")
	if len(res.Items) != 1 || res.Items[0].ID != "workflows/payment-svc-migration-rule" {
		t.Fatalf("buildSpawnKBInjection items = %+v", res.Items)
	}
	if !strings.Contains(block, "<!-- gtmux:kb-context -->") || !strings.Contains(block, "schema dry-run") {
		t.Fatalf("unexpected injected block:\n%s", block)
	}
	if strings.Contains(block, "super-secret-value") || strings.Contains(block, "hypothesis") {
		t.Fatalf("injected block leaked sensitive or hypothesis content:\n%s", block)
	}

	// Recording best-effort usage receipt must succeed without error.
	recordSpawnKBUsage("task-kb-inject-1", "%9", res)
	summary, err := knowledge.SummarizeUsage(0)
	if err != nil || summary.Reports != 1 || summary.Stages["shown"] != 1 {
		t.Fatalf("usage summary after spawn inject = %+v err=%v", summary, err)
	}
}
