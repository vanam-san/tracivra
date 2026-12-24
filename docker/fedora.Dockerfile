# Builds the Fedora package.
FROM node:26-bookworm-slim AS node
FROM oven/bun:1.4.5 AS bun
FROM golang:1.26 AS go
FROM fedora:45

COPY --from=go /usr/local/go /usr/local/go
COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=bun /usr/local/bin/bun /usr/local/bin/bun
RUN ln -s bun /usr/local/bin/bunx
ENV GOPATH=/go PATH=/usr/local/go/bin:/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin

RUN dnf install -y --setopt=install_weak_deps=False --setopt=max_parallel_downloads=10 \
        --setopt=minrate=100k --setopt=timeout=15 \
        dbus-x11 dejavu-sans-fonts gcc git gtk4-devel ImageMagick openbox pkgconf-pkg-config \
        webkitgtk6.0-devel xorg-x11-server-Xvfb xorg-x11-xauth xdotool \
    && dnf clean all
RUN go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
WORKDIR /work
