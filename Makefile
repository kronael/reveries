.PHONY: prepare build test test-all right image clean

prepare:
	pnpm install
	$(MAKE) -C ml-api prepare

build:
	pnpm build
	$(MAKE) -C ml-api build

test:
	pnpm test
	$(MAKE) -C ml-api test
	./scripts/migrate-to-siglip.test.sh

test-all:
	pnpm test
	$(MAKE) -C ml-api test-all
	./scripts/migrate-to-siglip.test.sh

right:
	pnpm --filter @home-gallery/plugin build:types
	$(MAKE) -C ml-api right

image:
	sudo docker build -t reveries-gallery:local .
	sudo docker build -f Dockerfile.gallery -t reveries-go:local .
	sudo docker build -t reveries-ml-api:local ml-api

clean:
	pnpm clean
	$(MAKE) -C ml-api clean
