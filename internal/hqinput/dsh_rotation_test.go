package hqinput

import (
	"path/filepath"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestHQAD003RotationBriefAndWindowSupportDSHAndAgy(t *testing.T) {
	dshBrief := RotationBrief{
		Request: "req-1", Pane: "%20", Agent: "dsh", Home: "home-dsh",
		Session: "dsh-new", Stamp: "1:2:3", Instance: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		ClientPID: 1234, Deadline: 999999,
	}
	if !dshBrief.Valid() {
		t.Fatalf("dsh RotationBrief should be valid: %+v", dshBrief)
	}
	otherBrief := dshBrief
	otherBrief.Agent = "gemini"
	if otherBrief.Valid() {
		t.Fatal("unsupported agent RotationBrief must not be valid")
	}

	t.Setenv("HOME", t.TempDir())
	path := filepath.Join(state.Dir(), "hqwake", "rotate-pending.json")
	if err := state.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	for _, agent := range []string{"dsh", "agy"} {
		body := `{"pane":"%20","agent":"` + agent + `","retiring":"old","input":"/new","createdAt":1,"sentAt":2,"reserveBrief":true}`
		if err := state.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := RotationWindow("%20", 5)
		if err != nil || got != RotationHandoff {
			t.Fatalf("RotationWindow(%s) = (%v, %v), want RotationHandoff", agent, got, err)
		}
	}
}
