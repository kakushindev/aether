FROM golang:1.27-alpine3.25@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build-stage

WORKDIR /tmp/build

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build the project
RUN CGO_ENABLED=0 go build .

FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e

LABEL name="aether"
LABEL maintainer="Satou Fuyuki <satoufuyuki@proton.me>"

WORKDIR /app

# Install needed deps, yt-dlp uses QuickJS for YouTube and ffmpeg to merge video with audio
RUN apk add --no-cache tini ffmpeg quickjs-ng python3 py3-pip \
    && echo "--js-runtimes quickjs" > /etc/yt-dlp.conf

# Sites break old versions regularly, bump this when downloads start to fail
ARG YTDLP_VERSION=2026.12.12
RUN python3 -m venv /opt/yt-dlp \
    && /opt/yt-dlp/bin/pip install --no-cache-dir "yt-dlp[default,curl-cffi]==${YTDLP_VERSION}" \
    && ln -s /opt/yt-dlp/bin/yt-dlp /usr/local/bin/yt-dlp

COPY --from=build-stage /tmp/build/aether main

ENTRYPOINT ["tini", "--"]
CMD ["/app/main"]
