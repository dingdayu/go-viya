.PHONY: fmt vet test test-cli race tidy tidy-cli check release-check

fmt:
	gofmt -w .

vet:
	go vet ./...

test:
	go test -race -cover ./...

test-cli:
	cd examples/viya-cli && go test -race ./...

cli-dist:
	cd examples/viya-cli && VERSION="$${VERSION:-$$(git describe --tags --always --dirty)}" ./scripts/package-cli.sh

race:
	go test -race ./...

tidy:
	go mod tidy

tidy-cli:
	cd examples/viya-cli && go mod tidy

check: fmt tidy tidy-cli vet test test-cli

release-check:
	go run golang.org/x/exp/cmd/gorelease@latest -base=latest
