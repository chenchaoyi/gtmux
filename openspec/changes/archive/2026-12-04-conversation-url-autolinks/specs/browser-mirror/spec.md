## ADDED Requirements

### Requirement: Browser chat autolinks and bare HTTP(S) URLs

Browser Markdown (`mdRender` and `mdPreview`) SHALL recognize CommonMark angle-bracket autolinks (`<http://...>`, `<https://...>`, `<mailto:...>`) and bare `http://` / `https://` prose URLs with balanced trailing punctuation trimmed, emitting `<a target="_blank" rel="noopener noreferrer">` elements while keeping code spans, placeholders, and unsafe/local angle brackets non-interactive and preserving whole URLs across preview truncation.

#### Scenario: Angle-bracket and bare URLs in browser Chat

- **WHEN** a prompt or reply contains `<https://example.org/install>` or `(https://example.org/docs_(v2))`
- **THEN** browser Chat renders `_blank` `noopener noreferrer` links to `https://example.org/install` and `https://example.org/docs_(v2)` without surrounding `< >` or outer parentheses

#### Scenario: Unsafe schemes and truncated preview inputs

- **WHEN** browser Markdown renders `<file:///tmp/a>`, `<javascript:alert(1)>`, `` `https://example.org` ``, or `mdPreview` truncates a long message across a URL
- **THEN** unsafe/local angle brackets and code spans have no `href`, and `mdPreview` never emits a shortened URL destination
