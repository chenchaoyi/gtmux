## ADDED Requirements

### Requirement: Structured human-friendly knowledge reading preserves exact source slices

Across macOS, Web, and Mobile/iPad, reading a knowledge entry SHALL surface explicit takeaway paragraphs in a top Takeaways card when surrounded by longer prose, and fold trailing evidence or history sections into a collapsed disclosure with a count hint. Splitting SHALL use exact source substrings with zero character loss and SHALL leave bodies intact when reference links or HTML comments are present.

#### Scenario: Buried rule and trailing provenance fold cleanly without losing text

- **WHEN** an entry contains incident prose, an explicit `通用判据：` or `Rule:` paragraph, and trailing `2026-10-10 新增…` / `出处：…` lines
- **THEN** the explicit rule appears in the top Takeaways card, the trailing dated/provenance lines fold into the collapsed Evidence & history disclosure, and no characters are dropped or rewritten

#### Scenario: Code fences, reference links, and HTML comments stay safe

- **WHEN** a history-like heading sits inside a fenced code block, or the body contains `[ref]:` definitions or `<!--` comments
- **THEN** fenced headings do not trigger folding, and reference-link or comment-bearing bodies remain unsplit in a single Markdown scope

### Requirement: Standing-rule promotion uses three scope cards, optional notes, and separate product feedback

Across macOS, Web, and Mobile/iPad, standing-rule promotion SHALL show three scope cards (`hq`, `machine`, `repo`, or `hq` only for sensitive entries), apply non-sensitive rules in one step, and place product feedback (`everyone`) in secondary actions. Notes on promote, feedback, retire, withdraw, and dismiss SHALL be optional in the UI while sending a non-empty default audit reason to the CLI/API when blank.

#### Scenario: Applying a standing rule requires no forced typing

- **WHEN** a user opens Promote to rule on a non-sensitive entry and leaves the optional note empty
- **THEN** the three scope cards (`hq`, `machine`, `repo`) exclude product feedback, the primary Apply rule button is immediately enabled, and submitting sends a non-empty default audit reason with immediate rule write

#### Scenario: Product feedback stays separate and optional

- **WHEN** a user invokes Send feedback to gtmux from an entry's secondary actions on a non-sensitive entry
- **THEN** it prepares a product feedback (`everyone`) promotion without auto-carrying into local rule files, using an optional note with a default audit reason

### Requirement: macOS surfaces governance actions and readable list previews alongside playbook authoring rules

On macOS, entry toolbars SHALL expose Retire, Ask HQ to refine, and Send feedback to gtmux outside the collapsed Info inspector, and list rows SHALL show a single-line preview while masking sensitive entries. The shipped HQ playbook (`en` and `zh`) SHALL instruct HQ to author entries as top concise rule bullets plus `## Evidence & history` / `## 证据与历史` and flag obsolete pitfalls for retirement.

#### Scenario: macOS list rows mask sensitive previews and expose governance actions

- **WHEN** the macOS knowledge view renders ordinary and sensitive entries
- **THEN** ordinary rows show a single-line takeaway/prose snippet, sensitive rows show only an encrypted placeholder without body text, and the detail toolbar exposes Retire and Ask HQ to refine directly
