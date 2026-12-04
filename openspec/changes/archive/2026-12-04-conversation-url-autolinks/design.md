## Context

Both mobile (`mobileapp/src/ui/markdown.ts` + `MarkdownView.tsx` + `RangeText.tsx`) and Web (`internal/server/web/app.js` `mdInline` / `mdRender`) intentionally use small, zero-HTML-injection hand-rolled Markdown parsers. Mobile `MarkdownView` already routes `link` nodes cleanly:
1. `file://` / absolute path references -> authenticated conversation document preview (`openFile`),
2. `http://127.0.0.1:<port>`, `http://localhost:<port>`, `http://[::1]:<port>` -> in-app localhost dev server preview (`openPreview`, or muted non-clickable text on guest connections),
3. `https?://` and `mailto:` -> `Linking.openURL(href)` (native OS browser / mail handler).

Because `parseInline` and `mdInline` only matched `[label](destination)`, CommonMark autolinks (`<https://...>`) and bare GFM URLs (`https://...`) fell through as plain text.

## Decisions

- **Parse at the inline tokenizer layer (`markdown.ts` and `app.js`)**: Emitting `{t: 'link', s, href}` (mobile) and `<a>` (Web) reuses all existing styling, iOS `RangeText` (`ConversationTextView`) link run indexing, text selection pinning, and localhost/guest routing without special-casing downstream components.
- **Strict scheme, boundary, and host validation**:
  - Angle-bracket autolinks accept only literal `http://`, `https://`, or `mailto:` (`local@domain`), never `file://`, `javascript:`, HTML tags, or entity-obfuscated schemes (`<https&#58//...>`), preserving the `conversation-documents` invariant that unlinked paths never grant file access.
  - Bare URLs require `http://` or `https://` not preceded by `[A-Za-z0-9+.:/@-]` (allowing start-of-line, whitespace, CJK characters, and punctuation while rejecting `git+https://` or `myhttps://`).
  - HTTP(S) host validation requires an IPv4 literal, bracketed IPv6 literal, `localhost`, `hostname:port` (`1..65535`), or multi-label domain with non-empty alphanumeric/punycode/Unicode labels — keeping prose placeholders like `https://` and `<https://...>` as plain text.
- **Balanced trailing punctuation trimming**: Bare URLs strip trailing prose punctuation (`. , ; : ! ? ' ， 。 ； ： ！ ？ 、 ） 】 》 」 』`) and unbalanced closing `)` / `]` / `}` while preserving balanced parentheses/brackets inside paths such as `https://en.wikipedia.org/wiki/Tmux_(software)` and `http://[::1]:3000/`.
- **Flat link-label parsing**: Pass `{allowLinks: false}` / `inLink = true` when parsing link label children so URL text inside a link never re-triggers bare URL matching or deep recursion.
- **Preview boundary safety on Web**: Extend `mdPreview`'s 8192-char slice to the next whitespace (bounded) before tokenizing so a bare URL straddling char 8192 never produces a truncated `href`.
