.PHONY: prepare prepare-browser prepare-models prepare-corpus demo-set build bundle test \
	test-contract test-pipeline test-harness test-all test-models \
	test-model-pipeline test-components right right-webapp image clean \
	e2e e2e-local smoke test-demo test-demo-unit

REVERIES_URL ?= http://127.0.0.1:49179
PLAYWRIGHT_BIN ?= ./node_modules/.bin/playwright
E2E_SPECS ?= $(patsubst tests/e2e/%,%,$(filter-out \
	tests/e2e/specs/local-flow.spec.js tests/e2e/specs/smoke.spec.js \
	tests/e2e/specs/demo.spec.js tests/e2e/specs/users.spec.js \
	tests/e2e/specs/move.spec.js tests/e2e/specs/passkey.spec.js \
	tests/e2e/specs/stories.spec.js \
	tests/e2e/specs/slideshow-effects.spec.js,\
	$(wildcard tests/e2e/specs/*.spec.js)))
REVERIES_BIN ?=
REVERIES_WEBAPP_DIR ?= packages/webapp/dist

prepare:
	$(MAKE) -C go prepare
	pnpm install --frozen-lockfile
	$(MAKE) -C inference-api prepare

prepare-browser:
	pnpm --filter @home-gallery/e2e-playwright exec \
		playwright install --with-deps chromium

prepare-models:
	cd inference-api && uv run python download_models.py

prepare-corpus:
	python3 scripts/download-corpus.py

demo-set:
	python3 scripts/create-demo.py

build:
	$(MAKE) -C go build
	pnpm build
	$(MAKE) -C inference-api build

bundle:
	timeout --kill-after=5s 10m ./scripts/bundle.sh

test:
	$(MAKE) test-harness
	$(MAKE) test-demo-unit
	$(MAKE) -C go test
	pnpm test
	$(MAKE) -C inference-api test
	./scripts/migrate-to-siglip.test.sh

test-contract:
	$(MAKE) -C go test-contract

test-pipeline:
	$(MAKE) -C go test TEST_PACKAGES="./internal/index ./internal/extractor ./internal/database ./internal/pipeline ./internal/storage ./cmd/reveries"

test-harness:
	node --test tests/e2e/local-harness.test.mjs

test-demo-unit:
	python3 -X dev -W error tests/fixtures/demo/manifest-test.py
	python3 -X dev -W error scripts/create-demo-test.py

test-demo:
	PYTHONPATH=inference-api REVERIES_BIN="$(REVERIES_BIN)" \
		REVERIES_WEBAPP_DIR="$(REVERIES_WEBAPP_DIR)" \
		PLAYWRIGHT_BIN="$(PLAYWRIGHT_BIN)" \
		timeout --foreground $${DEMO_TIMEOUT:-60m} \
		inference-api/.venv/bin/python tests/e2e/run-demo.py

test-components:
	pnpm --filter @home-gallery/webapp test:components

test-models:
	$(MAKE) -C inference-api test-models

test-model-pipeline:
	$(MAKE) -C inference-api test-model-pipeline

right-webapp:
	pnpm --filter @home-gallery/webapp typecheck
	pnpm --filter @home-gallery/webapp build
	./scripts/webapp-size.sh

test-all:
	$(MAKE) build
	$(MAKE) test
	$(MAKE) -C go test-latency
	$(MAKE) test-components
	$(MAKE) e2e-local
	$(MAKE) test-models
	$(MAKE) test-model-pipeline

right:
	$(MAKE) -C go right
	$(MAKE) right-webapp
	$(MAKE) -C inference-api check right

e2e:
	cd tests/e2e && test -x "$(PLAYWRIGHT_BIN)" || { echo "Failed: Playwright is absent at $(PLAYWRIGHT_BIN)"; exit 1; }
	cd tests/e2e && REVERIES_URL=$(REVERIES_URL) "$(PLAYWRIGHT_BIN)" test $(E2E_SPECS)

e2e-local:
	pnpm --filter @home-gallery/webapp build
	REVERIES_BIN="$(REVERIES_BIN)" REVERIES_WEBAPP_DIR="$(REVERIES_WEBAPP_DIR)" PLAYWRIGHT_BIN="$(PLAYWRIGHT_BIN)" ./tests/e2e/run-local.sh

smoke:
	EXPECT_ML=1 FORBID_SKIPS=1 $(MAKE) e2e E2E_SPECS=specs/smoke.spec.js

include scripts/image.mk

clean:
	pnpm clean
	$(MAKE) -C go clean
	$(MAKE) -C inference-api clean

.PHONY: icons
icons:
	cd packages/webapp/public && \
	image_tool=magick && \
	if ! command -v "$$image_tool" >/dev/null; then image_tool=convert; fi && \
	for size in 192 512; do \
		ffmpeg -v error -y -width "$$size" -height "$$size" -i logo.svg -frames:v 1 -f image2pipe -c:v png - | \
		"$$image_tool" png:- +dither -colors 128 -strip -define png:exclude-chunk=time logo$$size.png || exit 1; \
	done && ffmpeg -v error -width 192 -height 192 -i favicon.svg -f image2pipe -c:v png - | "$$image_tool" png:- -define icon:auto-resize=48,32,16 favicon.ico
