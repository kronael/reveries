FROM python:3.13.5-slim-bookworm AS base

ENV UV_COMPILE_BYTECODE=1 \
    UV_LINK_MODE=copy

COPY --from=ghcr.io/astral-sh/uv:0.8.8 /uv /uvx /bin/
WORKDIR /srv/app/reveries-inference-api

COPY pyproject.toml uv.lock LICENSE NOTICE ./
RUN uv sync --frozen --no-dev --no-install-project

FROM base AS models

COPY config.py download_models.py ./
ENV MODEL_DIR=/models \
    HF_HOME=/models/hf
RUN uv run python download_models.py

FROM python:3.13.5-slim-bookworm
LABEL org.opencontainers.image.licenses="GPL-3.0-only"

RUN groupadd --system reveries \
  && useradd --system --gid reveries --home /nonexistent reveries

WORKDIR /srv/app/reveries-inference-api
COPY --from=base /srv/app/reveries-inference-api/.venv .venv
COPY --from=models /models /models
COPY config.py contract.py faces.py main.py model_utils.py objects.py routes.py services.py siglip.py ./
COPY LICENSE NOTICE ./

ENV HF_HUB_OFFLINE=1 \
    TRANSFORMERS_OFFLINE=1 \
    MODEL_DIR=/models \
    HF_HOME=/models/hf \
    PATH="/srv/app/reveries-inference-api/.venv/bin:$PATH" \
    PORT=3001

USER reveries
EXPOSE 3001

HEALTHCHECK --interval=30s --timeout=5s --start-period=60s --retries=3 \
  CMD ["python", "-c", "import urllib.request; urllib.request.urlopen('http://127.0.0.1:3001/ready', timeout=3)"]

ENTRYPOINT ["python", "-m", "uvicorn"]
CMD ["main:app", "--host", "0.0.0.0", "--port", "3001"]
