package mine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenchaoyi/gtmux/internal/dsh"
	"github.com/chenchaoyi/gtmux/internal/sessionpolicy"
)

// CQH-006: readLog caps line buffering at 4 MiB via ReadSlice while advancing exact byte
// offsets across oversized lines, and mine.Run lists DSH sessions once per pass.
func TestCQH006MineBoundedReadLogAndSinglePassDSHList(t *testing.T) {
	t.Run("readLog_skips_oversized_line_and_tracks_exact_offsets", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "transcript.jsonl")
		line1 := "first-normal-line\n"
		oversized := strings.Repeat("x", maxLogLineBytes+128) + "\n"
		line3 := "third-normal-line\n"
		partial := "unfinished-tail-no-newline"
		payload := line1 + oversized + line3 + partial
		if err := os.WriteFile(p, []byte(payload), 0o600); err != nil {
			t.Fatal(err)
		}

		type seenLine struct {
			off  int64
			text string
		}
		var seen []seenLine
		_, end, err := readLog(p, 0, readOpts{}, func(string) bool { return false }, func(line string, c *convo) {
			seen = append(seen, seenLine{off: c.sourceOffset, text: line})
		})
		if err != nil {
			t.Fatalf("readLog error: %v", err)
		}
		wantEnd := int64(len(line1) + len(oversized) + len(line3))
		if end != wantEnd {
			t.Fatalf("end offset = %d, want %d (partial tail must stay unconsumed)", end, wantEnd)
		}
		if len(seen) != 2 {
			t.Fatalf("expected 2 parsed normal lines (oversized skipped), got %d: %+v", len(seen), seen)
		}
		if seen[0].off != 0 || seen[0].text != line1 {
			t.Fatalf("seen[0] = %+v, want off=0 text=%q", seen[0], line1)
		}
		wantThirdOff := int64(len(line1) + len(oversized))
		if seen[1].off != wantThirdOff || seen[1].text != line3 {
			t.Fatalf("seen[1] = %+v, want off=%d text=%q", seen[1], wantThirdOff, line3)
		}

		// Appending newline to the partial tail resumes cleanly from end.
		f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString("\n"); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()

		var seen2 []seenLine
		_, end2, err := readLog(p, end, readOpts{}, func(string) bool { return false }, func(line string, c *convo) {
			seen2 = append(seen2, seenLine{off: c.sourceOffset, text: line})
		})
		if err != nil {
			t.Fatalf("second readLog error: %v", err)
		}
		if end2 != int64(len(payload)+1) {
			t.Fatalf("end2 = %d, want %d", end2, len(payload)+1)
		}
		if len(seen2) != 1 || seen2[0].off != wantEnd || seen2[0].text != partial+"\n" {
			t.Fatalf("seen2 = %+v, want single completed tail at off=%d", seen2, wantEnd)
		}
	})

	t.Run("mine_run_lists_dsh_sessions_once_per_pass", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		t.Setenv("DSH_HOME", t.TempDir())
		t.Setenv("CODEX_HOME", t.TempDir())

		now := time.Unix(1_800_000_000, 0)
		sessionsRoot := filepath.Join(dsh.Home(), "sessions", "project")
		for i := 0; i < 4; i++ {
			id := fmt.Sprintf("dsh-sess-%d", i)
			sdir := filepath.Join(sessionsRoot, id)
			if err := os.MkdirAll(sdir, 0o700); err != nil {
				t.Fatal(err)
			}
			fpath := filepath.Join(sdir, "session.v4.jsonl")
			hdr := fmt.Sprintf(`{"type":"session","version":4,"id":%q,"cwd":"/project"}`+"\n", id)
			evt := fmt.Sprintf(`{"type":"user/message","seq":1,"time":%d,"data":{"role":"user","source":{"kind":"user"},"content":[{"type":"text","text":"hello %d"}]}}`+"\n", now.UnixMilli(), i)
			if err := os.WriteFile(fpath, []byte(hdr+evt), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := sessionpolicy.SaveFor("dsh", id, sessionpolicy.Settings{
				HQ:        true,
				Knowledge: true,
			}); err != nil {
				t.Fatalf("SaveFor(%s): %v", id, err)
			}
		}

		listCalls := 0
		prevList := listDSHSessionsFn
		t.Cleanup(func() { listDSHSessionsFn = prevList })
		listDSHSessionsFn = func() ([]dsh.Session, error) {
			listCalls++
			return dsh.Sessions.List()
		}

		rep, err := Run(filepath.Join(t.TempDir(), "mine-ledger"), Options{
			Roots: []Root{{Agent: "dsh", Dir: sessionsRoot, Glob: "*/session.v4.jsonl"}},
			Now:   now,
		})
		if err != nil {
			t.Fatalf("mine.Run: %v", err)
		}
		if rep.Files != 4 {
			t.Fatalf("rep.Files = %d, want 4", rep.Files)
		}
		if listCalls != 1 {
			t.Fatalf("dsh.Sessions.List called %d times for 4 files, want exactly 1", listCalls)
		}
	})
}
