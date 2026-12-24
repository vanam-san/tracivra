#!/usr/bin/env bash
# Runs inside the images from docker/. It works on a copy, so the checkout stays clean.
# Usage: in-container.sh check | windows-deb VERSION | rpm VERSION
set -euo pipefail
mkdir -p /work
tar -C /src --exclude=node_modules --exclude=./.git --exclude=./dist --exclude=./desktop/bin -cf - . | tar -C /work -xf -
cd /work
if [[ "$1" != check ]]; then
  scripts/set-version.sh "$2"
fi
cd desktop

case "$1" in
  check)
    (cd frontend && bun install --frozen-lockfile)
    mkdir -p frontend/dist && touch frontend/dist/.keep
    wails3 generate bindings -ts -clean=true
    (cd frontend && bun run format:check && bun run lint && bun run typecheck && bun run test && bun run build && bun audit)
    go vet ./...
    go test ./...
    ;;
  windows-deb)
    wails3 task windows:package ARCH=amd64
    wails3 task linux:create:deb
    cp bin/Tracivra-amd64-installer.exe "/out/Tracivra-$2-windows-amd64-setup.exe"
    cp bin/tracivra-desktop.deb "/out/tracivra_${2}_amd64.deb"
    ;;
  rpm)
    wails3 task linux:create:rpm
    cp bin/tracivra-desktop.rpm "/out/tracivra-$2-1.x86_64.rpm"
    ;;
  *)
    echo "unknown task: $1" >&2
    exit 2
    ;;
esac
