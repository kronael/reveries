name = reveries-inference-api
PYTHONPATH := .
export PYTHONPATH

.PHONY: prepare build test test-all test-models check right image clean

prepare:
	uv sync --python 3.13 --group dev

build:
	uv run python -m compileall -q .

test:
	uv run python -X dev -W error -m pytest tests/ \
		--ignore=tests/integration --ignore=tests/models

test-all: test test-models

test-models:
	timeout --foreground 10m uv run python -X dev -W error \
		-m pytest -s tests/models/test_vision.py
	timeout --foreground 15m uv run python -X dev -W error \
		-m pytest -s tests/models/test_siglip.py

check:
	uv run ruff check .
	uv run ruff format --check .

right:
	uv run pyright .

image:
	sudo docker build -t $(name):local .

clean:
	find . -type f -name '*.pyc' -delete
