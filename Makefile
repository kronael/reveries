.PHONY: prepare build test test-contract test-all test-components right right-webapp image clean e2e e2e-local smoke

GALLERY_URL ?= http://127.0.0.1:49179

prepare:
	$(MAKE) -C go prepare
	pnpm install
	$(MAKE) -C inference-api prepare

build:
	$(MAKE) -C go build
	pnpm build
	$(MAKE) -C inference-api build

test:
	$(MAKE) -C go test
	pnpm test
	$(MAKE) -C inference-api test
	./scripts/migrate-to-siglip.test.sh

test-contract:
	$(MAKE) -C go test-contract

test-components:
	pnpm --filter @home-gallery/webapp test:components

right-webapp:
	pnpm --filter @home-gallery/webapp typecheck
	pnpm --filter @home-gallery/webapp build

test-all:
	$(MAKE) -C go test-all
	pnpm test
	$(MAKE) -C inference-api test-all
	./scripts/migrate-to-siglip.test.sh

right:
	$(MAKE) -C go right
	pnpm --filter @home-gallery/plugin build:types
	$(MAKE) -C inference-api right

e2e:
	cd tests/e2e && GALLERY_URL=$(GALLERY_URL) ./node_modules/.bin/playwright test

e2e-local:
	./tests/e2e/run-local.sh

smoke:
	@test -n "$$GALLERY_USER" || { echo "Failed: smoke needs GALLERY_USER and GALLERY_PASSWORD"; exit 1; }
	EXPECT_ML=1 $(MAKE) e2e

image:
	sudo docker build -t reveries-gallery:local .
	sudo docker build -f Dockerfile.gallery -t reveries-go:local .
	sudo docker build -t reveries-inference-api:local inference-api

clean:
	pnpm clean
	$(MAKE) -C inference-api clean
