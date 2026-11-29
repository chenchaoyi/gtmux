# Change: Antigravity (`agy`) Quota Limits Across Usage Surfaces

## Why

Antigravity CLI (`agy`) natively exposes structured, zero-token subscription quota windows via `agy -p /quota --output-format json` (and its 4-column TSV fallback), reporting remaining quota fractions and UTC reset timestamps for `Gemini Models` (Weekly + 5-hour) and `Claude and GPT models` (Weekly + 5-hour). Previously, `gtmux` treated `agy` as token-only (`account: "unsupported"`), leaving Antigravity users without subscription-window bars, pace/headroom indicators, or tightest-window warnings across CLI, Menu-Bar App, Mobile, iPad, Web, and Usage Widgets.

## What Changes

- Probe `agy -p /quota --output-format json --print-timeout 25s` inside the isolated probe directory when `limitsCommand` is not disabled and an Antigravity home + `agy` binary are present, caching results in `account-usage/agy-limits.json` with independent TTL (`limitsTTLMin` / `limitsTTLNearMin`), lock (`agy-limits.lock`), and failure backoff (`1/2/5/15m`) isolated from Claude's `limits.json`.
- Parse both structured `command.data.groups[].buckets[]` JSON and 4-column TSV `response` fallback, skipping disabled buckets, converting `remaining_fraction` to `pct_used` (clamping non-exhausted fractions below `100%` so partial remaining quota never falsely triggers `TierFull`), and omitting epoch-zero (`1970-01-01T00:00:00Z`) reset timestamps on unstarted 5-hour windows.
- Introduce `KindSessionModel` (`"session-model"`) alongside `KindWeekModel` (`"week-model"`) so model-grouped 5-hour windows (`Gemini`, `Claude & GPT`) keep distinct identities, localized titles, and 5-hour pace spans across CLI, macOS Menu-Bar App, Mobile/iPad, and Usage Widgets.
- Declare `account: "quota"` for `agy` in `internal/radar/usagesources.go` and update bilingual CLI and agent-integration documentation.

## Surfaces

- **Terminal (`gtmux limits` / `gtmux usage`)**: Displays `agy week (Gemini)`, `agy 5h (Gemini)`, `agy week (Claude & GPT)`, and `agy 5h (Claude & GPT)` bars, reset countdowns, and warning footers; respects `--agent agy` and `--refresh`.
- **Menu-Bar App (`macapp/`)**: Renders Antigravity's multi-window Quota Card with `5h (<model>)` / `Weekly (<model>)` bars, pace ticks, and comparative summary insights.
- **Phone (`mobileapp/`)**: Renders Antigravity's Quota Card in the Usage Sheet with distinct model-qualified 5-hour and weekly windows, pace ticks, and agent-scope filtering, plus iOS Home/Lock Screen Usage Widgets.
- **iPad (`mobileapp/`)**: Renders Antigravity's Quota Card in the multi-column Usage Sheet and iPadOS Usage Widgets.
- **Web (`/api/usage`)**: Serves Antigravity's `limits.windows` (`kind: "week-model"` and `kind: "session-model"`) and `sources` (`account: "quota"`) over the shared owner-authenticated usage JSON endpoint.
