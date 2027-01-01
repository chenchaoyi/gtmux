package relay

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

type Request struct {
	Agent        string  `json:"agent,omitempty"`
	HomeID       string  `json:"home_id,omitempty"`
	ThreadID     string  `json:"thread_id,omitempty"`
	ReplyAttempt string  `json:"reply_attempt,omitempty"`
	SourcePID    int     `json:"source_pid,omitempty"`
	SourceStart  string  `json:"source_start,omitempty"`
	ID           string  `json:"id"`
	Kind         string  `json:"kind"`
	Pane         string  `json:"pane"`
	Session      string  `json:"session"`
	PanePID      string  `json:"pane_pid"`
	TaskID       string  `json:"task_id,omitempty"`
	Body         string  `json:"body"`
	For          string  `json:"for"`
	Blocking     bool    `json:"blocking"`
	State        string  `json:"state"`
	CreatedAt    int64   `json:"created_at"`
	ClaimedAt    int64   `json:"claimed_at,omitempty"`
	Reply        string  `json:"reply,omitempty"`
	ReplyAt      int64   `json:"reply_at,omitempty"`
	ReplyChannel string  `json:"reply_channel,omitempty"`
	FetchedAt    int64   `json:"fetched_at,omitempty"`
	Notice       *Notice `json:"notice,omitempty"`
	Delivered    bool    `json:"delivered,omitempty"`
}

var ErrConflict = errors.New("request ID already belongs to different content")
var ErrState = errors.New("request is not in that state")
var ErrMissing = errors.New("request not found")

func dir() string { return state.StorePath("relay") }
func validID(id string) bool {
	if len(id) < 3 || len(id) > 80 {
		return false
	}
	for _, c := range id {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}
func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	return hex.EncodeToString(b[:])
}
func path(id string) string { return filepath.Join(dir(), id+".json") }

var tryFlock = syscall.Flock

func transaction(fn func() error) error {
	return transactionContext(context.Background(), fn)
}
func transactionContext(ctx context.Context, fn func() error) error {
	if err := state.MkdirAll(dir(), 0700); err != nil {
		return err
	}
	f, err := state.OpenFile(filepath.Join(dir(), ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if ctx.Done() == nil {
		if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
			return err
		}
	} else {
		for {
			if err = ctx.Err(); err != nil {
				return err
			}
			err = tryFlock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
			if err == nil {
				break
			}
			if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(20 * time.Millisecond):
			}
		}
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	if err = ctx.Err(); err != nil {
		return err
	}
	return fn()
}
func read(id string) (Request, error) {
	if !validID(id) {
		return Request{}, ErrMissing
	}
	return decodeRequest(os.ReadFile(path(id)))
}

func decodeRequest(b []byte, err error) (Request, error) {
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Request{}, ErrMissing
		}
		return Request{}, err
	}
	var r Request
	err = json.Unmarshal(b, &r)
	return r, err
}
func write(r Request) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	f, err := state.CreateTemp(dir(), ".request-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path(r.ID)); err != nil {
		return err
	}
	d, err := os.Open(dir())
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
func validRequestInput(r Request) bool {
	if r.Agent == RemoteAgent && (r.For != "hq" || r.Pane != "" || r.PanePID != "" || r.SourcePID != 0 || r.TaskID != "") {
		return false
	}
	threadSource := (r.Agent == "codex" || r.Agent == RemoteAgent) && r.HomeID != "" && r.ThreadID != "" && len(r.ThreadID) <= 256
	return validID(r.ID) && (r.Kind == "report" || r.Kind == "ask") &&
		strings.TrimSpace(r.Body) != "" && (r.Pane != "" || threadSource) && r.Session != ""
}

func Put(r Request) (Request, bool, error) {
	if !validRequestInput(r) {
		return Request{}, false, errors.New("invalid request")
	}
	var out Request
	var fresh bool
	err := transaction(func() error {
		old, e := read(r.ID)
		if errors.Is(e, ErrMissing) {
			old, e = readArchived(r.ID)
		}
		if e == nil {
			if old.Kind != r.Kind || old.Agent != r.Agent || old.HomeID != r.HomeID || old.ThreadID != r.ThreadID || old.SourcePID != r.SourcePID || old.SourceStart != r.SourceStart || old.Pane != r.Pane || old.Session != r.Session || old.PanePID != r.PanePID || old.TaskID != r.TaskID || old.Body != r.Body || old.For != r.For || old.Blocking != r.Blocking {
				return ErrConflict
			}
			out = old
			return nil
		}
		if !errors.Is(e, ErrMissing) {
			return e
		}
		r.State = "pending"
		r.CreatedAt = time.Now().Unix()
		if e = write(r); e != nil {
			return e
		}
		out = r
		fresh = true
		return nil
	})
	return out, fresh, err
}

// BeginReplyAttempt persists the at-most-once mutation boundary. A missing
// receipt after this point remains pull-readable, never automatically replayed.
func BeginReplyAttempt(id string) error {
	return transaction(func() error {
		r, err := read(id)
		if err != nil {
			return err
		}
		if r.State != "replied" || r.Delivered || r.ReplyAttempt != "" {
			return ErrState
		}
		r.ReplyAttempt = "submitting"
		return write(r)
	})
}

func ClearReplyAttempt(id string) error {
	return transaction(func() error {
		r, err := read(id)
		if err != nil {
			return err
		}
		if r.ReplyAttempt != "submitting" || r.Delivered {
			return ErrState
		}
		r.ReplyAttempt = ""
		return write(r)
	})
}
func Get(id string) (Request, error) {
	r, err := read(id)
	if errors.Is(err, ErrMissing) && validID(id) {
		return readArchived(id)
	}
	return r, err
}

// GetFromExistingStore proves the parent is available before attributing an
// ENOENT to a single report. The root handle pins that directory during read.
func GetFromExistingStore(id string) (Request, error) {
	if !validID(id) {
		return Request{}, ErrMissing
	}
	root, err := os.OpenRoot(dir())
	if err != nil {
		return Request{}, err
	}
	defer root.Close()
	r, err := decodeRequest(root.ReadFile(id + ".json"))
	if errors.Is(err, ErrMissing) {
		return readArchivedFromRoot(root, id)
	}
	return r, err
}
func List() []Request {
	entries, _ := os.ReadDir(dir())
	var out []Request
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		r, err := read(strings.TrimSuffix(e.Name(), ".json"))
		if err == nil {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt == out[j].CreatedAt {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt < out[j].CreatedAt
	})
	return out
}
func Claim(id string) (Request, error) {
	var out Request
	err := transaction(func() error {
		r, e := read(id)
		if e != nil {
			return e
		}
		if r.State != "pending" && !(r.State == "claimed" && time.Now().Unix()-r.ClaimedAt > 300) {
			return ErrState
		}
		r.State = "claimed"
		r.ClaimedAt = time.Now().Unix()
		if e = write(r); e == nil {
			out = r
		}
		return e
	})
	return out, err
}
func Resolve(id, reply string) (Request, error) {
	var out Request
	err := transaction(func() error {
		r, e := read(id)
		if e != nil {
			return e
		}
		if r.State == "replied" && r.Reply == reply {
			out = r
			return nil
		}
		if r.State != "claimed" {
			return ErrState
		}
		if r.For == "user" && strings.TrimSpace(reply) != "" {
			return errors.New("user-directed requests must be answered by the user in the source pane")
		}
		if strings.TrimSpace(reply) == "" {
			r.State = "closed"
		} else {
			r.State = "replied"
			r.Reply = reply
			r.ReplyAt = time.Now().Unix()
			if r.Agent == "codex" || r.Agent == RemoteAgent {
				r.ReplyChannel = "inbox"
			}
		}
		if e = write(r); e == nil {
			out = r
		}
		return e
	})
	return out, err
}
func MarkDelivered(id string) error {
	return transaction(func() error {
		r, e := read(id)
		if e != nil {
			return e
		}
		if r.State != "replied" {
			return ErrState
		}
		r.Delivered = true
		if r.ReplyAttempt != "" {
			r.ReplyAttempt = "accepted"
		}
		return write(r)
	})
}
