#!/usr/bin/env bash
# Builds the installers into dist/. Needs Docker only. Usage: scripts/package.sh [VERSION]
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:-1.0.0}
mkdir -p dist
build() {
  docker build -q -t "tracivra-$1" -f "docker/$1.Dockerfile" docker
  docker run --rm -v "$PWD:/src:ro" -v "$PWD/dist:/out" \
    -v tracivra-gomod:/go/pkg/mod -v tracivra-gocache:/root/.cache/go-build \
    "tracivra-$1" bash /src/scripts/in-container.sh "$2" "$version"
}
build ubuntu windows-deb
build fedora rpm
ls -l dist
