## Context
The existing local MCP process inherits one caller. A shared HTTP listener must never inherit its operator's authority. The existing CLI inventory and uninstall verbs own local changes.

## Decisions
Use a dedicated loopback listener behind an operator HTTPS proxy. Publish protected resource metadata. Delegate authentication, consent and PKCE to an existing OAuth provider with authenticated HTTPS token introspection. Pin resource, issuer and introspection endpoint at startup. Accept only active, unexpired tokens with the expected audience, subject and client ID. Intersect token scopes with a private reloadable allowlist. Reload on every request, fail closed on invalid or missing configuration. No static device credentials, owner endpoints or shared MCP sessions. Default to counts. Keep report and ask independently grantable. Require a trusted issuer conversation claim for inbox and read. Namespace requests by issuer, resource, grant, client, subject and conversation. Only HQ can answer. Remote replies stay in their inbox. Audit bounded actions without body or token.

Use a General settings section. Inspect without writes, offer optional skill installation, and review exactly which registered hooks, owned skill and remote service to remove. Recheck before execution, refuse stale plans and verify the result even after errors. The active app and executable stay under their installer. Never offer history or credential purge. Use the CLI for ownership decisions.

## Risks and rollout
No implicit listener, client registration, reverse proxy, external deployment or change to a user's account. A real connector needs an operator-managed authorization server and HTTPS endpoint. Stopped services can interrupt clients and require separate explicit selection.
