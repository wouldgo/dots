# Workspace wallpapers: fetch, recolor, check. `make` lists the targets.

GO       ?= go
BIN      := bin/wallpapers
OUT      := ../../home/dot_local/share/wallpapers
CACHE    ?= $(or $(XDG_CACHE_HOME),$(HOME)/.cache)/wallpapers
# 0 keeps the photo's colors, 1 is fully gruvbox
STRENGTH ?= 0.7

# Places: latitude longitude width_km
rovereto  := 45.8906 11.0400 25
follonica := 42.9264 10.7614 30
elba      := 42.7800 10.2500 45
ziano     := 46.2856 11.5650 25

# Workspaces: number:place, one wallpaper each
WORKSPACES := 1:rovereto 2:follonica 3:elba 4:ziano

ws_num   = $(word 1,$(subst :, ,$(1)))
ws_place = $(word 2,$(subst :, ,$(1)))
WALLPAPERS := $(foreach w,$(WORKSPACES),$(OUT)/$(call ws_num,$(w))-landscape.jpg)
PHOTOS     := $(foreach w,$(WORKSPACES),$(CACHE)/$(call ws_place,$(w)).jpg)
SOURCES    := $(shell find . -name '*.go' -not -name '*_test.go') go.mod

.DEFAULT_GOAL := help
.PHONY: help build wallpapers fetch test vet fmt fmt-check lint check release clean clean-cache

help: ## List the targets
	@awk -F':.*## ' '/^[a-z-]+:.*## / { printf "  %-12s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

build: $(BIN) ## Build bin/wallpapers

$(BIN): $(SOURCES)
	$(GO) build -trimpath -o $@ ./cmd/wallpapers

wallpapers: $(WALLPAPERS) ## Recolor every workspace picture into the repo

fetch: $(PHOTOS) ## Download the photos missing from the cache

# A cached photo is never fetched again: delete it to refresh it
$(CACHE)/%.jpg: | $(BIN)
	@mkdir -p $(CACHE)
	$(BIN) fetch $($*) $@

define workspace_rule
$(OUT)/$(call ws_num,$(1))-landscape.jpg: $(CACHE)/$(call ws_place,$(1)).jpg $(BIN)
	$(BIN) recolor $$< $$@ $(STRENGTH)
endef
$(foreach w,$(WORKSPACES),$(eval $(call workspace_rule,$(w))))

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

release: check wallpapers ## Check, then rebuild the wallpapers in the repo

clean: ## Remove bin/
	rm -rf bin

clean-cache: ## Remove the downloaded photos
	rm -rf $(CACHE)
