## ADDED Requirements

### Requirement: Transcript mining captures standing positive preferences and per-project human focus
The transcript miner SHALL emit `approval` candidates for explicit standing preference statements following an assistant reply, and SHALL track per-project human activity counts in its incremental ledger while remaining a leaf package with no dependency on `internal/knowledge`.

#### Scenario: Standing positive preference is mined while generic praise is ignored
- **WHEN** a human replies after an assistant turn with an explicit standing preference such as `"以后都按这个风格写"` or `"I prefer concise bullet summaries from now on"`
- **THEN** `mine.Run` emits a `Candidate` with `Kind == "approval"` and `spoolFromMined` maps it to topic `"best-practices"` with key `"best-practices/pref-mined-<id>"`
- **AND** generic acknowledgments such as `"ok"`, `"好的"`, `"thanks"`, or `"可以"` emit no `approval` candidate

#### Scenario: Mixed correction and preference lines keep correction precedence
- **WHEN** a human reply matches both correction cues and approval cues (for example `"不对，以后都先跑测试"`)
- **THEN** `mine.Run` classifies the candidate as `Kind == "correction"` rather than `Kind == "approval"`

#### Scenario: Per-project focus is tallied and pruned by TTL
- **WHEN** human turns are processed across multiple projects and `mine.ReadStatus` is queried
- **THEN** `Status.TopProjects` reports each project's human line count, distinct session count, and latest activity timestamp sorted by activity descending, and projects inactive beyond the 90-day signature TTL are pruned on save

### Requirement: Dream planning detects overlapping and stale preference drift
`knowledge.PlanDream` SHALL flag live non-sensitive `preference` entries that overlap within the same repository scope or remain stale and unreinforced beyond 90 days for temporal-supersession review.

#### Scenario: Overlapping preferences in the same scope are flagged for temporal reconciliation
- **WHEN** two live non-sensitive `preference` entries share the same `AudienceRepo` scope and share a normalized tag or overlapping significant title tokens
- **THEN** `dreamPlan` includes preference-drift review reasons on the overlapping entries, prioritizes reconciling them, and appends a temporal-supersession instruction to the packet

#### Scenario: Stale unreinforced preference is flagged without flagging recently used preferences
- **WHEN** a live non-sensitive `preference` entry has `Hits == 0` and has been inactive for more than 90 days
- **THEN** `dreamPlan` flags it as a stale unreinforced preference for review
- **AND** a `preference` entry with recent activity or non-zero hits is not flagged as stale
