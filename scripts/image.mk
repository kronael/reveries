DOCKER_BIN ?= docker
DOCKER_PRIVILEGE ?=
GALLERY_IMAGE ?= reveries-gallery:local
INFERENCE_IMAGE ?= reveries-inference:local
INFERENCE_CORPUS_DIR ?= /srv/data/reveries_dev/photos
SOURCE_COMMIT ?= $(shell git rev-parse --verify HEAD)

DOCKER_IMAGE_COMMAND := $(strip $(DOCKER_PRIVILEGE) $(DOCKER_BIN))

.PHONY: image image-check image-gallery image-inference image-test
.NOTPARALLEL: image

image: image-gallery image-inference

image-check:
	bash -n scripts/image-test.sh
	@status=0; IMAGE_TEST_TIMEOUT_SECONDS=invalid \
		./scripts/image-test.sh >/dev/null 2>&1 || status=$$?; \
		test "$$status" -eq 2
	@status=0; IMAGE_TEST_UID=0 \
		./scripts/image-test.sh >/dev/null 2>&1 || status=$$?; \
		test "$$status" -eq 2
	$(DOCKER_IMAGE_COMMAND) compose --file docker-compose.yml config >/dev/null
	$(DOCKER_IMAGE_COMMAND) compose --file docker-compose.yml \
		--profile extraction config >/dev/null
	$(DOCKER_IMAGE_COMMAND) compose --dry-run --file docker-compose.yml \
		build gallery inference-embeddings

image-gallery:
	timeout --foreground 30m $(DOCKER_IMAGE_COMMAND) build \
		--memory 2g --file Dockerfile.gallery \
		--build-arg SOURCE_COMMIT="$(SOURCE_COMMIT)" \
		--tag "$(GALLERY_IMAGE)" .

image-inference:
	timeout --foreground 30m $(DOCKER_IMAGE_COMMAND) build \
		--memory 2g --file inference-api/Dockerfile \
		--build-arg SOURCE_COMMIT="$(SOURCE_COMMIT)" \
		--tag "$(INFERENCE_IMAGE)" inference-api

image-test: image
	DOCKER_BIN="$(DOCKER_BIN)" DOCKER_PRIVILEGE="$(DOCKER_PRIVILEGE)" \
		GALLERY_IMAGE="$(GALLERY_IMAGE)" \
		INFERENCE_IMAGE="$(INFERENCE_IMAGE)" \
		INFERENCE_CORPUS_DIR="$(INFERENCE_CORPUS_DIR)" \
		EXPECTED_SOURCE_COMMIT="$(SOURCE_COMMIT)" \
		./scripts/image-test.sh
