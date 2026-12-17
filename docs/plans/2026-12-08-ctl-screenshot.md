# `orso ctl screenshot`: slice plan

- Status: approved (2026-12-08)
- Spec: docs/specs/2026-12-08-ctl-screenshot.md (approved 2026-12-08, with the amendments to F1.2, F3.3 and F3.4 approved the same day; the criteria below use the amended text)
- Parent: #244
- Branches: each slice `feat/ctl-screenshot-<issue>-<short>`, based on `main` once its dependencies are merged, PR into `main` ([branching.md](../conventions/branching.md)). Slices 2–5 depend only on slice 1, so after it merges they can run in parallel. Overlaps to expect: slices 2, 3 and 4 touch `src/preview/screenshots.rs`; slices 2 and 3 also share `src/http/ctl.rs`, the capture host and the e2e spec file. The later one to merge rebases.

## Decisions made in this plan

- **Capture host: mount one `BrowserFrame` off-screen** and call its exposed `captureSide` and `canCapture` (`defineExpose` in `BrowserFrame.vue`), with its own rectangle as the area to capture. Nothing is extracted from the shared component. The off-screen frame uses its own frame key (`capture`) so its test id (`browser-frame-iframe-capture`) never collides with the visible frame's. If the component can't render without its toolbar, the slice adds one prop to `browser-frame/` (Platform review), and nothing else.
- **Where the host lives:** the component is in `web/src/modules/preview/` and exported through the module's `index.ts`. It's mounted once in the app shell (`web/src/app/`, Platform), so any open window answers whatever route it's showing.
- **Wire contract, fixed in slice 1** (slices 2 and 3 only add values, never reshape it):
  - Event `preview.capture {projectId, requestId, path, device}`. Slice 1 always sends `path: "/"` and `device: "desktop"`.
  - Answer `POST /api/projects/{id}/screenshots/{requestId}`: `Content-Type: image/png` with the PNG, or `application/json` `{ "error": "<message>" }`. The waiting command then fails with that message in the standard error envelope. An unknown or expired `requestId`, or one that belongs to another project, answers 404.
  - The daemon names the saved file itself and never uses `requestId` in a path. It reads `width` and `height` from the PNG header.
- **Request registry:** a plain per-project single slot on `AppState` (a second request is refused, F3.6), not anything heavier.
- **PNG check:** `review::shots::image_mime` is used by a second module here, so it moves to a shared place in slice 1's PR ([architecture.md](../conventions/architecture.md) rule 2) and `preview` accepts PNG only.
- **Capture size:** slice 1 hard-codes desktop at 1440 × 900; slice 2 adds tablet and mobile.
- **Release held until all five slices are merged** (see Deployment).

## Coverage

All 24 criteria, each in exactly one slice:

| Slice | Criteria |
|---|---|
| 1 | F1.1, F1.2, F1.3, F1.4, F1.5, F1.6, F2.3, F2.5, F3.1, F4.1, F4.3, F4.4 |
| 2 | F2.1, F2.2, F2.4 |
| 3 | F3.2, F3.3, F3.4, F3.5, F3.6 |
| 4 | F4.2 |
| 5 | F1.7, F5.1, F5.2 |

## Slice 1: Agent takes a screenshot of the preview (walking skeleton)

- Tracker: #249
- Depends on: none
- Flow: agent runs `orso ctl screenshot` in an orso session → gets the path of a PNG of the home page at desktop size, and reads the file to look at it
- Acceptance criteria:
  - F1.1: Given the orso app is open on the project and the dev server is `ready`, when the agent runs `orso ctl screenshot`, then the command prints one pretty JSON object `{path, width, height, note}` on stdout and exits 0, like the other ctl commands. `path` is an absolute path to a PNG that exists.
  - F1.2: Given F1.1, then the PNG shows the page at `/` laid out at desktop size (1440 × 900 CSS px). Its pixel size is that times the app window's pixel ratio (1x, or 2x on a Retina screen), scaled down so the longest side is at most 1600 px, and `width` and `height` are the PNG's real size. (The bridge's capture always uses the window's pixel ratio, so a fixed 1x isn't possible without changing it.)
  - F1.3: Given F1.1, then the preview frame the person sees keeps its page, scroll position, device and zoom, and nothing visible appears or flashes in the app.
  - F1.4: Given the capture finished (success or failure), then the off-screen frame is removed and no timer or listener from it is left.
  - F1.5: Given `ORSO_HOOK_EXE` or the hook env vars are missing, when the agent runs the command, then it prints one plain sentence, exits non-zero and sends no request (same as the other ctl commands).
  - F1.6: Given the route is hook-token authorised (it is listed in `src/auth.rs`'s hook routes), when the token is wrong or stale, then the daemon answers 403 and no screenshot is requested. With the right token and no daemon token the call is accepted.
  - F2.3: Given a successful capture, then `note` is "approximate: backgrounds, fonts and pseudo-elements may be missing", the same text every time. It's printed on success only.
  - F2.5: Only the first screen is captured. A page taller than the viewport is cut at the viewport height; scrolling and full-page capture are out of scope.
  - F3.1: Given no orso app window answers, then the command fails within 10 seconds (the daemon answers at 9) with "No orso window took the screenshot. Open this project in orso, then try again." The daemon forgets the request, and an answer that arrives late is refused with 404 and not saved.
  - F4.1: Given a successful capture, then the PNG is saved under `<state_dir>/<project id>/screenshots/`.
  - F4.3: Given any number of screenshots, then `git status` in the project is unchanged: nothing is written to the working tree.
  - F4.4: Given the upload route is called without the daemon token, then it answers 401 and saves nothing (it is an ordinary app route). Given the daemon token but a body that is not a PNG (checked by its bytes, with the helper `review` already uses) or is over 4 MiB, then it answers 400 or 413 and saves nothing. 4 MiB is deliberately above the review shots' 2 MiB: these are always PNG, with no JPEG fallback.
- End-to-end test: `e2e/specs/preview/ctl-screenshot.spec.ts`. The fixture's fake agent (`e2e/fixtures`, Python ACP) gets a new mode `screenshot` that, on a prompt, runs `"$ORSO_HOOK_EXE" ctl screenshot` and replies with its stdout. Scenarios on the starter project:
  1. Happy path: open the app, wait for the preview, send the chat a prompt. The reply holds `{path, width, height, note}`; the file starts with the PNG signature, its header size equals the reported `width`/`height`, the longest side is at most 1600, and the aspect ratio is 1440:900 (so a page taller than the viewport is cut, F2.5).
  2. Same with the browser context at `deviceScaleFactor: 2`: the header size equals the reported size and the longest side is at most 1600.
  3. During and after, the visible preview frame keeps its page and no `browser-frame-iframe-capture` remains in the DOM.
  4. No app page open (the chat is started over the API): the reply holds the "No orso window took the screenshot…" sentence within 10 seconds, and no file is saved.
- Unit tests, one per criterion: F1.1, F1.5, F2.3 in `src/ctl.rs` tests and `tests/ctl.rs` (the `note` constant lives in the CLI); F1.6, F3.1, F4.1, F4.3, F4.4 in `tests/preview/` (router with a fake app that answers the event, and one with none; also a real PNG against a truncated one with a valid signature, a requestId from another project, and a filename that never contains the requestId); F1.2, F1.3, F1.4, F2.5 in `web/src/modules/preview/` vitest (capture host over a mocked bridge, reusing `BrowserFrame.test.ts`'s helpers).
- Touches: `src/ctl.rs`, `src/http/ctl.rs`, `src/http/mod.rs` (routes only), `src/auth.rs`, `src/state.rs`, `src/composition.rs`, `src/events.rs`, `src/preview/screenshots.rs` (new), `src/preview/http.rs`, the shared PNG check, `Cargo.toml` (`[[test]]` entries for new `tests/preview/` files), `tests/ctl.rs`, `web/src/core/{socket,types,api}.ts`, `web/src/modules/preview/` (host), `web/src/app/` (one mount), possibly `web/src/components/ui/browser-frame/` (one prop), `e2e/fixtures` and the e2e spec, `docs/architecture.md`, `docs/conventions/testing.md` (route contract rows for the two new routes), `src/preview/AGENTS.md`, `web/src/modules/preview/AGENTS.md`
- Owner: Sites & onboarding (`preview`)  ·  Shared seams: `src/ctl.rs`, `src/http/ctl.rs`, `tests/ctl.rs`, `src/auth.rs`, `src/state.rs`, `src/composition.rs`, `src/events.rs`, `src/http/mod.rs`, `Cargo.toml`, `web/src/core/`, `web/src/app/`, `browser-frame/` (if touched), e2e fixtures → `Platform review needed`. Touching `src/*.rs` and `src/http/` makes the selector run everything, so `just test-affected --e2e` is the full run.
- Not in this slice: `--path` and `--device` (slice 2); the specific failure reasons (slice 3); keeping only 10 files (slice 4); the agent guide (slice 5)
- Settle first, in this order: (a) a hidden off-screen frame captures correctly, including lazy-loaded images and a route the dev server is still compiling, proven on the starter template; (b) the e2e fake agent can run the CLI with the hook token it was given; (c) one real provider (Claude Code, with auto-approve off) can read a PNG from `<state_dir>/<project id>/screenshots/`, recorded as evidence in the PR. A window that's in the background may throttle its timers and eat the 5-second budget; say so in the PR if seen.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 2: Agent chooses the page and the size

- Tracker: #245
- Depends on: 1
- Flow: agent runs `orso ctl screenshot --path /about --device mobile` → gets a shot of /about laid out at 390 px
- Acceptance criteria:
  - F2.1: Given `--device desktop|tablet|mobile`, then the frame is laid out at the preview's own widths (desktop 1440 = `DESKTOP_MIN_WIDTH`, tablet 768, mobile 390) and these viewport heights: desktop 900, tablet 1024, mobile 844. The heights live with the capture host, not in the shared `devices.ts`. The default is `desktop`. Any other value is rejected before any request with a one-line message listing the three.
  - F2.2: Given `--path`, then that path (with query, no scheme or host) on the project's preview origin is captured. The default is `/`. A value with a scheme or host (`https://…`, `//…`) is rejected before any request: only the project's own preview can be captured.
  - F2.4: Given the bridge answers on a page that is a 404 or an error page, then the shot is taken and returned (the agent sees what the person would see). If the bridge does not answer, F3.3 applies instead.
- End-to-end test: `e2e/specs/preview/ctl-screenshot.spec.ts` (added scenarios): the fake agent runs `ctl screenshot --path /about --device mobile`; the reported aspect ratio is 390:844 and the longest side is at most 1600. With `--path /no-such-page` a PNG is still returned.
- Unit tests, one per criterion: F2.1, F2.2 in `src/ctl.rs` tests (rejected before any request) and `tests/ctl.rs`; F2.1, F2.4 in `web/src/modules/preview/` vitest (sizes, heights, a 404 page with a bridge).
- Touches: `src/ctl.rs`, `src/http/ctl.rs`, `src/preview/screenshots.rs`, the capture host
- Owner: Sites & onboarding  ·  Shared seams: `src/ctl.rs`, `src/http/ctl.rs`, `tests/ctl.rs` → `Platform review needed`
- Not in this slice: failure reasons (slice 3). The event payload already carries `path` and `device` from slice 1, so `types.ts` doesn't change.
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 3: Agent gets a plain reason when it can't

- Tracker: #246
- Depends on: 1
- Flow: agent runs `orso ctl screenshot` when it can't be taken → gets one sentence saying why, within 10 seconds
- Acceptance criteria:
  - F3.2: Given the dev server is `starting` or `crashed`, then the command fails at once with that status (and the crash message when there is one) and asks the app for nothing.
  - F3.3: Given the app can't load the page (cross-site preview, the frame never loads, or no `ready` from the bridge within 5 seconds, for instance a route the dev server is still compiling), then the app answers the daemon with that reason and the command prints it. The last one reads "The page didn't load in time, try again." A page whose bridge says `capture: false` or never answers (a project not using `@orso/astro`) gives "This page can't screenshot itself (no orso bridge)."
  - F3.4: Given the bridge's capture throws, comes out blank, or takes more than 3 seconds, then the command prints the bridge's message (or "The page took too long to capture." on the timeout), not a blank file.
  - F3.5: Given two orso windows are open on the project, then the first answer wins and the second is ignored; exactly one file is saved.
  - F3.6: Given a screenshot for the project is already being taken, when a second `screenshot` arrives, then it fails at once with 409 "A screenshot is already being taken, try again." and the first is not disturbed.
- End-to-end test: `e2e/specs/preview/ctl-screenshot.spec.ts` (added scenarios): with the project's dev server stopped, the fake agent's reply holds the dev server's status sentence; two commands run at once, and the second reply is the 409 sentence.
- Unit tests, one per criterion: F3.2, F3.5, F3.6 in `tests/preview/`; F3.3, F3.4 in `web/src/modules/preview/` vitest (no `ready` within 5 seconds, `capture: false`, a capture that throws, a blank result, a capture that takes over 3 seconds; the host passes `captureSide` an explicit 3-second timeout, since its default is 10).
- Touches: `src/http/ctl.rs`, `src/preview/screenshots.rs`, `src/preview/http.rs`, the capture host
- Owner: Sites & onboarding  ·  Shared seams: `src/http/ctl.rs` → `Platform review needed`
- Not in this slice: the file-count cap (slice 4)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 4: Old screenshots are cleared away

- Tracker: #247
- Depends on: 1
- Flow: person looks at the project's state folder after many screenshots → sees only the newest 10, so disk use stays bounded
- Acceptance criteria:
  - F4.2: Given more than 10 PNGs are in that folder, when a new one is saved, then the oldest by modified time are deleted until 10 remain.
- End-to-end test: none. Deliberate departure from the template: this is store behaviour with no UI of its own, so [testing.md](../conventions/testing.md) puts it at the integration level. Slice 1's spec already proves a screenshot is saved. Please approve this at the plan gate.
- Unit tests, one per criterion: F4.2 in `tests/preview/`: save 12 PNGs through the upload route and assert 10 remain and they are the newest.
- Touches: `src/preview/screenshots.rs`
- Owner: Sites & onboarding  ·  Shared seams: none
- Not in this slice: nothing else
- Done when: F4.2 has a passing test, the required checks are green, and the PR links this item

## Slice 5: Agents are told it exists, and how far to trust it

- Tracker: #248
- Depends on: 1
- Flow: agent starts an orso session → its guide says to look at the page after a visual change, and not to treat missing backgrounds or fonts as site bugs
- Acceptance criteria:
  - F1.7: Given the file is saved in the state directory (where chat attachments already live), then the agent can read it under each supported provider's permissions, as it reads chat attachments today. The plan checks this per provider.
  - F5.1: Given an agent session of any provider, then `ORSO_GUIDE` mentions `ctl screenshot`, says to check a visual change with it before saying it's done, and says a missing background image, web font or `::before`/`::after` in the shot may be the capture and not the site.
  - F5.2: Given the provider tests that list the guide's `ctl` commands, then they include `screenshot`.
- Per-provider check for F1.7 (from the launch code in `src/assistant/providers.rs`; I haven't run any provider):

  | Provider | Reads outside the project folder |
  |---|---|
  | Claude | auto-approve on: `--dangerously-skip-permissions`, allowed. Off: the provider's own permission prompt |
  | Codex | on: `--dangerously-bypass-approvals-and-sandbox`, allowed. Off: its sandbox and prompts |
  | Cursor | on: `--force --trust`, allowed. Off: its prompt |
  | opencode | on: `permission: allow`, allowed. Off: its prompt |

  Chat attachments live in the same state directory and are read the same way, so a screenshot is no worse off than an attachment today. Nothing in the daemon adds a read allowance for either. This is raised as a question at the plan gate.
- End-to-end test: none. Deliberate departure from the template: the guide is text, so a Rust test over the built guide is the proof. Please approve this at the plan gate.
- Unit tests, one per criterion: F1.7 in `src/assistant/` tests (the saved path is under the same `<state_dir>/<project id>/` root `attach` writes to; the real-provider read is the evidence recorded in slice 1); F5.1, F5.2 in `src/assistant/providers.rs` tests.
- Touches: `src/assistant/providers.rs` and its tests; `finding-help-docs-drift` is run for the preview and assistant help, and any article it flags is edited ([ownership.md](../conventions/ownership.md) definition of done)
- Owner: Assistant  ·  Shared seams: none
- Not in this slice: nothing else
- Done when: every criterion above has a passing test, the required checks are green, and the PR links this item

## Deployment

Merge only: the daemon, the app UI and the guide ship together in the next orso release through the release PR ([ai-sdlc.md](../conventions/ai-sdlc.md#release)); no slice needs a manual step. **Hold the release PR until all five slices are merged.** Slice 1 alone gives a worse failure message and no guide, and `release/next` is kept open continuously. ⚠️ confirm the Deployment rule: the repo states none, only the Release checklist.
