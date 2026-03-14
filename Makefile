APP_NAME := mks
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT   := $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
DATE     := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS  := -s -w \
	-X github.com/sirawong/mks/internal/vcs.Version=$(VERSION) \
	-X github.com/sirawong/mks/internal/vcs.Commit=$(COMMIT) \
	-X github.com/sirawong/mks/internal/vcs.Date=$(DATE)

.PHONY: build test lint format run clean install help

## build: Build the binary
build:
	go build -ldflags="$(LDFLAGS)" -o $(APP_NAME) .

## test: Run all tests with race detection and coverage
test:
	go test -v -race -coverprofile=coverage.out ./...

## lint: Run golangci-lint
lint:
	golangci-lint run ./...

## format: Format source code
format:
	gofmt -w .
	goimports -w .

## run: Build and run the CLI
run: build
	./$(APP_NAME)

## run-dry: Build and run with --dry-run
run-dry: build
	./$(APP_NAME) --dry-run

## run-verbose: Build and run with verbose output
run-verbose: build
	./$(APP_NAME) -v

## clean: Remove build artifacts
clean:
	rm -f $(APP_NAME) coverage.out

## install: Install to GOPATH/bin
install:
	go install -ldflags="$(LDFLAGS)" .

## tidy: Tidy go modules
tidy:
	go mod tidy

## coverage: Run tests and open coverage report
coverage: test
	go tool cover -html=coverage.out

## help: Show this help
help:
	@echo "Usage: make [target]"
	@echo ""
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/## //' | column -t -s ':'
