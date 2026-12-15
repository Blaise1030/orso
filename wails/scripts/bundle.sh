#!/usr/bin/env bash
# Bundle the Wails desktop app like src-tauri's `tauri build --bundles app,dmg`: orso.app (Tauri's
# icon, Info.plist, ad-hoc signed) and orso-v<version>-<target>.dmg under target/wails/<target>/.
#
# Usage: wails/scripts/bundle.sh [aarch64-apple-darwin | x86_64-apple-darwin]  (default: this Mac)
# Needs Go, Node with pnpm, and Xcode's command line tools. The version is package.json's.
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
default=x86_64-apple-darwin
[ "$(uname -m)" = arm64 ] && default=aarch64-apple-darwin
target=${1:-$default}
case $target in
  aarch64-apple-darwin) goarch=arm64 arch=arm64 ;;
  x86_64-apple-darwin) goarch=amd64 arch=x86_64 ;;
  *) echo "bundle.sh: unknown target $target" >&2; exit 1 ;;
esac
version=$(node -p "require('$root/package.json').version")
out=$root/target/wails/$target
app=$out/orso.app

# The web app and the starter template are embedded at build time.
pnpm -C "$root/web" install --frozen-lockfile
pnpm -C "$root/web" build
(cd "$root/wails" && go generate ./static)

rm -rf "$out"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
(cd "$root/wails" &&
  CGO_ENABLED=1 GOOS=darwin GOARCH=$goarch CC="clang -arch $arch" MACOSX_DEPLOYMENT_TARGET=11.0 \
  CGO_LDFLAGS="-framework UniformTypeIdentifiers" \
  go build -tags desktop,production -trimpath -ldflags "-s -w -X github.com/Blaise1030/orso/wails/platform.Version=$version" \
    -o "$app/Contents/MacOS/orso" .)
cp "$root/src-tauri/icons/icon.icns" "$app/Contents/Resources/icon.icns"

# Same identifier as the Tauri app, so the Wails build replaces it rather than sitting beside it.
cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key><string>en</string>
  <key>CFBundleDisplayName</key><string>orso</string>
  <key>CFBundleExecutable</key><string>orso</string>
  <key>CFBundleIconFile</key><string>icon</string>
  <key>CFBundleIdentifier</key><string>io.github.blaise1030.orso</string>
  <key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
  <key>CFBundleName</key><string>orso</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$version</string>
  <key>CFBundleVersion</key><string>$version</string>
  <key>LSApplicationCategoryType</key><string>public.app-category.developer-tools</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSSupportsAutomaticGraphicsSwitching</key><true/>
</dict>
</plist>
PLIST
plutil -lint "$app/Contents/Info.plist" >/dev/null

# Ad-hoc signed like the Tauri app: no Apple signing secrets yet, so no notarization.
codesign --force --deep --sign - "$app"
codesign --verify --deep --strict "$app"

stage=$out/dmg
mkdir -p "$stage"
cp -R "$app" "$stage/"
ln -s /Applications "$stage/Applications"
hdiutil create -quiet -volname orso -srcfolder "$stage" -ov -format UDZO "$out/orso-v$version-$target.dmg"
rm -rf "$stage"
echo "$out/orso-v$version-$target.dmg"
