# Proposal: Inline `/` and `$` Command & Skill Autocomplete Popover

## Problem

Typing `/` (or `$`) in the Web or Mobile session composer currently displays only a muted pill button (`Browse Commands & Skills (/)…`) above the input field. That UX has three friction points:

1. Visually it resembles static helper text rather than an interactive action, leaving users unsure how to choose a command or skill.
2. Typing `/` does not present matching commands or skills in place — users must click the button (duplicating the adjacent `/` button) to open a modal dialog.
3. Typing a second character (e.g. `/com` or `$open`) immediately hides the hint because it triggers only on exact `'/'` or `'$'`, preventing type-to-filter completion.

## Solution

Replace the bare hint pill across Web, iPhone, and iPad with a real **inline autocomplete popover** anchored directly above the composer input:

- Triggers on single-token leading `/<query>` (matching both commands and skills) or `$<query>` (matching skills) without spaces or newlines, and stays suppressed while a staged command chip is active or after explicit dismissal for the same input value.
- Reuses the existing per-pane `/api/pane/commands` catalog cache (lazy-fetching once on demand) and ranks prefix matches before substring matches.
- **Web** supports full keyboard navigation (`ArrowUp`/`ArrowDown`, `Tab`/`Enter` to apply when candidates match, `Escape` to dismiss) plus mouse click, while still allowing raw `/custom` submission when zero catalog candidates match.
- **Mobile (iPhone / iPad)** renders a compact touch-friendly scrollable list (`keyboardShouldPersistTaps="always"`) directly above the input.
- Both surfaces preserve full parity with the modal palette (staging `input_hint`/custom commands, confirming destructive `requires_confirm` commands, attaching skill chips, and clearing the triggering `/query` or `$query` token on selection) and retain a clear footer action to open the full `Commands & Skills` dialog pre-filled with the current query.

## Surfaces

- **Terminal**: Unchanged (native agent CLI handles its own slash completion).
- **Menubar**: Unchanged (no session composer input).
- **Phone**: Inline `/` and `$` autocomplete popover above `Composer` input with tap-to-apply, destructive confirmation, skill chip attachment, and footer link to full `CommandPaletteSheet`.
- **iPad**: Shared RN `Composer` inline popover above the composer input, matching Phone behavior across split/wide layouts.
- **Web**: Inline `/` and `$` autocomplete popover above the composer textarea with keyboard navigation (`↑`/`↓`/`Tab`/`Enter`/`Esc`), hover sync, click-to-apply, and footer action to open the full `Commands & Skills` dialog.
