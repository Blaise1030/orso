#!/usr/bin/env bash
# Builds the orso CLI (wails/cmd/orso, with the web app embedded) for each target and packages it as
# a release publishes it: orso-v<version>-<t>.tar.gz (orso, README.md, CHANGELOG.md), a versionless
# orso-<t>.tar.gz alias for the site's /releases/latest/download links, and a .sha256 for each.
# Pure Go (CGO_ENABLED=0), so one machine cross-builds every target. Used by release.yml.
# usage: release-cli.sh <version> <out dir> <target>...   (after `pnpm -C web build`)
set -euo pipefail
version=$1
out=$2
shift 2
root=$(cd "$(dirname "$0")/../.." && pwd)
# go generate treats a missing web/dist as optional; a release must not ship without the UI.
[ -f "$root/web/dist/index.html" ] || { echo "release-cli.sh: build the web app first (pnpm -C web build)" >&2; exit 1; }
(cd "$root/wails" && go generate ./static)
mkdir -p "$out"
out=$(cd "$out" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

for t in "$@"; do
  case $t in
    aarch64-apple-darwin) os=darwin arch=arm64 ;;
    x86_64-apple-darwin) os=darwin arch=amd64 ;;
    x86_64-unknown-linux-gnu) os=linux arch=amd64 ;;
    aarch64-unknown-linux-gnu) os=linux arch=arm64 ;;
    *) echo "release-cli.sh: unknown target $t" >&2; exit 1 ;;
  esac
  name=orso-v$version-$t
  mkdir "$work/$name"
  (cd "$root/wails" && CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
    -ldflags "-s -w -X github.com/Blaise1030/orso/wails/platform.Version=$version" -o "$work/$name/orso" ./cmd/orso)
  cp "$root/README.md" "$root/CHANGELOG.md" "$work/$name/"
  tar -czf "$out/$name.tar.gz" -C "$work" "$name"
  cd "$out"
  shasum -a 256 "$name.tar.gz" > "$name.tar.gz.sha256"
  cp "$name.tar.gz" "orso-$t.tar.gz"
  shasum -a 256 "orso-$t.tar.gz" > "orso-$t.tar.gz.sha256"
  cd - >/dev/null
done
