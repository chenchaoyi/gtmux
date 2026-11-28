// Package codexbridge observes root-thread identity on one verified local TUI
// connection. Frames are unchanged except for the verified worktree-trust
// compatibility read documented in trust_config.go. It stores no message bodies.
package codexbridge

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/chenchaoyi/gtmux/internal/transcript"
)

const observationLimit = 512 << 10
const observationFrameLimit = 64 << 20
const pendingObservationLimit = 64
const methodNotFound = -32601

// Codex IDs are strings or signed integers. Compare their decoded values,
// including escaped spellings of the same string.
type observedID struct {
	text   string
	number int64
	isText bool
}

func readObservedID(raw json.RawMessage) (observedID, bool) {
	if len(raw) > 256 {
		return observedID{}, false
	}
	return decodeObservedID(raw)
}

func decodeObservedID(raw json.RawMessage) (observedID, bool) {
	// A long spelling can still alias a short ID through JSON escapes.
	if len(raw) == 0 || len(raw) > 6*256+2 {
		return observedID{}, false
	}
	if raw[0] == '"' {
		var text string
		err := json.Unmarshal(raw, &text)
		return observedID{text: text, isText: true}, err == nil && len(text) <= 256
	}
	n, err := strconv.ParseInt(string(raw), 10, 64)
	return observedID{number: n}, err == nil
}

type operation struct {
	initialize      bool
	sequence        uint64
	restoreOnReject bool
	ambiguous       bool
}

// Only root and initialize operations can establish identity. Other requests
// supply correlation evidence within the same fixed observation limits.
type observer struct {
	mu                sync.Mutex
	pending           map[observedID]operation
	ordinary          map[observedID]bool // true if the ID was reused before completion
	untrackedNumber   int64               // highest possibly outstanding numeric ID outside the maps
	haveUntracked     bool
	untrackedString   bool
	correlationLost   bool
	home              string
	ready             bool
	homeReady         atomic.Bool
	latest            uint64
	initializeVersion uint64
	rootUncertain     bool
	bind              func(string, string)
	selectRoot        func()
	rejectRoot        func()
	resetHome         func()
	disableExtraRetry func()
}

func (b *frontendBinding) observer() *observer {
	return &observer{home: b.attachment.HomeID, bind: b.stage, selectRoot: b.selectRoot, rejectRoot: b.rejectRoot,
		resetHome: b.resetHome, disableExtraRetry: b.disableExtraRetry}
}

func (o *observer) request(data []byte) {
	if !observedObject(data) {
		// Codex only dispatches JSON-RPC objects. An unparseable frame is
		// insufficient evidence for extra renewal, but proves no new home.
		if o.disableExtraRetry != nil {
			o.disableExtraRetry()
		}
		return
	}
	fields, ok := observationFields(data, "id", "method")
	if !ok {
		method, unique := observationFields(data, "method")
		o.loseCorrelation(!unique || observedInitialize(method["method"]))
		return
	}
	rawMethod := fields["method"]
	if rawMethod == nil {
		return // a client response to a server request has no method
	}
	if rawMethod[0] != '"' {
		if o.disableExtraRetry != nil {
			o.disableExtraRetry()
		}
		return
	}
	var method string
	// A longer spelling cannot name one of the observed root methods.
	if len(rawMethod) <= 256 && json.Unmarshal(rawMethod, &method) != nil {
		return
	}
	selection := false
	switch method {
	case "thread/start", "thread/fork":
		selection = true
		request, ok := observationFields(data, "params")
		if !ok {
			o.loseCorrelation(false)
			return
		}
		params := request["params"]
		if len(params) != 0 && !bytes.Equal(params, []byte("null")) {
			fields, ok := observationFields(params, "ephemeral")
			if !ok {
				o.loseCorrelation(false)
				return
			}
			selection = string(fields["ephemeral"]) != "true"
		}
	case "initialize", "thread/resume":
		selection = true
	}
	if !selection && len(fields["id"]) == 0 {
		return // ordinary notification
	}
	id, ok := readObservedID(fields["id"])
	if !ok && !selection {
		// Correlate a possibly aliased ordinary ID for exclusion only.
		id, ok = decodeObservedID(fields["id"])
		if !ok {
			return
		}
	}
	if !ok {
		o.loseCorrelation(method == "initialize")
		return
	}

	o.mu.Lock()
	defer o.mu.Unlock()
	if o.correlationLost {
		if method == "initialize" {
			o.beginSelection(&operation{initialize: true})
		}
		return
	}
	op := operation{initialize: method == "initialize"}
	previous, duplicate := o.pending[id]
	if selection {
		o.beginSelection(&op)
	} else if duplicate && previous.sequence != 0 {
		// Even an ordinary request can make a pending root reply ambiguous.
		// Initialize must then obtain its home from a fresh request.
		o.beginSelection(&operation{initialize: previous.initialize})
	}
	if duplicate {
		o.pending[id] = operation{ambiguous: true}
		return
	}
	if _, exists := o.ordinary[id]; exists {
		o.ordinary[id] = true
		return
	}
	if selection && (id.isText && o.untrackedString || !id.isText && o.haveUntracked && id.number <= o.untrackedNumber) {
		return
	}
	if len(o.pending)+len(o.ordinary) >= pendingObservationLimit {
		if !selection || len(o.ordinary) == 0 {
			o.noteUntracked(id)
			return
		}
		// An identity operation may use an ordinary slot, but the evicted
		// request can still reply. Preserve its possible ID in the summary.
		for evicted := range o.ordinary {
			o.noteUntracked(evicted)
			delete(o.ordinary, evicted)
			break
		}
	}
	if !selection {
		if o.ordinary == nil {
			o.ordinary = make(map[observedID]bool)
		}
		o.ordinary[id] = false
		return
	}
	if o.pending == nil {
		o.pending = make(map[observedID]operation)
	}
	o.pending[id] = op
}

func (o *observer) noteUntracked(id observedID) {
	if id.isText {
		o.untrackedString = true
	} else if !o.haveUntracked || id.number > o.untrackedNumber {
		o.untrackedNumber, o.haveUntracked = id.number, true
	}
}

func (o *observer) beginSelection(op *operation) {
	o.latest++
	op.sequence = o.latest
	// A rejection can restore eligibility only when no preceding selection
	// could already have changed the backend's root.
	op.restoreOnReject = !o.rootUncertain && o.ready
	o.rootUncertain = true
	if op.initialize {
		o.initializeVersion = op.sequence
		o.ready = false
		o.homeReady.Store(false)
		if o.resetHome != nil {
			o.resetHome()
		}
	} else if o.selectRoot != nil {
		o.selectRoot()
	}
}

// A valid object with ambiguous correlation fields may alias another
// request. Require a fresh connection for new bindings in this case. Only
// an uncertain initialize affects the separately verified home.
func (o *observer) loseCorrelation(homeUncertain bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if homeUncertain {
		o.beginSelection(&operation{initialize: true})
	}
	if o.correlationLost {
		return
	}
	o.correlationLost, o.rootUncertain = true, true
	o.pending, o.ordinary = nil, nil
	if !homeUncertain && o.selectRoot != nil {
		o.selectRoot()
	}
}

func observedInitialize(raw json.RawMessage) bool {
	var method string
	return decodeObservation(raw, &method) && method == "initialize"
}

func observedObject(data []byte) bool {
	if len(data) > observationFrameLimit {
		return false
	}
	data = bytes.TrimLeft(data, " \t\r\n")
	return len(data) != 0 && data[0] == '{' && utf8.Valid(data) && json.Valid(data)
}

// observationFields takes a frame already validated by observedObject, or a
// value sliced from it. It walks the object at one level and borrows byte
// ranges. Unknown values, including entire histories, are neither decoded
// into objects nor copied. Correlation keys must appear at most once, exactly
// as spelled by the wire contract.
func observationFields(data []byte, keys ...string) (map[string]json.RawMessage, bool) {
	if len(data) == 0 || data[0] != '{' {
		// Callers may pass an optional value or the frame's leading whitespace.
		data = bytes.TrimLeft(data, " \t\r\n")
		if len(data) == 0 || data[0] != '{' {
			return nil, false
		}
	}
	fields := make(map[string]json.RawMessage, len(keys))
	data = bytes.TrimLeft(data[1:], " \t\r\n")
	for data[0] != '}' {
		end := observedStringEnd(data)
		name := data[:end]
		// Valid JSON guarantees a colon after the key and a value after it.
		data = bytes.TrimLeft(bytes.TrimLeft(data[end:], " \t\r\n")[1:], " \t\r\n")
		end = observedValueEnd(data)
		// Even with every character escaped, relevant field names are short.
		if len(name) <= 256 {
			var field string
			if json.Unmarshal(name, &field) != nil {
				return nil, false
			}
			for _, key := range keys {
				if strings.EqualFold(field, key) {
					if field != key || fields[key] != nil {
						return nil, false
					}
					fields[key] = data[:end]
					break
				}
			}
		}
		data = bytes.TrimLeft(data[end:], " \t\r\n")
		if data[0] == ',' {
			data = bytes.TrimLeft(data[1:], " \t\r\n")
		}
	}
	return fields, true
}

func observedStringEnd(data []byte) int {
	for i := 1; ; i++ {
		switch data[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
}

func observedValueEnd(data []byte) int {
	switch data[0] {
	case '"':
		return observedStringEnd(data)
	case '{', '[':
		depth := 1
		i := 1
		for depth != 0 {
			switch data[i] {
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			case '"':
				i += observedStringEnd(data[i:]) - 1
			}
			i++
		}
		return i
	default:
		return bytes.IndexAny(data, ",]} \t\r\n")
	}
}

func decodeObservation(raw json.RawMessage, out any) bool {
	return raw == nil || len(raw) <= observationLimit && json.Unmarshal(raw, out) == nil
}

func observedError(raw json.RawMessage) (int64, json.RawMessage, bool) {
	failure, ok := observationFields(raw, "code", "message")
	if !ok {
		return 0, nil, false
	}
	var number *int64
	message := failure["message"]
	// The validated frame already guarantees string syntax. Ordinary
	// completions need its type, independent of the length of its text.
	if !decodeObservation(failure["code"], &number) || number == nil || len(message) < 2 || message[0] != '"' {
		return 0, nil, false
	}
	return *number, message, true
}

type observedRoot struct {
	home, id, parent, cwd, source string
	ephemeral                     bool
}

func readObservedRoot(raw json.RawMessage) (observedRoot, bool) {
	var root observedRoot
	if bytes.Equal(raw, []byte("null")) {
		return root, true
	}
	result, ok := observationFields(raw, "codexHome", "thread")
	if !ok || !decodeObservation(result["codexHome"], &root.home) {
		return root, false
	}
	if result["thread"] == nil || bytes.Equal(result["thread"], []byte("null")) {
		return root, true
	}
	thread, ok := observationFields(result["thread"], "id", "parentThreadId", "cwd", "ephemeral", "source")
	if !ok {
		return root, false
	}
	// Source can be a structured subagent value. It cannot prove a root.
	if source := thread["source"]; len(source) != 0 && source[0] == '"' {
		if !decodeObservation(source, &root.source) {
			return root, false
		}
	}
	ok = decodeObservation(thread["id"], &root.id) && decodeObservation(thread["parentThreadId"], &root.parent) &&
		decodeObservation(thread["cwd"], &root.cwd) && decodeObservation(thread["ephemeral"], &root.ephemeral)
	return root, ok
}

func (o *observer) response(data []byte) {
	if !observedObject(data) {
		return
	}
	fields, ok := observationFields(data, "id", "method", "result", "error")
	if !ok || fields["method"] != nil || (fields["result"] == nil) == (fields["error"] == nil) {
		return
	}
	key, ok := decodeObservedID(fields["id"])
	if !ok {
		return
	}
	failed := fields["error"] != nil
	var code int64
	var message json.RawMessage
	if failed {
		if code, message, ok = observedError(fields["error"]); !ok {
			return
		}
	}

	o.mu.Lock()
	observed, pending := o.pending[key]
	if !pending {
		if ambiguous, exists := o.ordinary[key]; exists && !ambiguous {
			delete(o.ordinary, key)
		}
	}
	o.mu.Unlock()
	if !pending || observed.ambiguous {
		return
	}
	// Ordinary completion does not use the stricter root proof limits.
	if len(fields["id"]) > 256 || len(message) > observationLimit {
		return
	}

	var root observedRoot
	if !failed {
		if root, ok = readObservedRoot(fields["result"]); !ok {
			return
		}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	op, ok := o.pending[key]
	if !ok || op != observed {
		return
	}
	delete(o.pending, key)
	if op.initialize {
		if !failed && op.sequence == o.initializeVersion {
			o.ready = root.home != "" && transcript.CodexHomeIDForPath(root.home) == o.home
			o.homeReady.Store(o.ready)
		}
		return
	}
	if op.sequence != o.latest || !o.ready {
		return
	}
	if failed {
		// JSON-RPC -32601 proves the method was unavailable for dispatch.
		// Invalid params, cancellation and internal failures do not.
		if op.restoreOnReject && code == methodNotFound && len(message) > 2 {
			o.rootUncertain = false
			if o.rejectRoot != nil {
				o.rejectRoot()
			}
		}
		return
	}
	if root.id != "" && len(root.id) <= 256 && !root.ephemeral && root.parent == "" &&
		(root.source == "cli" || root.source == "vscode") {
		o.rootUncertain = false
		o.bind(root.id, root.cwd)
	}
}

func (o *observer) homeVerified() bool { return o.homeReady.Load() }
