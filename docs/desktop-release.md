# Desktop app

The Tauri macOS app is back in `src-tauri/`: a window that starts the `orso` daemon as a
sidecar, loads its web UI, and stops it on quit.

- Run it: `just desktop-dev`. Bundle `orso.app` and a DMG: `just desktop-build` (builds the
  release daemon as the sidecar first).
- Before a PR that changes `src-tauri/`, run `cargo fmt`, `clippy -D warnings` and the tests on
  it locally ([verification.md](conventions/verification.md)). The *Desktop (macOS)* job in
  `.github/workflows/ci.yml` runs the same by hand (Actions → CI → Run workflow).
- Releases no longer build it: they ship the Wails app below, which is also ad-hoc signed only: notarization and an auto-updater are not set up,
  so macOS asks users to allow it once (System Settings → Privacy & Security → Open Anyway).

The desktop app takes review screenshots with a native snapshot of its own webview
(`capture_region`), which needs no Screen Recording permission.

## Wails app (`wails/`)

The Go port of the daemon with a Wails window around it, run in one process. It is bundled
the same way as the Tauri app: same identifier (`io.github.blaise1030.orso`) and icon
(`wails/build/icon.icns`), ad-hoc signed, one DMG per architecture.

- Run it: `just wails`. Bundle `orso.app` and a DMG: `just wails-build` (this Mac's
  architecture) or `just wails-build x86_64-apple-darwin`. Output:
  `target/wails/<target>/orso.app` and `orso-v<version>-<target>.dmg`, with the version from
  `package.json`.
- The script (`wails/scripts/bundle.sh`) builds the web app, embeds it with
  `go generate ./static`, builds with `-tags desktop,production` and
  `-X github.com/Blaise1030/orso/wails/platform.Version=<version>` (the one version the app,
  `/api/health` and agents' `clientInfo` report), writes `Info.plist`, signs ad-hoc and makes the DMG with an
  Applications shortcut. It needs Go, Node with pnpm and Xcode's command line tools; the
  `wails` CLI is not used.
- Launched from Finder, the app adds Homebrew and the system folders to `PATH` (as the Tauri
  app does for its sidecar), and takes a free port when `127.0.0.1:7800` is in use.
- Like the Tauri app it is not notarized and has no auto-updater; its update check only links the new DMG.
- Releases ship it. `.github/workflows/desktop-release.yml` (called by `release.yml`; run it
  by hand to backfill a release) runs `.github/scripts/release-dmg.sh`, which attaches
  `orso-v<version>-<target>.dmg` for Apple Silicon and Intel plus a versionless
  `orso-<target>.dmg` alias that the site's `releases/latest/download` links and the app's
  update check link. The job runs `go vet` and `go test` on Apple Silicon and cross-compiles
  the Intel build. The DMGs are attached only when both build; the release is already published by
  then, so after a failed build its DMG links 404 until this workflow is re-run by hand.
- The CLI tarballs (`release.yml`, `.github/scripts/release-cli.sh`) are the same Go daemon,
  `wails/cmd/orso`, cross-built for macOS and Linux with `CGO_ENABLED=0`.
- No release dry run exists: `.github/scripts/release-check.sh` builds every asset locally and
  checks the names, checksums, DMG `Info.plist`, `install.sh`, the Homebrew formula and the
  workflows.

