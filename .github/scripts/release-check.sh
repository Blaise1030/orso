#!/usr/bin/env bash
# Local proof of a release, since release.yml has no dry run: runs the release's own build scripts
# for every target into target/release-check/dist, then checks what a published release must hold.
#   F1.1 the 4 DMGs, built from wails/, and no orso-go-* asset
#   F1.3 each DMG's app: bundle id io.github.blaise1030.orso, name orso
#   F3.1 the 8 CLI tarballs and their .sha256, each holding the Go orso binary for its target
#   F3.2 scripts/install.sh, pointed at the local files, installs an orso that prints the version
#   F3.3 homebrew-formula.sh points at those tarballs and checksums
#   auto-update F6.1 (docs/specs/2026-12-24-auto-update.md; every other F-number
#        here is from 2026-12-15-remove-rust.md):
#        each Mac target's orso-<target>.app.zip and .sha256, holding only a validly signed orso.app
#   and the workflows: no Rust or Tauri, DMG upload needs the Go build, e2e runs the Linux Go binary.
# F3.2 runs on this machine's own target: Linux x86_64 needs a Linux host (or Docker).
# usage: .github/scripts/release-check.sh [--no-build]   (macOS; --no-build checks an earlier build)
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"
version=$(node -p "require('./package.json').version")
dist=$root/target/release-check/dist
macs="aarch64-apple-darwin x86_64-apple-darwin"
targets="$macs x86_64-unknown-linux-gnu aarch64-unknown-linux-gnu"
fails=0
pass() { echo "PASS $*"; }
fail() { echo "FAIL $*"; fails=$((fails + 1)); }

if [ "${1:-}" != --no-build ]; then
  rm -rf "$dist"
  pnpm -C web install --frozen-lockfile
  pnpm -C web build
  # shellcheck disable=SC2086
  .github/scripts/release-cli.sh "$version" "$dist" $targets
  for t in $macs; do .github/scripts/release-dmg.sh "$version" "$t" "$dist"; done
fi
mkdir -p "$dist"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

echo "== assets in $dist (v$version)"
ls "$dist"

# A Go binary built from this repo's wails/ module (go version -m reads its embedded build info).
from_wails() { go version -m "$1" 2>/dev/null | grep -q "mod[[:space:]]*github.com/Blaise1030/orso/wails[[:space:]]"; }

# F1.1 and F1.3
stray=$(cd "$dist" && ls | grep '^orso-go-' || true)
[ -z "$stray" ] && pass "F1.1 no orso-go-* asset" || fail "F1.1 orso-go-* assets: $stray"
# Each .sha256 names its own asset (shasum -c hashes the file named inside) and matches it.
sha_ok() { (cd "$dist" && [ "$(cut -d' ' -f3 "$1.sha256")" = "$1" ] && shasum -a 256 -c "$1.sha256" >/dev/null); }
for t in $macs; do
  for f in "orso-v$version-$t.dmg" "orso-$t.dmg"; do
    [ -f "$dist/$f" ] || { fail "F1.1 missing $f"; continue; }
    sha_ok "$f" && pass "F1.1 $f.sha256 matches" || fail "F1.1 $f.sha256"
  done
  [ -f "$dist/orso-$t.dmg" ] || continue
  mnt=$work/mnt-$t
  mkdir "$mnt"
  hdiutil attach -quiet -nobrowse -readonly -mountpoint "$mnt" "$dist/orso-$t.dmg"
  plist=$mnt/orso.app/Contents/Info.plist
  id=$(plutil -extract CFBundleIdentifier raw "$plist")
  name=$(plutil -extract CFBundleName raw "$plist")
  ver=$(plutil -extract CFBundleShortVersionString raw "$plist")
  [ "$id" = io.github.blaise1030.orso ] && [ "$name" = orso ] && [ "$ver" = "$version" ] &&
    pass "F1.3 $t: $id, $name, $ver" || fail "F1.3 $t: id=$id name=$name version=$ver"
  bin=$mnt/orso.app/Contents/MacOS/orso
  arch=${t%%-*}
  [ "$arch" = aarch64 ] && arch=arm64
  from_wails "$bin" && [ "$(file -b "$bin")" = "Mach-O 64-bit executable $arch" ] &&
    pass "F1.1 $t app is the Go app ($arch)" || fail "F1.1 $t app: $(file -b "$bin")"
  hdiutil detach -quiet "$mnt"
done

# auto-update F6.1. The updater refuses a zip with a second top-level entry, such as __MACOSX.
for t in $macs; do
  f=orso-$t.app.zip
  [ -f "$dist/$f" ] || { fail "auto-update F6.1 missing $f"; continue; }
  sha_ok "$f" && pass "auto-update F6.1 $f.sha256 matches" || fail "auto-update F6.1 $f.sha256"
  top=$(zipinfo -1 "$dist/$f" | cut -d/ -f1 | sort -u)
  [ "$top" = orso.app ] && pass "auto-update F6.1 $f holds only orso.app" || { fail "auto-update F6.1 $f holds: $top"; continue; }
  x=$work/x-$f
  mkdir "$x"
  unzip -q "$dist/$f" -d "$x"
  plist=$x/orso.app/Contents/Info.plist
  id=$(plutil -extract CFBundleIdentifier raw "$plist")
  ver=$(plutil -extract CFBundleShortVersionString raw "$plist")
  [ "$id" = io.github.blaise1030.orso ] && [ "$ver" = "$version" ] &&
    pass "auto-update F6.1 $t: $id, $ver" || fail "auto-update F6.1 $t: id=$id version=$ver"
  codesign --verify --deep --strict "$x/orso.app" &&
    pass "auto-update F6.1 $t app signature verifies" || fail "auto-update F6.1 $t app signature"
done

# F3.1
for t in $targets; do
  case $t in
    aarch64-apple-darwin) want="Mach-O 64-bit executable arm64" ;;
    x86_64-apple-darwin) want="Mach-O 64-bit executable x86_64" ;;
    x86_64-unknown-linux-gnu) want="ELF 64-bit LSB executable, x86-64" ;;
    aarch64-unknown-linux-gnu) want="ELF 64-bit LSB executable, ARM aarch64" ;;
  esac
  for f in "orso-v$version-$t.tar.gz" "orso-$t.tar.gz"; do
    [ -f "$dist/$f" ] || { fail "F3.1 missing $f"; continue; }
    sha_ok "$f" && pass "F3.1 $f.sha256 matches" || fail "F3.1 $f.sha256"
    x=$work/x-$f
    mkdir "$x"
    tar -xzf "$dist/$f" -C "$x"
    bin=$x/orso-v$version-$t/orso
    from_wails "$bin" && file -b "$bin" | grep -q "^$want" && pass "F3.1 $f: Go orso, $want" || fail "F3.1 $f: $(file -b "$bin" 2>&1)"
  done
done

# F3.2: install.sh from the local files, on this machine's target.
host=x86_64-apple-darwin
[ "$(uname -m)" = arm64 ] && host=aarch64-apple-darwin
ORSO_BASE_URL="file://$dist" ORSO_VERSION=$version ORSO_INSTALL_DIR=$work/bin sh scripts/install.sh || true
got=$("$work/bin/orso" --version 2>&1 || true)
# from_wails: a fallback to the published release would install another build.
[ "$got" = "orso $version" ] && from_wails "$work/bin/orso" && pass "F3.2 install.sh ($host): $got" || fail "F3.2 install.sh ($host): '$got'"
"$work/bin/orso" --help 2>/dev/null | grep -q "Usage:" && pass "F3.2 orso --help prints Usage: (the Homebrew formula's test)" || fail "F3.2 orso --help has no Usage:"

# F3.3
.github/scripts/homebrew-formula.sh "$version" "$dist" > "$work/orso.rb" || fail "F3.3 homebrew-formula.sh failed"
ruby -c "$work/orso.rb" >/dev/null && pass "F3.3 formula parses" || fail "F3.3 formula does not parse"
for t in $targets; do
  url="https://github.com/Blaise1030/CMS/releases/download/v$version/orso-v$version-$t.tar.gz"
  sha=$(cut -d' ' -f1 "$dist/orso-v$version-$t.tar.gz.sha256" 2>/dev/null || true)
  [ -n "$sha" ] && grep -A1 -F "url \"$url\"" "$work/orso.rb" | grep -q "sha256 \"$sha\"" && pass "F3.3 formula $t" || fail "F3.3 formula $t"
done

# The workflows, read as YAML.
ruby -ryaml -e '
  fails = 0
  check = ->(ok, what) { puts "#{ok ? "PASS" : "FAIL"} #{what}"; fails += 1 unless ok }
  d = YAML.load_file(".github/workflows/desktop-release.yml")["jobs"]
  r = YAML.load_file(".github/workflows/release.yml")["jobs"]
  check[d.keys.sort == %w[build-go upload], "F1.1 desktop-release has only the Go build and the upload (#{d.keys.join(", ")})"]
  check[Array(d["upload"]["needs"]) == ["build-go"] && d["upload"]["if"].nil?, "F1.1 upload needs build-go and fails when it fails"]
  check[d["build-go"]["steps"].any? { |s| s["run"].to_s.include?(".github/scripts/release-dmg.sh") }, "F1.1 build-go runs release-dmg.sh"]
  steps = d["build-go"]["steps"]
  at = ->(text) { steps.index { |s| "#{s["run"]} #{s["uses"]}".include?(text) } }
  zip = at[".github/scripts/check-update-zip.sh "]
  check[zip && zip.between?(at["release-dmg.sh"], at["actions/upload-artifact"]) && (steps[zip].keys & %w[if continue-on-error]).empty?,
        "auto-update F6.2 build-go checks every update zip after the build and before the upload"]
  check[!File.read(".github/workflows/release.yml").match?(/rust/i), "F3.1 release.yml has no Rust"]
  check[!File.read(".github/workflows/desktop-release.yml").match?(/tauri|orso-go-/i), "F1.1 desktop-release.yml names no Tauri or orso-go- asset"]
  tap = r["publish"]["steps"].map { |s| s["run"].to_s }.find { |run| run.include?("homebrew-formula.sh") }.to_s
  check[tap.include?("git@github.com:Blaise1030/homebrew-tap.git tap") && tap.include?(%(homebrew-formula.sh "$VERSION" dist > tap/Formula/orso.rb)) && tap.include?("git push"),
        "F3.3 publish writes the formula for the release assets to homebrew-tap Formula/orso.rb"]
  check[r["build"]["steps"].any? { |s| s["run"].to_s.include?(".github/scripts/release-cli.sh") }, "F3.1 release build runs release-cli.sh"]
  e = r["e2e"]
  dl = e["steps"].find { |s| s["uses"].to_s.start_with?("actions/download-artifact") }
  check[Array(e["needs"]).include?("build") && dl && dl["with"]["name"] == "cli", "F3.4 e2e takes the build job binaries"]
  check[e["steps"].any? { |s| s["run"].to_s.include?("orso-v$VERSION-x86_64-unknown-linux-gnu.tar.gz") } && e["runs-on"] == "ubuntu-latest", "F3.4 e2e runs the Linux x86_64 tarball binary"]
  check[e.dig("env", "ORSO_BIN") == "bin/orso", "F3.4 e2e starts bin/orso (ORSO_BIN)"]
  check[e["steps"].last["run"] == "pnpm -C e2e e2e --shard=${{ matrix.shard }}/4" && e["strategy"]["matrix"]["shard"] == [1, 2, 3, 4],
        "F3.4 e2e runs the full suite in 4 shards"]
  check[!e.key?("continue-on-error") && e["steps"].none? { |s| s.key?("continue-on-error") } && e["if"] == "needs.check.outputs.release == " + 39.chr + "true" + 39.chr,
        "F3.4 e2e can fail the release, and skips only when there is nothing to release"]
  check[Array(r["publish"]["needs"]).include?("e2e"), "F3.4 publish waits for e2e"]
  check[Array(r["publish"]["needs"]).include?("desktop") && r["desktop"]["with"]["attach"] == false && !Array(r["desktop"]["needs"]).include?("publish"),
        "publish waits for the Mac app and uploads it with everything else"]
  exit(fails == 0 ? 0 : 1)
' || fails=$((fails + 1))

echo "== $fails failed"
[ "$fails" -eq 0 ]
