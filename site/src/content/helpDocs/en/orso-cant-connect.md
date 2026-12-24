---
title: "orso won't open or can't connect"
description: What to do when the app shows a start-up or connection error.
category: troubleshooting
order: 1
---

The orso app runs a small background program on your Mac that does the actual work: it opens your repo, runs the preview and talks to GitHub. If the window says **orso could not start**, or stops responding, that program has usually stopped.

## Quit and open orso again

Quit orso completely (**orso → Quit orso**, or ⌘Q), then open it again from Applications. This restarts the background program and fixes most problems.

## Make sure orso is installed properly

- orso should be in your **Applications** folder. Drag it there from the DMG rather than opening it from the DMG. See [Install orso](/help/install-orso/).
- If macOS blocked it, open **System Settings → Privacy & Security** and click **Open Anyway**.
- If you see **Restart to update** or **Download update**, install the update. A fix may already be out.

## Still stuck

Note your version from **Settings → About**, then [report a problem](/help/report-a-problem/). Include the exact message orso shows.
