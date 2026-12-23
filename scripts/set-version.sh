#!/usr/bin/env bash
# Stamps a version into the desktop app and its installers. Usage: set-version.sh 1.2.3
set -euo pipefail
cd "$(dirname "$0")/../desktop"
[[ "${1:-}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "usage: set-version.sh MAJOR.MINOR.PATCH" >&2; exit 2; }
v='[0-9]+\.[0-9]+\.[0-9]+'
sed -Ei "s/^(  version: \")$v/\1$1/" build/config.yml
sed -Ei "s/^(version: \")$v/\1$1/" build/linux/nfpm/nfpm.yaml
sed -Ei "s/((file_version|product_version|FileVersion|ProductVersion)\": \")$v/\1$1/" build/windows/info.json
sed -Ei "s/(INFO_PRODUCTVERSION \")$v/\1$1/" build/windows/nsis/wails_tools.nsh
sed -Ei "s/(name=\"io.github.vanam-san.tracivra\" version=\")$v/\1$1/" build/windows/wails.exe.manifest
sed -Ei "s/^(var version = \")$v/\1$1/" preferences.go
