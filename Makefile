GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
GOVULNCHECK := go run golang.org/x/vuln/cmd/govulncheck@v1.10.0
ACTIONLINT := go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
QUALITY_GATES := go run ./cmd/quality-gates
COVERAGE_MIN := 90
FUZZ_TIME := 10s
PACKAGES := $(shell go list ./... 2>/dev/null)
CHECK_PACKAGES ?= ./...
SUITE_REPORT := .gates/suite.json
SUITE_STATUS := .gates/suite.status
MUTATION_RUNNER := .gates/quality-gates
SLOW_TESTS := ^TestFunctionalSlow

ifdef GATES_RUN_SLOW_TESTS
SKIP_SLOW :=
else
SKIP_SLOW := -skip '$(SLOW_TESTS)'
endif

define run_level
	@go test -list '^Test$(1)' ./... | grep -q '^Test$(1)' || { echo "no $(1) tests found"; exit 1; }
	go test -race -shuffle=on -count=1 $(SKIP_SLOW) -run '^Test$(1)' ./...
endef

.PHONY: hooks config lint test suite static coverage acceptance functional component integration fuzz mutation \
	web-check web-lint web-types web-unit web-e2e web-contract web-audit

hooks:
	git config core.hooksPath .githooks

web-check:
	@$(MAKE) --no-print-directory --jobs=3 --output-sync=target web-lint web-types web-unit

web-lint:
	pnpm --dir web run lint

web-types:
	pnpm --dir web run typecheck

web-unit:
	pnpm --dir web run test

web-e2e:
	pnpm --dir web run e2e

web-contract:
	pnpm --dir web run contract

web-audit:
	pnpm --dir web run audit

config:
	scripts/gates validate
	$(ACTIONLINT)
	$(GOLANGCI_LINT) config verify
	$(QUALITY_GATES) catalog-verify

ifeq ($(strip $(PACKAGES)),)
lint test suite static coverage acceptance functional component integration fuzz mutation:
	@echo "$@: no Go packages to check"
else
lint:
	@test -z "$$(gofmt -l $(subst /...,,$(CHECK_PACKAGES)))" || { gofmt -l $(subst /...,,$(CHECK_PACKAGES)); exit 1; }
	@! grep -rnE --include='*.go' '//[[:space:]]*nolint' .
	$(GOLANGCI_LINT) run $(CHECK_PACKAGES)

test:
	@if [ -n "$(GATES_SUITE_RECORDED)" ]; then \
		test "$$(cat $(SUITE_STATUS))" = 0; \
	else \
		go test -short -race -shuffle=on $(CHECK_PACKAGES); \
	fi

suite:
	@mkdir -p $(dir $(SUITE_REPORT))
	@rm -f $(SUITE_STATUS) coverage.out
	@status=0; go test -json -race -shuffle=on -count=1 -covermode=atomic -coverpkg=./... -coverprofile=coverage.out $(SKIP_SLOW) ./... >$(SUITE_REPORT) || status=$$?; \
		echo $$status >$(SUITE_STATUS); \
		if [ $$status -ne 0 ]; then $(QUALITY_GATES) suite-failures $(SUITE_REPORT); fi

acceptance:
	$(call run_level,Acceptance)

functional:
	$(call run_level,Functional)

component:
	$(call run_level,Component)

integration:
	$(call run_level,Integration)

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
	$(MUTATION_RUNNER) mutate $(if $(MUTATION_BASE),changed $(MUTATION_BASE),full)
endif
