# `orso ctl screenshot`: the agent can see the page

- Status: approved (2026-12-08); amendments to F1.2, F3.3 and F3.4 (2026-12-08, found while planning) await approval
- Tracker: none yet (created at the plan step)
- Areas: **Daemon:** `src/ctl.rs` (command), `src/http/ctl.rs` (thin route), `src/preview/` (new `screenshots.rs` store and request registry; upload handler in `preview/http.rs`), `src/auth.rs` (hook-token route list), `src/state.rs` and `src/composition.rs` (registry on `AppState`), `src/events.rs` (event name), `src/assistant/providers.rs` (agent guide). **Web:** `web/src/modules/preview/` (hidden capture host), `web/src/components/ui/browser-frame/` (handshake and capture code reused; device widths read from `devices.ts`), `web/src/core/` (`socket.ts`, `types.ts`, `api.ts`). **Bridge:** `packages/astro/` (reused, unchanged).
- Platform review needed: `src/auth.rs`, `src/state.rs`, `src/composition.rs`, `src/events.rs`, `web/src/core/`, `web/src/components/ui/browser-frame/`, `docs/architecture.md` (updated for the new event and registry).

## Problem

An agent editing a site can read the files and check that the dev server is up (`orso ctl preview-status`), but it can't see the page. It edits CSS and says "fixed" without looking, so spacing, overlap and overflow bugs reach the person. The agent runs on the daemon side and the page is rendered inside the orso app, so the daemon can't see it either.

## Words used here

- **The orso app:** the web UI the person uses, in a browser tab or the Mac app. Every open window of it counts.
- **The bridge:** a small script the `@orso/astro` integration injects into the previewed page while `astro dev` runs. The app talks to it with `postMessage`. It says `ready` after the app's `hello`, and reports whether the page can capture itself (`capture: true|false`). Its `capture` op redraws a rectangle of the page into a PNG.
- **Preview origin:** the daemon serves each project's dev server on a loopback port of its own (`web/src/core/previewOrigin.ts`). The app builds the page's address with `previewHref`, including the one-time token the origin trades for a cookie. **Cross-site** means the app page and that origin are on different sites (a hosted app driving a loopback daemon), so the browser won't keep the cookie in a frame and the page 401s after its first load.
- **State directory:** the daemon's per-project folder that already holds chat attachments and canvas pins (`<state_dir>/<project id>/`).

## How the pieces fit

```
agent: "$ORSO_HOOK_EXE" ctl screenshot --path /about --device mobile
  → daemon  POST /api/ctl/screenshot          (hook token, like the other ctl commands)
  → daemon sends event  preview.capture {projectId, requestId, path, device}
      on the events WebSocket every open app window already listens to
  → each window of that project: mounts an off-screen iframe at the device size,
    loads the page, waits for the bridge `ready`, sends `capture` for the whole viewport,
    removes the iframe
  → first window to finish: POST /api/projects/{id}/screenshots/{requestId}  (PNG, or an error message)
  → daemon saves the PNG and answers the waiting ctl call with its path
```

- Capture is the bridge's existing self-capture: the page is redrawn through an SVG `foreignObject`, not a real browser screenshot. It's approximate (F2.3).
- The preview frame the person is looking at is never touched.
- The app reuses the code `BrowserFrame.vue` already has for the handshake, the capture round trip and `previewHref`. No second implementation; the plan decides whether to extract it or mount `BrowserFrame` off-screen.
- Time budget, all inside the CLI's existing 10-second request limit: the daemon gives up at 9 seconds; the app waits up to 5 seconds for the page to load and answer `ready`, then up to 3 seconds for the capture, and reports its own failure before the daemon's deadline.

## Flows

### F1: Agent takes a screenshot of the preview
`agent runs "orso ctl screenshot" in an orso session → gets the path of a PNG of the home page at desktop size, and reads the file to look at it`

Acceptance criteria:
- F1.1: Given the orso app is open on the project and the dev server is `ready`, when the agent runs `orso ctl screenshot`, then the command prints one pretty JSON object `{path, width, height, note}` on stdout and exits 0, like the other ctl commands. `path` is an absolute path to a PNG that exists.
- F1.2: Given F1.1, then the PNG shows the page at `/` laid out at desktop size (1440 × 900 CSS px). Its pixel size is that times the app window's pixel ratio (1x, or 2x on a Retina screen), scaled down so the longest side is at most 1600 px, and `width` and `height` are the PNG's real size. (The bridge's capture always uses the window's pixel ratio, so a fixed 1x isn't possible without changing it.)
- F1.3: Given F1.1, then the preview frame the person sees keeps its page, scroll position, device and zoom, and nothing visible appears or flashes in the app.
- F1.4: Given the capture finished (success or failure), then the off-screen frame is removed and no timer or listener from it is left.
- F1.5: Given `ORSO_HOOK_EXE` or the hook env vars are missing, when the agent runs the command, then it prints one plain sentence, exits non-zero and sends no request (same as the other ctl commands).
- F1.6: Given the route is hook-token authorised (it is listed in `src/auth.rs`'s hook routes), when the token is wrong or stale, then the daemon answers 403 and no screenshot is requested. With the right token and no daemon token the call is accepted.
- F1.7: Given the file is saved in the state directory (where chat attachments already live), then the agent can read it under each supported provider's permissions, as it reads chat attachments today. The plan checks this per provider.

### F2: Agent chooses the page and the size, and knows what is approximate
`agent runs "orso ctl screenshot --path /about --device mobile" → gets a shot of /about laid out at 390 px, with a note about what may be missing`

Acceptance criteria:
- F2.1: Given `--device desktop|tablet|mobile`, then the frame is laid out at the preview's own widths (desktop 1440 = `DESKTOP_MIN_WIDTH`, tablet 768, mobile 390) and these viewport heights: desktop 900, tablet 1024, mobile 844. The heights live with the capture host, not in the shared `devices.ts`. The default is `desktop`. Any other value is rejected before any request with a one-line message listing the three.
- F2.2: Given `--path`, then that path (with query, no scheme or host) on the project's preview origin is captured. The default is `/`. A value with a scheme or host (`https://…`, `//…`) is rejected before any request: only the project's own preview can be captured.
- F2.3: Given a successful capture, then `note` is "approximate: backgrounds, fonts and pseudo-elements may be missing", the same text every time. It's printed on success only.
- F2.4: Given the bridge answers on a page that is a 404 or an error page, then the shot is taken and returned (the agent sees what the person would see). If the bridge does not answer, F3.3 applies instead.
- F2.5: Only the first screen is captured. A page taller than the viewport is cut at the viewport height; scrolling and full-page capture are out of scope.

### F3: Agent gets a plain reason when it can't
`agent runs "orso ctl screenshot" with the app closed → gets one sentence saying what to do, within 10 seconds`

Failures use the standard error envelope: the daemon answers with a status and `{error:{code,message}}`, and the command prints `orso ctl: <message> (<status>)` on stderr and exits non-zero, through the existing ctl error path.

Acceptance criteria:
- F3.1: Given no orso app window answers, then the command fails within 10 seconds (the daemon answers at 9) with "No orso window took the screenshot. Open this project in orso, then try again." The daemon forgets the request, and an answer that arrives late is refused with 404 and not saved.
- F3.2: Given the dev server is `starting` or `crashed`, then the command fails at once with that status (and the crash message when there is one) and asks the app for nothing.
- F3.3: Given the app can't load the page (cross-site preview, the frame never loads, or no `ready` from the bridge within 5 seconds, for instance a route the dev server is still compiling), then the app answers the daemon with that reason and the command prints it. The last one reads "The page didn't load in time, try again." A page whose bridge says `capture: false` or never answers (a project not using `@orso/astro`) gives "This page can't screenshot itself (no orso bridge)."
- F3.4: Given the bridge's capture throws, comes out blank, or takes more than 3 seconds, then the command prints the bridge's message (or "The page took too long to capture." on the timeout), not a blank file.
- F3.5: Given two orso windows are open on the project, then the first answer wins and the second is ignored; exactly one file is saved.
- F3.6: Given a screenshot for the project is already being taken, when a second `screenshot` arrives, then it fails at once with 409 "A screenshot is already being taken, try again." and the first is not disturbed.

### F4: Files are kept tidy and stay out of the site
`person looks at the project's files after many screenshots → sees no screenshot files in the site and no pile of old shots on disk`

Acceptance criteria:
- F4.1: Given a successful capture, then the PNG is saved under `<state_dir>/<project id>/screenshots/`.
- F4.2: Given more than 10 PNGs are in that folder, when a new one is saved, then the oldest by modified time are deleted until 10 remain.
- F4.3: Given any number of screenshots, then `git status` in the project is unchanged: nothing is written to the working tree.
- F4.4: Given the upload route is called without the daemon token, then it answers 401 and saves nothing (it is an ordinary app route). Given the daemon token but a body that is not a PNG (checked by its bytes, with the helper `review` already uses) or is over 4 MiB, then it answers 400 or 413 and saves nothing. 4 MiB is deliberately above the review shots' 2 MiB: these are always PNG, with no JPEG fallback.

### F5: Agents are told it exists, and how far to trust it
`agent starts an orso session → its guide says to look at the page after a visual change, and not to treat missing backgrounds or fonts as site bugs`

Acceptance criteria:
- F5.1: Given an agent session of any provider, then `ORSO_GUIDE` mentions `ctl screenshot`, says to check a visual change with it before saying it's done, and says a missing background image, web font or `::before`/`::after` in the shot may be the capture and not the site.
- F5.2: Given the provider tests that list the guide's `ctl` commands, then they include `screenshot`.

## Tests

| Flows | Level | Where |
|---|---|---|
| F1.1, F1.5, F1.6, F2.1, F2.2 (CLI side) | Rust integration and unit | `tests/ctl.rs` (command contract), inline `src/ctl.rs` tests |
| F1.6, F3.1, F3.2, F3.5, F3.6, F4.1–F4.4 (routes, registry, store) | Rust integration | `tests/preview/` |
| F1.3, F1.4, F2.1, F2.4, F3.3, F3.4 (capture host) | vitest next to the source | `web/src/modules/preview/` |
| F1.1, F1.2, F2.5, F3.1 across daemon and UI | Playwright | `e2e/specs/preview/` |
| F5.1, F5.2 | Rust unit | `src/assistant/providers.rs` tests |

## Out of scope

- A headless or system browser, or any download. This uses the app's own frame.
- Full-page or scrolled capture, clicking, typing or navigating by the agent, and reading console errors or the DOM.
- Closing the bridge's capture gaps (CSS background images, web fonts, pseudo-elements, video, canvas, iframes, cross-origin images). The first follow-up should be background images.
- Screenshots when no orso app window is open (no fallback, F3.1).
- Capturing the live frame the person is looking at, or anything outside the project's preview origin.
- Queueing screenshot requests (F3.6 refuses a second one).

## Open questions

- None that block approval. Defaults chosen, change them here if you disagree: viewport heights 900, 1024 and 844; the 5-second page wait and 3-second capture wait inside the 9-second daemon deadline; a 4 MiB upload cap.

## Release notes

Agents can now look at your site. While working in orso they can take a screenshot of any page at desktop, tablet or phone size to check their own changes. Screenshots are approximate, and need the orso app open.
