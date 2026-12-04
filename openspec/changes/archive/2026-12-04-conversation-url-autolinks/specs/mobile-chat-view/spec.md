## ADDED Requirements

### Requirement: Autolinks and bare HTTP(S) URLs open in the native browser

Shared App Markdown SHALL recognize CommonMark angle-bracket autolinks (`<http://...>`, `<https://...>`, `<mailto:...>`) and bare `http://` / `https://` prose URLs with trailing punctuation trimmed, while keeping code spans, scheme-prefixed tokens, placeholders, and non-HTTP(S)/mailto angle brackets inert. External HTTP(S) and `mailto:` links SHALL invoke `Linking.openURL`, while loopback preview URLs route through `openPreview`.

#### Scenario: Tapping an angle-bracket or bare HTTPS install link in Chat

- **WHEN** an agent reply or user prompt contains `<https://builds.ccy.dev/install/token>` or `直接打开：https://builds.ccy.dev/install/token。`
- **THEN** the angle brackets and trailing `。` are not part of the link target, the URL renders as a single tappable link in `MarkdownView` / `RangeText`, and tapping it calls `Linking.openURL` with `https://builds.ccy.dev/install/token`

#### Scenario: Code spans, placeholders, and local paths remain inert

- **WHEN** message prose contains `` `https://example.com/api` ``, `<https://...>`, `git+https://github.com/org/repo`, or `<file:///tmp/secret.md>`
- **THEN** none of them produce an actionable link or invoke `openFile` / `Linking.openURL`
