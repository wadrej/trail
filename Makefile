
default: help

.PHONY: tidy
tidy: ## Tidy dependencies and verify
	go mod tidy
	go mod verify

.PHONY: test
test: vulncheck lint test-cover ## Run tests

.PHONY: test-cover
test-cover: ## Run tests with coverage
	go test -v -race -coverprofile=coverage.out ./...
    go tool cover -func=coverage.out

.PHONY: lint
lint: ## Run linter
	golangci-lint run ./...

.PHONY: vulncheck
vulncheck: ## Check for vulnerabilities via go tool
	go tool govulncheck ./...
