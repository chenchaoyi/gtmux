## Context

The terminal can remain visually unchanged after a shortcut. A receipt at the end of Characters or below the last row on a phone is easy to miss. Ctrl+D is particularly risky to repeat.

## Goals / Non-Goals

Identify individual keys, distinguish selection from delivery, preserve retry identity, and keep the target visible. No macros, new commands, delivery assumptions or gestures.

## Decisions

- Keep the header and status above the scroll view. Show a one-shot preview when selecting, the actual chord during dispatch and the result only after the server replies. Use a selection tick for local touch only. Keep the target locator distinct from the chord.
- Use monochrome stroke icons paired with familiar key names or short bilingual shortcut descriptions. Show the actual fixed chord on shortcuts. Use the catalog and existing capability tests for all dispatches.
- At standard sizes pin modifiers, shortcuts and tabs. Let controls scroll together in shallow windows or at large sizes. Keep all key targets at least 44pt. Use the spare slot for a wider Space when navigation has four columns.
- Renew the receipt timeout on each dispatch even for identical batched sends. Clear stale labels across target changes and label expired attempts with the actual selected key. Preserve the uncertainty lock and retry the same payload only on explicit request.

## Risks / Trade-offs

Shortcut meanings vary by program. Keep exact chords visible, avoid execution claims and distinguish unknown outcomes from rejection. Renderer tests cannot prove haptic feel or spoken feedback.
