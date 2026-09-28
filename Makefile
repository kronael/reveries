.PHONY: prepare build test test-all right image clean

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

image:
	sudo docker build -t reveries-gallery:local .
	sudo docker build -f Dockerfile.gallery -t reveries-go:local .
	sudo docker build -t reveries-inference-api:local inference-api

clean:
	pnpm clean
	$(MAKE) -C inference-api clean
