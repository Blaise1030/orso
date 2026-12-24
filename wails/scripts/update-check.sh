#!/usr/bin/env bash
# Proof, by hand on a Mac with the signing certificate, that an older signed Orso replaces itself with a
# newer one. A local server plays GitHub, and the older app runs from a temporary folder.
#   F4.1 a copy of the newer app with one file changed is refused and deleted
#   F2.1 F6.3 the genuine newer app is installed, and reopens from the same place
#   F6.1 the newer app is notarized and stapled (only when the NOTARY_* variables are set)
#   F2.2 the updater package's own tests, which cover putting the old version back
# Quit Orso first: the reopened app uses the normal port, 7800. A window opens three times.
# usage: SIGN_IDENTITY="Developer ID Application: …" [NOTARY_KEY=… NOTARY_KEY_ID=… NOTARY_ISSUER=…]
#          wails/scripts/update-check.sh
#        wails/scripts/update-check.sh --no-build   (after a failure: reuses the builds in target/update-check)
# After a pass the builds are deleted: every Orso would accept the signed v99.0.0 as an update.
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
old=0.0.1 new=99.0.0
target=x86_64-apple-darwin
[ "$(uname -m)" = arm64 ] && target=aarch64-apple-darwin
zip=orso-$target.app.zip
dist=$root/target/update-check
port=7800
fails=0
pass() { echo "PASS $*"; }
fail() { echo "FAIL $*"; fails=$((fails + 1)); }
die() { echo "update-check.sh: $*" >&2; exit 1; }

# wait_for <seconds> <command…>: until the command succeeds.
wait_for() {
  local end=$((SECONDS + $1))
  shift
  until "$@"; do
    [ "$SECONDS" -lt "$end" ] || return 1
    sleep 0.2
  done
}

# The program's path, not its arguments: dev servers have orso-projects in theirs.
orso_pids() { ps -axo pid=,comm= | awk '/\.app\/Contents\/MacOS\/orso$/ { print $1 }'; }
one_orso() { [ "$(orso_pids | wc -l)" -eq 1 ]; }
refuse_if_busy() {
  [ -z "$(orso_pids)" ] || die "Orso is running (pid $(orso_pids | xargs)). Quit it first."
  ! nc -z 127.0.0.1 $port 2>/dev/null || die "port $port is taken. Stop what uses it first."
}

case ${1:-} in
  "") build=1; : "${SIGN_IDENTITY:?}" ;;
  --no-build) build= ;;
  *) die "unknown option $1" ;;
esac
refuse_if_busy

work=$(cd "$(mktemp -d)" && pwd -P)
mine=/$(basename "$work")/ # only this run's processes have it in their command; /private may be missing
tests=
stop_mine() {
  pkill -f "$mine" || return 0
  wait_for 10 none_mine || pkill -KILL -f "$mine" || true
}
none_mine() { ! pgrep -f "$mine" >/dev/null; }
cleanup() {
  local status=$?
  set +e
  [ -z "$tests" ] || kill "$tests" 2>/dev/null
  stop_mine
  if [ "$status" -ne 0 ]; then
    for log in "$work"/*.log "$work"/tmp/wails-update-*.log; do
      [ -s "$log" ] && echo "== $(basename "$log")" && tail -n 60 "$log"
    done
  fi
  rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 130' INT TERM
mkdir "$work/home" "$work/projects" "$work/tmp" "$work/gotmp" "$work/app" "$work/altered" "$work/genuine"

v3=$(cd "$root/wails" && go list -m -f '{{.Dir}}' github.com/wailsapp/wails/v3)
(cd "$v3" && TMPDIR=$work/gotmp exec go test -timeout 3m ./pkg/updater/...) > "$work/package-tests.log" 2>&1 &
tests=$!

if [ -n "$build" ]; then
  rm -rf "$dist"
  mkdir -p "$dist"
  bundle=$root/wails/scripts/bundle.sh
  # bundle.sh empties its output folder at the start of each run.
  SKIP_NOTARIZE=1 BUNDLE_VERSION=$old "$bundle" "$target"
  mv "$root/target/wails/$target/orso.app" "$dist/older.app"
  if [ -n "${NOTARY_KEY:-}${NOTARY_KEY_ID:-}${NOTARY_ISSUER:-}" ]; then
    env -u SKIP_NOTARIZE BUNDLE_VERSION=$new "$bundle" "$target"
    touch "$dist/notarized"
  else
    SKIP_NOTARIZE=1 BUNDLE_VERSION=$new "$bundle" "$target"
  fi
  mv "$root/target/wails/$target/$zip" "$dist/$zip"
  refuse_if_busy # the builds take minutes
fi
[ -d "$dist/older.app" ] && [ -f "$dist/$zip" ] || die "no builds in $dist: run without --no-build"

echo "== the builds"
signed() { codesign --verify --deep --strict "$1" 2>/dev/null; }
version_in() { plutil -extract CFBundleShortVersionString raw "$1/Contents/Info.plist"; }
app=$work/app/orso.app
ditto "$dist/older.app" "$app"
ditto -xk "$dist/$zip" "$work/genuine"
genuine=$work/genuine/orso.app
signed "$app" && [ "$(version_in "$app")" = $old ] && pass "the older app is signed, v$old" || fail "the older app"
signed "$genuine" && [ "$(version_in "$genuine")" = $new ] && pass "the newer app is signed, v$new" || fail "the newer app"
if [ -f "$dist/notarized" ]; then
  xcrun stapler validate "$genuine" >/dev/null && pass "F6.1 the zip's app is stapled" || fail "F6.1 the zip's app is not stapled"
  gate=$(spctl -a -vv "$genuine" 2>&1) && echo "$gate" | grep -q "source=Notarized Developer ID" &&
    pass "F6.1 macOS accepts the zip's app as notarized" || fail "F6.1 spctl: $gate"
else
  echo "NOTE the newer app is not notarized (no NOTARY_* variables): F6.1 is not proven"
fi
ditto "$genuine" "$work/altered/orso.app"
printf x >> "$work/altered/orso.app/Contents/Resources/icon.icns"
! signed "$work/altered/orso.app" && pass "the altered app's signature is broken" || fail "the altered app still verifies"
ditto -c -k --keepParent "$work/altered/orso.app" "$work/altered.zip"

# GitHub: v$new is the latest release, and its zip is whatever offer.zip is now.
node -e '
  const [version, asset, dir] = process.argv.slice(1), fs = require("fs")
  const server = require("http").createServer((req, res) => {
    const base = "http://" + req.headers.host
    if (req.url === "/repos/Blaise1030/orso/releases/latest")
      res.end(JSON.stringify({ tag_name: "v" + version, html_url: base + "/notes", assets: [{ name: asset, url: base + "/asset" }] }))
    else if (req.url === "/asset") res.end(fs.readFileSync(dir + "/offer.zip"))
    else res.writeHead(404).end()
  }).listen(0, "127.0.0.1", () => fs.writeFileSync(dir + "/github.port", String(server.address().port)))
' $new "$zip" "$work/" > "$work/github.log" 2>&1 &
wait_for 10 test -s "$work/github.port" || die "the local server did not start"
github=http://127.0.0.1:$(cat "$work/github.port")

# http <method> <url>: prints "<status> <body>".
http() {
  node -e '
    const [method, url, token] = process.argv.slice(1)
    fetch(url, { method, body: method === "POST" ? "{\"force\":false}" : undefined, signal: AbortSignal.timeout(40000),
      headers: { authorization: "Bearer " + token, "content-type": "application/json" } })
      .then(async (r) => console.log(r.status, await r.text())).catch(() => process.exit(1))
  ' "$1" "$2" "${token:-}"
}
answers() { http GET "$1" | grep -qF "$2"; } # <url> <text>

# start <log>: opens the app; sets pid, url and token.
start() {
  HOME=$work/home TMPDIR=$work/tmp ORSO_UPDATE_API=$github \
    "$app/Contents/MacOS/orso" -addr 127.0.0.1:0 -projects-dir "$work/projects" > "$work/$1" 2>&1 &
  pid=$!
  wait_for 20 grep -q "^orso ready: " "$work/$1" || { fail "the older app did not start"; return 1; }
  local ready
  ready=$(sed -n 's/^orso ready: //p' "$work/$1")
  url=${ready%%/\?t=*} token=${ready##*\?t=}
}
exited() { ! kill -0 "$1" 2>/dev/null; }
beside() { ls -A "$work/app" | grep -vx orso.app | xargs; }

offer_altered() {
  echo "== an altered app is offered"
  mv "$work/altered.zip" "$work/offer.zip"
  start altered.log || return 0
  wait_for 60 answers "$url/api/updates" '"state":"manual"' && pass "F4.1 the altered app is not offered (manual)" ||
    fail "F4.1 /api/updates: $(http GET "$url/api/updates")"
  grep -q "not signed by Orso" "$work/altered.log" && pass "F4.1 refused because it is not signed by Orso" ||
    fail "F4.1 the log doesn't say it is not signed by Orso"
  [ -z "$(beside)" ] && pass "F4.1 the altered copy is deleted" || fail "F4.1 left beside the app: $(beside)"
  answers "$url/api/health" "\"version\":\"$old\"" && pass "F4.1 v$old still runs" || fail "F4.1 v$old does not answer"
  kill "$pid" 2>/dev/null || true
  wait_for 20 exited "$pid" || { fail "the older app did not quit"; kill -KILL "$pid" || true; }
}

offer_genuine() {
  echo "== the genuine app is offered"
  cp "$dist/$zip" "$work/offer.zip"
  start genuine.log || return 0
  wait_for 60 answers "$url/api/updates" '"state":"ready"' && pass "F6.3 v$new is ready" ||
    { fail "F6.3 /api/updates: $(http GET "$url/api/updates")"; return 0; }
  local reply began listener
  reply=$(http POST "$url/api/updates/restart" || true)
  began=$SECONDS
  case $reply in
    202*) pass "F2.1 restart answers 202" ;;
    *) fail "F2.1 restart: $reply"; return 0 ;;
  esac
  # At 30 seconds the package's helper gives up and opens the older app again.
  wait_for 30 exited "$pid" && pass "F2.1 v$old quit after $((SECONDS - began))s (limit 30s)" ||
    { fail "F2.1 v$old still runs after 30s"; return 0; }
  wait_for 60 answers "http://127.0.0.1:$port/api/health" "\"version\":\"$new\"" && pass "F6.3 v$new answers on port $port" ||
    { fail "F6.3 port $port: $(http GET "http://127.0.0.1:$port/api/health")"; return 0; }
  listener=$(lsof -nP -t -iTCP:$port -sTCP:LISTEN | head -n 1)
  [ "$(realpath "$(ps -o comm= -p "$listener")")" = "$app/Contents/MacOS/orso" ] &&
    pass "F2.1 it runs from the same place" || fail "F2.1 it runs from $(ps -o comm= -p "$listener")"
  signed "$app" && pass "F6.3 the installed app's signature is intact" || fail "F6.3 the installed app's signature is broken"
  # The helper is an Orso process too, until it has tidied up.
  wait_for 20 one_orso && pass "F2.1 one Orso is running" || fail "F2.1 running Orsos: $(orso_pids | xargs)"
  [ -z "$(beside)" ] && pass "F6.3 nothing is left beside the app" || fail "F6.3 left beside the app: $(beside)"
}

if [ "$fails" -eq 0 ]; then
  offer_altered
  offer_genuine
fi

echo "== the updater package's own tests"
wait "$tests" && pass "F2.2 go test ./pkg/updater/..." || fail "F2.2 go test ./pkg/updater/... (log below)"
tests=

echo "== $fails failed"
[ "$fails" -eq 0 ]
rm -rf "$dist" "$root/target/wails/$target"
