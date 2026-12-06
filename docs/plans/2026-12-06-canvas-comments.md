# Canvas comments: slice plan

- Status: approved (2026-12-06)
- Spec: [docs/specs/2026-12-06-canvas-comments.md](../specs/2026-12-06-canvas-comments.md)
- Parent: #192
- Integration branch: `features/canvas-comments` for slices 2 to 6 ([branching.md](../conventions/branching.md)). It merges into `main` once all five are in, so a half-built comment tool can never ship in a release. Slice 1 goes straight to `main`.

Six slices, split by flow. Slice 1 stands alone. Slice 2 is the walking skeleton of comments and creates the pin store, routes and bridge pin work that 3 to 6 extend. Slices 2 to 6 run one after another: they all edit the bridge's pin layer and the same e2e spec, so running them in parallel would only produce conflicts.

```
S1 saved view  (alone, to main)
S2 leave a comment → S3 reopen it → S4 pins follow elements → S5 resolve → S6 says why it can't comment
   └──────────── all on features/canvas-comments, then one merge to main ────────────┘
```

**Rules for every slice that edits `packages/astro/src/bridge.js`:** run `just sync-orso-integration` so the copies in `templates/astro-starter/integrations/orso/` and `site/integrations/orso/` match (`packages/astro/AGENTS.md`). After a rebase, run it again. Never resolve a conflict in a copy by hand.

**Two kinds of pin, one layer.** The Review inbox already uses the bridge's pin layer for area boxes (`ReviewChange.vue` → `BrowserFrame`). Canvas pins are point markers drawn by the same layer. Each pin in the `pins` message carries `kind` (`"area"` is the default, so review pins are untouched; `"comment"` is new). Every slice that changes the layer must keep a bridge test showing a review (area) pin still draws and posts `pin` as before.

## Criteria coverage

| Slice | Criteria |
|---|---|
| S1 | F5.1, F5.2, F5.3, F5.4, F5.5 |
| S2 | F1.1, F1.2, F1.3, F1.4, F1.5, F1.6, F1.7, F1.9, F2.4 |
| S3 | F2.1, F2.2, F2.3, F2.5, F3.3, F4.4 |
| S4 | F3.1, F3.2 |
| S5 | F4.1, F4.2, F4.3 |
| S6 | F1.8 |

26 criteria, each in exactly one slice. F1.6's "even after a pin is deleted" is proven at store level in S2 (the store has a delete function used by its test) and again in S3's e2e, once the Delete pin menu exists.

## Slice 1: Reopen the preview on the view you left

- Tracker: #193
- Depends on: none
- Flow: Designer picks Desktop, Tablet, Mobile or Canvas, then reloads or restarts → sees the same view
- Acceptance criteria:
  - F5.1: Given the designer picks Desktop, Tablet or Mobile, when the app reloads or restarts, then the preview opens on that device, not on Canvas.
  - F5.2: Given they pick Canvas, when the app reloads or restarts, then the preview opens on the canvas.
  - F5.3: Given they leave Canvas by picking a device, then the next load opens on that device (it doesn't fall back to Desktop or to Canvas).
  - F5.4: Given a saved value that isn't one of the four views (an old or edited value), then the preview opens on Desktop.
  - F5.5: The saved view is the same for every project on this machine, like dark mode.
- How: keep the existing `orso.preview.canvas` key and add `orso.preview.device`, so people who already saved Canvas keep it. No migration.
- End-to-end test: `e2e/specs/preview/saved-view.spec.ts`: open a project's preview → choose Tablet → reload → still Tablet → choose Canvas → reload → still Canvas → choose Mobile → reload → Mobile.
- Unit tests: vitest on `web/src/modules/preview/store.ts`, one per criterion (F5.1 to F5.5). F5.2 also checks an existing `orso.preview.canvas = true` with no device key still opens Canvas. F5.4 sets a bad device value first. F5.5 opens two projects and checks they read the same value.
- Touches: `web/src/modules/preview/store.ts` (and the toolbar that reads `device`/`canvas`, if needed)
- Owner: Sites & onboarding · Shared seams: none
- Not in this slice: anything about comments
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, `finding-help-docs-drift` shows no help article about the preview views is out of date, and the PR links this item

## Slice 2: Leave a comment on the canvas

- Tracker: #194
- Depends on: none (targets `features/canvas-comments`)
- Flow: Designer presses C, clicks a spot on a frame, types what to change → sees a numbered pin there and the agent working in a new chat
- Acceptance criteria:
  - F1.1: Given the canvas is showing, when the designer presses `C` or chooses Comment in the canvas toolbar, then the comment tool is on (toolbar state, cursor). `Esc` or `V` turns it off. `C` and `V` do nothing while typing in an input, in the chat or in the page.
  - F1.2: Given the tool is on, when they click a spot on any frame, then a composer opens there with the element's label. The first click works even on a frame they hadn't clicked into. The click doesn't follow a link or press a button in the page. Nothing is sent and no chat exists yet. Clicking blank space uses the nearest element, and `body` if nothing else.
  - F1.3: Given the composer is open and empty, when they press `Esc` or click away, then it closes and no pin and no chat session is created.
  - F1.4: Given the composer has text, when they submit, then a pin appears there, numbered with the project's next number, and a new chat session starts whose first message holds the note, the page path, the frame, and the element's label, selector, file and line (when known) and screenshot.
  - F1.5: Given a comment was submitted, then the chat panel shows the new session and the tool turns off. A session the designer was already in keeps running.
  - F1.6: Numbers go up per project and are never reused, even after a pin is deleted.
  - F1.7: Given creating the session or saving the pin fails, then the composer stays open with the text intact and shows the error. No half-made pin is left.
  - F1.9: Given a submit failed at any step (starting the chat, sending the note, or saving the pin), when the designer submits again, then it continues from the step that failed: the same chat session is used, and the note is not sent twice.
  - F2.4: Given pins saved by the daemon, then no file in the project's working tree changes: `git status` stays clean.
- How the pieces fit:
  - **Daemon store:** `{state_dir}/{project}/pins.json`, route `/api/projects/{id}/pins` (`POST` create, `GET` list), the project id checked like the other project routes. Writes take a per-project lock and write a temp file, then rename. An unreadable file is moved aside to `pins.json.bad` and the store starts empty.
  - **Submit order:** start the chat session and send the first message through the existing chat path, then `POST` the pin with that session id. If the `POST` fails, the composer stays open with the text and the error (F1.7). The composer remembers the chat session id and which step failed, so a retry resumes from that step: it never starts a second chat or sends the note twice (F1.9).
  - **Keys:** the page is cross-origin, so the bridge forwards `C`, `V` and `Esc` keydowns to the app (a new `key` op), with a flag saying whether focus is in an editable field; the app ignores them when it is, or when its own focus is in an input.
  - **Canvas:** `PreviewCanvas.vue`, `PreviewPanel.vue` and `frameBridge.ts` get the comment mode, the `key` op and the `pins` message; with the tool on, every frame takes the pointer so the first click lands.
  - **Bridge:** comment mode is a second mode of the element picker that also returns the click point; `version` goes to 4.
- End-to-end test: `e2e/specs/preview/canvas-comments.spec.ts`: open the canvas → press `C` → click a heading on the Desktop frame → composer shows `h1…` → type "make this bigger" → submit → pin `1` is on the frame, the chat panel shows a new session whose first message contains the note and the selector → the tool is off → press `C`, click a Tablet frame you hadn't clicked, `Esc` → no second pin. A second test intercepts the pins request to fail (Playwright route interception) → submit → composer keeps the text and shows the error, no pin.
- Unit tests: one per criterion, by id.
  - Rust: unit tests for the store in `src/preview/pins.rs` (numbering, never reused after its delete function, 20 concurrent creates give 20 distinct numbers, a corrupt file is moved aside, a failed write leaves the old file intact); integration in `tests/preview/pins.rs` (a new `[[test]]` in `Cargo.toml`) for the routes (F1.4, F1.6, F1.7) and a clean `git status` after a create (F2.4).
  - vitest in `web/src/modules/preview/`: shortcuts and typing guard (F1.1), composer open/close (F1.2, F1.3), first-message text (F1.4), chat switch with a running session left running (F1.5), failed submit keeps the text (F1.7), and a retry after each failing step (create, send, save pin) reuses the session and sends the note once (F1.9).
  - Bridge tests in `packages/astro/test/`: comment-mode click returns element and click point and swallows links and buttons, including a first click on an unfocused frame (F1.2); `key` forwarding with the editable-focus flag (F1.1); a review (area) pin still draws and posts `pin`.
- Touches:
  - `src/preview/pins.rs` (new), `src/preview/http.rs`, `src/preview/mod.rs`, `src/preview/AGENTS.md` (file list), `tests/preview/pins.rs`, `Cargo.toml`
  - `web/src/modules/preview/` (comment tool, composer, pin client with `useDaemon`, pin types, `PreviewCanvas.vue`, `PreviewPanel.vue`, `frameBridge.ts`, `index.ts`)
  - `packages/astro/src/bridge.js`, then `just sync-orso-integration`
  - `.github/scripts/ci-select.mjs` and its test: map `packages/astro/` bridge changes to the `preview` e2e specs, so a bridge-only slice runs its own spec in CI
  - `web/src/modules/chat/` only if the chat's send path can't be reached through the exports it already has (`useChatStore`, `useAgentOutboxStore`); expected: no change
- Owner: Sites & onboarding, with Editing reviewing the bridge
- Shared seams: **Platform review needed: `src/http/mod.rs` (new routes), `.github/scripts/ci-select.mjs` and `Cargo.toml` (a new `[[test]]`, so CI runs everything for this PR)**. Pin types and client stay inside the preview module, so `web/src/core/types.ts` and `api.ts` are not touched
- Size: the largest slice, one reviewer-visible flow across daemon, bridge and web. See the gate question
- Not in this slice: reopening a pin's chat (S3), Delete pin (S3), element-anchoring (S4), Resolve (S5), disabled and old-bridge states (S6). Pins drawn here sit at the click point on their frame and aren't reloaded on a new page load
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 3: Click a pin to reopen its chat

- Tracker: #195
- Depends on: S2
- Flow: Designer clicks a pin → sees the chat it started, with its whole transcript
- Acceptance criteria:
  - F2.1: Given a pin, when the designer clicks it, then the chat panel opens that pin's session with its full transcript, the pin is selected, and the frame does not navigate.
  - F2.2: Given pins exist, when the app restarts or the page reloads, then the same pins are back with the same numbers and sessions.
  - F2.3: Given a pin's session is gone from chat history, when the designer clicks the pin, then they see "This chat is no longer available", the original note and Delete pin, not an empty chat.
  - F2.5: Given a 51st chat pushes the oldest session out of history, then its pin becomes orphaned (F2.3). This is accepted for now.
  - F3.3: A pin shows only on the frame and page path it was left on, always, without the designer clicking into that frame. Navigating a frame to another path hides it; navigating back shows it.
  - F4.4: Given a pin, when they choose Delete pin, then the pin is gone and its chat stays in history.
- How: clicking a pin opens a small menu beside it (only Delete pin for now; S5 adds Resolve and Reopen) and opens its chat. The app sends the bridge only the pins for that frame's page path that aren't resolved, so the bridge's 200-pin cap can't cut open pins. New `DELETE` route on `/api/projects/{id}/pins/{pin}`.
- End-to-end test: extend `canvas-comments.spec.ts`: leave a comment → reload the app → pin `1` is back on Desktop only → click it → the menu shows and the chat panel opens the same session with the transcript → navigate the Desktop frame to another page → pin hidden → back → shown → Delete pin → gone, chat still listed → leave a new comment → numbered `2` (never reused).
- Unit tests: one per criterion, by id.
  - vitest: pin-to-session lookup and selected state (F2.1); orphan mapping with a session list that lacks the id, and at 51 sessions (F2.3, F2.5); frame and path filter (F3.3).
  - Rust integration in `tests/preview/pins.rs`: list returns the saved pins after the store reopens (F2.2); delete removes the pin only and doesn't change the counter (F4.4).
  - Bridge: a `pins` message draws only the given pins at their stored point and clicking one posts `pin` (F2.1); a review (area) pin still draws.
- Touches: `src/preview/pins.rs`, `src/preview/http.rs`, `web/src/modules/preview/` (pin menu, orphan screen), `web/src/modules/chat/` only to open a session by id through `useChatStore.setActive` (already exported), `packages/astro/src/bridge.js` (+ sync)
- Owner: Sites & onboarding · Shared seams: **Platform review needed: `src/http/mod.rs` (the new route)**
- Not in this slice: pins following their element (S4), Resolve and Reopen (S5)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 4: Pins follow the element after edits

- Tracker: #196
- Depends on: S3
- Flow: Agent edits the page → each pin is still on its element
- Acceptance criteria:
  - F3.1: Given a pin, when the page reloads and its selector finds an element, then the pin sits on that element's new position.
  - F3.2: Given the selector finds nothing, then the pin stays at its last point as Detached. It is not removed. This also happens on another task whose page lacks the element.
- How: the **last point is the point stored when the comment was left**; it is never updated, so there is no update route. The bridge draws the pin on the selector's element at the stored fraction of its box, and at the stored point when the selector finds nothing.
- End-to-end test: extend `canvas-comments.spec.ts`: leave a comment on a heading → edit the page file so the heading moves down → the preview reloads → the pin is on the heading's new position → remove the heading → the pin shows Detached at its old point with the tooltip "Element not found".
- Unit tests: one per criterion, by id. Bridge tests: selector found → pin at the element box plus stored fraction (F3.1); not found → stored point, Detached style and tooltip (F3.2); a review (area) pin still draws.
- Touches: `packages/astro/src/bridge.js` (+ sync), `web/src/modules/preview/` (state mapping)
- Owner: Editing (bridge) with Sites & onboarding · Shared seams: none
- Not in this slice: Resolve and the dimmed style (S5)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 5: Resolve a pin

- Tracker: #197
- Depends on: S4
- Flow: Designer is done with a comment → sees it leave the page but stay in history
- Acceptance criteria:
  - F4.1: Given a pin, when the designer chooses Resolve, then it is hidden from the canvas and its chat stays in history.
  - F4.2: Given resolved pins, when they turn on "Show resolved" in the canvas toolbar, then those pins show dimmed, and Reopen makes one Open again. The toggle is not remembered after the app restarts.
  - F4.3: Given the agent finishes its turn in a pin's session, then the pin's state does not change.
- How: new `PATCH` route on `/api/projects/{id}/pins/{pin}` for the resolved flag. The app sends the bridge resolved pins only while "Show resolved" is on. Nothing in the code subscribes a pin to its chat, so F4.3's test is that a finished turn leaves a resolved pin resolved.
- End-to-end test: extend `canvas-comments.spec.ts`: leave two comments → click pin 1, choose Resolve → pin 1 hidden, its chat still listed → toggle "Show resolved" → pin 1 dimmed → Reopen → normal → reload the app → "Show resolved" is off.
- Unit tests: one per criterion, by id. Rust integration: the resolve route (F4.1). vitest: show-resolved not persisted (F4.2), a finished turn leaves state alone (F4.3). Bridge: dimmed style; a review (area) pin still draws.
- Touches: `src/preview/pins.rs`, `src/preview/http.rs`, `web/src/modules/preview/`, `packages/astro/src/bridge.js` (+ sync)
- Owner: Sites & onboarding · Shared seams: **Platform review needed: `src/http/mod.rs` (the new route)**
- Not in this slice: the disabled and old-bridge states (S6)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 6: The tool says why it can't comment (and the docs)

- Tracker: #198
- Depends on: S5 (for order only: it shares the canvas toolbar and the e2e spec with S2 to S5)
- Flow: Designer tries to comment when the page can't take it → sees why
- Acceptance criteria:
  - F1.8: Given a frame's page is not running (build error or no dev server), then the tool is disabled for that frame with a reason. Given the page's bridge is too old to support comments, then the tool is disabled with "Update the Orso Astro integration". Neither is silent.
- How: the `ready` message already carries the bridge `version` (`frameBridge.ts`); below 4 means too old. Build errors and a missing dev server come from the preview store's existing page-error state.
- End-to-end test: extend `canvas-comments.spec.ts`: introduce a build error in the page → the Comment tool is disabled with the reason → fix it → enabled. A bridge-level test covers "too old" by serving a bridge reporting version 3.
- Unit tests: vitest: disabled-reason mapping for build error, no dev server and version below 4 (F1.8).
- Also in this slice, because it is the last of the feature: the help article on the preview canvas (run `finding-help-docs-drift`, edit `site/src/content/helpDocs/`, following `site/AGENTS.md`), and a check that `src/preview/AGENTS.md` lists `pins.rs`.
- Touches: `web/src/modules/preview/` (toolbar, composer), `site/src/content/helpDocs/`, `src/preview/AGENTS.md`
- Owner: Sites & onboarding · Shared seams: none
- Not in this slice: the show-resolved toggle (S5), the 200-pin cap, any change to the pin store
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Deployment

- Tracker: #199 · Blocked by: every slice item · Deployed by: a human, ticking each step at release (the issue is now the live copy; don't edit this section)

The repo's SDLC doc has no Deployment rule, so these steps are my proposal. ⚠️ confirm the Deployment rule.

1. [ ] Merge S1 to `main` (no order constraint; it ships with the next release).
2. [ ] When S2 to S6 are merged into `features/canvas-comments`, run `just test` and `just e2e` on it, then merge it into `main` in one PR. ⚠️ confirm: this is what stops the release PR from shipping a half-built tool.
3. [ ] Release as usual (`release/next`, the checklist in `ai-sdlc.md`). The bridge change only reaches a site when its `integrations/orso` copy is updated; F1.8 tells the designer to do that.
4. [ ] Check after release: press `C` on the canvas of a project on the new integration, and confirm a pin and a chat appear. Rollback: revert the merge of `features/canvas-comments`.
