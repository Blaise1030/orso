#!/usr/bin/env bash
# Tests check-update-zip.sh (auto-update F6.2). Needs a Mac with Go and Node; run by ci.yml's daemon job.
# Each case has one thing wrong. No app signed by Orso exists here, so past the signature check a fake
# codesign stands in, and past the ticket check a fake xcrun. The checks being tested use Apple's real tools.
# usage: .github/scripts/check-update-zip.test.sh
set -euo pipefail
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
t=aarch64-apple-darwin
zip=orso-$t.app.zip
fails=0

# The requirement as Go compiles it, to compare with what check-update-zip.sh reads from the source.
mkdir "$work/go"
{ echo 'package main'; sed -n '/^const orsoSignature = /,/^$/p' wails/updates/genuine.go; } > "$work/go/genuine.go"
printf 'package main\n\nfunc main() { print(orsoSignature) }\n' > "$work/go/main.go"
go run "$work/go/genuine.go" "$work/go/main.go" 2> "$work/requirement"

# Fake codesign: says "signed by Orso" when asked for exactly the app's requirement and the app is unaltered.
mkdir "$work/signed" "$work/stapled"
cat > "$work/signed/codesign" <<FAKE
#!/bin/bash
[ "\$1 \$2 \$3 \$4" = "--verify --deep --strict -R" ] || { echo "fake codesign: unexpected \$*"; exit 1; }
[ "\$5" = "\$(cat "$work/requirement")" ] || { echo "fake codesign: not genuine.go's requirement: \$5"; exit 1; }
exec /usr/bin/codesign --verify --deep --strict "\$6"
FAKE
# Fake xcrun: says a ticket is stapled.
cat > "$work/stapled/xcrun" <<'FAKE'
#!/bin/bash
[ "$1 $2" = "stapler validate" ] && [ -d "$3/Contents" ]
FAKE
chmod +x "$work/signed/codesign" "$work/stapled/xcrun"

# A tiny ad-hoc signed orso.app 1.2.3, zipped as bundle.sh does.
app=$work/orso.app
mkdir -p "$app/Contents/MacOS" "$work/good"
echo 'int main(void) { return 0; }' | clang -arch arm64 -x c - -o "$app/Contents/MacOS/orso"
plutil -create xml1 "$app/Contents/Info.plist"
plutil -insert CFBundleExecutable -string orso "$app/Contents/Info.plist"
plutil -insert CFBundleIdentifier -string io.github.blaise1030.orso "$app/Contents/Info.plist"
plutil -insert CFBundleShortVersionString -string 1.2.3 "$app/Contents/Info.plist"
plutil -insert LSMinimumSystemVersion -string 11.0 "$app/Contents/Info.plist"
codesign --force --sign - "$app" 2>/dev/null
codesign --verify --deep --strict "$app"
ditto -c -k --keepParent --norsrc --noextattr --noqtn --noacl "$app" "$work/good/$zip"
sum() { (cd "$1" && shasum -a 256 "$zip" > "$zip.sha256"); }
sum "$work/good"

# expect <case> <fakes, as PATH folders> <version> <dir> [<text the output must hold>...]; no text: it must pass
expect() {
  local name=$1 fakes=$2 version=$3 dir=$4 out code=0 want
  shift 4
  out=$(PATH=$fakes:$PATH .github/scripts/check-update-zip.sh "$version" "$t" "$dir" 2>&1) || code=$?
  if [ $# -eq 0 ] && [ $code -ne 0 ]; then
    echo "FAIL $name: exit $code, want 0: $out"; fails=$((fails + 1)); return
  fi
  if [ $# -gt 0 ] && [ $code -eq 0 ]; then
    echo "FAIL $name: exit 0, want a failure"; fails=$((fails + 1)); return
  fi
  for want in "$@"; do
    case $out in
      *"$want"*) ;;
      *) echo "FAIL $name: no '$want' in: $out"; fails=$((fails + 1)); return ;;
    esac
  done
  echo "PASS $name"
}
both=$work/signed:$work/stapled

expect "good zip (fake codesign, fake stapler)" "$both" 1.2.3 "$work/good"

mkdir "$work/empty"
expect "missing zip" "$both" 1.2.3 "$work/empty" "$zip is missing"

cp -R "$work/good" "$work/badsum"
echo "$(printf '0%.0s' {1..64})  $zip" > "$work/badsum/$zip.sha256"
expect "bad checksum" "$both" 1.2.3 "$work/badsum" "$zip.sha256 is missing or does not match"

cp -R "$work/good" "$work/extra"
echo hi > "$work/notes.txt"
(cd "$work" && zip -q "extra/$zip" notes.txt)
sum "$work/extra"
expect "extra top-level file" "$both" 1.2.3 "$work/extra" "must hold only orso.app" notes.txt

# The second text is codesign's own: the app is intact, and only the requirement refuses it.
expect "not signed by Orso (real codesign)" "$work/stapled" 1.2.3 "$work/good" \
  "is not signed by Orso" "failed to satisfy specified code requirement"

expect "no stapled ticket (fake codesign, real stapler)" "$work/signed" 1.2.3 "$work/good" \
  "has no stapled notarization ticket" "does not have a ticket stapled to it"

expect "wrong version (fake codesign, fake stapler)" "$both" 1.2.4 "$work/good" "is version 1.2.3, not 1.2.4"

# altered <case> <text>: $app was changed; sign and zip it again, and expect that text.
altered() {
  codesign --force --sign - "$app" 2>/dev/null
  rm -rf "$work/altered" && mkdir "$work/altered"
  ditto -c -k --keepParent --norsrc --noextattr --noqtn --noacl "$app" "$work/altered/$zip"
  sum "$work/altered"
  expect "$1" "$both" 1.2.3 "$work/altered" "$2"
}
plutil -remove LSMinimumSystemVersion "$app/Contents/Info.plist"
altered "no oldest macOS (fake codesign, fake stapler)" "doesn't say which macOS it needs"
plutil -insert LSMinimumSystemVersion -string 11.0 "$app/Contents/Info.plist"
echo 'int main(void) { return 0; }' | clang -arch x86_64 -x c - -o "$app/Contents/MacOS/orso"
altered "the other chip's app (fake codesign, fake stapler)" "is not built for arm64"

echo "== $fails failed"
[ "$fails" -eq 0 ]
