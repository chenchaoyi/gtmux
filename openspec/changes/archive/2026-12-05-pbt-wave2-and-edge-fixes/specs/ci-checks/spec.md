# Delta Specification: ci-checks

## MODIFIED Requirements

### Requirement: Property-based tests run within existing Go and Mobile CI gates

Property-based test suites (`PBT-*`) in Go (`pgregory.net/rapid`, `testing.F`) and `mobileapp` (`fast-check`) SHALL run inside standard `go test -race ./...` and `cd mobileapp && npm run check` CI gates with bounded default budgets, keeping `CGO_ENABLED=0` builds and sealed test-design traceability intact. Deep budgets SHALL be exposed via `make test-pbt` and `make test-pbt-deep`.

#### Scenario: Default PR CI executes Wave 1 Go and Mobile PBT suites

- **WHEN** `go test -race ./...` and `cd mobileapp && npm run check` run on a PR
- **THEN** all `PBT-001` through `PBT-010` property tests and fuzz seed corpora execute deterministically within bounded budgets
- **AND** `CGO_ENABLED=0 go build ./cmd/gtmux` remains unaffected because PBT helpers are confined to `_test.go` and `devDependencies`

#### Scenario: Wave 2 state-machine and conservation suites run in PR CI

- **WHEN** `go test -race ./...` or `make test-pbt` runs on a PR
- **THEN** `PBT-011` through `PBT-014` (`hqnudge`, `hqwake`, `server` share lattice, `usage` incremental conservation) execute deterministically within bounded budgets

#### Scenario: Shrunk counterexample is reproducible

- **WHEN** a `rapid` or `fast-check` property fails on a generated input or state-machine sequence
- **THEN** the runner prints the shrunk minimal counterexample and replay seed so the failure can be reproduced locally and pinned into the regression corpus
