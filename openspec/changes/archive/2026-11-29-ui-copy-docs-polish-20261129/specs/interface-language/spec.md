## ADDED Requirements

### Requirement: Consistent bilingual terminology, localized error recovery, and CLI help exit codes

User-facing CLI, Web, macOS, and mobile surfaces SHALL render localized English or Chinese copy without `"EN / ZH"` concatenations, raw English backend errors where structured codes exist, or mechanical spacing artifacts, naming HQ `HQ` across Go, Swift, TypeScript, and Web JS literals. CLI subcommands SHALL exit `0` on `-h`/`--help` and `2` on invalid flags, missing values, or `reap --for` without `--snooze`.

#### Scenario: Asking a CLI subcommand for help or passing an invalid option

- **WHEN** a user runs `gtmux <subcommand> --help` or passes an unknown option to a CLI subcommand
- **THEN** `--help` prints localized usage to standard output and exits `0`, whereas an unknown or incomplete option writes a localized error to standard error and exits `2` without executing the default command action

#### Scenario: Web or mobile send refusal with a structured failure code

- **WHEN** `/api/send` or `/api/keyinput` refuses input with a structured `SendFailureCode` or HTTP 4xx status
- **THEN** the client renders localized recovery guidance in the active interface language rather than raw English server error text
