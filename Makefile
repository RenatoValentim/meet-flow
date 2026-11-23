GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
GOVULNCHECK := go run golang.org/x/vuln/cmd/govulncheck@v1.10.0
ACTIONLINT := go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
QUALITY_GATES := go run ./cmd/quality-gates
COVERAGE_MIN := 90
FUZZ_TIME := 10s
PACKAGES := $(shell go list ./... 2>/dev/null)
CHECK_PACKAGES ?= ./...
SUITE_REPORT := .gates/suite.json
MUTATION_RUNNER := .gates/quality-gates
SLOW_TESTS := ^TestFunctionalSlow

ifdef GATES_RUN_SLOW_TESTS
SKIP_SLOW :=
else
SKIP_SLOW := -skip '$(SLOW_TESTS)'
endif

define run_level
	@if [ -n "$(GATES_SUITE_RECORDED)" ]; then \
		$(QUALITY_GATES) suite-level $(2) $(SUITE_REPORT); \
	else \
		go test -list '^Test$(1)' ./... | grep -q '^Test$(1)' || { echo "no $(1) tests found"; exit 1; }; \
		go test -race -shuffle=on -count=1 $(SKIP_SLOW) -run '^Test$(1)' ./...; \
	fi
endef

.PHONY: hooks config threat-model lint test suite regression static coverage acceptance functional component integration fuzz mutation mutation-full

hooks:
	git config core.hooksPath .githooks

config:
	scripts/gates validate
	$(ACTIONLINT)
	$(GOLANGCI_LINT) config verify
	$(QUALITY_GATES) catalog-verify

threat-model:
	@grep -q '^- \*\*Status:\*\* Approved' docs/security/threat-model-increment-1.md

ifeq ($(strip $(PACKAGES)),)
lint test suite regression static coverage acceptance functional component integration fuzz mutation mutation-full:
	@echo "$@: no Go packages to check"
else
lint:
	@test -z "$$(gofmt -l $(subst /...,,$(CHECK_PACKAGES)))" || { gofmt -l $(subst /...,,$(CHECK_PACKAGES)); exit 1; }
	@! grep -rnE --include='*.go' '//[[:space:]]*nolint' .
	$(GOLANGCI_LINT) run $(CHECK_PACKAGES)

test:
	@if [ -n "$(GATES_SUITE_RECORDED)" ]; then \
		$(QUALITY_GATES) suite-level unit $(SUITE_REPORT); \
	else \
		go test -short -race -shuffle=on $(CHECK_PACKAGES); \
	fi

suite:
	@mkdir -p $(dir $(SUITE_REPORT))
	@status=0; go test -json -race -shuffle=on -count=1 -covermode=atomic -coverpkg=./... -coverprofile=coverage.out $(SKIP_SLOW) ./... >$(SUITE_REPORT) || status=$$?; \
		if [ $$status -ne 0 ]; then $(QUALITY_GATES) suite-failures $(SUITE_REPORT); fi

regression:
	@if [ -n "$(GATES_SUITE_RECORDED)" ]; then \
		$(QUALITY_GATES) suite-level regression $(SUITE_REPORT); \
	else \
		go test -race -shuffle=on -count=1 $(SKIP_SLOW) ./...; \
	fi

acceptance:
	$(call run_level,Acceptance,acceptance)

functional:
	$(call run_level,Functional,functional)

component:
	$(call run_level,Component,component)

integration:
	$(call run_level,Integration,integration)

fuzz:
	@found=0; for package in $(PACKAGES); do \
		for target in $$(go test -list '^Fuzz' $$package | grep '^Fuzz'); do \
			found=1; \
			echo "fuzz $$package $$target"; \
			go test -run '^$$' -fuzz "^$$target$$" -fuzztime $(FUZZ_TIME) $$package || exit 1; \
		done; \
	done; \
	test $$found -eq 1 || { echo "no fuzz targets found"; exit 1; }

static:
	go vet ./...
	$(GOVULNCHECK) ./...

coverage:
	@if [ -z "$(GATES_SUITE_RECORDED)" ]; then \
		go test -race -covermode=atomic -coverpkg=./... -coverprofile=coverage.out $(SKIP_SLOW) ./...; \
	fi
	@go tool cover -func=coverage.out | LC_ALL=C awk -v min=$(COVERAGE_MIN) '/^total:/ { value = $$NF + 0; printf "coverage: %.1f%% (minimum %s%%)\n", value, min; exit (value < min) }'

mutation:
	@mkdir -p $(dir $(MUTATION_RUNNER))
	go build -o $(MUTATION_RUNNER) ./cmd/quality-gates
	$(MUTATION_RUNNER) mutate routine "$$MUTATION_BASE"

mutation-full:
	@mkdir -p $(dir $(MUTATION_RUNNER))
	go build -o $(MUTATION_RUNNER) ./cmd/quality-gates
	$(MUTATION_RUNNER) mutate full
endif
