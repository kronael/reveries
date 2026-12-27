FROM python:3.13.5-slim-bookworm AS base

ENV PYTHONUNBUFFERED=1 \
    UV_COMPILE_BYTECODE=1 \
    UV_LINK_MODE=copy

COPY --from=ghcr.io/astral-sh/uv:0.8.8 /uv /uvx /bin/

WORKDIR /srv/app/reveries-inference-api

COPY pyproject.toml uv.lock ./
RUN uv sync --frozen --no-cache --no-dev --no-install-project

FROM base AS models

COPY config.py download_models.py ./
COPY models/ /models/

ENV HF_HOME=/models/hf \
    MODEL_DIR=/models

RUN uv run python download_models.py

FROM python:3.13.5-slim-bookworm

RUN apt-get update -yy \
  && apt-get install -yy --no-install-recommends ca-certificates libgomp1 \
  && rm -rf /var/lib/apt/lists/* \
  && groupadd --gid 10002 reveries \
  && useradd --uid 10002 --gid reveries --home-dir /nonexistent \
       --no-create-home --shell /usr/sbin/nologin reveries

WORKDIR /srv/app/reveries-inference-api

COPY --from=base /srv/app/reveries-inference-api/.venv .venv
COPY --from=models --chown=reveries:reveries /models /models
COPY config.py contract.py faces.py main.py model_utils.py objects.py routes.py services.py siglip.py text.py ./
COPY LICENSE NOTICE ./
COPY licenses/ licenses/

ENV HF_HOME=/models/hf \
    HF_HUB_DISABLE_TELEMETRY=1 \
    HF_HUB_OFFLINE=1 \
    MODEL_DIR=/models \
    MKL_NUM_THREADS=2 \
    NUMEXPR_NUM_THREADS=1 \
    OMP_NUM_THREADS=2 \
    OPENBLAS_NUM_THREADS=1 \
    PATH=/srv/app/reveries-inference-api/.venv/bin:$PATH \
    PYTHONDONTWRITEBYTECODE=1 \
    TRANSFORMERS_OFFLINE=1 \
    UVICORN_HOST=127.0.0.1 \
    UVICORN_PORT=49180

USER 10002:10002

ARG SOURCE_COMMIT=unknown

LABEL org.opencontainers.image.revision=$SOURCE_COMMIT \
      org.opencontainers.image.licenses="GPL-3.0-only"

STOPSIGNAL SIGINT

# bash asks by itself, so that a check does not start a Python each time.
HEALTHCHECK --interval=30s --timeout=5s --start-period=60s --retries=3 \
  CMD ["bash", "-c", \
    "exec 3<>/dev/tcp/127.0.0.1/$UVICORN_PORT && printf 'GET /ready HTTP/1.0\\r\\n\\r\\n' >&3 && read -r _ status _ <&3 && [ $status = 200 ]"]

# Docker stores every line on its disk: no line per request.
ENTRYPOINT ["python", "-m", "uvicorn", "--no-access-log"]
CMD ["main:app"]
