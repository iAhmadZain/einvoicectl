#!/usr/bin/env bash
# Print the licences of everything compiled into the release binaries: the Go
# standard library and every module linked for any release target.
set -euo pipefail

cd "$(dirname "$0")/.."
export LC_ALL=C CGO_ENABLED=0

goroot="$(go env GOROOT)"
# Homebrew keeps Go's LICENSE one level above GOROOT.
golicense="$goroot/LICENSE"
[ -f "$golicense" ] || golicense="$goroot/../LICENSE"
[ -f "$golicense" ] || { echo "third-party-notices: Go LICENSE not found" >&2; exit 1; }

go mod download

# Assigned first so that a failing go command stops the script.
modules="$(for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
	GOOS="${target%/*}" GOARCH="${target#*/}" go list -deps \
		-f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' \
		./cmd/einvoicectl
done)"
modules="$(printf '%s\n' "$modules" | sort -u)"

section() { printf '\n%s\n%s\n' "================================================================" "$1"; }

echo "Third-party software in einvoicectl release binaries."
section "Go standard library and runtime ($(go env GOVERSION))"
echo
cat "$golicense"

while IFS='|' read -r path version dir; do
	[ -n "$path" ] || continue
	section "$path $version"
	found=0
	while IFS= read -r file; do
		printf '\n--- %s ---\n\n' "${file#"$dir"/}"
		cat "$file"
		case "${file##*/}" in LICEN* | COPYING*) found=1 ;; esac
	done < <(find "$dir" -type f \( -iname 'LICEN[CS]E*' -o -iname 'COPYING*' -o -iname 'NOTICE*' -o -iname 'PATENTS' \) ! -name '*.go' | sort)
	[ "$found" = 1 ] || { echo "third-party-notices: no licence file in $path $version" >&2; exit 1; }
done <<<"$modules"
