.PHONY: prepare build test test-latency test-all right clean

GO ?= go
STATICCHECK ?= $(CURDIR)/dist/staticcheck
GOVULNCHECK ?= $(CURDIR)/dist/govulncheck
TEST_PACKAGES ?= ./...
SOURCE_VERSION ?= $(shell git describe --tags --abbrev=0 2>/dev/null || echo development)

prepare:
	$(GO) mod download
	cd tools && $(GO) mod download

build:
	mkdir -p dist
	$(GO) build -ldflags="-X main.buildVersion=$(SOURCE_VERSION)" -o dist/reveries ./cmd/reveries

test:
	$(GO) test -race -count=1 $(TEST_PACKAGES)

test-latency:
	@test "$$($(GO) env GOOS)" = linux || \
		{ echo "The latency and resident-memory gate requires Linux"; exit 1; }
	GOMEMLIMIT=400MiB REVERIES_LATENCY=1 $(GO) test -count=1 \
		-run '^Test(Search|Naming|LongQuery)Latency$$' -v ./cmd/reveries
	GOMEMLIMIT=400MiB REVERIES_LATENCY=1 $(GO) test -count=1 \
		-run '^TestPictureQueryLatency$$' -v ./cmd/reveries
	GOMEMLIMIT=400MiB REVERIES_LATENCY=1 $(GO) test -count=1 \
		-run '^TestJourneyReloadLatency$$' -v ./cmd/reveries
	GOMEMLIMIT=400MiB REVERIES_LATENCY=1 $(GO) test -count=1 \
		-run '^TestLoadMemory$$' -v ./cmd/reveries
	GOMEMLIMIT=400MiB REVERIES_LATENCY=1 $(GO) test -count=1 \
		-run '^TestBuildMemory$$' -v ./internal/database

test-all: test test-latency

right: dist/staticcheck dist/govulncheck
	@files="$$($$($(GO) env GOROOT)/bin/gofmt -l .)"; test -z "$$files" || { echo "Failed: run gofmt on $$files"; exit 1; }
	$(GO) vet ./...
	$(STATICCHECK) ./...
	$(GOVULNCHECK) ./...

dist/staticcheck: PKG := honnef.co/go/tools/cmd/staticcheck
dist/govulncheck: PKG := golang.org/x/vuln/cmd/govulncheck
dist/staticcheck dist/govulncheck: go.mod tools/go.mod tools/go.sum
	mkdir -p dist
	cd tools && GOBIN=$(CURDIR)/dist $(GO) install $(PKG)

clean:
	rm -f dist/reveries dist/staticcheck dist/govulncheck
	rmdir dist 2>/dev/null || true
