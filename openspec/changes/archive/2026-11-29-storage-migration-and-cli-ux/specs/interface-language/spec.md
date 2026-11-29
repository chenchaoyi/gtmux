## MODIFIED Requirements

### Requirement: Consistent bilingual terminology, localized error recovery, and CLI help exit codes

CLI, Web, macOS, and mobile surfaces SHALL render localized EN/ZH copy without `"EN / ZH"` concatenations or raw English errors where structured codes exist, naming HQ `HQ` everywhere. Global `--lang` SHALL accept `=` and space syntax while preserving subcommand `--lang` for `hq`/`knowledge` and child `doctor` runs; subcommands SHALL exit `0` on `-h`/`--help` and `2` on invalid flags without side effects; `[y/N]` SHALL default to No.

#### Scenario: Asking a CLI subcommand for help or passing an invalid option

- **WHEN** a user runs `gtmux <subcommand> --help` (including sub-verbs or wrapper commands without an installed agent binary) or passes an unknown/incomplete option to a CLI subcommand
- **THEN** `--help` prints localized usage to standard output and exits `0`, whereas an unknown or incomplete option writes a localized error to standard error and exits `2` without mutating state or starting `tmux`

#### Scenario: Web or mobile send refusal with a structured failure code

- **WHEN** `/api/send` or `/api/keyinput` refuses input with a structured `SendFailureCode` or HTTP 4xx status
- **THEN** the client renders localized recovery guidance in the active interface language rather than raw English server error text
