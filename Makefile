.PHONY: build test lint clean

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")

build:
	go build -ldflags "-X main.version=$(VERSION)" -o ops-bot ./cmd/ops-bot

test:
	go test ./...

lint:
	go vet ./...

clean:
	rm -f ops-bot

# Cross-compile for Linux (common deploy target)
build-linux:
	GOOS=linux GOARCH=amd64 go build -ldflags "-X main.version=$(VERSION)" -o ops-bot-linux-amd64 ./cmd/ops-bot
	GOOS=linux GOARCH=arm64 go build -ldflags "-X main.version=$(VERSION)" -o ops-bot-linux-arm64 ./cmd/ops-bot
