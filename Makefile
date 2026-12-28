# Developer shortcuts. `make check` runs the core gate; CI adds scoped platform gates.
.PHONY: build app app-release install test test-pbt test-pbt-deep cover fmt vet lint check clean docs-fix publisher-test ci-test test-design design-check

# Tests redirect HOME. Inherited agent overrides would still reach real profiles.
GO_TEST_ENV := env -u CODEX_HOME -u KIMI_CODE_HOME -u DSH_HOME -u AGY_CONFIG_DIR

BIN      ?= gtmux
PKG       = ./cmd/gtmux
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
# GTMUX_TUNNEL_REG bakes the hosted-tunnel registration gate into the binary
# (empty by default → hosted `gtmux tunnel` cleanly tells you to use --quick).
LDFLAGS   = -s -w -X github.com/chenchaoyi/gtmux/internal/app.Version=$(VERSION) -X github.com/chenchaoyi/gtmux/internal/app.TunnelRegSecret=$(GTMUX_TUNNEL_REG) -X github.com/chenchaoyi/gtmux/internal/app.RelayToken=$(GTMUX_RELAY_TOKEN)

build: ## Build the gtmux CLI (cgo-free) into ./$(BIN)
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(BIN) $(PKG)

app: ## Build the native menu-bar app (Gtmux.app) — Swift + the bundled CLI
	cd macapp && GTMUX_VERSION=$(VERSION) ./build.sh

.PHONY: release-push release-watch release-check
release-push release-watch release-check: ## Publish or watch a reviewed tag with local capacity recovery, or probe this host
	@set -e; if test -f macapp/.release.env; then set -a; . ./macapp/.release.env; set +a; fi; \
	python3 scripts/mac_fallback.py $(patsubst release-%,%,$@) "$$TAG"

app-release: ## Build a signed+notarized Gtmux.app and publish it to the release + cask (local path; see docs/release-signing.md)
	macapp/release.sh

install: ## Install gtmux into $GOBIN / $GOPATH/bin
	go install -ldflags "$(LDFLAGS)" $(PKG)

test: ## Run tests with the race detector
	$(GO_TEST_ENV) go test -race ./...

test-pbt: ## Run Go, Mobile, and Worker Property-Based Testing suites (standard PR budget)
	$(GO_TEST_ENV) go test -race ./internal/advice ./internal/ansi ./internal/app ./internal/codexrpc ./internal/connect ./internal/diag ./internal/dispatch ./internal/events ./internal/hq ./internal/hqnudge ./internal/hqsurface ./internal/hqwake ./internal/hqworkspace ./internal/insights ./internal/knowledge ./internal/mine ./internal/prompt ./internal/resource ./internal/routing ./internal/server ./internal/state ./internal/transcript ./internal/usage -run 'TestPBT|Fuzz'
	cd mobileapp && npx jest --ci src/diag/pbt.test.ts src/screens/pendingChatEcho.pbt.test.ts src/ui/ansi.pbt.test.ts src/ui/markdown_security.pbt.test.ts src/ui/term.pbt.test.ts src/trace/mergeHistory.pbt.test.ts
	cd relay-worker && node --experimental-strip-types --test test/pbt.spec.ts
	cd tunnel-worker && npm run test:runtime -- test/pbt.spec.ts
	cd download-worker && npm test

test-pbt-deep: ## Run PBT suites with extended check and fuzz budgets
	$(GO_TEST_ENV) go test -race ./internal/advice ./internal/ansi ./internal/app ./internal/codexrpc ./internal/connect ./internal/diag ./internal/dispatch ./internal/events ./internal/hq ./internal/hqnudge ./internal/hqsurface ./internal/hqwake ./internal/hqworkspace ./internal/insights ./internal/knowledge ./internal/mine ./internal/prompt ./internal/resource ./internal/routing ./internal/server ./internal/state ./internal/transcript ./internal/usage -run 'TestPBT' -rapid.checks=2000
	$(GO_TEST_ENV) go test ./internal/prompt -run '^$$' -fuzz=FuzzParseOptions -fuzztime=15s
	$(GO_TEST_ENV) go test ./internal/prompt -run '^$$' -fuzz=FuzzIsStartupGate -fuzztime=15s
	$(GO_TEST_ENV) go test ./internal/ansi -run '^$$' -fuzz=FuzzStripDroppingFaint -fuzztime=15s
	cd mobileapp && FAST_CHECK_NUM_RUNS=500 npx jest --ci src/diag/pbt.test.ts src/screens/pendingChatEcho.pbt.test.ts src/ui/ansi.pbt.test.ts src/ui/markdown_security.pbt.test.ts src/ui/term.pbt.test.ts src/trace/mergeHistory.pbt.test.ts
	cd relay-worker && node --experimental-strip-types --test test/pbt.spec.ts
	cd tunnel-worker && npm run test:runtime -- test/pbt.spec.ts
	cd download-worker && npm test

cover: ## Run tests and print a coverage summary
	$(GO_TEST_ENV) go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

fmt: ## Check formatting (fails if anything needs gofmt)
	@unformatted="$$(git ls-files -z --cached --others --exclude-standard -- '*.go' | xargs -0 gofmt -l)"; \
	if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi

vet: ## go vet
	go vet ./...

lint: ## staticcheck (pinned via go run)
	# PINNED, not @latest: staticcheck v0.8.0 raised its floor to Go 1.26 while this
	# repo still built on 1.25, so `@latest` broke every build the day it shipped — a
	# green gate that turns red on someone else's release schedule is not a gate. The
	# repo moved to 1.26 when 1.25 left support (2026-09-22) and to 1.27 on 2026-09-24;
	# v0.8.1 cannot decode Go 1.27.2 export data (version 5); keep its
	# analysis toolchain at the verified 1.27.1 until upstream supports that format.
	# Builds, race tests and vulncheck still run on the caller/CI current Go.
	GOTOOLCHAIN=go1.27.1 go run honnef.co/go/tools/cmd/staticcheck@v0.8.1 ./...

vulncheck: ## Reachable known vulnerabilities with a fix available (needs network; CI runs it)
	./scripts/vulncheck.sh

docs-fix: ## Rewrite the docs' rendered examples from the code (CI only reports)
	$(GO_TEST_ENV) go test ./internal/docs -run TestDocExamples -update

publisher-test: ## Test the maintainer publisher adapter with synthetic credentials
	python3 -m unittest discover -s mobileapp/scripts -p '*_test.py'

ci-test: ## Test change selection, result aggregation and scanner failure handling
	python3 -m unittest discover -s scripts -p '*_test.py'

test-design: ## Check reviewed designs, test sources and the case index
	python3 scripts/test_design.py

design-check: ## Check source design, bilingual docs, OpenSpec specs and boundaries
	./scripts/check-design.sh --source-only

.PHONY: probe-check
probe-check: ## Reject unbounded synchronous probes in background polling
	go run ./scripts/probeguard internal/resource internal/radar internal/hq internal/hqnudge internal/limits internal/usage

check: fmt test-design design-check vet lint publisher-test ci-test probe-check test ## Run the core gate locally; platform gates run separately

clean: ## Remove build artifacts
	rm -f $(BIN) coverage.out
	rm -rf dist/ macapp/.build macapp/build
