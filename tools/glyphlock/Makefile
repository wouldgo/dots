# glyphlock: build, check, try and release. `make` lists the targets.

GO      ?= go
PREFIX  ?= $(HOME)/.local
BIN     := bin/glyphlock
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
GOFLAGS := -trimpath -ldflags '$(LDFLAGS)'
# Arguments for `make try` and `make preview`
ARGS    ?=

.DEFAULT_GOAL := help
.PHONY: help build install uninstall test vet fmt fmt-check lint check preview try release clean

help: ## List the targets
	@awk -F':.*## ' '/^[a-z-]+:.*## / { printf "  %-10s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

build: ## Build bin/glyphlock
	$(GO) build $(GOFLAGS) -o $(BIN) ./cmd/glyphlock

install: build ## Install into $(PREFIX)/bin, where sway looks for it
	install -Dm755 $(BIN) $(PREFIX)/bin/glyphlock

uninstall: ## Remove the installed binary
	rm -f $(PREFIX)/bin/glyphlock

test: ## Run the tests
	$(GO) test -count=1 ./...

vet: ## Run go vet
	$(GO) vet ./...

fmt: ## Format the sources
	gofmt -w .

fmt-check: ## Fail on unformatted sources
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "unformatted:"; echo "$$out"; exit 1; fi

lint: ## Run golangci-lint
	golangci-lint run ./...

check: fmt-check vet lint test ## Everything a release needs to pass

preview: build ## Draw every figure to bin/<figure>.png, without locking
	@for f in $$($(BIN) -list); do $(BIN) $(ARGS) -figure $$f -preview bin/$$f.png; done

try: build ## Lock a nested sway in a window, closed on unlock: ARGS='-figure d12'
	@conf=$$(mktemp --suffix=.conf); trap 'rm -f "$$conf"' EXIT; \
	printf 'exec sh -c %s\n' "'$(abspath $(BIN)) $(ARGS) && swaymsg exit'" > "$$conf"; \
	env -u SWAYSOCK WLR_BACKENDS=wayland sway -c "$$conf"

release: check build ## Check, build and checksum bin/glyphlock-$(VERSION)
	cp $(BIN) $(BIN)-$(VERSION)
	cd bin && sha256sum glyphlock-$(VERSION) > glyphlock-$(VERSION).sha256

clean: ## Remove bin/
	rm -rf bin
