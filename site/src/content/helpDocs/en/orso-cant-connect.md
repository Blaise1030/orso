---
title: "Orso won't open or can't connect"
description: What to do when the app shows a start-up or connection error.
category: troubleshooting
order: 1
---

The Orso app runs a small background program on your Mac that does the actual work: it opens your repo, runs the preview and talks to GitHub. If the window says **orso could not start**, or stops responding, that program has usually stopped.

## Quit and open Orso again

Quit Orso completely (**Orso → Quit**, or ⌘Q), then open it again from Applications. This restarts the background program and fixes most problems.

## Make sure Orso is installed properly

- Orso should be in your **Applications** folder. Drag it there from the DMG rather than opening it from the DMG. See [Install orso](/help/install-orso/).
- If macOS blocked it, open **System Settings → Privacy & Security** and click **Open Anyway**.
- If you see **Update available**, install the update. A fix may already be out.

## Still stuck

Note your version from **Settings → About**, then [report a problem](/help/report-a-problem/). Include the exact message Orso shows.
