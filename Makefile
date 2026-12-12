.PHONY: test build

# Pins spec to its latest main first. A changed go.mod belongs in the commit.
# GOPROXY=direct: the public proxy caches @main and lags behind a fresh push.
test:
	GOPROXY=direct go get github.com/contestdatabase/spec@main
	test -z "$$(gofmt -l .)"
	go vet ./...
	go test ./... -v

build:
	go build -o bin/acd ./cmd/acd
