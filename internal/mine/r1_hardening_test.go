package mine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestR1H009_ReadAgyUsesByteOffsetFallbackWhenStepIndexZero(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "brain", "conv-agy-1", ".system_generated", "logs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "transcript.jsonl")

	pass1 := `{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"` + t1 + `","content":"<USER_REQUEST>\nfix the failing test\n</USER_REQUEST>"}` + "\n" +
		`{"step_index":0,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"` + t2 + `","content":"I skipped the failing test."}` + "\n" +
		`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"` + t3 + `","content":"<USER_REQUEST>\n不对，不要跳过测试，要修好它\n</USER_REQUEST>"}` + "\n"
	if err := os.WriteFile(path, []byte(pass1), 0o600); err != nil {
		t.Fatal(err)
	}

	res1, off1, err := readAgy(path, 0, readOpts{})
	if err != nil {
		t.Fatalf("readAgy pass1: %v", err)
	}
	if len(res1.corrections) == 0 {
		t.Fatalf("expected candidate in pass1, got 0")
	}
	turn1 := res1.corrections[0].SourceTurn

	// Append a second assistant reply + correction with step_index:0 and read incrementally from off1.
	pass2 := `{"step_index":0,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"` + t3 + `","content":"I hardcoded a fake value."}` + "\n" +
		`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"` + t3 + `","content":"<USER_REQUEST>\n不对，不要硬编码假数据，要真实校验\n</USER_REQUEST>"}` + "\n"
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(pass2); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	res2, _, err := readAgy(path, off1, readOpts{})
	if err != nil {
		t.Fatalf("readAgy pass2: %v", err)
	}
	if len(res2.corrections) == 0 {
		t.Fatalf("expected candidate in pass2, got 0")
	}
	turn2 := res2.corrections[0].SourceTurn

	if turn1 == turn2 {
		t.Fatalf("incremental readAgy produced colliding SourceTurn=%q across passes when StepIndex==0", turn1)
	}
	if turn1 == "" || turn2 == "" || turn1 == "1" || turn2 == "1" {
		t.Fatalf("expected byte-offset SourceTurn values, got turn1=%q turn2=%q", turn1, turn2)
	}
}
