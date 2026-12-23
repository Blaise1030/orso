# The Mac app updates itself: slice plan

- Status: draft
- Spec: `docs/specs/2026-12-24-auto-update.md`
- Parent: not tracked yet
- Cost: unknown · model claude-opus-5-6 · review claude-opus-5-6 · generated 2026-12-24

```mermaid
graph LR
  S1["1 · Prove a real update"] --> S2["2 · Update notice"]
  S2 --> S3["3 · Warn before losing work"]
  S2 --> S4["4 · Recover from failures"]
  S3 --> S5["5 · Check releases, turn it on"]
  S4 --> S5
```

**Off until slice 5.** Until then a released Orso only shows **Download update**, as today, so any slice can be merged and released at any time. The spec's temporary switch does this: only an app with `ORSO_UPDATE_API` set can update itself. Slice 1 tests that it is off, and slice 5 removes it.

**Slice 1 decides whether to go on.** If a real swap fails, stop there and return to the spec's Approach.

## Slice 1: Prove a real update

- Tracker: not tracked yet
- Depends on: none
- Flow: maintainer opens an older signed Orso pointed at a newer build → asks it to restart → sees the newer version running
- Acceptance criteria:
  - F2.1: Given an update is ready, when the person clicks **Restart to update**, then Orso quits, the installed app is replaced, and the new version opens from the same place.
  - F4.1: Given a downloaded app without Orso's signature (unsigned, altered, or signed by another team), when it is checked, then it is deleted and never offered.
  - F4.2: Given a genuine but older build published under a newer version number, when it is checked, then it is refused, because the version inside the app must equal the release's.
  - F4.3: Given an update was offered some time ago, when the person clicks **Restart to update**, then F4.1 and F4.2 are checked again before Orso quits. If they fail, Orso stays open and shows **Download update**.
  - F4.4: Given a request to restart without the daemon's token, when it arrives, then it gets 401 and nothing happens.
  - F6.1: Given a release build, when it finishes, then each architecture also has `orso-<target>.app.zip` and its `.sha256`, holding only `orso.app`, signed, notarized and stapled.
  - F6.3: Given two signed builds, when the older one is pointed at a local server offering the newer, then it updates and reopens as the newer one.
- End-to-end test: `wails/scripts/update-check.sh`, by hand on a Mac with the signing certificate. It builds and signs two versions, serves the newer one locally in GitHub's format, opens the older one from a temporary folder, asks it to restart through the API, and checks that the reopened app answers with the newer version. It then offers a signed copy with one file changed, and checks that it is refused and deleted (F4.1, altered). It refuses to start while another Orso is running, because the reopened app uses the normal port and projects folder. It also runs the package's own tests.
- Unit tests: `wails/updates/*_test.go`, against a fake GitHub server.
  - F2.1: quits only after answering 202. F4.3: a copy changed after it was ready is refused, Orso stays open and the state is `manual`. Slice 2 proves that **Download update** then appears.
  - The switch: an app that can self-update, without `ORSO_UPDATE_API`, never downloads and never becomes `ready`.
  - F4.1, against the real `codesign`: an unsigned app, and one signed by Apple as "another team". The altered app is in the end-to-end test, because it needs our certificate.
  - F4.2: with the signature check replaced by one that passes, so only the version can fail it.
  - F4.4: in `wails/server/`.
  - F6.1: `release-check.sh` checks the zip's name, checksum and contents. The hand run above proves signed, notarized and stapled.
- Touches: `wails/updates/` (new, with `AGENTS.md`), `.github/CODEOWNERS`, `wails/main.go`, `wails/go.mod`, `wails/server/server.go`, `wails/scripts/`, `.github/scripts/release-dmg.sh`, `.github/scripts/release-check.sh`, `docs/architecture.md`, the route table in `docs/conventions/testing.md`
- Builds: `State`, `Status`, `Deps` without `Busy`, `GET /api/updates`, `POST /api/updates/restart`, `ORSO_UPDATE_API` and the switch; with it set, one check at start (slice 2 adds the schedule). `bundle.sh` staples the app itself, not only the DMG, before zipping it.
- Owner: Platform  ·  Shared seams: `wails/server/`
- Not in this slice: anything people see
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 2: Update notice

- Tracker: not tracked yet
- Depends on: 1
- Flow: person opens Orso → keeps working → sees "Orso v<version> is ready" with **Restart to update**, or **Download update** when it can't update itself
- Acceptance criteria:
  - F1.1: Given the Mac app, when it starts, then it checks for an update within 1 minute, and again 24 hours after each successful check. Once an update is ready it stops checking until Orso restarts.
  - F1.2: Given the app can self-update and there is an update, when the check finds it, then it downloads in the background with no notice until it is ready.
  - F1.3: Given the update is downloaded and passes F4, when it is ready, then the corner notice says "Orso v<version> is ready" with **Restart to update** and a **What's new** link to that GitHub release, and Settings → About shows the same.
  - F1.4: Given the notice was closed for a version, when Orso is opened again on the old version, even on another port, then the notice stays hidden for that version, and About offers it once it has downloaded again.
  - F1.5: Given a Mac with an Apple chip running the Intel build, when it updates, then it gets the Apple Silicon build.
  - F1.6: Given a slow connection, when the download takes longer than 30 seconds, then it carries on. It is dropped only after 60 seconds without receiving anything.
  - F5.1: Given the Mac app can't self-update, when there is an update, then the notice and About show **Download update**, as today.
  - F5.2: Given an update was refused, or its download failed 3 times (retried 1 hour apart), when there is still an update, then **Download update** is shown instead. A newer release, or restarting Orso, starts afresh; a failed swap stays remembered (F2.3).
  - F5.3: Given the Mac is offline, GitHub fails, or the release's files aren't uploaded yet, when a check fails, then no error is shown and it tries again in 1 hour.
  - F5.4: Given a local build (it lacks Orso's signature), when there is an update, then it shows **Download update** and never replaces itself.
  - F5.5: Given a browser tab, or `orso serve` from the command line, when it runs, then it shows no update notice, as today.
- End-to-end test:
  - `e2e/specs/updates/update-ready.spec.ts`: marked as the Mac app, `/api/updates` answers `ready` → the notice shows the version → **Restart to update** sends one restart request.
  - `e2e/specs/settings/desktop-update-go.spec.ts` moves to `e2e/specs/updates/`. It still expects this Mac's DMG link, but the fake GitHub is now given to the app through `ORSO_UPDATE_API`.
- Unit tests:
  - `wails/updates/*_test.go`, with a fake clock and short timeouts: F1.1, F1.2, F1.5, F1.6, F5.1 to F5.4. F1.4: a new daemon on another port still knows.
  - `web/src/app/UpdateNotice.test.ts`: F1.3, F1.4, F5.5, and F4.3's last step: when the state goes from `ready` to `manual`, **Download update** replaces **Restart to update**.
  - The switch: without `ORSO_UPDATE_API`, an app that can self-update finds an update, says `manual` and downloads nothing.
- Touches: `wails/updates/`, `wails/platform/events.go`, `wails/platform/prefs.go`, `web/src/app/`, `web/src/App.vue`, `AboutSettings.vue`, `web/src/core/`, `web/src/demo/daemon.ts`, `e2e/specs/`
- Builds: the schedule, `update.changed`, `POST /api/updates/dismiss`. Deletes the web app's own GitHub check.
- Owner: Platform  ·  Shared seams: `wails/platform/`, `web/src/core/types.ts`, `web/src/core/api.ts`
- Not in this slice: warnings (3), failed swaps and cleanup (4)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 3: Warn before losing work

- Tracker: not tracked yet
- Depends on: 2
- Flow: person clicks **Restart to update** with an agent working or unsaved edits → is asked first
- Acceptance criteria:
  - F3.1: Given an agent is running in any project, when the person clicks **Restart to update**, then a dialog says "An agent is still working. Restarting stops it." with **Restart anyway** and **Not now**.
  - F3.2: Given that dialog, when the person picks **Not now**, then nothing changes and the update stays ready.
  - F3.3: Given unsaved changes in the content, design or project settings editor, when the person clicks **Restart to update**, then the dialog says "You have unsaved changes. Restarting discards them." with the same buttons.
  - F3.4: Given both, when the person clicks **Restart to update**, then one dialog says both.
- End-to-end test: `e2e/specs/updates/restart-warning.spec.ts`: the restart answers 409 `agent_running` → the dialog shows → **Not now** sends nothing more → click again → **Restart anyway** sends `force: true`. Then edit an entry without saving → the dialog names unsaved changes.
- Unit tests: F3.1, F3.2: `wails/updates/http_test.go` (409, then 202 with `force`) and `UpdateNotice.test.ts`. F3.3, F3.4: `UpdateNotice.test.ts`, with a page guard that reports unsaved changes.
- Touches: `wails/updates/http.go`, `wails/server/server.go`, `web/src/app/`
- Builds: `Deps.Busy` (loops `chat.Manager.AnyRunning` over the projects), `force`
- Owner: Platform  ·  Shared seams: `wails/server/`
- Not in this slice: terminal commands (out of scope)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 4: Recover from failures

- Tracker: not tracked yet
- Depends on: 2. Can be built beside slice 3; merge 3 first, as both touch the notice.
- Flow: person's update fails → Orso opens on the old version → sees why, with **Download update**
- Acceptance criteria:
  - F2.2: Given the new version can't be put in place, or macOS finds its signature broken afterwards, when the swap fails, then the old version is restored and opened.
  - F2.3: Given a swap failed, when the old version opens, then the notice says "Orso couldn't update itself to v<version>" with **Download update**, and that version isn't downloaded automatically again.
  - F2.4: Given shutting down takes more than 20 seconds, when Orso is restarting to update, then it exits anyway, so two copies never run at once. (The package gives up at 30 seconds and opens a second copy.)
  - F2.5: Given an update is ready and the person quits without restarting, when Orso closes, then the downloaded copy is deleted, and it is downloaded again next time. When Orso closes to install the update, the copy is kept.
  - F2.6: Given a crash left a downloaded copy, when Orso starts, then it deletes `wails-update-*` folders beside the app that are more than 24 hours old and hold only `orso.app` or a partial download.
  - F2.7: Given the person clicked **Restart to update**, when the installer can't start, then Orso stays open and shows **Download update**, and this doesn't count as a failed swap at the next start.
- End-to-end test: `e2e/specs/updates/update-failed.spec.ts`: `/api/updates` answers `swap_failed` → the notice says Orso couldn't update itself and links the download.
- Unit tests:
  - `wails/updates/*_test.go`, in a temporary folder: F2.3, F2.5 (both kinds of closing), F2.6 (keeps a fresh folder, and one holding another app), F2.7.
  - `wails/main_test.go`: F2.4, with a daemon that never stops.
  - F2.2: the package's own tests cover restoring; `update-check.sh` runs them. We don't break a real app to test it.
- Touches: `wails/updates/`, `wails/main.go`, `web/src/app/`
- Builds: the `swap_failed` state and the saved attempted version
- Owner: Platform  ·  Shared seams: none
- Not in this slice: going back after a crash on opening (out of scope)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 5: Check releases, turn it on

- Tracker: not tracked yet
- Depends on: 2, 3, 4
- Flow: maintainer runs a release with a bad update file → sees the build fail, and nothing is uploaded. With good files, released apps update themselves
- Acceptance criteria:
  - F6.2: Given the release workflow, when a zip is missing, holds anything beside `orso.app`, lacks Orso's signature or a stapled ticket, or has the wrong version, then the build fails before anything is uploaded.
- End-to-end test: run `desktop-release.yml` on the branch with **attach** off: it passes, and its log shows both zips checked. Then `update-check.sh` once more.
- Unit tests:
  - The switch is gone: slice 2's test is reversed. Without `ORSO_UPDATE_API`, an app that can self-update asks `api.github.com` (a fake connection), downloads, and becomes `ready`.
  - F6.2: `.github/scripts/check-update-zip.test.sh`, on a Mac: a missing zip, an extra file, no signature, no stapled ticket, and a wrong version each fail with their own message. It runs in `desktop-release.yml`, as `ci.yml`'s script tests run on Linux, which has no `codesign`.
- Touches: `.github/scripts/`, `.github/workflows/desktop-release.yml`, `wails/updates/` (removes the switch), `docs/desktop-release.md`, `.github/release-notes.md`, "Stay up to date" in `site/src/content/helpDocs/en/install-orso.md`
- Builds: nothing from the Approach's shapes
- Owner: Platform  ·  Shared seams: none
- Not in this slice: changing the release order
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Deployment

- Tracker: not tracked yet · Blocked by: every slice item · Deployed by: a human, ticking each step at release

1. [ ] Run `wails/scripts/update-check.sh` on `release/next`. Before the release, because a broken updater can't be fixed by an update.
2. [ ] Merge the `chore(release)` PR.
3. [ ] Check that the release has both `orso-<target>.app.zip` files, and install its DMG by hand.
4. [ ] After the next release, check that the installed app offers it and updates. This is the first real update.

If step 4 fails, people can still download a fixed version by hand from the site, and from the notice when Orso opens on the old version.
