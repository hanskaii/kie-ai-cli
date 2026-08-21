VERSION ?= dev
LDFLAGS := -s -w -X github.com/hanskaii/kie-ai-cli/internal/cli.Version=$(VERSION)

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o kie ./cmd/kie

check:
	test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	go vet ./...
	go test ./...
	sh -n install.sh

# Regenerate the embedded model catalog from the kie.ai docs.
catalog:
	uv run --with pyyaml tools/gen_catalog.py \
		--out internal/catalog/catalog.json --markdown MODELS.md

install: build
	install -m 0755 kie $(or $(PREFIX),/usr/local)/bin/kie

clean:
	rm -rf kie dist

.PHONY: build check catalog install clean
