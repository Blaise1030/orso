#!/usr/bin/env bash
# Builds the macOS app (wails/scripts/bundle.sh) for one target and packages its DMG as a release
# publishes it: orso-v<version>-<t>.dmg, a versionless orso-<t>.dmg alias for the site's
# /releases/latest/download links and the in-app update check, orso-<t>.app.zip for the self-updater,
# and a .sha256 for each.
# Used by desktop-release.yml. bundle.sh reads the version from package.json, so they must match.
# usage: release-dmg.sh <version> <aarch64-apple-darwin|x86_64-apple-darwin> <out dir>
set -euo pipefail
version=$1
t=$2
out=$3
root=$(cd "$(dirname "$0")/../.." && pwd)
have=$(node -p "require('$root/package.json').version")
[ "$have" = "$version" ] || { echo "release-dmg.sh: package.json is $have, not $version" >&2; exit 1; }
"$root/wails/scripts/bundle.sh" "$t"
mkdir -p "$out"
cd "$out"
name=orso-v$version-$t.dmg
cp "$root/target/wails/$t/$name" "$name"
shasum -a 256 "$name" > "$name.sha256"
cp "$name" "orso-$t.dmg"
shasum -a 256 "orso-$t.dmg" > "orso-$t.dmg.sha256"
case $version in *-nightly.*) exit 0 ;; esac # a nightly does not update itself, so no zip
cp "$root/target/wails/$t/orso-$t.app.zip" "orso-$t.app.zip"
shasum -a 256 "orso-$t.app.zip" > "orso-$t.app.zip.sha256"
