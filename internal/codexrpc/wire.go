package codexrpc

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/chenchaoyi/gtmux/internal/transcript"
)

const maxWireFrameBytes = 2 << 20

var errWireFrameLimit = errors.New("wire frame limit exceeded")

type frameBudgetReader struct {
	r         io.Reader
	totalRead int64
	limit     int64
}

func (f *frameBudgetReader) Read(p []byte) (int, error) {
	if f.totalRead >= f.limit {
		return 0, errWireFrameLimit
	}
	remaining := f.limit - f.totalRead
	if int64(len(p)) > remaining {
		p = p[:remaining]
	}
	n, err := f.r.Read(p)
	f.totalRead += int64(n)
	return n, err
}

type wire struct {
	enc    *json.Encoder
	dec    *json.Decoder
	budget *frameBudgetReader
}

func newWire(c connection) wire {
	budget := &frameBudgetReader{r: c.reader, limit: maxWireFrameBytes + 1}
	return wire{
		enc:    json.NewEncoder(c.writer),
		dec:    json.NewDecoder(budget),
		budget: budget,
	}
}

func (w wire) send(id int, method string, params any) error {
	return w.enc.Encode(map[string]any{"id": id, "method": method, "params": params})
}

func (w wire) decodeFrame(r *wireResponse) error {
	start := w.dec.InputOffset()
	w.budget.limit = start + maxWireFrameBytes + 1
	if err := w.dec.Decode(r); err != nil {
		return err
	}
	if w.dec.InputOffset()-start > maxWireFrameBytes {
		return errWireFrameLimit
	}
	return nil
}

func (w wire) read(ctx context.Context, id int) (wireResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for drained := 0; ; drained++ {
		if drained > 0 {
			if err := ctx.Err(); err != nil {
				return wireResponse{}, err
			}
		}
		var r wireResponse
		if err := w.decodeFrame(&r); err != nil {
			return wireResponse{}, err
		}
		if r.matchesID(id) {
			return r, nil
		}
	}
}

func (w wire) initialize(ctx context.Context, homeID string) string {
	if w.send(1, "initialize", map[string]any{
		"clientInfo":   map[string]string{"name": "gtmux", "title": "gtmux", "version": "1"},
		"capabilities": map[string]bool{"experimentalApi": true},
	}) != nil {
		return "initialize-unavailable"
	}
	r, err := w.read(ctx, 1)
	if err != nil || r.Error != nil {
		return "initialize-unavailable"
	}
	var server struct {
		Home string `json:"codexHome"`
	}
	if json.Unmarshal(r.Result, &server) != nil || server.Home == "" || transcript.CodexHomeIDForPath(server.Home) != homeID {
		return "server-home-mismatch"
	}
	if w.enc.Encode(map[string]any{"method": "initialized", "params": map[string]any{}}) != nil {
		return "initialize-unavailable"
	}
	return ""
}
