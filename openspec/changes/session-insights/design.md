# Design — Session Insights (Phase 1)

## Architecture & Import Boundaries
- `internal/insights` imports only `{internal/dsh, internal/events, internal/mine, internal/panecommands, internal/state, internal/transcript, internal/usage}` plus the Go standard library (`CGO_ENABLED=0`).
- `internal/insights` NEVER imports `internal/app` or `internal/hq`.
- `internal/state/layout.go` registers `"insights": "hq"` in `groupedStores` so the store works identically across flat, grouped, and purpose layouts via `state.StorePath("insights", ...)`.
- `internal/server` receives typed callbacks in `server.Deps` (`InsightsJSON`, `InsightsSessionsJSON`) wired by `internal/app/serve.go`; guest share tokens are rejected with `403`.

## Single-Ledger Incremental Storage
- Directory: `state.StorePath("insights")` containing `index.json` (single atomic owner-private JSON file) and `insights.lock`.
- Each tracked native transcript file holds a watermark `{agent, path, session_id, project, size, mtime, offset, summary, carry}` where `summary` is a compact per-session record (~600–900 B) accumulating:
  - `first_at`, `last_at`, `prompt_count`, `turn_count`, `correction_count`
  - `hour_counts` (`[168]int` sparse map or compact day×hour bins)
  - `prompt_buckets` (4 deterministic styles: `visual_or_grounded`, `structured_long`, `medium_single`, `short_vague`, each tracking `{prompts, corrections, turns}`)
  - `skills` (map of skill/command name → invocation count)
  - `tools` (map of tool name → `{calls, errors, max_streak, loops, top_error}`)
  - `input_tokens`, `cached_tokens`, `output_tokens`
  - `friction_score`, `friction_reasons`
- On each `Sync(dir, opts)`:
  - Skips files whose `(size, mtime)` are unchanged (`O(stat)`).
  - Resets watermark to 0 if `size < offset` (file truncated/replaced).
  - Reads only `[offset, size)` bytes incrementally, updating per-session running state (`carry`) so splitting any JSONL stream at arbitrary byte boundaries yields identical summaries to a full single-pass scan.
  - Enforces an optional wall-clock time budget (`Budget time.Duration`, e.g., 200 ms on `gtmux serve` slow-tick) so multi-GB initial indexing completes smoothly over background ticks without blocking UI requests.
  - Prunes entries for files deleted from disk.

## Deterministic Signals (Zero LLM Tokens)
- **Noise subtraction**: Reuses `transcript.ClassifyUserPrompt`, `transcript.CleanAgyUserContent`, `mine.HeadKey`, and `events` send-audit summaries so `gtmux send`, HQ wakes, tool results, and harness wrappers are never counted as human prompts.
- **Prompt style bucketing**:
  1. `grounded`: prompt attaches an image/screenshot path or references concrete file paths/line numbers/error traces/acceptance lists.
  2. `structured`: ≥ 80 runes or multi-line structured instructions without image/file grounding.
  3. `medium`: 20–79 runes single-intent instruction.
  4. `short_vague`: < 20 runes with no file path, code symbol, or image attachment.
- **Correction/rework detection**: Uses deterministic correction markers (EN + ZH, aligned with `internal/mine/lexicon.go`) on user follow-up turns within the same session, attributing each correction back to the preceding prompt style bucket.
- **Skills & dormant discovery**: Extracts skill invocations from tool calls (`SKILL.md` reads, `skill` tool calls) and slash/skill prefixes (`/cmd`, `$skill`), then compares against installed skills discovered via `panecommands.DiscoverWithHome` to list dormant skills (0 invocations in the selected window).
- **Tool friction & loops**: Tracks calls, error flags (`is_error`, non-zero exit codes, tool failure markers), consecutive error streaks (`>= 3` increments `loops`), and normalized error samples.

## Usage Counter Cache Hygiene
- Adds `usage.PruneStaleCounters(now time.Time, maxAge time.Duration, logExists func(agent, sessionID string) bool) int` (wired into `diskHygieneSweep` with `maxAge = 60 days`).
- Decodes each `usage/*.json` filename (`agent\x00sessionID` or legacy `sessionID`), keeps any file modified within `maxAge` OR whose backing native transcript still exists, and removes stale orphan counter files safely.
