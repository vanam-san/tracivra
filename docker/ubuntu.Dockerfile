# Builds the Windows installer and the Ubuntu package.
FROM node:26-bookworm-slim AS node
FROM oven/bun:1.4.5 AS bun
FROM golang:1.26 AS go
FROM ubuntu:24.04

COPY --from=go /usr/local/go /usr/local/go
COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=bun /usr/local/bin/bun /usr/local/bin/bun
RUN ln -s bun /usr/local/bin/bunx
ENV GOPATH=/go PATH=/usr/local/go/bin:/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        build-essential ca-certificates curl dbus-x11 fonts-dejavu-core git imagemagick \
        libgtk-4-dev libwebkitgtk-6.0-dev nsis openbox pkg-config x11-utils xauth xdotool xvfb \
    && rm -rf /var/lib/apt/lists/*
RUN go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
WORKDIR /work
