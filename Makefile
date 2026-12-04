STATE_DIR ?= $(HOME)/.local/state/ssh-portfolio
GO_FILES := $(shell find . -name '*.go' -not -path './web/node_modules/*' -not -path './.git/*')

.PHONY: build test fmt check

build:
	npm --prefix web ci
	npm --prefix web run build
	mkdir -p "$(STATE_DIR)/bin"
	go build -o "$(STATE_DIR)/bin/portfolio-worker" ./cmd/worker
	go build -o "$(STATE_DIR)/bin/portfolio-gateway" ./cmd/gateway
	go build -o "$(STATE_DIR)/bin/portfolio-web" ./cmd/web
	docker build -f guest/Dockerfile -t ssh-portfolio-guest:local .

test:
	go test -race ./...

fmt:
	gofmt -w $(GO_FILES)

check:
	@test -z "$$(gofmt -l $(GO_FILES))" || { echo 'gofmt required; run make fmt' >&2; exit 1; }
	go mod tidy -diff
	go vet ./...
	go test -race ./...
