#!/usr/bin/env bash
# Pilot report for a directory of invoices, built on this machine only:
#
#   scripts/pilot-report.sh <dir> [--profile auto|en16931|zatca]
#                           [--client-label LABEL] [--out DIR]
#
# Writes pilot-report.md and pilot-findings.csv (both anonymised: no file names
# and no invoice values) and PRIVATE-invoice-index.csv (file names; never send
# it) into --out, default ./pilot-out.
#
# The official ZATCA SDK result is added only if PILOT_SDK_ACCEPT_TERMS=1 or
# PILOT_SDK_ZIP is set; see scripts/pilot-sdk-check.sh and docs/pilot-terms.md.
#
# Needs: bash, python3, and go unless EINVOICECTL names a built binary.
set -euo pipefail

scripts="$(cd "$(dirname "$0")" && pwd)"

usage() {
	echo "usage: $0 <dir> [--profile auto|en16931|zatca] [--client-label LABEL] [--out DIR]" >&2
	exit 2
}

dir="" profile=auto label="" out=pilot-out
while [ $# -gt 0 ]; do
	case "$1" in
	--profile) [ $# -ge 2 ] || usage; profile="$2"; shift 2 ;;
	--client-label) [ $# -ge 2 ] || usage; label="$2"; shift 2 ;;
	--out) [ $# -ge 2 ] || usage; out="$2"; shift 2 ;;
	-*) usage ;;
	*) [ -z "$dir" ] || usage; dir="$1"; shift ;;
	esac
done
[ -n "$dir" ] || usage

# Client data: readable by this user only.
umask 077
work="$(mktemp -d "${TMPDIR:-/tmp}/einvoicectl-pilot.XXXXXX")"
work="$(cd "$work" && pwd -P)"
trap 'rm -rf "$work"' EXIT
mkdir "$work/stage" "$work/sdk-logs"

bin="${EINVOICECTL:-}"
if [ -z "$bin" ]; then
	bin="$work/einvoicectl"
	(cd "$scripts/.." && CGO_ENABLED=0 go build -trimpath -o "$bin" ./cmd/einvoicectl)
fi

# 1 means findings, which is what the report is for.
status=0
"$bin" batch "$dir" --profile "$profile" --format jsonl >"$work/batch.jsonl" || status=$?
[ "$status" -le 1 ] || exit "$status"
"$bin" rules --json >"$work/rules.json"

sdk_note=""
if [ "${PILOT_SDK_ACCEPT_TERMS:-0}" != 1 ] && [ -z "${PILOT_SDK_ZIP:-}" ]; then
	echo "the operator did not enable it: the SDK is used only after its terms are accepted (PILOT_SDK_ACCEPT_TERMS=1 or PILOT_SDK_ZIP)." >"$work/sdk-note"
	sdk_note="$work/sdk-note"
else
	python3 "$scripts/pilot_report.py" stage --work "$work" --dir "$dir"
	if ! "$scripts/pilot-sdk-check.sh" "$work/stage" "$work/sdk-logs" >"$work/sdk-note"; then
		sdk_note="$work/sdk-note"
		echo "pilot-report: ZATCA SDK not run: $(cat "$work/sdk-note")" >&2
	fi
fi

mkdir -p "$out"
python3 "$scripts/pilot_report.py" report --work "$work" --out "$out" \
	--client-label "$label" ${sdk_note:+--sdk-note "$sdk_note"}
echo "wrote $out/pilot-report.md and $out/pilot-findings.csv"
echo "keep $out/PRIVATE-invoice-index.csv to yourself: it holds the file names"
