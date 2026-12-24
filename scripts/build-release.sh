#!/usr/bin/env bash
# Build one release archive: scripts/build-release.sh <version> <os> <arch>
# writes dist/einvoicectl_<version>_<os>_<arch>.tar.gz.
set -euo pipefail

[ $# -eq 3 ] || { echo "usage: $0 <version> <os> <arch>" >&2; exit 2; }
version="$1" os="$2" arch="$3"

cd "$(dirname "$0")/.."
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT

CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
	-ldflags "-s -w -X main.version=$version" -o "$stage/einvoicectl" ./cmd/einvoicectl
cp LICENSE NOTICE README.md "$stage/"
scripts/third-party-notices.sh >"$stage/THIRD_PARTY_NOTICES"

mkdir -p dist
# COPYFILE_DISABLE keeps macOS tar from adding ._ files.
COPYFILE_DISABLE=1 tar -czf "dist/einvoicectl_${version}_${os}_${arch}.tar.gz" -C "$stage" \
	einvoicectl LICENSE NOTICE README.md THIRD_PARTY_NOTICES
