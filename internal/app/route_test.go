package app

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/limits"
	"github.com/chenchaoyi/gtmux/internal/routing"
)

func TestMER002_RoutePresetsAndResolveCLI(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var out, errOut bytes.Buffer

	rc := runRoute([]string{"presets", "--json"}, &out, &errOut, routing.ResolveLive, func() routing.Config {
		return routing.Config{}
	})
	if rc != 0 {
		t.Fatalf("route presets --json rc=%d stderr=%s", rc, errOut.String())
	}
	var presets []routing.PresetConfig
	if err := json.Unmarshal(out.Bytes(), &presets); err != nil {
		t.Fatalf("invalid presets JSON: %v\n%s", err, out.String())
	}
	names := map[string]bool{}
	for _, p := range presets {
		names[p.Name] = true
	}
	for _, want := range []string{"cruise", "fast", "standard", "deep"} {
		if !names[want] {
			t.Fatalf("missing built-in preset %q in %+v", want, presets)
		}
	}

	out.Reset()
	errOut.Reset()
	rc = runRoute([]string{"resolve", "--preset", "deep", "--agent", "codex", "--json"}, &out, &errOut, func(req routing.Request) (routing.Result, error) {
		return routing.Resolve(req, routing.Env{
			Limits: limits.Report{
				Windows: []limits.Window{{Agent: "codex", Label: "codex week", PctUsed: 20}},
			},
			HasLimits: true,
			LookPath:  func(string) (string, error) { return "/usr/local/bin/codex", nil },
		})
	}, func() routing.Config { return routing.Config{} })
	if rc != 0 {
		t.Fatalf("route resolve rc=%d stderr=%s", rc, errOut.String())
	}
	var res routing.Result
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("invalid resolve JSON: %v", err)
	}
	if res.Preset != "deep" || res.Profile.Agent != "codex" || res.Profile.Effort != "high" || !strings.Contains(res.LaunchCmd, `model_reasoning_effort="high"`) {
		t.Fatalf("unexpected resolve result: %+v", res)
	}
	if res.QuotaState != routing.QuotaHealthy {
		t.Fatalf("quota_state = %q, want healthy", res.QuotaState)
	}

	// Invalid --for fails with exit 2.
	out.Reset()
	errOut.Reset()
	if rc := runRoute([]string{"resolve", "--for", "bogus"}, &out, &errOut, routing.ResolveLive, routing.LoadConfig); rc != 2 {
		t.Fatalf("expected rc=2 for invalid --for, got %d", rc)
	}
}
