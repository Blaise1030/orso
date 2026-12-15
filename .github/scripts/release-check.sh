#!/usr/bin/env bash
# Local proof of a release, since release.yml has no dry run: runs the release's own build scripts
# for every target into target/release-check/dist, then checks what a published release must hold.
#   F1.1 the 4 DMGs, built from wails/, and no orso-go-* asset
#   F1.3 each DMG's app: bundle id io.github.blaise1030.orso, name orso
#   F3.1 the 8 CLI tarballs and their .sha256, each holding the Go orso binary for its target
#   F3.2 scripts/install.sh, pointed at the local files, installs an orso that prints the version
#   F3.3 homebrew-formula.sh points at those tarballs and checksums
#   and the workflows: no cargo or Tauri, DMG upload needs the Go build, e2e runs the Linux Go binary.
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
for t in $macs; do
  for f in "orso-v$version-$t.dmg" "orso-$t.dmg"; do
    [ -f "$dist/$f" ] || { fail "F1.1 missing $f"; continue; }
    (cd "$dist" && shasum -a 256 -c "$f.sha256" >/dev/null) && pass "F1.1 $f.sha256 matches" || fail "F1.1 $f.sha256"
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
  from_wails "$bin" && file "$bin" | grep -q "$arch" && pass "F1.1 $t app is the Go app ($arch)" || fail "F1.1 $t app: $(file -b "$bin")"
  hdiutil detach -quiet "$mnt"
done

# F3.1
for t in $targets; do
  for f in "orso-v$version-$t.tar.gz" "orso-$t.tar.gz"; do
    [ -f "$dist/$f" ] || { fail "F3.1 missing $f"; continue; }
    (cd "$dist" && shasum -a 256 -c "$f.sha256" >/dev/null) && pass "F3.1 $f.sha256 matches" || fail "F3.1 $f.sha256"
  done
  x=$work/x-$t
  mkdir "$x"
  [ -f "$dist/orso-v$version-$t.tar.gz" ] || continue
  tar -xzf "$dist/orso-v$version-$t.tar.gz" -C "$x"
  bin=$x/orso-v$version-$t/orso
  case $t in
    aarch64-apple-darwin) want="Mach-O 64-bit executable arm64" ;;
    x86_64-apple-darwin) want="Mach-O 64-bit executable x86_64" ;;
    x86_64-unknown-linux-gnu) want="ELF 64-bit LSB executable, x86-64" ;;
    aarch64-unknown-linux-gnu) want="ELF 64-bit LSB executable, ARM aarch64" ;;
  esac
  from_wails "$bin" && file -b "$bin" | grep -q "$want" && pass "F3.1 $t: Go orso, $want" || fail "F3.1 $t: $(file -b "$bin")"
done

# F3.2: install.sh from the local files, on this machine's target.
host=x86_64-apple-darwin
[ "$(uname -m)" = arm64 ] && host=aarch64-apple-darwin
ORSO_BASE_URL="file://$dist" ORSO_VERSION=$version ORSO_INSTALL_DIR=$work/bin sh scripts/install.sh || true
got=$("$work/bin/orso" --version 2>&1 || true)
# from_wails: a fallback to the published release would install another build.
[ "$got" = "orso $version" ] && from_wails "$work/bin/orso" && pass "F3.2 install.sh ($host): $got" || fail "F3.2 install.sh ($host): '$got'"
"$work/bin/orso" --help 2>/dev/null | grep -q "Usage:" && pass "F3.3 orso --help prints Usage: (the formula's test)" || fail "F3.3 orso --help has no Usage:"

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
  check[!File.read(".github/workflows/release.yml").match?(/cargo|rust/i), "F3.1 release.yml has no cargo or Rust"]
  check[r["build"]["steps"].any? { |s| s["run"].to_s.include?(".github/scripts/release-cli.sh") }, "F3.1 release build runs release-cli.sh"]
  e = r["e2e"]
  dl = e["steps"].find { |s| s["uses"].to_s.start_with?("actions/download-artifact") }
  check[Array(e["needs"]).include?("build") && dl && dl["with"]["name"] == "cli", "F3.4 e2e takes the build job binaries"]
  check[e["steps"].any? { |s| s["run"].to_s.include?("orso-v${{ needs.check.outputs.version }}-x86_64-unknown-linux-gnu.tar.gz") } && e["runs-on"] == "ubuntu-latest", "F3.4 e2e runs the Linux x86_64 tarball binary"]
  check[e["steps"].none? { |s| s["run"].to_s.include?("--grep") || s["run"].to_s.include?("specs/") }, "F3.4 e2e runs the full suite"]
  check[Array(r["publish"]["needs"]).include?("e2e"), "F3.4 publish waits for e2e"]
  exit(fails == 0 ? 0 : 1)
' || fails=$((fails + 1))

echo "== $fails failed"
[ "$fails" -eq 0 ]
