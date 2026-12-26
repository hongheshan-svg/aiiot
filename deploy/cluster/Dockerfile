# syntax=docker/dockerfile:1
#
# aiiotd with libopus linked in, plus the simulator and the load tool. Build
# from the repository root; compose.yaml does.
#
# Build arguments:
#   TAGS            "demo" for fake speech vendors (tests and load runs only)
#   CONSOLE         0 leaves the web console out
#   TEST_SKEW       1 lets TEST_CLOCK_OFFSET_SECONDS move the clock (drills only)
#   TEST_MIGRATION  1 adds one migration (the rolling update drill only)

ARG GO_VERSION=1.27
ARG NODE_VERSION=24
ARG ALPINE_VERSION=3.23
ARG OPUS_VERSION=1.6.1
ARG OPUS_SHA256=6ffcb593207be92584df15b32466ed64bbec99109f007c82205f0194572411a1
ARG CONSOLE=1

# libopus (BSD) from the official release, as a static library only.
FROM golang:${GO_VERSION}-alpine AS libopus
ARG OPUS_VERSION
ARG OPUS_SHA256
RUN apk add --no-cache gcc make musl-dev pkgconf
ADD --checksum=sha256:${OPUS_SHA256} https://downloads.xiph.org/releases/opus/opus-${OPUS_VERSION}.tar.gz /tmp/opus.tar.gz
RUN mkdir /tmp/opus && tar -xzf /tmp/opus.tar.gz -C /tmp/opus --strip-components=1 \
 && cd /tmp/opus \
 && ./configure --prefix=/opt/opus --disable-shared --enable-static --disable-doc --disable-extra-programs \
 && make -j4 && make install

FROM node:${NODE_VERSION}-alpine AS console-1
WORKDIR /web
RUN corepack enable
COPY web/admin/package.json web/admin/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/admin ./
RUN VITE_BACKEND=http pnpm exec vite build --outDir /site --emptyOutDir

FROM alpine:${ALPINE_VERSION} AS console-0
RUN mkdir /site

FROM console-${CONSOLE} AS console

FROM libopus AS build
ARG TAGS=""
ARG VERSION=cluster
ARG TEST_SKEW=0
ARG TEST_MIGRATION=0
ENV CGO_ENABLED=1 PKG_CONFIG_PATH=/opt/opus/lib/pkgconfig
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=console /site/ internal/api/console/build/site/
RUN set -e; overlay=""; \
    if [ "$TEST_SKEW" = 1 ]; then \
      sh deploy/cluster/test/skew.sh /tmp/skew; overlay="-overlay=/tmp/skew/overlay.json"; \
    fi; \
    if [ "$TEST_MIGRATION" = 1 ]; then \
      for db in postgres sqlite; do \
        cp deploy/cluster/test/drill_migration.sql "internal/infra/store/migrations/$db/29990101000000_drill.sql"; \
      done; \
    fi; \
    mkdir /out; \
    for cmd in aiiotd aiiot-sim aiiot-load; do \
      go build $overlay -trimpath -tags "netgo,osusergo,$TAGS" \
        -ldflags "-linkmode external -extldflags '-static' -X github.com/hongheshan-svg/aiiot/internal/version.Version=$VERSION" \
        -o "/out/$cmd" "./cmd/$cmd"; \
    done

FROM alpine:${ALPINE_VERSION}
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 aiiot && mkdir /data && chown aiiot /data
COPY --from=build /out/ /usr/local/bin/
COPY LICENSE NOTICE /usr/share/doc/aiiot/
USER aiiot
ENV AIIOT_DATA_DIR=/data
EXPOSE 8080 9090 9500 9501
ENTRYPOINT ["aiiotd"]
CMD ["serve", "--config", "/etc/aiiot/aiiot.yaml"]
