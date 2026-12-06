# Canvas comments

- Status: approved (2026-12-06)
- Tracker: #192
- Areas: `web/src/modules/preview/` (comment tool, pin UI), `web/src/modules/chat/` (open or start a session, through `@/modules/chat` only), `src/preview/` (pin store and routes), `packages/astro/` (the bridge: pin layer and comment mode), `tests/preview/`, `e2e/specs/preview/`, the help article on the preview canvas (`site/src/content/helpDocs/`). Update the `AGENTS.md` of `preview` and `chat` only if their rules change.

## Problem

Designers on a content team judge a page by looking at it. To ask the agent for a change today they describe the spot in words in the chat, or pick an element and paste it. Nothing on the page remembers which spot a conversation was about, so they can't come back to it.

This is step one of making the preview canvas feel like Figma. Edit-in-place, an inspector and canvas polish get their own specs.

## Words used here

| Term | Means |
|---|---|
| Canvas | The Preview panel's board with Desktop, Tablet and Mobile **frames** side by side (`PreviewCanvas.vue`). A frame is one device-sized copy of the page |
| Bridge | The script `packages/astro` injects into the previewed page. It runs inside the frame (which is cross-origin), so it is how the app finds elements and draws on the page |
| Element picker | The existing tool that clicks an element and returns its label (`h1.title`), CSS selector, source file and line, text, and a screenshot (`PickedElement`) |
| Pin | The numbered marker on a frame. It is drawn by the bridge's existing pin layer |
| Comment | A pin plus the **chat session** it started. It is a prompt to the agent, not a note for teammates |
| Chat session | One record in the project's chat history (`sessions.json`), with its transcript |
| Task | The git branch you are previewing |

A **review comment** (the amber boxes on a screenshot in the Review inbox) is a different feature: a note to a teammate, stored in a review. Canvas comments live on the live preview and start an agent chat. The UI calls the first "review comments" and the second "pins".

## How it works (decisions, so the criteria below are testable)

- **Pins are stored by the daemon**, per project, in `{state_dir}/{project}/pins.json`, owned by the `preview` module (`src/preview/`, routes in `http.rs`). They are not in the repo. No new `AppState` field, port or event is expected; if the plan finds one is needed, it goes to Platform review.
- **A pin stores:** a number, page path, device frame, selector, source file and line (when known), where in the element it sits (a fraction of its box), the last page point, the chat session id, the first note, a created time and a resolved flag. The file also holds the project's next pin number.
- **The pin does not copy the transcript.** Chat history keeps only the newest 50 chats, so a pin can outlive its session. The app already has the session list, so it checks whether the session exists (F2.3). `src/chat/` does not change.
- **Reuse, not a second system:**
  - Comment mode is a second mode of the **element picker**. It also returns the click point, which is the one new thing the picker needs.
  - The pins are drawn by the bridge's **existing pin layer** (`setPins`/`drawPins`, and the `pin` message when clicked). The layer gains an element anchor and the states below. Its existing cap of 200 pins per page stays.
  - A comment starts a session with `useChatStore.newChat` and sends the first message through the chat's existing send path. The current session, if any, keeps running.
- **The selector is a CSS path.** After an edit it may match a different element than before. That is accepted: F3.1 follows whatever the selector now finds.

## Pin states

| State | Looks like | Click does |
|---|---|---|
| Open | Numbered pin on its element | Opens its chat |
| Selected | Pin highlighted | (its chat is open) |
| Detached | Different style, at the last point, tooltip "Element not found" | Opens its chat |
| Resolved | Hidden. Dimmed with "Show resolved" | Opens its chat |
| Orphaned (session gone) | Pin as usual | Shows "This chat is no longer available" with the note and Delete pin |

Resolve, Reopen and Delete pin are in a small menu that opens beside the pin when it is clicked, above the chat opening.

## Flows

### F1: Leave a comment
`Designer presses C, clicks a spot on a frame, types what to change → sees a numbered pin there and the agent working in a new chat`

Acceptance criteria:
- F1.1: Given the canvas is showing, when the designer presses `C` or chooses Comment in the canvas toolbar, then the comment tool is on (toolbar state, cursor). `Esc` or `V` turns it off. `C` and `V` do nothing while typing in an input, in the chat or in the page.
- F1.2: Given the tool is on, when they click a spot on any frame, then a composer opens there with the element's label. The first click works even on a frame they hadn't clicked into. The click doesn't follow a link or press a button in the page. Nothing is sent and no chat exists yet. Clicking blank space uses the nearest element, and `body` if nothing else.
- F1.3: Given the composer is open and empty, when they press `Esc` or click away, then it closes and no pin and no chat session is created.
- F1.4: Given the composer has text, when they submit, then a pin appears there, numbered with the project's next number, and a new chat session starts whose first message holds the note, the page path, the frame, and the element's label, selector, file and line (when known) and screenshot.
- F1.5: Given a comment was submitted, then the chat panel shows the new session and the tool turns off. A session the designer was already in keeps running.
- F1.6: Numbers go up per project and are never reused, even after a pin is deleted.
- F1.7: Given creating the session or saving the pin fails, then the composer stays open with the text intact and shows the error. No half-made pin is left.
- F1.9: Given a submit failed at any step (starting the chat, sending the note, or saving the pin), when the designer submits again, then it continues from the step that failed: the same chat session is used, and the note is not sent twice.
- F1.8: Given a frame's page is not running (build error or no dev server), then the tool is disabled for that frame with a reason. Given the page's bridge is too old to support comments, then the tool is disabled with "Update the Orso Astro integration". Neither is silent.

### F2: Reopen a comment's session
`Designer clicks a pin → sees the chat it started, with its whole transcript`

Acceptance criteria:
- F2.1: Given a pin, when the designer clicks it, then the chat panel opens that pin's session with its full transcript, the pin is selected, and the frame does not navigate.
- F2.2: Given pins exist, when the app restarts or the page reloads, then the same pins are back with the same numbers and sessions.
- F2.3: Given a pin's session is gone from chat history, when the designer clicks the pin, then they see "This chat is no longer available", the original note and Delete pin, not an empty chat.
- F2.4: Given pins saved by the daemon, then no file in the project's working tree changes: `git status` stays clean.
- F2.5: Given a 51st chat pushes the oldest session out of history, then its pin becomes orphaned (F2.3). This is accepted for now.

### F3: Pins stay where they were left
`Agent edits the page → each pin is still on its element`

Acceptance criteria:
- F3.1: Given a pin, when the page reloads and its selector finds an element, then the pin sits on that element's new position.
- F3.2: Given the selector finds nothing, then the pin stays at its last point as Detached. It is not removed. This also happens on another task whose page lacks the element.
- F3.3: A pin shows only on the frame and page path it was left on, always, without the designer clicking into that frame. Navigating a frame to another path hides it; navigating back shows it.

### F4: Resolve and clean up
`Designer is done with a comment → sees it leave the page but stay in history`

Acceptance criteria:
- F4.1: Given a pin, when the designer chooses Resolve, then it is hidden from the canvas and its chat stays in history.
- F4.2: Given resolved pins, when they turn on "Show resolved" in the canvas toolbar, then those pins show dimmed, and Reopen makes one Open again. The toggle is not remembered after the app restarts.
- F4.3: Given the agent finishes its turn in a pin's session, then the pin's state does not change.
- F4.4: Given a pin, when they choose Delete pin, then the pin is gone and its chat stays in history.

### F5: The preview remembers its view
`Designer picks Desktop, Tablet, Mobile or Canvas, then reloads or restarts → sees the same view`

Today the canvas on/off switch is saved (`orso.preview.canvas` in `localStorage`) but the device is not: it resets to Desktop. This flow saves the whole choice as one setting. It is small and ships on its own, before the comment work.

Acceptance criteria:
- F5.1: Given the designer picks Desktop, Tablet or Mobile, when the app reloads or restarts, then the preview opens on that device, not on Canvas.
- F5.2: Given they pick Canvas, when the app reloads or restarts, then the preview opens on the canvas.
- F5.3: Given they leave Canvas by picking a device, then the next load opens on that device (it doesn't fall back to Desktop or to Canvas).
- F5.4: Given a saved value that isn't one of the four views (an old or edited value), then the preview opens on Desktop.
- F5.5: The saved view is the same for every project on this machine, like dark mode.

## How each is tested

| Flow | Level |
|---|---|
| Pin store, numbering, routes and wire types (F1.4, F1.6, F2.2, F2.4, F4) | Integration tests in `tests/preview/` |
| Orphan check, state mapping, comment-mode rules (F1.1, F1.3, F1.8, F2.3, F2.5) | vitest next to the files in `web/src/modules/preview/` |
| Bridge: anchor, detached, click handling (F1.2, F3) | Bridge tests in `packages/astro` |
| Saved view (F5) | vitest on the preview store, including a bad saved value |
| The whole loop on the canvas (F1.4, F1.5, F2.1, F3.3, F4.1) | One Playwright spec in `e2e/specs/preview/` |

The help article is updated by the slice that ships the tool, not by a criterion.

## Out of scope

- Edit text in place, the inspector, zoom to selection and multi-select: separate specs.
- Pins shared with teammates, replies and mentions (pins are local, like the chats they open).
- Comments in the single-device view, and on a published site.
- Dragging a pin to move it.
- Resolving automatically when the agent finishes.
- Keeping pins from being orphaned by the 50-chat limit.

## Open questions

Defaults chosen; say if any is wrong:
- Pins belong to the project and show on whichever task you are previewing, matched by page path. On a task where the element doesn't exist they show as Detached.
- Pins are capped at the bridge's 200 per page.
- The saved view is one global setting, not per project, and it is stored in the browser or app (`localStorage`) like the canvas switch and dark mode. The canvas's pan and zoom position is not saved (out of scope).

## Release notes

The preview now reopens on the view you left it in: Desktop, Tablet, Mobile or Canvas. On the preview canvas, press `C` and click anywhere on the page to tell the agent what to change. A numbered pin marks the spot, and clicking it brings back the conversation.
