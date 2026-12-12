.PHONY: test

test:
	test -z "$$(gofmt -l .)"
	go vet ./...
	go test ./... -v
