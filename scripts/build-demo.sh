#!/usr/bin/env bash
# Rebuild the demo data of the static site from the synthetic fixtures.
# The output is deterministic: generated_at is removed.
set -euo pipefail

cd "$(dirname "$0")/.."
command -v jq >/dev/null 2>&1 || { echo "FAIL: jq is required" >&2; exit 1; }

mkdir -p bin site/demo
CGO_ENABLED=0 go build -trimpath -ldflags "-X main.version=pre-release" -o bin/einvoicectl ./cmd/einvoicectl

for name in good zatca_good bad; do
	status=0
	json=$(./bin/einvoicectl check "testdata/$name.xml" --format json) || status=$?
	# 1 means findings, which the demo is there to show.
	[ "$status" -le 1 ] || { echo "FAIL: check of $name.xml exited $status" >&2; exit 1; }
	jq 'del(.generated_at)' <<<"$json" >"site/demo/$name.json"
	echo "site/demo/$name.json"
done
