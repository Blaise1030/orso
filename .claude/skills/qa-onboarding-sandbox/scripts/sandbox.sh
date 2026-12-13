#!/bin/sh
# Clean-Mac sandbox for QA of orso's first-run experience (macOS only).
#   sandbox.sh setup [released [TAG] | local]   create the sandbox and fetch a daemon build
#   sandbox.sh start | stop | reset | clean | status
# Env: SB (default /tmp/orso-clean), PORT (default 7813).
# The daemon runs under sandbox-exec with the real home, Homebrew and /usr/local made unreadable,
# so it sees a Mac with no gh, Claude Code, OpenCode or Node. Setting HOME alone is NOT enough:
# the daemon also probes /opt/homebrew/bin, /usr/local/bin and the login shell's PATH.
set -eu
SB="${SB:-/tmp/orso-clean}"; PORT="${PORT:-7813}"
REAL_HOME="$(cd ~ && pwd -P)"
HERE="$(cd "$(dirname "$0")" && pwd)"
REPO="$(cd "$HERE/../../../.." && pwd)"

profile() {
  cat > "$SB/profile.sb" <<EOP
(version 1)
(allow default)
; Hide what a brand-new Mac would not have.
(deny file-read* file-write* (subpath "/opt/homebrew"))
(deny file-read* file-write* (subpath "/usr/local"))
(deny file-read* file-write* (subpath "$REAL_HOME"))
; The sandbox folder is the new user's home.
(allow file-read* file-write* (subpath "$SB"))
(allow file-read* file-write* (subpath "/private$SB"))
EOP
}

fresh_home() {
  rm -rf "$SB/home" "$SB/runtimes" "$SB/projects" "$SB/tmp" "$SB/shots"
  mkdir -p "$SB/home/bin" "$SB/runtimes" "$SB/projects" "$SB/tmp" "$SB/shots"
  # A login shell in the sandbox puts these first, like a Mac whose user installed tools there.
  printf 'export PATH="$HOME/bin:$HOME/.local/bin:$HOME/.opencode/bin:$PATH"\n' > "$SB/home/.zprofile"
  cp "$SB/home/.zprofile" "$SB/home/.zshrc"
  # Optional TEST-ONLY stand-in for `brew install gh` (the sandbox hides real Homebrew).
  cp "$HERE/brew-standin.sh" "$SB/home/bin/brew"; chmod +x "$SB/home/bin/brew"
}

case "${1:-}" in
  setup)
    mkdir -p "$SB/bin" "$SB/dl"; profile; fresh_home
    if [ "${2:-released}" = local ]; then
      bin="$REPO/target/release/orso"; [ -x "$bin" ] || bin="$REPO/target/debug/orso"
      [ -x "$bin" ] || { echo "no warm target/release/orso or target/debug/orso; don't cold-build for this"; exit 1; }
      mkdir -p "$SB/bin/local"; cp "$bin" "$SB/bin/local/orso"; echo "bin/local/orso" > "$SB/binpath"
    else
      tag="${3:-$(gh release view -R Blaise1030/orso --json tagName -q .tagName)}"
      gh release download "$tag" -R Blaise1030/orso -p "orso-aarch64-apple-darwin.tar.gz" -D "$SB/dl" --clobber
      rm -rf "$SB/bin"/orso-*; tar -xzf "$SB/dl/orso-aarch64-apple-darwin.tar.gz" -C "$SB/bin"
      ls -d "$SB"/bin/orso-*/orso | sed "s#^$SB/##" > "$SB/binpath"
    fi
    [ -s "$SB/token.txt" ] || printf 'd%.0s' $(seq 64) > "$SB/token.txt"
    echo "sandbox ready: $SB ($(cat "$SB/binpath"))" ;;
  start)
    "$0" stop >/dev/null 2>&1 || true
    profile
    sandbox-exec -f "$SB/profile.sb" env -i HOME="$SB/home" TMPDIR="$SB/tmp" PATH=/usr/bin:/bin:/usr/sbin:/sbin \
      "$SB/$(cat "$SB/binpath")" serve --port "$PORT" --token "$(cat "$SB/token.txt")" \
      --projects-dir "$SB/projects" --runtime-dir "$SB/runtimes" > "$SB/daemon.log" 2>&1 &
    sleep 4; head -2 "$SB/daemon.log"
    echo "open: http://orso.localhost:$PORT/?t=$(cat "$SB/token.txt")" ;;
  stop)   pkill -f "orso serve --port $PORT" || true ;;
  reset)  "$0" stop >/dev/null 2>&1 || true; fresh_home; echo "fresh home, no tools installed" ;;
  clean)  "$0" stop >/dev/null 2>&1 || true; rm -rf "$SB"; echo "removed $SB" ;;
  status) pgrep -fl "orso serve --port $PORT" || echo "daemon not running"; du -sh "$SB" 2>/dev/null || true ;;
  *) sed -n 2,6p "$0"; exit 1 ;;
esac
