#!/usr/bin/env bash
# Run the official ZATCA SDK (fatoora) on every .xml file of a directory:
#
#   scripts/pilot-sdk-check.sh <xml-dir> <log-dir>
#
# writes <log-dir>/<name>.log for <xml-dir>/<name>.xml. File names must have no
# spaces (fatoora does not quote them). Called by scripts/pilot-report.sh.
#
# The SDK is ZATCA's, not part of this repository, and sits behind a terms
# page. Read it first (https://sandbox.zatca.gov.sa/downloadSDK), then either
#   PILOT_SDK_ACCEPT_TERMS=1       download the pinned release, or
#   PILOT_SDK_ZIP=/path/to.zip     use an archive you downloaded yourself.
# The archive must match PILOT_SDK_SHA256, by default the pinned R3.4.9.
#
# The invoices are checked in a container without network access. If it cannot
# run, the reason is printed on stdout and the exit status is 1.
#
# Needs: unzip, docker.
set -euo pipefail

# Keep in step with scripts/diff-validate.sh (a test compares them).
# The SDK readme requires Java >= 11 and < 15.
ZATCA_IMAGE=eclipse-temurin:11-jre
ZATCA_SDK_URL='https://sadzit.sharepoint.com/:u:/s/EXTERNALZATCA/IQDRc_tByQ-8Q781gfdRGD6ZAYfH_bceOCya9zw6_ITpvA4?e=dhtIeG&download=1'
ZATCA_SDK_SHA256=587492220afd6666d974762bdb4a7961431e841993884fc3f2a210375a55434c

cannot() { echo "$*"; exit 1; }

[ $# -eq 2 ] || { echo "usage: $0 <xml-dir> <log-dir>" >&2; exit 2; }
input="$(cd "$1" && pwd -P)"
logs="$(cd "$2" && pwd -P)"

zip="${PILOT_SDK_ZIP:-}"
[ -n "$zip" ] || [ "${PILOT_SDK_ACCEPT_TERMS:-0}" = 1 ] ||
	cannot "the SDK terms were not accepted."
[ -z "$zip" ] || [ -f "$zip" ] || cannot "PILOT_SDK_ZIP is set but there is no archive at that path."
command -v unzip >/dev/null || cannot "unzip is not installed."
command -v docker >/dev/null || cannot "Docker is not installed (the SDK runs on Java 11 to 14 in a container)."
docker info >/dev/null 2>&1 || cannot "Docker is not available (is it running?)."

work="$(mktemp -d "${TMPDIR:-/tmp}/einvoicectl-sdk.XXXXXX")"
work="$(cd "$work" && pwd -P)"
trap 'rm -rf "$work"' EXIT

if [ -z "$zip" ]; then
	zip="$work/sdk.zip"
	curl -fsSL -c "$work/cookies" -b "$work/cookies" "$ZATCA_SDK_URL" -o "$zip" ||
		cannot "the SDK download failed; download it from ZATCA and set PILOT_SDK_ZIP."
fi
sum="$(if command -v sha256sum >/dev/null; then sha256sum "$zip"; else shasum -a 256 "$zip"; fi | cut -d' ' -f1)"
[ "$sum" = "${PILOT_SDK_SHA256:-$ZATCA_SDK_SHA256}" ] ||
	cannot "the SDK archive is not the pinned release (checksum mismatch)."
unzip -q "$zip" -d "$work/zatca" || cannot "the SDK archive could not be unpacked."
sdk="$(cd "$work/zatca"/zatca-einvoicing-sdk-Java-* && pwd)" || cannot "the archive is not the ZATCA Java SDK."

# The build sees no invoice; it needs the network for the image and jq.
printf 'FROM %s\nRUN apt-get update && apt-get install -y --no-install-recommends jq\n' "$ZATCA_IMAGE" |
	docker build -q -t einvoicectl-pilot-zatca - >/dev/null 2>"$work/build.log" ||
	cannot "the Java container image could not be built."

docker run --rm --network none -v "$input:/in:ro" -v "$logs:/out" -v "$sdk:/sdk" -w /sdk \
	einvoicectl-pilot-zatca bash -c '
	bash install.sh >/dev/null
	export FATOORA_HOME=/sdk/Apps SDK_CONFIG=/sdk/Configuration/config.json
	chmod +x Apps/fatoora
	for f in /in/*.xml; do
		[ -e "$f" ] || continue
		n=$(basename "$f" .xml)
		Apps/fatoora -validate -invoice "$f" >"/out/$n.log" 2>&1 || true
	done' >"$work/run.log" 2>&1 || cannot "the SDK container failed."
