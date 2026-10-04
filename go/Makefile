.PHONY: prepare build oracle test parity test-all right clean

GO ?= go
NODE ?= node
PNPM ?= pnpm
GO_VERSION := $(shell sed -n 's/^go //p' go.mod)
STATICCHECK ?= $(CURDIR)/dist/staticcheck
GOVULNCHECK ?= $(CURDIR)/dist/govulncheck

prepare:
	$(GO) mod download

build:
	mkdir -p dist
	$(GO) build -o dist/parity ./cmd/parity
	$(GO) build -o dist/gallery ./cmd/gallery

oracle:
	@test "$$($(NODE) --version)" = "v22.23.2"
	cd .. && $(PNPM) --filter @home-gallery/common \
		--filter @home-gallery/events --filter @home-gallery/logger \
		--filter @home-gallery/plugin \
		--filter @home-gallery/stream build:js
	cd .. && $(PNPM) --filter @home-gallery/cli \
		--filter @home-gallery/database --filter @home-gallery/extractor \
		--filter @home-gallery/query --filter @home-gallery/server \
		--filter @home-gallery/storage build

test:
	$(GO) test -race -count=1 ./internal/cli ./internal/common ./internal/logging \
		./internal/database ./internal/events ./internal/extractor \
		./internal/parity \
		./internal/plugins ./internal/query ./internal/server \
		./internal/storage ./internal/stream ./cmd/gallery ./cmd/parity

parity: build oracle
	TZ=UTC LANG=C.UTF-8 NODE_OPTIONS= PARITY_BIN="$(CURDIR)/dist/parity" \
		$(NODE) --test parity/common.test.mjs \
		parity/filesystem_common.test.mjs \
		parity/first_entries.test.mjs \
		parity/logging_structured.test.mjs \
		parity/logging_transport.test.mjs \
		parity/api_error.test.mjs \
		parity/cache.test.mjs \
		parity/cli_arg_mappings.test.mjs \
		parity/cli_command.test.mjs \
		parity/cli_config.test.mjs \
		parity/cli_defaults.test.mjs \
		parity/cli_env.test.mjs \
		parity/cli_find.test.mjs \
		parity/cli_map.test.mjs \
		parity/cli_transform.test.mjs \
		parity/cli_options.test.mjs \
		parity/cli_read.test.mjs \
		parity/cli_resolve.test.mjs \
		parity/cli_validate.test.mjs \
		parity/command_defaults.test.mjs \
		parity/database.test.mjs \
		parity/database_route.test.mjs \
		parity/events.test.mjs \
		parity/events_api.test.mjs \
		parity/extractor.test.mjs \
		parity/exif.test.mjs \
		parity/exif_read.test.mjs \
		parity/ffprobe.test.mjs \
		parity/ffprobe_read.test.mjs \
		parity/frames.test.mjs \
		parity/js_sort.test.mjs \
		parity/geo.test.mjs \
		parity/native.test.mjs \
		parity/persistence_common.test.mjs parity/runtime.test.mjs \
		parity/plugins.test.mjs \
		parity/poster.test.mjs \
		parity/preview.test.mjs \
		parity/raw_preview_exif.test.mjs \
		parity/process.test.mjs \
		parity/query_context.test.mjs \
		parity/query_executor.test.mjs \
		parity/query_compare.test.mjs \
		parity/query_filters.test.mjs \
		parity/query_order.test.mjs \
		parity/query_run.test.mjs \
		parity/query_transform.test.mjs \
		parity/query_table.test.mjs \
		parity/query_parser.test.mjs \
		parity/query_utils.test.mjs \
		parity/query_cache.test.mjs \
		parity/sanitize.test.mjs \
		parity/semantic.test.mjs \
		parity/server.test.mjs \
		parity/social.test.mjs \
		parity/sources.test.mjs \
		parity/webapp.test.mjs \
		parity/storage.test.mjs parity/stream_json.test.mjs \
		parity/stream_sync.test.mjs
	TZ=America/New_York LANG=C.UTF-8 NODE_OPTIONS= \
		PARITY_BIN="$(CURDIR)/dist/parity" \
		$(NODE) --test parity/timezone.test.mjs

test-all: test parity

right: dist/staticcheck dist/govulncheck
	$(GO) vet \
		./internal/cli ./internal/common ./internal/database ./internal/events \
		./internal/extractor ./internal/logging ./internal/parity \
		./internal/plugins ./internal/query ./internal/server \
		./internal/storage ./internal/stream ./cmd/gallery ./cmd/parity
	$(STATICCHECK) \
		./internal/cli ./internal/common ./internal/database ./internal/events \
		./internal/extractor ./internal/logging ./internal/parity \
		./internal/plugins ./internal/query ./internal/server \
		./internal/storage ./internal/stream ./cmd/gallery ./cmd/parity
	$(GOVULNCHECK) ./...

dist/staticcheck: PKG := honnef.co/go/tools/cmd/staticcheck@v0.8.1
dist/govulncheck: PKG := golang.org/x/vuln/cmd/govulncheck@v1.5.0
dist/staticcheck dist/govulncheck: go.mod
	mkdir -p dist
	GOTOOLCHAIN=go$(GO_VERSION) GOBIN=$(CURDIR)/dist $(GO) install $(PKG)

clean:
	rm -f dist/parity dist/gallery dist/staticcheck dist/govulncheck
	rmdir dist 2>/dev/null || true
