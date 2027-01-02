package hq

import "testing"

func TestRotationInitialRender(t *testing.T) {
	for _, agent := range []string{"codex", "agy"} {
		cmd := "/exit"
		if agent == "agy" {
			cmd = "/clear"
		}
		for _, scenario := range []string{"late", "changed", "copy", "held", "disappeared", "blank"} {
			t.Run(agent+"/"+scenario, func(t *testing.T) {
				p := &spyPane{}
				x := p.io()
				i := 0
				x.Sleep = func() {}
				x.CaptureColor = func() string {
					i++
					switch {
					case scenario == "blank" || i < 3:
						return box("")
					case i == 3 && scenario == "changed":
						return box(cmd + " extra")
					case i == 4 && scenario == "disappeared":
						return box("")
					}
					return box(cmd)
				}
				x.Hold = func() string {
					if i == 2 && scenario == "held" {
						return "changed"
					}
					return ""
				}
				x.InMode = func() bool { return i == 2 && scenario == "copy" }
				ok := rotationDraftReady(x, cmd, agent)
				if ok != (scenario == "late") || (ok && i != 4) || i > 6 || p.enters != 0 || len(p.pasted) != 0 {
					t.Fatalf("ok=%t captures=%d", ok, i)
				}
			})
		}
	}
}
