#!/usr/bin/env bash
# Build from a private staging tree so embedded launchers always match this checkout.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
out=${1:-"$root/tb-setup"}
case "$out" in /*) ;; *) out="$PWD/$out" ;; esac
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp -R "$root/tui/." "$tmp/"
cp "$root/install.sh" "$root/install.ps1" "$root/thoughtbox-onboarding.json" "$tmp/internal/desk/assets/"
cd "$tmp"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${TUI_VERSION:-dev}" -o "$out" ./cmd/tb-setup
