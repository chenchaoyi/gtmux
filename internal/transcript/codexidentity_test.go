package transcript

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPHH002CodexHomeIDStableAcrossSymlinkedCreation(t *testing.T) {
	realRoot := t.TempDir()
	linkParent := t.TempDir()
	linkRoot := filepath.Join(linkParent, "home-link")
	if err := os.Symlink(realRoot, linkRoot); err != nil {
		t.Fatal(err)
	}
	codexDir := filepath.Join(linkRoot, ".codex")
	t.Setenv("HOME", linkRoot)
	t.Setenv("CODEX_HOME", codexDir)

	before := CodexHomeID()
	if err := os.MkdirAll(codexDir, 0o700); err != nil {
		t.Fatal(err)
	}
	after := CodexHomeID()
	if before != after {
		t.Fatalf("CodexHomeID drifted after creating symlinked .codex dir: before=%q after=%q", before, after)
	}
	if !DefaultCodexHome() {
		t.Fatal("DefaultCodexHome should stay true under symlinked HOME")
	}
}
