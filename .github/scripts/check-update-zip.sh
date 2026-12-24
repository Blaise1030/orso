#!/usr/bin/env bash
# Checks one target's update zip before a release uploads it (auto-update F6.2): orso-<t>.app.zip matches its
# .sha256 and holds only orso.app, signed by Orso, with a stapled ticket, the release's version, the oldest macOS it
# opens on, and a program for that chip.
# The self-updater doesn't check the .sha256, the ticket or the chip. Stops at the first thing wrong. macOS only.
# Used by desktop-release.yml. Test: check-update-zip.test.sh.
# usage: check-update-zip.sh <version> <aarch64-apple-darwin|x86_64-apple-darwin> <dir with the built files>
set -euo pipefail
version=$1
t=$2
dir=$3
root=$(cd "$(dirname "$0")/../.." && pwd)
zip=orso-$t.app.zip
die() { echo "check-update-zip.sh: $*" >&2; exit 1; }

# The app's own requirement, from its source, so a zip that passes here is one the app accepts.
# The Go string expression is also a JavaScript one; if that stops being true, node or the check below fails.
go=$root/wails/updates/genuine.go
requirement=$(node -p "$(sed -n '/^const orsoSignature = /,/^$/{s/^const orsoSignature = //;p;}' "$go")") ||
  die "can't read orsoSignature from $go"
case $requirement in "=anchor apple "*) ;; *) die "can't read orsoSignature from $go" ;; esac

cd "$dir"
[ -f "$zip" ] || die "$zip is missing"
# The .sha256 must name this zip: shasum -c hashes whichever file is named inside.
[ -f "$zip.sha256" ] && [ "$(cut -d' ' -f3 "$zip.sha256")" = "$zip" ] && shasum -a 256 -c "$zip.sha256" >/dev/null ||
  die "$zip.sha256 is missing or does not match"
top=$(zipinfo -1 "$zip" | cut -d/ -f1 | sort -u) || die "$zip can't be read"
[ "$top" = orso.app ] || die "$zip must hold only orso.app, but holds: ${top//$'\n'/, }"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
unzip -q "$zip" -d "$work" || die "$zip can't be unpacked"
app=$work/orso.app
codesign --verify --deep --strict -R "$requirement" "$app" || die "the app in $zip is not signed by Orso"
xcrun stapler validate "$app" || die "the app in $zip has no stapled notarization ticket"
got=$(plutil -extract CFBundleShortVersionString raw -o - "$app/Contents/Info.plist") || die "the app in $zip has no version"
[ "$got" = "$version" ] || die "the app in $zip is version $got, not $version"
plutil -extract LSMinimumSystemVersion raw -o - "$app/Contents/Info.plist" | grep -Eqx '[0-9]+(\.[0-9]+){0,2}' ||
  die "the app in $zip doesn't say which macOS it needs"
arch=x86_64
[ "$t" = aarch64-apple-darwin ] && arch=arm64
lipo "$app/Contents/MacOS/orso" -verify_arch $arch || die "the app in $zip is not built for $arch"
echo "$zip: checksum, contents, signature, ticket, version $version, macOS and chip are right"
