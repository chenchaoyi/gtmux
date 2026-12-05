# Change: Recognize angle-bracket and bare HTTP(S) URLs in conversation Markdown

## Why

Agent replies and user prompts frequently include CommonMark angle-bracket autolinks (`<https://builds.ccy.dev/install/...>`) or bare prose URLs (`https://github.com/...`). Previously, the mobile (`mobileapp/src/ui/markdown.ts`) and Web (`internal/server/web/app.js`) Markdown parsers only produced links for `[label](url)` syntax, leaving `<https://...>` and bare `https://...` URLs as non-clickable plain text on the conversation page instead of letting the user tap to open them directly in the system native browser.

## What Changes

- Parse CommonMark angle-bracket autolinks (`<https://...>`, `<http://...>`, `<mailto:...>`) into link spans with surrounding `<` and `>` removed and raw query strings preserved.
- Parse GFM-style bare `http://` and `https://` URLs in prose with valid host/port verification, scheme-boundary checks (ignoring tokens like `git+https://...` and placeholders like `https://...`), and balanced trailing English/Chinese punctuation trimming.
- Suppress nested link/autolink parsing inside link labels (`allowLinks: false` / `inLink`) so URL labels render flat without deep recursion.
- Route external HTTP(S) and `mailto:` autolinks/bare URLs through `Linking.openURL` on mobile (opening directly in the native system browser / mail app, including via iOS `ConversationTextView` `RangeText`) and `<a target="_blank" rel="noopener noreferrer">` on Web, while preserving in-app `localhost` web preview routing and refusing unlinked `file://` or unsafe protocols.

## Surfaces

- **Terminal / CLI**: Unaffected (terminal emulators handle OSC-8 and raw URLs natively).
- **macOS menu-bar app**: Unaffected (radar summary consumer only).
- **Phone**: Chat, Trace, Situation Board, and Matter/Knowledge Markdown views render `<https://...>` and bare `https?://...` URLs as tappable links that open directly in the native browser (`Linking.openURL`), keeping loopback preview and `file://` rules intact.
- **iPad**: Same shared `MarkdownView` and `RangeText` link behavior across SplitShell and modal sheets.
- **Web**: Single-pane Chat, Trace, and Workbench tiles render `<https://...>`, `<mailto:...>`, and bare `https?://...` URLs as safe `_blank` external anchors, and `mdPreview` avoids slicing URLs mid-token.
