DOCKER_BIN ?= docker
DOCKER_PRIVILEGE ?=
REVERIES_IMAGE ?= reveries:local
INFERENCE_IMAGE ?= reveries-inference:local
INFERENCE_CORPUS_DIR ?= /srv/data/reveries/photos
SOURCE_COMMIT ?= $(shell git rev-parse --verify HEAD)$(shell git diff --quiet HEAD -- || echo -dirty)

SOURCE_VERSION ?= $(shell git describe --tags --abbrev=0 2>/dev/null || echo development)

DOCKER_IMAGE_COMMAND := $(strip $(DOCKER_PRIVILEGE) $(DOCKER_BIN))

.PHONY: image image-check image-reveries image-inference image-test
.NOTPARALLEL: image

image: image-reveries image-inference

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
		build reveries inference

image-reveries:
	timeout --foreground 30m $(DOCKER_IMAGE_COMMAND) build \
		--memory 2g --file Dockerfile \
		--build-arg SOURCE_COMMIT="$(SOURCE_COMMIT)" \
		--build-arg SOURCE_VERSION="$(SOURCE_VERSION)" \
		--tag "$(REVERIES_IMAGE)" .

image-inference:
	timeout --foreground 30m $(DOCKER_IMAGE_COMMAND) build \
		--memory 2g --file inference-api/Dockerfile \
		--build-arg SOURCE_COMMIT="$(SOURCE_COMMIT)" \
		--tag "$(INFERENCE_IMAGE)" inference-api

image-test: image
	DOCKER_BIN="$(DOCKER_BIN)" DOCKER_PRIVILEGE="$(DOCKER_PRIVILEGE)" \
		REVERIES_IMAGE="$(REVERIES_IMAGE)" \
		INFERENCE_IMAGE="$(INFERENCE_IMAGE)" \
		INFERENCE_CORPUS_DIR="$(INFERENCE_CORPUS_DIR)" \
		EXPECTED_SOURCE_COMMIT="$(SOURCE_COMMIT)" \
		./scripts/image-test.sh
