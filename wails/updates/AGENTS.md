# Updates (`wails/updates/`)

The Mac app replacing itself with a newer release. Spec: `docs/specs/2026-12-24-auto-update.md`. Platform owns it.

- **Off for now.** Without `ORSO_UPDATE_API` nothing is checked, downloaded or installed. #591 removes this switch once #588, #589 and #590 are in.
- Wails v3's `pkg/updater` does the download, swap, restore and relaunch inside our Wails v2 app. It installs by starting the app again as a helper, so `main()` calls `updater.HandleHelperMode()` before it reads flags, and after `ctl` and `git-shim`, which agents run with an environment they choose.
- `genuine.go` decides what may be installed. Its two checks run after the download and again right before the restart. The package's own checks don't replace them: they accept an unsigned app. A program running as the same person could still change the copy between our last check and the swap; it could change the installed app just as well.
- Only `main.go` passes `Deps`. `orso serve` and `-headless` never update themselves.
- `go test ./updates` never swaps anything. After changing this package, or the Wails version, run `wails/scripts/update-check.sh` on a Mac with the signing certificate: it's the only proof of a real update.
