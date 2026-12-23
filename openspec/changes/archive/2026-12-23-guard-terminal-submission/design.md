## Context
No-box Codex captures include soft wraps, blank paragraphs and mutable status hints. Terminal input and capture cannot be atomic.

## Goals / Non-Goals
Protect user edits and prevent false success. Plain shell passthrough and explicitly addressed native transports retain their contracts.

## Decisions
Keep the draft boundary in dispatch. Require evidence of emptiness before appending. Refuse existing text unless an attributed retry can resume without pasting. Compare history and queue to the pre-submit view. Use event ordering and full payload correlation for long prompts. Keep the phone response quick and condition ledger changes on evidence. Check exact command text and target again before Enter.

## Risks / Trade-offs
Unknown terminal layouts may require operator inspection. A last-moment edit between the final capture and the key operation remains possible. Preserve attempts on uncertainty and avoid blind retries. Use only synthetic inputs in tests.
