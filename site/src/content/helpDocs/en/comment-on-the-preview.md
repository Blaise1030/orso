---
title: Comment on the preview canvas
description: Pin a request to a spot on the page, and come back to the conversation later.
category: editing-content
order: 4
---

The preview canvas shows your page at Desktop, Tablet and Mobile size side by side. You can leave a comment on any spot of it. A comment is a pin on the page plus a new chat with the assistant, started from what you wrote. You find the spot again later, and the conversation is one click away.

## Open the canvas

In the preview's toolbar, open the viewport menu and choose **Canvas**. Choose **Desktop**, **Tablet** or **Mobile** to go back to a single frame. The preview remembers your choice, so it opens on the same view the next time you open the project or restart orso.

## Leave a comment

1. Press `C`, or choose the **Comment** button (a speech bubble with a plus) in the canvas toolbar at the bottom of the board. The tool is on while the button is highlighted.
2. Click the spot you want changed, on any of the three frames. The click doesn't follow a link or press a button on your site.
3. Type what should change and choose **Comment**.

A numbered pin appears on that spot, and the assistant starts working in a new chat. The tool then turns itself off. The chat you were in before keeps running.

To leave without commenting, press `Esc` or `V`, or click away from an empty comment box. Nothing is created. `C` and `V` do nothing while you are typing in a field, in the chat or in the page.

Pins are numbered one, two, three and so on for the project, and a number is never used again, even after you delete a pin.

## Come back to a comment

Click a pin to open its chat with the whole conversation. A small menu opens beside the pin with **Resolve** and **Delete pin**.

- **Resolve** hides the pin from the canvas when you are done with it. Its chat stays in your chat history.
- **Show resolved**, the check-mark button in the canvas toolbar, shows resolved pins again, dimmed. Choose **Reopen** on one to make it a normal pin again. **Show resolved** turns off when you restart orso.
- **Delete pin** removes the pin. Its chat stays in your chat history.

When the assistant finishes its turn, the pin doesn't change by itself. Resolve it when you are happy with the result.

## Pins stay with the page

A pin stays on its element when the page changes: if the assistant moves a heading, the pin moves with it. A pin shows only on the frame and the page it was left on, so it disappears while that frame shows another page and comes back when you return.

If the element is gone, for example because the assistant removed it, the pin stays where you left it and shows **Element not found** when you point at it. Click it to open its chat as usual.

orso keeps your most recent 50 chats. If a pin's chat has dropped out of that history, clicking the pin shows **This chat is no longer available** with your original note and **Delete pin**.

## Where pins are saved

Pins are saved on this computer, next to orso's other project data. They are not part of your site's files, so they never show up as a change and nobody you share the task with sees them. A pin is a request to the assistant, not a note for a teammate; for a note to a teammate, use a [review comment](/help/review-a-change/).

## When the comment tool is turned off

If a frame's page can't take comments, orso says why under that frame. When no frame can, **Comment** is disabled and the reason shows above the toolbar. You see one of these:

- **This page failed to build.** The dev server found an error in your site. Fix it (you can ask the assistant: "fix the error shown in the preview") and the tool can be used again, with no reload of orso. See [The preview is blank or broken](/help/preview-not-loading/).
- **This page isn't running.** The page didn't answer, so its dev server is probably stopped or the page failed to build. Fix the error or restart the dev server.
- **Update the Orso Astro integration.** The copy of orso's integration in your site, in `integrations/orso/`, is older than comments need. Ask the assistant to update it, or copy it again with the steps in [Set up your site by hand](/help/set-up-by-hand/). The tool can be used again once the page loads with the new copy.
