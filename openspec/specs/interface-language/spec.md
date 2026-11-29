# interface-language Specification

## Purpose
Keep built-in settings, management actions and status messages concise, consistent across surfaces, and limited to what the application can verify.

## Requirements

### Requirement: Conventional interface terminology

Built-in Mac, phone, iPad and web interfaces SHALL use concise setting names, explicit action labels and factual status descriptions. Explanations SHALL describe the control's effect without personification or rhetorical questions. Equivalent controls SHALL use consistent English and Chinese terminology. Copy changes SHALL preserve user content, protocol fields, compatibility keys and historical release notes.

#### Scenario: Creating a share link

- **WHEN** a user names a share link and selects its permissions
- **THEN** the field identifies the link name and the explanation identifies selected panes and view/input permissions, without implying verified recipient identity

#### Scenario: No diagnostic problems are recorded

- **WHEN** the diagnostic view has no warning or error records
- **THEN** it reports the absence of records rather than claiming that the system has never had a problem

### Requirement: Consistent bilingual terminology, localized error recovery, and CLI help exit codes

User-facing CLI, Web, macOS, and mobile surfaces SHALL render localized English or Chinese copy without `"EN / ZH"` concatenations, raw English backend errors where structured codes exist, or mechanical spacing artifacts, naming HQ `HQ` across Go, Swift, TypeScript, and Web JS literals. CLI subcommands SHALL exit `0` on `-h`/`--help` and `2` on invalid flags, missing values, or `reap --for` without `--snooze`.

#### Scenario: Asking a CLI subcommand for help or passing an invalid option

- **WHEN** a user runs `gtmux <subcommand> --help` or passes an unknown option to a CLI subcommand
- **THEN** `--help` prints localized usage to standard output and exits `0`, whereas an unknown or incomplete option writes a localized error to standard error and exits `2` without executing the default command action

#### Scenario: Web or mobile send refusal with a structured failure code

- **WHEN** `/api/send` or `/api/keyinput` refuses input with a structured `SendFailureCode` or HTTP 4xx status
- **THEN** the client renders localized recovery guidance in the active interface language rather than raw English server error text
