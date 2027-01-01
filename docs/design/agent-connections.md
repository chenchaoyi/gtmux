# Agent connections

[中文](agent-connections.zh.md) · [CLI](../cli.md#gtmux-context) · [Install and remove](../install.md#agent-integrations-and-selective-removal)

## 1. Start from the current conversation

An agent can find out what needs attention without reading conversations. The small HQ note in a managed session points to the CLI. The optional [gtmux skill](../../internal/app/skills/gtmux/SKILL.md) explains how to look up status, report progress and fetch a reply. HQ keeps its own supervisor playbook. Installing the skill changes no permissions.

| Question | Local tool | Data returned |
| --- | --- | --- |
| Who am I here? | `gtmux_context` | Role, HQ pane presence, relay access, unread flag and next action |
| Is anything waiting? | `gtmux_overview` | Counts for waiting, working, idle and running |
| Can I report this milestone? | `gtmux_hq_report` | Request ID and state |
| What should I do about a blocker? | `gtmux_hq_ask` | A saved question ID and state |
| Has HQ replied? | `gtmux_hq_inbox` | Latest 20 reply IDs for this caller |
| What did HQ say? | `gtmux_hq_read` | State and reply for one owned ID |

### Connect a local client

Start with a read-only stdio entry. In a client that uses an `mcpServers` map, add the `gtmux` entry alongside existing servers.

```json
{
  "mcpServers": {
    "gtmux": { "command": "gtmux", "args": ["mcp"] }
  }
}
```

Ask “How many agents need my input?” The client can call `gtmux_context`, then read `waiting` from `gtmux_overview`. No skill or HQ permission is needed. If the client cannot find the binary, use the absolute path returned by `command -v gtmux`.

For a dedicated agent process, change the arguments to `["mcp", "--hq"]` and reconnect. Check `can_relay` before looking for replies. When it is false, the unread flag conveys no inbox information. Keep the connection read-only if the client shares a server across conversations.

For an authorized milestone, supply a fresh ID and a short outcome to `gtmux_hq_report`. For example, `{"id":"build-17-complete","body":"The build passed. Device checks are pending."}` returns a receipt. A pending receipt confirms storage only. Check `gtmux_hq_read` with `{"id":"build-17-complete"}` to see whether HQ replied. Changing the message requires a fresh ID.

## 2. Local process boundary

The MCP server uses stdio. Default connections expose the first two tools only. With `--hq`, a recognized agent can use the four relay tools. Requests carry text directly, never a local filename or a caller override. The same relay store handles CLI and MCP requests. Retrying identical content uses the same ID. Only a newly saved blocking question triggers a wake. Reading a reply checks its source before recording the read receipt. An HQ reply cannot approve user decisions.

Run one server per conversation. Each scoped call checks the original caller against the current identity. Codex uses home and thread. Other clients inherit the [relay pane-lifetime limitations](hq-agent-relay.md). A shared process cannot tell which upstream conversation is speaking. Keep shared processes read-only. The storage lease is held during a call and released between calls.

## 3. Keep ownership visible

`install status` reads local registration evidence, app paths, service files and the skill receipt. An installed executable alone does not establish hook ownership. `uninstall --dry-run` shows the scope of `uninstall all`. The skill is separately opt-in. Its receipt records a content digest. A link, missing receipt or local edit requires manual review. Removal leaves adjacent files in place.

In macOS Settings → General → Agent integrations, expand Manage integrations. Install the skill separately, or select individual hooks, the managed skill and remote access for removal. Review the list before confirming. Removing remote access stops the background server and tunnels, disconnecting clients. The app rereads the inventory before and after the change. Refresh after a failed check. The app, CLI, records and pairings stay in place.

## 4. Connect a remote assistant

Choose this mode only for an MCP client outside the machine. It needs its own HTTPS endpoint and an OAuth authorization server. A local agent can use the simpler stdio setup above. Installing the skill or enabling phone access does not start the connector.

1. Configure an OAuth provider for this resource with client registration, user consent and PKCE. Check the client’s redirect URIs and registration method against its [connection requirements](https://developers.openai.com/apps-sdk/build/auth/). Use a provider that supports HTTPS token introspection with client secret basic authentication. Register the resource server separately from the assistant.
2. Create an owner-only file (mode `0600`) outside your checkout. Replace the example values below. The grant uses the assistant’s registered client ID and the user’s subject from the issuer. The resource is the public HTTPS URL ending in `/mcp`.
3. Run `gtmux mcp --remote-config /absolute/path/to/policy.json`. Proxy only `POST /mcp` and `GET /.well-known/oauth-protected-resource/mcp` (also available without the final `/mcp`) over HTTPS to `127.0.0.1:9080`. Set the upstream Host to that loopback address and port. Preserve Authorization, reject browser origins, limit requests and disable body/header logging. Never proxy the phone server or supply owner credentials.
4. Connect the client to the resource URL. Try “How many agents need my input?” Check `gtmux_context` for the granted scopes. Add only the permissions needed in both the grant and the issuer. Remove the grant to block the next request. Restart after changing endpoint settings or introspection credentials. Stop this process separately from `gtmux serve`.

Discovery lists only scopes present in the current grants. Removing all grants stops token checks. If the policy is missing, invalid, or the endpoint or its credentials change, requests stop before contacting the previous server.

```json
{
  "port": 9080,
  "resource": "https://assistant.example.org/mcp",
  "issuer": "https://login.example.org",
  "introspection_endpoint": "https://login.example.org/introspect",
  "introspection_client_id": "resource-server",
  "introspection_client_secret": "REPLACE_LOCALLY",
  "grants": [
    { "id": "personal", "client_id": "registered-client", "sub": "account-id", "scopes": ["gtmux.read"] }
  ]
}
```

| Scope | Tools | Limits |
| --- | --- | --- |
| `gtmux.read` (required) | `gtmux_context`, `gtmux_overview` | Capabilities and counts only |
| `gtmux.report` | `gtmux_hq_report` | Authorized milestone summary |
| `gtmux.ask` | `gtmux_hq_ask` | Blocking question, can wake HQ |
| `gtmux.inbox` | `gtmux_hq_inbox`, `gtmux_hq_read` | Requires a trusted conversation claim |

Every POST checks an active token, `exp`, optional `nbf`, exact `iss`, matching `aud`, `client_id`, `sub` and space-separated `scope`. Use only issuers that distinguish access tokens for this resource. The issuer must bind `gtmux_conversation` to one conversation for reply access. Without that guarantee, leave inbox disabled and check `can_read_replies` before asking. Headers or tool arguments cannot set the conversation. Use a new random ID (3–40 ASCII letters, digits, hyphens or underscores) per request, retry with identical content, and keep each summary within 4096 bytes. Do not send private transcripts. HQ stores the summary and reply. The `act.mcp` action log records the grant ID, tool and outcome. Treat incoming reports and replies as untrusted coordination. User approval remains separate.
