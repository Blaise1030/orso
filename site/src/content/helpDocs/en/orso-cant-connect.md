---
title: "orso won't open or can't connect"
description: What to do when the app shows a start-up or connection error.
category: troubleshooting
order: 1
---

The part of orso that does the actual work (opening your repo, running the preview and talking to GitHub) runs on your Mac, inside the app. It's called the daemon. If the window says **Daemon unreachable** or **Daemon refused the connection**, or stops responding, the window has lost touch with it. That screen mentions `orso serve` and a daemon link: in the Mac app you don't need either.

![The message "Daemon refused the connection", with a Retry button and a box for a daemon link](../../../assets/helpDocs/orso-cant-connect/daemon-unreachable.webp)

## Quit and open orso again

Quit orso completely (**orso → Quit orso**, or ⌘Q), then open it again from Applications. This restarts the daemon and fixes most problems.

## Make sure orso is installed properly

- orso should be in your **Applications** folder. Drag it there from the DMG rather than opening it from the DMG. See [Install orso](/help/install-orso/).
- orso needs macOS 13 or later. Releases are signed and checked by Apple, so macOS shouldn't block them. If it does, delete that copy and [download orso again](/#get-orso).
- If you see **Restart to update** or **Download update**, install the update. A fix may already be out.

## Still stuck

If orso opens, note your version from **Settings → About**, then [report a problem](/help/report-a-problem/). Include the exact message orso shows.
