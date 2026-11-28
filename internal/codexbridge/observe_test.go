package codexbridge

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/chenchaoyi/gtmux/internal/transcript"
)

func readyObserver(t *testing.T) (*observer, *[]string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	var bound []string
	o := &observer{home: transcript.CodexHomeID(), bind: func(id, cwd string) { bound = append(bound, id) }}
	o.request([]byte(`{"id":0,"method":"initialize"}`))
	h, _ := json.Marshal(home)
	o.response([]byte(`{"id":0,"result":{"codexHome":` + string(h) + `}}`))
	return o, &bound
}

func rootResponse(id int, thread string) []byte {
	return []byte(fmt.Sprintf(`{"id":%d,"result":{"thread":{"id":%q,"ephemeral":false,"source":"vscode"}}}`, id, thread))
}

func TestObserverBindsOnlyItsOwnSuccessfulRootOperations(t *testing.T) {
	o, bound := readyObserver(t)
	for i, method := range []string{"thread/start", "thread/resume", "thread/fork"} {
		o.request([]byte(fmt.Sprintf(`{"id":%d,"method":%q,"params":{}}`, i+1, method)))
		o.response(rootResponse(i+1, fmt.Sprintf("root-%d", i+1)))
	}
	if strings.Join(*bound, ",") != "root-1,root-2,root-3" {
		t.Fatalf("root bindings = %v", *bound)
	}
	// A response/notification seen on this socket is not evidence unless this
	// socket issued the corresponding root operation.
	o.response(rootResponse(44, "foreign"))
	o.response([]byte(`{"method":"thread/started","params":{"thread":{"id":"foreign"}}}`))
	if len(*bound) != 3 {
		t.Fatal("global/foreign traffic claimed a pane", *bound)
	}
}

func TestObserverExcludesHelpersSubagentsAndFailures(t *testing.T) {
	for name, exchange := range map[string][2]string{
		"title helper":       {`{"id":1,"method":"thread/start","params":{"ephemeral":true,"threadSource":"thread_title"}}`, string(rootResponse(1, "helper"))},
		"ephemeral response": {`{"id":1,"method":"thread/start"}`, `{"id":1,"result":{"thread":{"id":"helper","ephemeral":true,"source":"vscode"}}}`},
		"subagent":           {`{"id":1,"method":"thread/resume"}`, `{"id":1,"result":{"thread":{"id":"child","source":{"subAgent":{"other":"x"}}}}}`},
		"exec":               {`{"id":1,"method":"thread/resume"}`, `{"id":1,"result":{"thread":{"id":"exec","source":"exec"}}}`},
		"error":              {`{"id":1,"method":"thread/start"}`, `{"id":1,"error":{"code":-32603}}`},
		"missing provenance": {`{"id":1,"method":"thread/start"}`, `{"id":1,"result":{"thread":{"id":"unknown"}}}`},
	} {
		t.Run(name, func(t *testing.T) {
			o, bound := readyObserver(t)
			o.request([]byte(exchange[0]))
			o.response([]byte(exchange[1]))
			if len(*bound) > 0 {
				t.Fatalf("unowned thread bound: %v", *bound)
			}
		})
	}
}

func TestObserverIgnoresLateRootAfterNewerSelection(t *testing.T) {
	o, bound := readyObserver(t)
	o.request([]byte(`{"id":1,"method":"thread/start"}`))
	o.request([]byte(`{"id":2,"method":"thread/start"}`))
	o.response(rootResponse(2, "new"))
	o.response(rootResponse(1, "old"))
	if strings.Join(*bound, ",") != "new" {
		t.Fatal("late operation stole foreground identity", *bound)
	}
}

func TestObserverCatalogTrafficCannotConsumeIdentityCapacity(t *testing.T) {
	o, bound := readyObserver(t)
	for i := 1; i < 1000; i++ {
		o.request([]byte(fmt.Sprintf(`{"id":%d,"method":"plugin/list"}`, i)))
	}
	if len(o.pending) != 0 {
		t.Fatal("catalog requests retained", len(o.pending))
	}
	o.response([]byte(`{"id":1,"result":{"largeCatalog":"` + strings.Repeat("x", observationLimit) + `"}}`))
	o.request([]byte(`{"id":1001,"method":"thread/start"}`))
	o.response(rootResponse(1001, "real"))
	if strings.Join(*bound, ",") != "real" {
		t.Fatal("catalog prevented a later binding", *bound)
	}
}

func TestObserverRequiresMatchingServerHome(t *testing.T) {
	o, bound := readyObserver(t)
	o.request([]byte(`{"id":5,"method":"initialize"}`))
	o.response([]byte(`{"id":5,"result":{"codexHome":"/synthetic/other-home"}}`))
	o.request([]byte(`{"id":6,"method":"thread/start"}`))
	o.response(rootResponse(6, "foreign"))
	if len(*bound) != 0 {
		t.Fatal("different server home claimed a pane", *bound)
	}
}

func TestObserverResumesLargeHistoryWithoutRetainingCatalogs(t *testing.T) {
	o, bound := readyObserver(t)
	o.request([]byte(`{"id":3,"method":"thread/resume"}`))
	response := `{"result":{"thread":{"id":"long-session","ephemeral":false,"source":"cli","turns":[{"text":"` + strings.Repeat("x", 2<<20) + `"}]}},"id":3}`
	o.response([]byte(response))
	if strings.Join(*bound, ",") != "long-session" || len(o.pending) != 0 {
		t.Fatal("long history prevented exact resume binding", *bound, len(o.pending))
	}
}

func TestObserverKeepsSuccessfulRootWorkspace(t *testing.T) {
	o, _ := readyObserver(t)
	var cwd string
	o.bind = func(_ string, dir string) { cwd = dir }
	o.request([]byte(`{"id":2,"method":"thread/resume"}`))
	o.response([]byte(`{"id":2,"result":{"thread":{"id":"saved-root","cwd":"/saved/project","source":"cli"}}}`))
	if cwd != "/saved/project" {
		t.Fatal("root workspace lost", cwd)
	}
}

func TestCBH002RootResponseUsesTheSameIdentityRulesAtEverySize(t *testing.T) {
	for _, size := range []int{0, observationLimit - 180, observationLimit, 2 << 20} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			history := strings.Repeat("x", size)
			for _, tc := range []struct {
				name, envelope, result, thread string
				ok                             bool
			}{
				{name: "valid", ok: true},
				{name: "duplicate-envelope", envelope: `,"id":1`},
				{name: "aliased-envelope", envelope: `,"ID":1`},
				{name: "request-envelope", envelope: `,"method":"thread/start"`},
				{name: "hybrid-envelope", envelope: `,"error":null`},
				{name: "duplicate-result", envelope: `,"result":{}`},
				{name: "duplicate-thread", result: `,"thread":{}`},
				{name: "aliased-thread", result: `,"Thread":{}`},
				{name: "duplicate-id", thread: `,"id":"original"`},
				{name: "alias-id", thread: `,"ID":"other"`},
				{name: "duplicate-source", thread: `,"source":"vscode"`},
				{name: "duplicate-parent", thread: `,"parentThreadId":null,"parentThreadId":null`},
				{name: "duplicate-cwd", thread: `,"cwd":"/synthetic","CWD":"/synthetic"`},
				{name: "duplicate-ephemeral", thread: `,"ephemeral":false`},
			} {
				t.Run(tc.name, func(t *testing.T) {
					o, bound := readyObserver(t)
					o.request([]byte(`{"id":1,"method":"thread/resume"}`))
					frame := fmt.Sprintf(`{"result":{"thread":{"id":"original","source":"vscode","ephemeral":false,"turns":[{"id":"unrelated","text":"%s","escaped":"a\\u0022b"}]%s}%s},"id":1%s}`, history, tc.thread, tc.result, tc.envelope)
					o.response([]byte(frame))
					if got := strings.Join(*bound, ","); tc.ok && got != "original" || !tc.ok && got != "" {
						t.Fatalf("unexpected root binding %q", got)
					}
				})
			}
		})
	}
}

func TestCBH002OrdinaryErrorAndSuccessReleaseExactIDs(t *testing.T) {
	for _, result := range []string{"result", "error"} {
		for _, kind := range []string{"string", "integer"} {
			t.Run(result+"-"+kind, func(t *testing.T) {
				o, bound := readyObserver(t)
				for i := range 66 {
					id := fmt.Sprint(200*(i%2) - i)
					if kind == "string" {
						id = fmt.Sprintf("%q", "ordinary-"+id)
					}
					o.request([]byte(fmt.Sprintf(`{"id":%s,"method":"config/read"}`, id)))
					if len(o.ordinary) != 1 {
						t.Fatalf("ordinary reservation count = %d", len(o.ordinary))
					}
					message := strings.Repeat("x", observationLimit+i%3-1)
					if i == 0 {
						message = ""
					}
					body := fmt.Sprintf(`{"text":%q}`, message)
					if result == "error" {
						body = fmt.Sprintf(`{"code":-32601,"message":%q}`, message)
					}
					o.response([]byte(fmt.Sprintf(`{"%s":%s,"id":%s}`, result, body, id)))
					if len(o.ordinary) != 0 {
						t.Fatal("a verified ordinary response left its ID reserved")
					}
				}
				o.request([]byte(`{"id":"fresh","method":"thread/resume"}`))
				o.response([]byte(`{"result":{"thread":{"id":"string-root","source":"vscode"}},"id":"fresh"}`))
				o.request([]byte(`{"id":-500,"method":"thread/resume"}`))
				o.response(rootResponse(-500, "integer-root"))
				if got := strings.Join(*bound, ","); got != "string-root,integer-root" || !o.homeVerified() {
					t.Fatalf("completed ordinary traffic prevented normal binding: %q", got)
				}
			})
		}
	}
}

func TestCBH002AmbiguousSelectionCannotRestoreExtraEligibility(t *testing.T) {
	for _, tc := range []struct {
		name     string
		requests []string
		response string
		rejected bool
	}{
		{"method not found", []string{`{"id":1,"method":"thread/resume"}`}, `{"id":1,"error":{"code":-32601,"message":"unsupported"}}`, true},
		{"internal error", []string{`{"id":1,"method":"thread/resume"}`}, `{"id":1,"error":{"code":-32603,"message":"error"}}`, false},
		{"no message", []string{`{"id":1,"method":"thread/resume"}`}, `{"id":1,"error":{"code":-32601}}`, false},
		{"hybrid", []string{`{"id":1,"method":"thread/resume"}`}, `{"id":1,"result":null,"error":{"code":-32601,"message":"unsupported"}}`, false},
		{"duplicate code", []string{`{"id":1,"method":"thread/resume"}`}, `{"id":1,"error":{"code":-32601,"Code":-32601,"message":"unsupported"}}`, false},
		{"wrong id", []string{`{"id":2,"method":"thread/resume"}`}, `{"id":1,"error":{"code":-32601,"message":"unsupported"}}`, false},
		{"numeric reuse", []string{`{"id":0,"method":"thread/resume"}`, `{"id":-0,"method":"thread/start"}`}, `{"id":0,"error":{"code":-32601,"message":"unsupported"}}`, false},
		{"string reuse", []string{`{"id":"a","method":"config/read"}`, `{"id":"\u0061","method":"thread/resume"}`}, `{"id":"a","error":{"code":-32601,"message":"unsupported"}}`, false},
		{"unknown request identity", []string{`{"id":1,"method":"thread/resume"}`, `{"method":"thread/start","id":true}`}, `{"id":1,"error":{"code":-32601,"message":"unsupported"}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o, bound := readyObserver(t)
			o.request([]byte(`{"id":42,"method":"thread/resume"}`))
			o.response(rootResponse(42, "incumbent"))
			if len(*bound) != 1 {
				t.Fatal("the original root was not established")
			}
			*bound = nil
			restored := false
			o.rejectRoot = func() { restored = true }
			for _, request := range tc.requests {
				o.request([]byte(request))
			}
			o.response([]byte(tc.response))
			if restored != tc.rejected || len(*bound) != 0 {
				t.Fatal("unexpected root or rejection authority", restored, *bound)
			}
		})
	}
}
