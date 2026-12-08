BINARY_NAME := server
MAIN_PACKAGE := ./cmd/server
BUILD_DIR := ./bin

# Environment file used for local runs and `make secrets`.
ENV_FILE ?= .env

# sqlc from PATH, or the copy `go install` drops in GOPATH/bin.
SQLC ?= $(shell command -v sqlc 2>/dev/null || printf '%s' "$$(go env GOPATH)/bin/sqlc")

# Build metadata
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS := -s -w -X main.version=$(VERSION)

# Default target
DEFAULT_GOAL := help

.PHONY: help build run test lint lint-sql vulncheck generate secrets secrets-plan secrets-list clean deploy

## help: Show available Makefile targets
help:
	@echo "Usage: make [target]"
	@echo ""
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/## /  /'

## build: Compile the binary for current architecture
build:
	@mkdir -p $(BUILD_DIR)
	go build -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY_NAME) $(MAIN_PACKAGE)

## run: Build and execute the application
run: build
	$(BUILD_DIR)/$(BINARY_NAME)

## test: Run all unit tests with race detection
test:
	go test -v -race ./...

## test-cover: Run tests and generate an HTML coverage report
test-cover:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

## lint: Format code, run go vet, ownership lint, and golangci-lint
lint: lint-sql
	go fmt ./...
	go vet ./...
	golangci-lint run

## lint-sql: Fail if a user-owned query is not scoped by user_id
lint-sql:
	go test ./internal/db/ -run 'TestQueriesAreOwnerScoped|TestEveryTableIsClassified' -count=1

## vulncheck: Scan the module for known vulnerabilities
vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

## generate: Regenerate sqlc queries, then run go:generate directives
generate:
	@test -x "$(SQLC)" || { \
		echo "sqlc not found; install it with:"; \
		echo "  go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest"; \
		exit 1; \
	}
	"$(SQLC)" generate
	go generate ./...

## secrets: Sync .env to Fly secrets (everything except HOST/PORT), staged
secrets:
	@test -f $(ENV_FILE) || { echo "missing $(ENV_FILE); copy .env.example first"; exit 1; }
	@lines=$$(sed -e 's/\r$$//' -e 's/^export //' $(ENV_FILE) \
		| grep -E '^[A-Za-z_][A-Za-z0-9_]*=.+' \
		| grep -vE '^(HOST|PORT)='); \
	if [ -z "$$lines" ]; then \
		echo "no secrets to import; fill in $(ENV_FILE) (excluding HOST/PORT)"; \
		exit 1; \
	fi; \
	printf '%s\n' "$$lines" | fly secrets import --stage
	@echo "staged; run 'fly secrets deploy' (or 'fly deploy') to apply"

## secrets-plan: Show which keys 'make secrets' would send (values hidden)
secrets-plan:
	@test -f $(ENV_FILE) || { echo "missing $(ENV_FILE); copy .env.example first"; exit 1; }
	@sed -e 's/\r$$//' -e 's/^export //' $(ENV_FILE) \
		| grep -E '^[A-Za-z_][A-Za-z0-9_]*=.+' \
		| grep -vE '^(HOST|PORT)=' \
		| cut -d= -f1

## secrets-list: List secret names currently set on Fly (values hidden)
secrets-list:
	@fly secrets list

## clean: Remove build artifacts and coverage reports
clean:
	rm -rf $(BUILD_DIR) coverage.out coverage.html

## deploy: Build and deploy the app to Fly
deploy:
	fly deploy