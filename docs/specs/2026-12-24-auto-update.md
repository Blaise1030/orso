# The Mac app updates itself

- Status: approved (2026-12-24), including the amendments below
- Tracker: #586
- Areas: `wails/updates/` (new, with its `AGENTS.md` and CODEOWNERS line), `wails/main.go`, `wails/server/` (wiring), `wails/platform/events.go`, `web/src/app/` (the update notice already lives there), `web/src/modules/settings/AboutSettings.vue`, `web/src/core/` (types, api), `wails/scripts/bundle.sh`, `.github/scripts/release-dmg.sh`, `.github/scripts/release-check.sh`, `.github/workflows/desktop-release.yml`, `docs/architecture.md`, `docs/desktop-release.md`
- Cost: unknown · model claude-opus-5-6 · review claude-opus-5-6 · generated 2026-12-24

## Problem

People using the Mac app stay on old versions unless they update by hand. Orso already notices a newer release (`web/src/app/desktopUpdateCheck.ts`), but its notice only links a DMG: the person downloads it, quits Orso, drags the app to Applications, confirms Replace, and opens it again.

The update nudge spec (`docs/specs/2026-11-22-desktop-update-nudge-design.md`) left self-updating out because the app wasn't signed. #583 changed that: releases are signed by team `AXS6M3D9AK` and notarized, so Orso can now prove that a download is genuine before installing it.

## Flows

Terms used below:
- **Daemon:** the local server inside the Mac app. Its pages and routes need the token the app opens with (`SECURITY.md`).
- **Update:** the newest GitHub release of `Blaise1030/orso`, when its version is higher than the running one.
- **Orso's signature:** a valid Apple signature with identifier `io.github.blaise1030.orso` and team `AXS6M3D9AK`.
- **Can self-update:** the running app is a `.app` with Orso's signature, in a folder the person can write to, and not running from a DMG or a macOS quarantine copy (App Translocation).
- **Downloaded copy:** the update, unpacked in a `wails-update-*` folder beside the installed app until it is swapped in.

### F1: An update arrives by itself
`person opens Orso → keeps working → sees "Update ready" with Restart to update`

Acceptance criteria:
- F1.1: Given the Mac app, when it starts, then it checks for an update within 1 minute, and again 24 hours after each successful check. Once an update is ready it stops checking until Orso restarts.
- F1.2: Given the app can self-update and there is an update, when the check finds it, then it downloads in the background with no notice until it is ready.
- F1.3: Given the update is downloaded and passes F4, when it is ready, then the corner notice says "Orso v<version> is ready" with **Restart to update** and a **What's new** link to that GitHub release, and Settings → About shows the same.
- F1.4: Given the notice was closed for a version, when Orso is opened again on the old version, even on another port, then the notice stays hidden for that version, and About offers it once it has downloaded again.
- F1.5: Given a Mac with an Apple chip running the Intel build, when it updates, then it gets the Apple Silicon build.
- F1.6: Given a slow connection, when the download takes longer than 30 seconds, then it carries on. It is dropped only after 60 seconds without receiving anything.

### F2: Restart into the new version
`person clicks Restart to update → Orso closes and reopens → sees the new version in Settings → About`

Acceptance criteria:
- F2.1: Given an update is ready, when the person clicks **Restart to update**, then Orso quits, the installed app is replaced, and the new version opens from the same place.
- F2.2: Given the new version can't be put in place, or macOS finds its signature broken afterwards, when the swap fails, then the old version is restored and opened.
- F2.3: Given a swap failed, when the old version opens, then the notice says "Orso couldn't update itself to v<version>" with **Download update**, and that version isn't downloaded automatically again.
- F2.4: Given shutting down takes more than 20 seconds, when Orso is restarting to update, then it exits anyway, so two copies never run at once. (The package gives up at 30 seconds and opens a second copy.)
- F2.5: Given an update is ready and the person quits without restarting, when Orso closes, then the downloaded copy is deleted, and it is downloaded again next time. When Orso closes to install the update, the copy is kept.
- F2.6: Given a crash left a downloaded copy, when Orso starts, then it deletes `wails-update-*` folders beside the app that are more than 24 hours old and hold only `orso.app` or a partial download.
- F2.7: Given the person clicked **Restart to update**, when the installer can't start, then Orso stays open and shows **Download update**, and this doesn't count as a failed swap at the next start.

### F3: Don't lose work
`person clicks Restart to update while an agent is working → is asked first`

Acceptance criteria:
- F3.1: Given an agent is running in any project, when the person clicks **Restart to update**, then a dialog says "An agent is still working. Restarting stops it." with **Restart anyway** and **Not now**.
- F3.2: Given that dialog, when the person picks **Not now**, then nothing changes and the update stays ready.
- F3.3: Given unsaved changes in the content, design or project settings editor, when the person clicks **Restart to update**, then the dialog says "You have unsaved changes. Restarting discards them." with the same buttons.
- F3.4: Given both, when the person clicks **Restart to update**, then one dialog says both.

### F4: Only genuine updates are installed
`someone tampers with a release → Orso refuses it → person keeps the working version`

Acceptance criteria:
- F4.1: Given a downloaded app without Orso's signature (unsigned, altered, or signed by another team), when it is checked, then it is deleted and never offered.
- F4.2: Given a genuine but older build published under a newer version number, when it is checked, then it is refused, because the version inside the app must equal the release's.
- F4.3: Given an update was offered some time ago, when the person clicks **Restart to update**, then F4.1 and F4.2 are checked again before Orso quits. If they fail, Orso stays open and shows **Download update**.
- F4.5: Given a newer release that needs a newer macOS than this Mac has, when it is checked, then it is refused, because the installer deletes the old app without noticing that the new one can't open. Added in review: the check runs in the old app, so it must be in the first version that updates itself.
- F4.4: Given a request to restart without the daemon's token, when it arrives, then it gets 401 and nothing happens.

### F5: When Orso can't update itself
`person runs Orso from the DMG → sees today's notice with a download link`

Acceptance criteria:
- F5.1: Given the Mac app can't self-update, when there is an update, then the notice and About show **Download update**, as today.
- F5.2: Given an update was refused, or its download failed 3 times (retried 1 hour apart), when there is still an update, then **Download update** is shown instead. A newer release, or restarting Orso, starts afresh; a failed swap stays remembered (F2.3).
- F5.3: Given the Mac is offline, GitHub fails, or the release's files aren't uploaded yet, when a check fails, then no error is shown and it tries again in 1 hour.
- F5.4: Given a local build (it lacks Orso's signature), when there is an update, then it shows **Download update** and never replaces itself.
- F5.5: Given a browser tab, or `orso serve` from the command line, when it runs, then it shows no update notice, as today.

### F6: Releases carry the update file
`maintainer publishes a release → it has a file each Mac can update from`

Acceptance criteria:
- F6.1: Given a release build, when it finishes, then each architecture also has `orso-<target>.app.zip` and its `.sha256`, holding only `orso.app`, signed, notarized and stapled.
- F6.2: Given the release workflow, when a zip is missing, holds anything beside `orso.app`, lacks Orso's signature or a stapled ticket, has the wrong version or chip, or doesn't name the oldest macOS it opens on, then the build fails before anything is uploaded.
- F6.3: Given two signed builds, when the older one is pointed at a local server offering the newer, then it updates and reopens as the newer one.

F6.3 runs by hand on a Mac, because CI has no signed older build. It is the first thing to prove: a small build that only does this comes before the rest of the work.

## Approach

Use Wails v3's updater package (`github.com/wailsapp/wails/v3/pkg/updater` v3.1.0) inside today's Wails v2 app. It does the download, unpacking, swap, restore and relaunch, and has tests for the failure cases (`pkg/updater/helper_test.go`). Orso adds when to check, the signature check, and its own notice.

**Main risk:** Wails doesn't document using this package outside a v3 app. It compiled and started beside v2.17.2 in a throwaway project, but no real swap has been tried. If F6.3 fails, stop and come back to this choice.

```
check GitHub ─▶ download zip ─▶ Orso's signature + version? ─▶ "Restart to update"
                                      │ no                            │ click
                                      ▼                               ▼
                              delete, show link        check again ─▶ quit ─▶ swap ─▶ reopen
```

Rejected:
- **Move to Wails v3 first:** rewrites the window, menu, folder picker and link handling, and the updater doesn't need it.
- **Sparkle:** the most proven on the Mac, but adds a framework with helpers to bundle and sign, a second signing key, and its own windows.
- **Our own swap code:** a mistake there can leave someone without a working app. The package handles those failures already.

Apple's signature is the proof that an update is genuine, so there is no separate update key to keep. A stolen GitHub login alone can't produce an update Orso accepts, unless it is also used to run the release workflow, which holds the signing secrets.

```go
// wails/updates (NEW)
type State string // "none" | "ready" | "manual" (show the download link) | "swap_failed" (same, saying why)

type Status struct {
	State   State  `json:"state"`
	Version string `json:"version,omitempty"` // the update's, without "v"
	Notes   string `json:"notesUrl,omitempty"`
}

type Deps struct {
	Version string            // the running version
	Arch    string            // the Mac's chip, not the build's (wails/daemon.go machineArch)
	APIBase string            // "" is api.github.com; ORSO_UPDATE_API sets it for F6.3
	Busy    func() bool       // an agent is running in any project
	Quit    func()            // closes the window
	Emit    func(kind string, fields map[string]any)
}
```

```
GET  /api/updates          -> Status + "agentRunning": true while an agent works   (NEW)
POST /api/updates/dismiss  {"version": "0.1.42"} -> 204               (NEW)
POST /api/updates/restart  {"force": false} -> 202                    (NEW)
     409 reason "agent_running" without force · 409 reason "not_ready"
event "update.changed"     Status, on every change of state           (NEW)
```

- `main()` calls `updater.HandleHelperMode()` first: the package starts the app again as the helper that does the swap.
- The package's defaults don't fit and are replaced: it would pick the DMG, which it can't install; and its HTTP client stops any download at 30 seconds.
- The daemon does all the checking. The web app's own GitHub check and its cache are deleted, so there is one schedule and one answer. The closed notice is remembered in the daemon's preferences (`wails/platform/prefs.go`), because the web app's own storage is lost when the port changes.
- Only the Mac app passes `Deps`; without them the state is `none`. Run without a window (`--headless`), it checks but never updates itself: at most `manual`. The notice stays limited to the Mac app's window.
- The web app finds unsaved changes by asking the editors' existing `beforeunload` guards. It asks the daemon about agents by sending `force: false`; a 409 means warn. With unsaved changes it reads `agentRunning` from `GET /api/updates` instead, because `force: false` would restart at once when no agent works. After a dialog that named an agent it sends `force: true`; otherwise `force: false`, so an agent that started meanwhile gets its own warning.
- The attempted version is saved before the swap. If the old version starts with it still there, the swap failed (F2.3).
- `ORSO_UPDATE_API` changes where to look. The signature is checked either way.
- **Temporary switch, removed by the last slice:** until every slice is merged, an app without `ORSO_UPDATE_API` never downloads or installs an update. At most it says `manual`, so a release made partway shows **Download update**, as today. With the variable set, it checks when it starts and can update itself.

## Out of scope

- Moving to Wails v3.
- Updating the command-line `orso` (Homebrew and `install.sh` do that) and Linux.
- Going back automatically if a new version crashes on opening. The package restores only when the swap itself fails.
- Warning about commands running in Orso's terminal.
- Asking for an administrator password. Without write access, F5.1 applies.
- Smaller "delta" downloads, beta channels, and forced updates.
- A setting to turn automatic updates off.
- Changing the release order. A release appears on GitHub a few minutes before its Mac files; F5.3 covers that gap.

## Open questions

None. Decided at approval (2026-12-24):

- Q: Is it acceptable that someone who always quits and never clicks Restart to update stays on the old version? → A: Yes, for now. The package always reopens the app after a swap, so it can't install quietly on quit.
- Q: Download without asking (F1.2)? → A: Yes.
- Q: Warn about a running agent, or block the restart (F3.1)? → A: Warn.

## Amendments

Found while reviewing the plan, 2026-12-24:

- F1.4: the closed notice must survive a port change, so it moves to the daemon.
- F2.5: closing to install must not delete the update being installed.
- F2.7 (new): what happens when the installer can't start.
- F4.3: says what is shown, instead of pointing to F5.2.
- Approach: the temporary switch, so a release made partway can't update itself.

## Release notes

Orso for Mac now updates itself. New versions download in the background, and you choose when to restart. You need to install this version by hand one last time.
