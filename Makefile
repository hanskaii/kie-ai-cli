VERSION ?= dev

build:
	go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o kie .

check:
	test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	go vet ./...

install: build
	install -m 0755 kie $(or $(PREFIX),/usr/local)/bin/kie

clean:
	rm -rf kie dist

.PHONY: build check install clean
