package transcript

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/chenchaoyi/gtmux/internal/state"
)

func TestCHH005_StatCachesAndO1AgySessionTitle(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	codexDir := filepath.Join(home, ".codex")
	t.Setenv("CODEX_HOME", codexDir)
	agyDir := filepath.Join(home, ".gemini", "antigravity-cli")
	t.Setenv("AGY_HOME", agyDir)

	// 1) claudeLogPath + LastMessageError cache hit and invalidation on file growth.
	projDir := filepath.Join(home, ".claude", "projects", "proj-a")
	if err := os.MkdirAll(projDir, 0o700); err != nil {
		t.Fatal(err)
	}
	claudeFile := filepath.Join(projDir, "claude-sess-1.jsonl")
	errLine := `{"type":"assistant","isApiErrorMessage":true,"message":{"role":"assistant","content":"API Error: 529 overloaded"}}` + "\n"
	if err := os.WriteFile(claudeFile, []byte(errLine), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := claudeLogPath("claude-sess-1"); got != claudeFile {
		t.Fatalf("claudeLogPath = %q, want %q", got, claudeFile)
	}
	if isErr, msg := LastMessageError("claude", "claude-sess-1"); !isErr || msg == "" {
		t.Fatalf("expected initial LastMessageError=true, got (%v, %q)", isErr, msg)
	}

	// Append recovery assistant turn -> size changes -> LastMessageError cache invalidates.
	f, err := os.OpenFile(claudeFile, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"type":"assistant","message":{"role":"assistant","content":"Recovered cleanly"}}` + "\n")
	_ = f.Close()
	if isErr, msg := LastMessageError("claude", "claude-sess-1"); isErr {
		t.Fatalf("stale LastMessageError cache after file growth: (%v, %q)", isErr, msg)
	}

	// 2) SessionTitles("codex") stat cache hit + invalidation on append.
	if err := os.MkdirAll(codexDir, 0o700); err != nil {
		t.Fatal(err)
	}
	idxPath := filepath.Join(codexDir, "session_index.jsonl")
	if err := os.WriteFile(idxPath, []byte(`{"id":"cx-1","thread_name":"First Title"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := SessionTitles("codex")["cx-1"]; got != "First Title" {
		t.Fatalf("SessionTitles initial = %q, want First Title", got)
	}
	idxF, err := os.OpenFile(idxPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = idxF.WriteString(`{"id":"cx-1","thread_name":"Renamed Title"}` + "\n")
	_ = idxF.Close()
	if got := SessionTitles("codex")["cx-1"]; got != "Renamed Title" {
		t.Fatalf("SessionTitles after append = %q, want Renamed Title", got)
	}

	// 3) AgySessionTitle reads only the single target .pbtxt file in O(1).
	annDir := filepath.Join(agyDir, "annotations")
	if err := os.MkdirAll(annDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(annDir, "target-conv.pbtxt"), []byte(`title:"Target Agy Session"`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := AgySessionTitle("target-conv"); got != "Target Agy Session" {
		t.Fatalf("AgySessionTitle = %q, want Target Agy Session", got)
	}
}

func TestSAC007UTF8ClippingWakeStrippingAndDeadPaneSweep(t *testing.T) {
	t.Run("errorSummary_rune_safe_cjk_clipping", func(t *testing.T) {
		longCJK := "API Error: 请求失败，服务器返回限流错误，请稍后重试：" + strings.Repeat("模型配额已超限", 15)
		got := errorSummary([]byte(`"` + longCJK + `"`))
		if !utf8.ValidString(got) {
			t.Fatalf("errorSummary produced invalid UTF-8: %q", got)
		}
		if !strings.HasSuffix(got, "…") || utf8.RuneCountInString(got) != 81 {
			t.Fatalf("errorSummary = %q (runes=%d), want 80 runes + ellipsis", got, utf8.RuneCountInString(got))
		}
	})

	t.Run("agy_and_opencode_strip_wake_from_mixed_human_turns_while_preserving_pure_wakes", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		agyHome := t.TempDir()
		t.Setenv("AGY_HOME", agyHome)

		pureWake := "<USER_REQUEST>» · gtmux·tick  │ 2 done · #a1b2c3</USER_REQUEST>"
		if got := CleanAgyUserContent(pureWake); !IsSystemWakePrompt(got) {
			t.Fatalf("pure agy wake must remain IsSystemWakePrompt, got %q", got)
		}

		mixedAgy := "<USER_REQUEST>» ◆ gtmux·waiting  demo:0.0 (%7) │ said:\"line 1\nline 2\" · #a1b2c3\nPlease inspect the failing CI job</USER_REQUEST>"
		if got := CleanAgyUserContent(mixedAgy); got != "Please inspect the failing CI job" {
			t.Fatalf("CleanAgyUserContent(mixed) = %q, want %q", got, "Please inspect the failing CI job")
		}

		// End-to-end opencode transcript round-trip with pure wake vs mixed wake+human prompt.
		const ocSID = "ses_sac007_wake_strip"
		AppendOpencode(ocSID, "user", "» · gtmux·tick  │ 1 done · #112233")
		AppendOpencode(ocSID, "assistant", "⟣ all quiet")
		AppendOpencode(ocSID, "user", "» ◆ gtmux·goal-changed  demo:0.0 (%8) │ #445566\nRun full regression suite")
		AppendOpencode(ocSID, "assistant", "Running tests now.")

		turns, err := Load("opencode", ocSID, 10)
		if err != nil {
			t.Fatalf("Load(opencode): %v", err)
		}
		if len(turns) != 2 {
			t.Fatalf("opencode turns = %d, want 2: %+v", len(turns), turns)
		}
		if !IsSystemWakePrompt(turns[0].Prompt) {
			t.Fatalf("turn[0] pure wake prompt lost system classification: %q", turns[0].Prompt)
		}
		if turns[1].Prompt != "Run full regression suite" {
			t.Fatalf("turn[1] mixed prompt = %q, want %q", turns[1].Prompt, "Run full regression suite")
		}
	})

	t.Run("reap_dead_pane_state_sweeps_spinwatch_and_crashburst", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		deadSpin := state.StorePath("spinwatch", "%99")
		liveSpin := state.StorePath("spinwatch", "%1")
		deadCrash := state.StorePath("crashburst", "%99-deadbeef1234")
		liveCrash := state.StorePath("crashburst", "%1-aabbccddeeff")
		for _, p := range []string{deadSpin, liveSpin, deadCrash, liveCrash} {
			if err := state.WriteMarker(p, "1"); err != nil {
				t.Fatalf("WriteMarker(%s): %v", p, err)
			}
		}

		removed := state.ReapDeadPaneState(map[string]bool{"%1": true})
		if removed < 2 {
			t.Fatalf("ReapDeadPaneState removed = %d, want >= 2", removed)
		}
		for _, dead := range []string{deadSpin, deadCrash} {
			if _, err := os.Stat(dead); !os.IsNotExist(err) {
				t.Fatalf("expected dead marker %s removed, err=%v", dead, err)
			}
		}
		for _, alive := range []string{liveSpin, liveCrash} {
			if _, err := os.Stat(alive); err != nil {
				t.Fatalf("expected live marker %s preserved, err=%v", alive, err)
			}
		}
	})
}
