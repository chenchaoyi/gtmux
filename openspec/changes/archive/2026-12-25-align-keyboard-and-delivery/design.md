## Context
The keyboard dock and header currently use different events. The verifier writes nested APK fields. An upload receipt may exist before the remote upload completes.

## Decisions
Share frame classification and listen for iOS size changes while suppressing redundant transitions. Preserve Android show and hide semantics. Check the actual APK digest and size before invoking device tools. Validate publication output before replacing the last good record. Forward the existing receipt when repeating a publish operation.

## Risks
Retain legacy flat verifier formats and the separate path for renewing an expired link. Preserve all user material. Removing the two internal forwarding functions leaves their full implementations and callers intact.
Use measured percentages for sorting and normalized fractions for drawing. Exclude gaps from the available drawing width.
Keep pasteboard access on the main actor and make the HQ service execution contract explicitly Sendable.
