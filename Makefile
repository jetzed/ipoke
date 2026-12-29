.PHONY: help check policy fmt fmt-check vet lint test test-race build security hooks update-prefixes

help:
	@echo IPoke task entry point:
	@echo "  make check            Run policy, fmt-check, vet, lint, test, and build"
	@echo "  make policy           Validate encoding, pins, version/env sync, catalog, hook modes"
	@echo "  make fmt              Format Go files with gofmt"
	@echo "  make fmt-check        Verify Go formatting without modifying files"
	@echo "  make vet              Run go vet on all packages"
	@echo "  make lint             Run golangci-lint v2"
	@echo "  make test             Run unit tests"
	@echo "  make test-race        Run unit tests with race detector"
	@echo "  make build            Build static IPoke binary (CGO disabled)"
	@echo "  make security         Run gitleaks (git history) and actionlint"
	@echo "  make hooks            Configure git core.hooksPath to .githooks"
	@echo "  make update-prefixes  Check Google catalogs and bump PATCH version if changed"

check: policy fmt-check vet lint test build

policy:
	go run ./scripts/check all

fmt:
	gofmt -w cmd internal scripts

fmt-check:
	go run ./scripts/check fmt

vet:
	go vet ./...

lint:
	golangci-lint run ./...

test:
	go test -count=1 ./...

test-race:
	go test -race -count=1 ./...

build:
	go run ./scripts/check build

security:
	gitleaks git --redact --no-banner
	actionlint

hooks:
	git config core.hooksPath .githooks

update-prefixes:
	go run ./scripts/update-prefixes
