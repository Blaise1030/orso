#!/usr/bin/env bash
# Bundle the Mac app: orso.app (the
# icon, Info.plist, signed), orso-v<version>-<target>.dmg and orso-<target>.app.zip (what the self-updater
# downloads) under target/wails/<target>/.
#
# Usage: wails/scripts/bundle.sh [aarch64-apple-darwin | x86_64-apple-darwin]  (default: this Mac)
# Needs Go, Node with pnpm, and Xcode's command line tools. The version is package.json's.
# Set SIGN_IDENTITY ("Developer ID Application: …"), NOTARY_KEY (path to the App Store Connect .p8),
# NOTARY_KEY_ID and NOTARY_ISSUER to sign and notarize; without SIGN_IDENTITY the app is ad-hoc signed.
# For local update tests only: BUNDLE_VERSION replaces package.json's version, and SKIP_NOTARIZE=1 signs with
# SIGN_IDENTITY but skips notarizing and stapling, so NOTARY_* are not needed.
set -euo pipefail

if [ -n "${SIGN_IDENTITY:-}" ] && [ "${SKIP_NOTARIZE:-}" != 1 ]; then
  : "${NOTARY_KEY:?}" "${NOTARY_KEY_ID:?}" "${NOTARY_ISSUER:?}"
fi

root=$(cd "$(dirname "$0")/../.." && pwd)
default=x86_64-apple-darwin
[ "$(uname -m)" = arm64 ] && default=aarch64-apple-darwin
target=${1:-$default}
case $target in
  aarch64-apple-darwin) goarch=arm64 arch=arm64 ;;
  x86_64-apple-darwin) goarch=amd64 arch=x86_64 ;;
  *) echo "bundle.sh: unknown target $target" >&2; exit 1 ;;
esac
version=${BUNDLE_VERSION:-$(node -p "require('$root/package.json').version")}
out=$root/target/wails/$target
# A nightly is an app of its own, so it sits beside the stable one instead of replacing it.
name=orso id=io.github.blaise1030.orso icon=icon.icns
case $version in *-nightly.*) name="orso nightly" id=$id.nightly icon=icon-nightly.icns ;; esac
app=$out/$name.app

# The web app and the starter template are embedded at build time.
pnpm -C "$root/web" install --frozen-lockfile
pnpm -C "$root/web" build
(cd "$root/wails" && go generate ./static)

rm -rf "$out"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
(cd "$root/wails" &&
  CGO_ENABLED=1 GOOS=darwin GOARCH=$goarch CC="clang -arch $arch" MACOSX_DEPLOYMENT_TARGET=13.0 \
  CGO_LDFLAGS="-framework UniformTypeIdentifiers" \
  go build -tags desktop,production -trimpath -ldflags "-s -w -X github.com/Blaise1030/orso/wails/platform.Version=$version" \
    -o "$app/Contents/MacOS/orso" .)
cp "$root/wails/build/$icon" "$app/Contents/Resources/icon.icns"

# The stable identifier is the one the old Tauri app used, so this build replaces an installed copy rather than sitting beside it.
cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key><string>en</string>
  <key>CFBundleDisplayName</key><string>$name</string>
  <key>CFBundleExecutable</key><string>orso</string>
  <key>CFBundleIconFile</key><string>icon</string>
  <key>CFBundleIdentifier</key><string>$id</string>
  <key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
  <key>CFBundleName</key><string>$name</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$version</string>
  <key>CFBundleVersion</key><string>$version</string>
  <key>LSApplicationCategoryType</key><string>public.app-category.developer-tools</string>
  <key>LSMinimumSystemVersion</key><string>13.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSSupportsAutomaticGraphicsSwitching</key><true/>
</dict>
</plist>
PLIST
plutil -lint "$app/Contents/Info.plist" >/dev/null

# Notarization requires the hardened runtime and a secure timestamp.
if [ -n "${SIGN_IDENTITY:-}" ]; then
  codesign --force --options runtime --timestamp --sign "$SIGN_IDENTITY" "$app"
else
  codesign --force --deep --sign - "$app"
fi
codesign --verify --deep --strict "$app"

# The template holds the install window's look and the Applications shortcut: see dmg-layout.sh.
dmg=$out/orso-v$version-$target.dmg
mnt=$out/mnt
hdiutil convert -quiet "$root/wails/build/dmg/template.dmg" -format UDRW -o "$out/rw.dmg"
mkdir "$mnt"
hdiutil attach -quiet -nobrowse -mountpoint "$mnt" "$out/rw.dmg"
trap 'hdiutil detach -quiet -force "$mnt"' EXIT
cp -R "$app" "$mnt/"
hdiutil detach -quiet "$mnt"
trap - EXIT
hdiutil convert -quiet "$out/rw.dmg" -format UDZO -o "$dmg"
rm -r "$out/rw.dmg" "$mnt"
if [ -n "${SIGN_IDENTITY:-}" ]; then
  codesign --timestamp --sign "$SIGN_IDENTITY" "$dmg"
fi
if [ -n "${SIGN_IDENTITY:-}" ] && [ "${SKIP_NOTARIZE:-}" != 1 ]; then
  xcrun notarytool submit "$dmg" --wait --key "$NOTARY_KEY" --key-id "$NOTARY_KEY_ID" --issuer "$NOTARY_ISSUER"
  xcrun stapler staple "$dmg"
  # Notarizing the DMG also issued a ticket for the app inside it.
  xcrun stapler staple "$app"
fi
# No resource forks or extended attributes: they add ._* entries, and the updater takes one top-level entry.
ditto -c -k --keepParent --norsrc --noextattr --noqtn --noacl "$app" "$out/orso-$target.app.zip"
echo "$dmg"
