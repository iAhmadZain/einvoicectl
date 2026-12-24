#!/usr/bin/env bash
# Cold install: build in a fresh golang container with an empty module cache,
# check the good fixture, then run the release image with no network.
#
# "go install github.com/iAhmadZain/einvoicectl/cmd/einvoicectl@<version>" is
# deferred until the repository is public.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
limit=120
builder=golang:1.27
image=einvoicectl:cold-check

if ! command -v docker >/dev/null 2>&1 || ! docker info >/dev/null 2>&1; then
	echo "SKIPPED: docker is not available; no cold-install check ran"
	exit 0
fi
command -v jq >/dev/null 2>&1 || { echo "FAIL: jq is required" >&2; exit 1; }

# The image download is not part of the install time.
docker image inspect "$builder" >/dev/null 2>&1 || docker pull -q "$builder" >/dev/null

start=$(date +%s)
json=$(docker run --rm \
	-e GOMODCACHE=/tmp/gomodcache -e GOCACHE=/tmp/gocache -e GOBIN=/tmp/bin \
	-v "$root":/src:ro -v "$root/testdata":/fixtures:ro -w /src "$builder" \
	sh -ec 'go install ./cmd/einvoicectl >&2; /tmp/bin/einvoicectl check /fixtures/good.xml --format json')
elapsed=$(($(date +%s) - start))

jq -e '.summary.errors == 0' >/dev/null <<<"$json" || { echo "FAIL: good.xml has errors" >&2; exit 1; }
[ "$elapsed" -lt "$limit" ] || { echo "FAIL: cold install took ${elapsed}s (limit ${limit}s)" >&2; exit 1; }
echo "PASS: cold install and check in ${elapsed}s (limit ${limit}s)"

docker build -q -t "$image" "$root" >/dev/null
offline() { docker run --rm --network=none -v "$root/testdata":/fixtures:ro "$image" "$@"; }

offline check /fixtures/good.xml --format json | jq -e '.summary.errors == 0 and .version == "0.0.1"' >/dev/null ||
	{ echo "FAIL: image check of good.xml" >&2; exit 1; }
status=0
offline check /fixtures/bad.xml >/dev/null || status=$?
[ "$status" -eq 1 ] || { echo "FAIL: image check of bad.xml exited $status, want 1" >&2; exit 1; }
echo "PASS: image runs with --network=none (good.xml clean, bad.xml exit 1)"
