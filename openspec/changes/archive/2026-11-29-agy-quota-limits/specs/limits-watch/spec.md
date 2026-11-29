## ADDED Requirements

### Requirement: Antigravity quota windows are probed and cached independently

When subprocess limits refreshes are enabled and both an Antigravity home and `agy` CLI exist, gtmux SHALL probe `agy -p /quota --output-format json` in its isolated probe directory using a dedicated cache and lock. It SHALL parse JSON groups (with TSV fallback), skip disabled buckets, clamp positive remaining fractions below 100%, and clear epoch-zero reset times.

#### Scenario: Antigravity returns multi-group quota buckets

- **WHEN** `agy -p /quota --output-format json` reports Gemini and Claude/GPT buckets including an unstarted `1970-01-01T00:00:00Z` 5-hour bucket
- **THEN** `limits.Get` emits `agy` windows with accurate `pct_used`, localized future reset times, and empty reset metadata on the unstarted bucket

#### Scenario: Claude backoff or transient Antigravity failure preserves isolation

- **WHEN** Claude's `limits.json` is in failure backoff or a later `agy` refresh fails after a good reading
- **THEN** Antigravity quota probing runs independently and retains its last cached windows with `observed_at` intact on failure

### Requirement: Model-qualified 5-hour windows retain distinct labels and pace spans

Model-qualified weekly buckets SHALL use `week-model` and model-qualified 5-hour buckets SHALL use `session-model` so CLI, Menu-Bar App, Mobile, iPad, Web, and Usage Widgets render distinct model-qualified titles and 5-hour pace spans without colliding across model groups.

#### Scenario: Multiple model-qualified 5-hour windows render across surfaces

- **WHEN** an agent reports multiple `session-model` 5-hour windows (`Gemini` and `Claude & GPT`) alongside `week-model` windows
- **THEN** each 5-hour window keeps its model name in localized titles, uses a 5-hour pace span, and does not displace weekly windows as the primary weekly cap
