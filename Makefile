# OpenCode Go

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
BUILD_DATE ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")

LDFLAGS := -ldflags "-X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildDate=$(BUILD_DATE)"

.PHONY: all build clean test lint fmt deps dev run

all: build

# Build the binary
build:
	go build $(LDFLAGS) -o bin/opencode ./cmd/opencode

# Build for multiple platforms
build-all:
	GOOS=darwin GOARCH=amd64 go build $(LDFLAGS) -o bin/opencode-darwin-amd64 ./cmd/opencode
	GOOS=darwin GOARCH=arm64 go build $(LDFLAGS) -o bin/opencode-darwin-arm64 ./cmd/opencode
	GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o bin/opencode-linux-amd64 ./cmd/opencode
	GOOS=linux GOARCH=arm64 go build $(LDFLAGS) -o bin/opencode-linux-arm64 ./cmd/opencode
	GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o bin/opencode-windows-amd64.exe ./cmd/opencode

# Install dependencies
deps:
	go mod download
	go mod tidy

# Run tests
test:
	go test -v -race -cover ./...

# Run tests with coverage report
test-coverage:
	go test -v -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

# Run linter
lint:
	golangci-lint run ./...

# Format code
fmt:
	go fmt ./...
	goimports -w .

# Development mode with hot reload
dev:
	go run ./cmd/opencode run

# Run the server
serve:
	go run ./cmd/opencode serve

# Clean build artifacts
clean:
	rm -rf bin/
	rm -f coverage.out coverage.html

# Generate code (if needed)
generate:
	go generate ./...

# Check for vulnerabilities
vuln:
	govulncheck ./...

# Install development tools
tools:
	go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	go install golang.org/x/tools/cmd/goimports@latest
	go install golang.org/x/vuln/cmd/govulncheck@latest
