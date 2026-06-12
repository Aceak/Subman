.PHONY: build install clean test vet

VERSION ?= 0.2.1
BINARY := subman
BUILD_DIR := build
LDFLAGS := -s -w -X github.com/neo/subman/internal/cli.version=$(VERSION)

build:
	go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY) ./cmd/subman/

install: build
	install -m 755 $(BUILD_DIR)/$(BINARY) /usr/local/bin/$(BINARY)

clean:
	rm -rf $(BUILD_DIR)

test:
	go test ./...

vet:
	go vet ./...

fmt:
	go fmt ./...
