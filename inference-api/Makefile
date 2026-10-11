name = reveries-inference-api
PYTHONPATH := .
export PYTHONPATH

.PHONY: prepare build test test-all check right image clean

prepare:
	uv sync --python 3.13 --group dev

build:
	uv run python -m compileall -q .

test:
	uv run python -X dev -W error -m pytest tests/ --ignore=tests/integration

test-all:
	uv run python -X dev -W error -m pytest tests/

check:
	uv run ruff check .
	uv run ruff format --check .

right:
	uv run pyright .

image:
	sudo docker build -t $(name):local .

clean:
	find . -type f -name '*.pyc' -delete
