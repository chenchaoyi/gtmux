## ADDED Requirements

### Requirement: Unified Decisions ordering places Blocking items strictly above HQ Suggestions across all surfaces
Across Web, macOS, iPhone, and iPad, workspace overview and HQ hub views SHALL present decision-requiring items under a unified two-tier priority hierarchy: Blocking items (`human_input` / `needs-input`) SHALL render above non-blocking HQ Suggestions (`proposals`). `Overview` payloads SHALL include a `decisions` summary (`blocking_count`, `suggestions_count`, `total_count`).

#### Scenario: Overview payload summarizes Blocking and Suggestions counts
- **WHEN** `GET /api/hq/workspace` or `gtmux hq workspace list --overview --json` builds the workspace overview with open human-input matters and active proposals
- **THEN** `overview.decisions.blocking_count` equals the number of blocking human-input matters, `overview.decisions.suggestions_count` equals the number of active proposals, and `overview.decisions.total_count` equals their sum

#### Scenario: Web, macOS, and Mobile render Blocking above HQ Suggestions
- **WHEN** a workspace snapshot contains both blocking `needs-input` matters and active `proposals`
- **THEN** Web (`app.js` / `hq-matter.js`), macOS (`HQWorkspaceOverview`), and Mobile/iPad (`HQOverview`) render the Blocking section before the HQ Suggestions section in visual and DOM/accessibility order

### Requirement: Owner HQ Calibration API exposes scorecard, user overrides, and omission reporting
The owner-authenticated server SHALL expose `GET /api/hq/calibration`, `POST /api/hq/calibration/override`, and `POST /api/hq/calibration/omission`, paired with `gtmux hq calibration [status|override|omission]` in CLI, allowing users across Web, macOS, and Mobile/iPad to inspect per-category judgment metrics, override category proactivity (`auto` | `normal` | `quiet`), report missed alerts (`omission`), and promote feedback items into Knowledge Base preferences.

#### Scenario: User overrides a category to quiet or force-active and sees immediate effect
- **WHEN** the owner sends `POST /api/hq/calibration/override` with `{ "about": "hygiene", "mode": "quiet", "reason": "No weekend reminders" }`
- **THEN** the override persists in `<HQHome>/calibration-overrides.json`, subsequent `GET /api/hq/calibration` returns `userOverride: "quiet"`, `effectiveMode: "quiet"`, and `shouldThrottle: true` for `hygiene`, and resetting `mode` to `"auto"` restores automatic SilentEvo evaluation

#### Scenario: User reports an HQ omission from UI or CLI
- **WHEN** the owner sends `POST /api/hq/calibration/omission` with `{ "what": "Missed disk >95% alert", "about": "hygiene", "harm": "high" }`
- **THEN** the server records an atomic `omission` entry in `advice.jsonl` with harm tier `high` and returns the updated calibration snapshot reflecting the incremented omission count and high-harm recovery state
