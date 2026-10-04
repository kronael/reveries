.PHONY: prepare build test test-all right image clean e2e e2e-local smoke

GALLERY_URL ?= http://127.0.0.1:49179

prepare:
	pnpm install
	$(MAKE) -C inference-api prepare

build:
	pnpm build
	$(MAKE) -C inference-api build

test:
	pnpm test
	$(MAKE) -C inference-api test
	./scripts/migrate-to-siglip.test.sh

test-all:
	pnpm test
	$(MAKE) -C inference-api test-all
	./scripts/migrate-to-siglip.test.sh

right:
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
