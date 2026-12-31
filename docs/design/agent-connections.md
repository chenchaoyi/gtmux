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

## 4. Further stages

- A graphical component picker should reuse the CLI inventory. Service shutdown requires its own explicit choice. Remove binaries through the installation channel. Offer export and a separate confirmation before any future data purge.
- A remote personal assistant or ChatGPT connector needs its own authenticated client identity, per-tool grants, a separate inbox, revocation and an audit trail. Do not forward a local process, tmux identity or owner token. No network connector ships in this phase.

### Proposed remote access

A user would pair one assistant with one gtmux server and review each grant. Start with aggregate counts. Add reporting, questions and reading that connection's replies separately. Derive the sender from the authenticated grant on the server. Scope request IDs to that grant. An assistant with several conversations needs a verified conversation boundary before enabling replies.

Before enabling a remote client, prove that a second grant cannot read the first inbox, replaying a request does not wake HQ twice, and revoking access stops existing connections on their next call. Keep only the time, connection, operation and outcome in the access log. Remote requests must never expose terminal input, raw transcripts, file access or owner credentials.
