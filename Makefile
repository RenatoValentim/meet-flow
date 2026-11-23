GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
GOVULNCHECK := go run golang.org/x/vuln/cmd/govulncheck@v1.10.0
ACTIONLINT := go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
COVERAGE_MIN := 90
FUZZ_TIME := 10s
PACKAGES := $(shell go list ./... 2>/dev/null)

define run_level
	@go test -list '^Test$(1)' ./... | grep -q '^Test$(1)' || { echo "no $(1) tests found"; exit 1; }
	go test -race -shuffle=on -count=1 -run '^Test$(1)' ./...
endef

.PHONY: hooks config threat-model lint test regression static coverage acceptance functional component integration fuzz

hooks:
	git config core.hooksPath .githooks

config:
	scripts/gates validate
	$(ACTIONLINT)
	$(GOLANGCI_LINT) config verify

threat-model:
	@grep -q '^- \*\*Status:\*\* Approved' docs/security/threat-model-increment-1.md

ifeq ($(strip $(PACKAGES)),)
lint test regression static coverage acceptance functional component integration fuzz:
	@echo "$@: no Go packages to check"
else
lint:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	@! grep -rnE --include='*.go' '//[[:space:]]*nolint' .
	$(GOLANGCI_LINT) run

test:
	go test -short -race -shuffle=on ./...

regression:
	go test -race -shuffle=on -count=1 ./...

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
	go test -race -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...
	@go tool cover -func=coverage.out | LC_ALL=C awk -v min=$(COVERAGE_MIN) '/^total:/ { value = $$NF + 0; printf "coverage: %.1f%% (minimum %s%%)\n", value, min; exit (value < min) }'
endif
