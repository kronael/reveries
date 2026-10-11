# Image builder
FROM node:22.23.2-alpine AS builder
ARG TARGETPLATFORM
ARG NO_SHARP

COPY .npmrc *.json *.yaml *.js *.md *.yml LICENSE NOTICE /build/
COPY licenses /build/licenses/
COPY e2e /build/e2e/
COPY packages /build/packages/
COPY scripts /build/scripts/
WORKDIR /build

RUN if [[ -n "$NO_SHARP" || "$TARGETPLATFORM" == "linux/arm/v6" || "$TARGETPLATFORM" == "linux/arm/v7" ]]; then node scripts/disable-dependency.js --prefix=packages/extractor sharp ; fi && \
  npm install --no-audit --loglevel verbose

RUN npm run build --loglevel verbose
RUN node scripts/bundle.js --bundle-file=bundle-docker.yml && \
  mkdir -p app && tar -xvf dist/latest/home-gallery-*.tar.gz -C app


# Final image
FROM node:22.23.2-alpine
LABEL org.opencontainers.image.title="Reveries Gallery"
LABEL org.opencontainers.image.licenses="GPL-3.0-only"

RUN apk add --no-cache \
  ffmpeg \
  vips-tools \
  perl

COPY --from=builder /build/app /app

VOLUME [ "/srv/data/reveries" ]

WORKDIR /srv/data/reveries

ENV HOME=/srv/data/reveries
ENV GALLERY_BASE_DIR=/srv/data/reveries
ENV GALLERY_CONFIG_DIR=/srv/data/reveries/config
ENV GALLERY_CACHE_DIR=/srv/data/reveries/cache
ENV GALLERY_CONFIG=/srv/data/reveries/config/gallery.config.yml
ENV GALLERY_OPEN_BROWSER=false
ENV GALLERY_USE_NATIVE=ffprobe,ffmpeg
# Use polling for safety of possible network mounts. Try 0 to use inotify via fs.watch
ENV GALLERY_WATCH_POLL_INTERVAL=300

EXPOSE 3000

HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD wget --quiet --tries=1 --spider http://127.0.0.1:3000/ || exit 1

ENTRYPOINT [ "node", "/app/gallery.js" ]
