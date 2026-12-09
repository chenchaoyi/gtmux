package hqsurface

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPHP3001_ProactiveConfigDefaultsAndExplicitOverrides(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	// Missing config.json -> gitWatch defaults true, prWatch defaults false.
	def := LoadProactive()
	if !def.GitWatchEnabled() || def.GitIntervalSec() != 20*60 || def.GitUnpushedSec() != 24*3600 {
		t.Fatalf("unexpected default gitWatch config: %+v", def)
	}
	if def.PRWatch || def.PRIntervalSec() != 15*60 {
		t.Fatalf("unexpected default prWatch config: %+v", def)
	}

	// Explicit overrides are honored strictly.
	cfgDir := filepath.Join(home, ".config", "gtmux")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	raw := `{"hqProactive":{"gitWatch":false,"gitIntervalMinutes":30,"gitUnpushedHours":48,"prWatch":true,"prIntervalMinutes":10}}`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got := LoadProactive()
	if got.GitWatchEnabled() || got.GitIntervalSec() != 30*60 || got.GitUnpushedSec() != 48*3600 {
		t.Fatalf("explicit gitWatch override failed: %+v", got)
	}
	if !got.PRWatch || got.PRIntervalSec() != 10*60 {
		t.Fatalf("explicit prWatch override failed: %+v", got)
	}
}
