# Design: Antigravity (`agy`) Quota Limits

## Context

`agy -p /quota --output-format json` executes locally in `<1s` with `0` model turns and `0` tokens, returning `command.data.groups` (`Gemini Models`, `Claude and GPT models`), each containing `weekly` and `5h` buckets with `remaining_fraction` (`0..1`) and RFC3339 `reset_time` (`1970-01-01T00:00:00Z` when an unused 5-hour rolling window has not started).

## Architecture & Isolation

1. **Independent Cache & Lock (`account-usage/agy-limits.json` + `agy-limits.lock`)**:
   - Claude's `claude -p /usage` uses `limits.json` and may sit in backoff when Claude is unauthenticated or rate-limited. Antigravity uses its own cache and lock under the existing `account-usage` store so Claude's backoff never suppresses Antigravity quota reads and vice versa.
   - `limitsCommand: ""` continues to disable all subprocess quota refreshes while serving any existing cached windows.
   - Automatic Antigravity probing runs only when an Antigravity data home (`$AGY_HOME` or `~/.gemini/antigravity-cli`) exists and `agy` resolves via `toolpath.Look`, keeping hermetic tests with empty `$HOME` isolated without extra configuration.

2. **Conversion & Reset Rules**:
   - Group names normalize concisely (`"Gemini Models"` -> `"Gemini"`, `"Claude and GPT models"` -> `"Claude & GPT"`, generic `"<Name> Models"` -> `"<Name>"`).
   - Disabled buckets (`disabled: true` in JSON or `"Disabled"` in TSV) are skipped.
   - `remaining_fraction <= 0` maps to `pct_used = 100` (`TierFull`); `remaining_fraction >= 1` maps to `0`; `0 < remaining_fraction < 1` maps to `clamp(round((1 - remaining_fraction) * 100), 0, 99)` so a tiny remaining fraction never falsely triggers `100%` spent status.
   - RFC3339 `reset_time` values at or before Unix epoch (`<= 0`, such as `1970-01-01T00:00:00Z`) map to `ResetUnix = 0` and `ResetAt = ""` so no surface displays `Jan 1` or treats an unstarted 5-hour bucket as expired.

3. **Model-Qualified 5-Hour Window Kind (`session-model`)**:
   - Antigravity exposes two concurrent 5-hour windows (`Gemini` and `Claude & GPT`). Using plain `KindSession` would collapse both labels to `"5h"` / `"5 小时"` on graphical cards.
   - Adding `KindSessionModel = "session-model"` with `Model: group` and `Label: "agy 5h (" + group + ")"` preserves distinct labels (`5h (Gemini)` / `5 小时（Gemini）`), 5-hour pace ticks (`5 * 3600` seconds), non-weekly warning semantics, and backward compatibility with older clients that fall back to `label`.
