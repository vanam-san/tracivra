#!/usr/bin/env bash
# Builds the command line downloads into dist/. Needs Go and zip. Usage: scripts/cli-archives.sh 1.2.3
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:?usage: cli-archives.sh VERSION}
mkdir -p dist
dist=$PWD/dist
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
cp LICENSE THIRD_PARTY_NOTICES.txt "$stage"
for os in windows linux; do
  for arch in amd64 arm64; do
    rm -f "$stage"/tracivra "$stage"/tracivra.exe
    name="tracivra-cli-v$version-$os-$arch"
    binary=tracivra
    [[ $os == linux ]] || binary=tracivra.exe
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
      -ldflags="-s -w -X tracivra/internal/cli.version=$version" -o "$stage/$binary" ./cmd/tracivra
    if [[ $os == windows ]]; then
      (cd "$stage" && zip -q "$dist/$name.zip" ./*)
    else
      tar -czf "$dist/$name.tar.gz" -C "$stage" .
    fi
  done
done
