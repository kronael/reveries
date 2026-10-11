.PHONY: prepare build test test-contract test-pipeline test-harness test-all test-models test-model-pipeline test-components right right-webapp image clean e2e e2e-local smoke

GALLERY_URL ?= http://127.0.0.1:49179
PLAYWRIGHT_BIN ?= ./node_modules/.bin/playwright
E2E_SPECS ?=
GALLERY_BIN ?=
GALLERY_WEBAPP_DIR ?= packages/webapp/dist

prepare:
	$(MAKE) -C go prepare
	pnpm install
	$(MAKE) -C inference-api prepare

build:
	$(MAKE) -C go build
	pnpm build
	$(MAKE) -C inference-api build

test:
	$(MAKE) test-harness
	$(MAKE) -C go test
	pnpm test
	$(MAKE) -C inference-api test
	./scripts/migrate-to-siglip.test.sh

test-contract:
	$(MAKE) -C go test-contract

test-pipeline:
	$(MAKE) -C go test TEST_PACKAGES="./internal/index ./internal/extractor ./internal/database ./internal/pipeline ./internal/storage ./cmd/gallery"

test-harness:
	node --test tests/e2e/local-harness.test.mjs

test-components:
	pnpm --filter @home-gallery/webapp test:components

test-models:
	$(MAKE) -C inference-api test-models

test-model-pipeline:
	$(MAKE) -C inference-api test-model-pipeline

right-webapp:
	pnpm --filter @home-gallery/webapp typecheck
	pnpm --filter @home-gallery/webapp build

test-all:
	$(MAKE) test-harness
	$(MAKE) -C go test-all
	pnpm test
	$(MAKE) -C inference-api test-all
	./scripts/migrate-to-siglip.test.sh

right:
	$(MAKE) -C go right
	pnpm --filter @home-gallery/plugin build:types
	$(MAKE) -C inference-api right

e2e:
	cd tests/e2e && test -x "$(PLAYWRIGHT_BIN)" || { echo "Failed: Playwright is absent at $(PLAYWRIGHT_BIN)"; exit 1; }
	cd tests/e2e && GALLERY_URL=$(GALLERY_URL) "$(PLAYWRIGHT_BIN)" test $(E2E_SPECS)

e2e-local:
	GALLERY_BIN="$(GALLERY_BIN)" GALLERY_WEBAPP_DIR="$(GALLERY_WEBAPP_DIR)" PLAYWRIGHT_BIN="$(PLAYWRIGHT_BIN)" ./tests/e2e/run-local.sh

smoke:
	@test -n "$$GALLERY_USER" && test -n "$$GALLERY_PASSWORD" || { echo "Failed: smoke needs GALLERY_USER and GALLERY_PASSWORD"; exit 1; }
	EXPECT_ML=1 FORBID_SKIPS=1 $(MAKE) e2e E2E_SPECS=specs/smoke.spec.js

include scripts/image.mk

clean:
	pnpm clean
	$(MAKE) -C inference-api clean
