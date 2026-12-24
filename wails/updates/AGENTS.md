# Updates (`wails/updates/`)

The Mac app replacing itself with a newer release. Spec: `docs/specs/2026-12-24-auto-update.md`. Platform owns it.

- **Installing is off for now.** Without `ORSO_UPDATE_API` the app asks api.github.com and at most says `manual`; it never downloads. The switch is one `if` in `canSelfUpdate`. #591 removes it once #589 and #590 are in.
- `Run` is the only checker: at start, 24 hours after a check that worked, 1 hour after a failed check or download. Three failed downloads, or one refused copy, give up on that version until a newer release or a restart. Tests replace `Service.wait`, so none waits for real. Once an update is `ready`, it stops asking GitHub.
- Every change of `Status` goes through `show`, which also publishes `update.changed`.
- `guard.go` limits every request: 60 seconds without a byte, 500 MB for the download, and 10 MB for any other answer. It also turns a 404 into an error, because the package takes one for "up to date".
- Wails v3's `pkg/updater` does the download, swap, restore and relaunch inside our Wails v2 app. It installs by starting the app again as a helper, so `main()` calls `updater.HandleHelperMode()` before it reads flags, and after `ctl` and `git-shim`, which agents run with an environment they choose.
- `genuine.go` decides what may be installed. Its two checks run after the download and again right before the restart. The package's own checks don't replace them: they accept an unsigned app. A program running as the same person could still change the copy between our last check and the swap; it could change the installed app just as well.
- The version is saved (`platform.SaveUpdateAttempt`) before the helper starts. At the next start, still running an older version means the swap failed: the state is `swap_failed`, and that version isn't downloaded again. A helper that can't start clears it.
- The downloaded copy is deleted when `Run` ends because Orso is closing, unless the helper waits to install it. So `Run` must end on every way out, and `server.Serve` waits for it. `leftovers.go` deletes what a crash or a failed swap left, at the first start after it is a day old. It deletes from the folder that holds the user's app, often `/Applications`: keep it refusing anything it isn't sure of.
- The helper waits 30 seconds for Orso to exit, then opens a second copy. `quitToUpdate` in `main.go` ends Orso after 20.
- Only `main.go` passes `Deps`; `orso serve` always answers `none`. `-headless` passes no `Quit`, so it says at most `manual`.
- A restart is refused with `agent_running` while `Deps.Busy` says an agent works; `{"force":true}` skips that check and no other. A page with unsaved edits reads `agentRunning` from `GET /api/updates` before it asks, because a restart without force goes ahead when no agent works.
- `go test ./updates` never swaps anything. After changing this package, or the Wails version, run `wails/scripts/update-check.sh` on a Mac with the signing certificate: it's the only proof of a real update.
