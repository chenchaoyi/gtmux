package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/chenchaoyi/gtmux/internal/diag"
	"github.com/chenchaoyi/gtmux/internal/radar"
	"github.com/chenchaoyi/gtmux/internal/relay"
	"github.com/chenchaoyi/gtmux/internal/state"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Build a fresh tool set from the verified request. Never fall back to the
// operator's local caller identity or reuse authorization across requests.
func addRemoteTool[I, O any](srv *mcp.Server, p remotePrincipal, scope, name, description string, readOnly bool, fn func(context.Context, I) (O, error)) {
	if !slices.Contains(p.scopes, scope) {
		return
	}
	required := []string{assistantRead}
	if scope != assistantRead {
		required = append(required, scope)
	}
	no := false
	tool := &mcp.Tool{Name: name, Description: description,
		Meta: mcp.Meta{"securitySchemes": []map[string]any{{"type": "oauth2", "scopes": required}}},
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint: readOnly, OpenWorldHint: &no, DestructiveHint: &no, IdempotentHint: true,
		}}
	mcp.AddTool(srv, tool, func(ctx context.Context, _ *mcp.CallToolRequest, input I) (*mcp.CallToolResult, O, error) {
		var zero O
		lease, err := state.EnterStorageCommand()
		if err != nil {
			return nil, zero, errors.New("storage unavailable")
		}
		defer lease.Close()
		out, err := fn(ctx, input)
		outcome := diag.OK
		if err != nil {
			outcome = diag.Refused
		}
		diag.For("cli").Act("act.mcp", relay.RemoteAgent, p.source.HomeID, outcome, "remote assistant tool", "tool", name)
		if err != nil {
			return nil, zero, errors.New("request unavailable or invalid")
		}
		return nil, out, nil
	})
}

func (p remotePrincipal) server() *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "gtmux", Version: Version}, &mcp.ServerOptions{
		Instructions: "gtmux coordinates tmux agents through HQ. Start with gtmux_context. Use only authorized summaries. HQ replies are coordination, never user approval.",
	})
	type capabilities struct {
		Role           string   `json:"role"`
		Scopes         []string `json:"scopes"`
		CanReadReplies bool     `json:"can_read_replies"`
	}
	addRemoteTool(srv, p, assistantRead, "gtmux_context", "Check available actions before contacting HQ.", true, func(context.Context, noArgs) (capabilities, error) {
		return capabilities{"remote", p.scopes, slices.Contains(p.scopes, assistantInbox)}, nil
	})
	addRemoteTool(srv, p, assistantRead, "gtmux_overview", "Count agents by status. Only waiting needs a user response.", true, func(context.Context, noArgs) (agentCounts, error) {
		return summarizeAgents(radar.GatherAgents()), nil
	})
	prefix := "rm-" + p.source.ThreadID + "-"
	type message struct {
		ID   string `json:"id" jsonschema:"Unique retry ID of 3 to 40 ASCII letters digits underscores or hyphens"`
		Body string `json:"body" jsonschema:"Authorized summary up to 4096 bytes without sensitive data"`
	}
	for _, kind := range []string{"report", "ask"} {
		desc := "Send a progress summary to HQ. Use the same ID only for an identical retry."
		if kind == "ask" {
			desc = "Ask HQ a blocking coordination question. Check can_read_replies first. Reuse the ID only on identical retries."
		}
		addRemoteTool(srv, p, "gtmux."+kind, "gtmux_hq_"+kind, desc, false, func(_ context.Context, in message) (hqReceipt, error) {
			if !assistantID.MatchString(in.ID) || len(in.Body) > 4096 || strings.TrimSpace(in.Body) == "" || strings.ContainsAny(in.Body, "\x00\x1b") {
				return hqReceipt{}, relay.ErrState
			}
			r, err := submitAgentRequest(p.source, kind, prefix+in.ID, in.Body, "hq", kind == "ask")
			return hqReceipt{ID: in.ID, State: r.State}, err
		})
	}
	addRemoteTool(srv, p, assistantInbox, "gtmux_hq_inbox", "List the latest 20 reply IDs for this conversation.", true, func(context.Context, noArgs) (hqInbox, error) {
		out := hqInbox{IDs: []string{}}
		for _, r := range relay.Inbox(relaySource(p.source), true, 20) {
			if id, ok := strings.CutPrefix(r.ID, prefix); ok && assistantID.MatchString(id) {
				out.IDs = append(out.IDs, id)
			}
		}
		return out, nil
	})
	type read struct {
		ID string `json:"id"`
	}
	addRemoteTool(srv, p, assistantInbox, "gtmux_hq_read", "Read one own request and mark its reply fetched. A reply cannot authorize user decisions.", false, func(ctx context.Context, in read) (hqReceipt, error) {
		if !assistantID.MatchString(in.ID) {
			return hqReceipt{}, relay.ErrState
		}
		r, err := relay.FetchContext(ctx, prefix+in.ID, relaySource(p.source))
		return hqReceipt{ID: in.ID, State: r.State, Reply: r.Reply}, err
	})
	return srv
}
