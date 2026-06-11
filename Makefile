BINARY ?= rancher-patcher
PKG := github.com/cwayne18/rancher-patcher

.PHONY: build test vet fmt clean tidy

build:
	CGO_ENABLED=0 go build -o $(BINARY) .

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

tidy:
	go mod tidy

clean:
	rm -f $(BINARY)
