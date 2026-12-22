FROM node:22.23.2-bookworm-slim AS webapp

ENV PNPM_HOME=/pnpm \
    PATH=/pnpm:$PATH

WORKDIR /build

RUN corepack enable \
  && corepack prepare pnpm@10.14.0 --activate

COPY package.json pnpm-lock.yaml pnpm-workspace.yaml tsconfig.base.json ./
COPY packages/ packages/

RUN pnpm install --frozen-lockfile --ignore-scripts
RUN pnpm --filter @home-gallery/webapp build

FROM golang:1.27.5-bookworm AS server

ARG SOURCE_COMMIT=unknown
ARG SOURCE_VERSION=development
ARG SOURCE_CREATED

WORKDIR /build/go

COPY go/go.mod go/go.sum ./
RUN go mod download

COPY go/ ./

RUN CGO_ENABLED=0 go build -trimpath \
  -ldflags="-s -w -X main.buildCommit=${SOURCE_COMMIT} -X main.buildVersion=${SOURCE_VERSION} -X main.buildCreated=${SOURCE_CREATED} -X main.buildCreatedBy=container" \
  -o /out/reveries ./cmd/reveries

FROM debian:bookworm-slim

RUN apt-get update -yy \
  && apt-get install -yy --no-install-recommends \
       ca-certificates \
       curl \
       ffmpeg \
       imagemagick \
       libimage-exiftool-perl \
       libvips-tools \
  && rm -rf /var/lib/apt/lists/* \
  && groupadd --gid 10001 reveries \
  && useradd --uid 10001 --gid reveries --home-dir /srv/data/reveries \
       --no-create-home --shell /usr/sbin/nologin reveries \
  && install -d -o reveries -g reveries /app /srv/data/reveries

COPY --from=server --chown=reveries:reveries /out/reveries /app/reveries
COPY --from=webapp --chown=reveries:reveries /build/packages/webapp/dist/ /app/public/
COPY --chown=reveries:reveries reveries.config.schema.json /app/
COPY --chown=reveries:reveries reveries.config-example.yml /app/
COPY --chown=reveries:reveries LICENSE /app/LICENSE
COPY --chown=reveries:reveries NOTICE /app/NOTICE
COPY --chown=reveries:reveries licenses/homegallery-MIT.txt /app/licenses/homegallery-MIT.txt
COPY --chown=reveries:reveries go/internal/extractor/vibrant_LICENSE.md /app/licenses/vibrant_LICENSE.md

ARG SOURCE_COMMIT=unknown

LABEL org.opencontainers.image.revision=$SOURCE_COMMIT \
      org.opencontainers.image.licenses="GPL-3.0-only"

ENV GOMEMLIMIT=400MiB \
    REVERIES_WEBAPP_DIR=/app/public \
    REVERIES_READY_URL_FILE=/tmp/reveries-ready-url \
    HOME=/srv/data/reveries

WORKDIR /srv/data/reveries

USER 10001:10001

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["sh", "-c", "read -r url < \"$REVERIES_READY_URL_FILE\" && exec curl --noproxy \"*\" --insecure --fail --silent --show-error \"$url\""]

ENTRYPOINT ["/app/reveries"]
CMD ["serve"]
