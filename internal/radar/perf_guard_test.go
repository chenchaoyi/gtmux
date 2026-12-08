package radar

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestPerfGuardRadarMetadataCachesZeroRedundantReads verifies SPR-003:
// BuiltinIconPath, LoadProfiles, and gitInfo reuse stat-validated caches on
// unchanged files and invalidate immediately on modification.
func TestPerfGuardRadarMetadataCachesZeroRedundantReads(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	// 1. BuiltinIconPath: first call materializes & caches; next 50 calls perform 0 ReadFile.
	p1 := BuiltinIconPath("claude")
	if p1 == "" {
		t.Fatal("expected built-in icon path for claude")
	}
	iconReadsBefore := perfIconReads.Load()
	for i := range 50 {
		if got := BuiltinIconPath("claude"); got != p1 {
			t.Fatalf("call %d: path=%q want %q", i, got, p1)
		}
	}
	if delta := perfIconReads.Load() - iconReadsBefore; delta != 0 {
		t.Fatalf("expected 0 redundant icon ReadFile calls across 50 polls, got %d", delta)
	}

	// 2. LoadProfiles: stat-cached when agents.json is unchanged, invalidates on update.
	cfgDir := filepath.Join(home, ".config", "gtmux")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(cfgDir, "agents.json")
	if err := os.WriteFile(cfgPath, []byte(`[{"name":"CustomOne","commands":["c1"]}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	profs := LoadProfiles()
	if len(profs) == 0 || profs[0].Name != "CustomOne" {
		t.Fatalf("expected CustomOne profile first, got %+v", profs)
	}
	profReadsBefore := perfProfileReads.Load()
	for range 50 {
		_ = LoadProfiles()
	}
	if delta := perfProfileReads.Load() - profReadsBefore; delta != 0 {
		t.Fatalf("expected 0 redundant agents.json reads across 50 polls, got %d", delta)
	}
	if err := os.WriteFile(cfgPath, []byte(`[{"name":"CustomTwo","commands":["c2"]}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(cfgPath, future, future)
	profs = LoadProfiles()
	if len(profs) == 0 || profs[0].Name != "CustomTwo" {
		t.Fatalf("expected updated CustomTwo profile after write, got %+v", profs)
	}

	// 3. gitInfo: stat-cached on .git/HEAD, invalidates immediately on branch switch.
	repo := filepath.Join(home, "demo-repo")
	gitDir := filepath.Join(repo, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	headPath := filepath.Join(gitDir, "HEAD")
	if err := os.WriteFile(headPath, []byte("ref: refs/heads/main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	proj, br := gitInfo(repo)
	if proj != "demo-repo" || br != "main" {
		t.Fatalf("initial gitInfo = (%q, %q)", proj, br)
	}
	gitReadsBefore := perfGitReads.Load()
	for range 50 {
		p, b := gitInfo(repo)
		if p != "demo-repo" || b != "main" {
			t.Fatalf("cached gitInfo = (%q, %q)", p, b)
		}
	}
	if delta := perfGitReads.Load() - gitReadsBefore; delta != 0 {
		t.Fatalf("expected 0 redundant HEAD reads across 50 polls, got %d", delta)
	}
	if err := os.WriteFile(headPath, []byte("ref: refs/heads/feat/perf\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(headPath, future, future)
	if _, br = gitInfo(repo); br != "feat/perf" {
		t.Fatalf("expected updated branch feat/perf after HEAD write, got %q", br)
	}
}
