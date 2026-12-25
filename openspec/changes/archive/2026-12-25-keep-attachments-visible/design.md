## Context
Cancelling scheduled focus leaves an already focused field active.

## Decisions
Set the focus guard synchronously and blur before opening the sheet. Reuse keyboard avoidance inside the modal. Keep the picker's post-dismiss lifecycle and guard double choices.

## Risks
Keyboard notifications can arrive late. Keep the draft and avoid forcing a focus change after the picker starts.
