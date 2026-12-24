#!/usr/bin/env bash
# Differential check: einvoicectl against the official validators, on the
# official fixtures. Everything third-party is fetched into a temporary
# directory and removed afterwards; only rule IDs, file names and counts are
# written to docs/.
#
# Needs: bash, git, curl, unzip, go, python3, docker.
#
# The ZATCA SDK sits behind a terms page. Read it first
# (https://sandbox.zatca.gov.sa/downloadSDK), then either
#   ZATCA_ACCEPT_TERMS=1 scripts/diff-validate.sh
# or point at an archive you downloaded yourself:
#   ZATCA_SDK_ZIP=/path/to/zatca-einvoicing-sdk-Java-238-R3.4.9.zip scripts/diff-validate.sh
# Without either, the ZATCA half is skipped and the report says so.
#
# KEEP_WORK=1 keeps the temporary directory for inspection.
set -euo pipefail

repo="$(cd "$(dirname "$0")/.." && pwd)"

EN_REPO=https://github.com/ConnectingEurope/eInvoicing-EN16931
EN_TAG=validation-1.3.17
EN_COMMIT=d0dea7300c2ad60d50af4a4f31e122fdbf7c0ed3
MAVEN=https://repo1.maven.org/maven2
SAXON_IMAGE=eclipse-temurin:21-jre
# The SDK readme requires Java >= 11 and < 15.
ZATCA_IMAGE=eclipse-temurin:11-jre
ZATCA_SDK_URL='https://sadzit.sharepoint.com/:u:/s/EXTERNALZATCA/IQDRc_tByQ-8Q781gfdRGD6ZAYfH_bceOCya9zw6_ITpvA4?e=dhtIeG&download=1'
ZATCA_SDK_SHA256=587492220afd6666d974762bdb4a7961431e841993884fc3f2a210375a55434c

die() { echo "diff-validate: $*" >&2; exit 1; }

for tool in git curl unzip go python3 docker; do
	command -v "$tool" >/dev/null || die "$tool is required"
done
docker info >/dev/null 2>&1 || die "Docker is not available: the official validators cannot run, so nothing was compared"

sha256() {
	if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1
}

fetch_jar() { # path-under-maven sha256
	local out="$work/lib/${1##*/}"
	curl -fsSL "$MAVEN/$1" -o "$out"
	[ "$(sha256 "$out")" = "$2" ] || die "checksum mismatch for ${1##*/}"
}

work="$(mktemp -d "${TMPDIR:-/tmp}/einvoicectl-diff.XXXXXX")"
work="$(cd "$work" && pwd -P)"
cleanup() {
	if [ "${KEEP_WORK:-0}" = 1 ]; then echo "work directory kept: $work"; else rm -rf "$work"; fi
}
trap cleanup EXIT
mkdir -p "$work/lib" "$work/en-in" "$work/en-out" "$work/zatca-in" "$work/zatca-out"

echo "== build einvoicectl"
(cd "$repo" && CGO_ENABLED=0 go build -trimpath -o "$work/einvoicectl" ./cmd/einvoicectl)

echo "== fetch EN 16931 $EN_TAG"
git -c advice.detachedHead=false clone -q --depth 1 --branch "$EN_TAG" "$EN_REPO" "$work/en"
[ "$(git -C "$work/en" rev-parse HEAD)" = "$EN_COMMIT" ] || die "$EN_TAG is not commit $EN_COMMIT"

fetch_jar net/sf/saxon/Saxon-HE/12.9/Saxon-HE-12.9.jar \
	8f3a9216a537367132293eacbba9df062eace8f8b16a184af59e2e4839d4cd41
fetch_jar org/xmlresolver/xmlresolver/5.3.3/xmlresolver-5.3.3.jar \
	1fe4d5b92f708dcdb82dbce12919e0171e6b5ca62c6dca6220483625098feb5f
fetch_jar org/xmlresolver/xmlresolver/5.3.3/xmlresolver-5.3.3-data.jar \
	b0c487ad2f3e558be8d829c916d2458d10aca6a5bafa7a4d0524b70845e48a5c

sdk=""
zip="${ZATCA_SDK_ZIP:-}"
if [ -z "$zip" ] && [ "${ZATCA_ACCEPT_TERMS:-0}" = 1 ]; then
	echo "== fetch ZATCA SDK"
	zip="$work/zatca-sdk.zip"
	curl -fsSL -c "$work/cookies" -b "$work/cookies" "$ZATCA_SDK_URL" -o "$zip"
fi
if [ -n "$zip" ]; then
	[ "$(sha256 "$zip")" = "$ZATCA_SDK_SHA256" ] || die "ZATCA SDK archive is not the pinned release (R3.4.9)"
	unzip -q "$zip" -d "$work/zatca"
	sdk="$(cd "$work/zatca"/zatca-einvoicing-sdk-Java-* && pwd)"
else
	echo "== ZATCA SDK not provided: skipping the ZATCA samples"
fi

echo "== prepare fixtures"
python3 "$repo/scripts/diff_report.py" prepare --work "$work" ${sdk:+--sdk "$sdk"}

echo "== official EN 16931 XSLT (Saxon-HE, $SAXON_IMAGE)"
docker run --rm --network none -v "$work:/w" "$SAXON_IMAGE" bash -c '
	cp=/w/lib/Saxon-HE-12.9.jar:/w/lib/xmlresolver-5.3.3.jar:/w/lib/xmlresolver-5.3.3-data.jar
	# A failing transform leaves no output; the report counts it.
	java -cp "$cp" net.sf.saxon.Transform -s:/w/en-in -o:/w/en-out \
		-xsl:/w/en/ubl/xslt/EN16931-UBL-validation.xslt 2>/w/saxon.log || true'

if [ -n "$sdk" ]; then
	echo "== official ZATCA SDK (fatoora, $ZATCA_IMAGE)"
	printf 'FROM %s\nRUN apt-get update && apt-get install -y --no-install-recommends jq\n' "$ZATCA_IMAGE" |
		docker build -q -t einvoicectl-diff-zatca - >/dev/null
	docker run --rm --network none -v "$work:/w" -v "$sdk:/sdk" -w /sdk einvoicectl-diff-zatca bash -c '
		bash install.sh >/dev/null
		export FATOORA_HOME=/sdk/Apps SDK_CONFIG=/sdk/Configuration/config.json
		chmod +x Apps/fatoora
		for f in /w/zatca-in/*.xml; do
			n=$(basename "$f" .xml)
			Apps/fatoora -validate -invoice "$f" >"/w/zatca-out/$n.log" 2>&1 || true
		done'
fi

echo "== run einvoicectl and compare"
python3 "$repo/scripts/diff_report.py" report --work "$work" \
	--doc "$repo/docs/differential.md" --table "$repo/docs/differential-fixtures.tsv"
