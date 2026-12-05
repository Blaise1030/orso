---
name: demokit
description: Use when asked for a product demo video, walkthrough clip, feature GIF, marketing or landing-page recording, or a "Screen Studio style" capture of a web app, with a visible cursor, click effects, zoom-ins or captions. Also when a Playwright recording looks lifeless because headless Chromium shows no cursor.
---

# Recording product demos

## Overview
Script the demo in Playwright and record it with `recordVideo`. Headless Chromium draws no cursor and doesn't zoom, so `demokit.ts` (in this directory) draws them into the page: a cursor that glides between targets, a ripple on each click, CSS zoom/pan that stays sharp (the page is re-rendered, not upscaled), and caption pills. Then trim and encode with ffmpeg.

## Requires
Node 18 or later, Playwright with Chromium (`npx playwright install chromium`), and `ffmpeg` on the PATH for trimming and encoding. Check with `node -v`, `npx playwright --version` and `ffmpeg -version` before starting; if one is missing, say which and how to install it, and stop.

## Look and feel: the wizard
Cursor style, click effect, easing, zoom depth, caption style and typing speed all come from a theme. If the project has no `demo-theme.json` yet, or the user wants to change how demos look, run the designer and let them pick:
```bash
node <this skill dir>/wizard.mjs path/to/demo-theme.json   # opens a local page with a live preview
```
It goes step by step (Cursor → Clicks → Motion & zoom → Captions → Save) and replays a sample demo, in light or dark, after every change. Save writes the JSON file. The preview runs the same `overlay.js` as recordings, so what the user sees there is what gets recorded.

## Setup
```ts
import { Demo, loadTheme } from "<this skill dir>/demokit"; // needs overlay.js beside it
const vp = { width: 1280, height: 720 };           // the size it will be shown at, not a big desktop
const context = await browser.newContext({
  viewport: vp, deviceScaleFactor: 1, reducedMotion: "no-preference",
  recordVideo: { dir: tmpDir, size: vp },           // size must equal the viewport
});
const started = Date.now();                          // the video starts with the context
const page = await context.newPage();
// …stage state first (log in, seed data, open the screen)…
const from = (Date.now() - started) / 1000;          // trim point: the clip starts here
const demo = new Demo(page, { theme: loadTheme("demo-theme.json") }); // missing file = defaults
```

## Storyboard → script
Write the story as 3–6 beats before coding: *what the viewer sees*, *what they should notice*. Each beat is roughly: caption → move/click → zoom onto the result → pause → zoom out.

| Call | Use |
|---|---|
| `demo.click(locator)` | Glide, press, real click. Use it instead of `locator.click()`, which jumps and shows nothing |
| `demo.type(locator, text, {delay})` | Click into a field and type at human speed (~55 ms/char) |
| `demo.moveTo(locator)` | Hover, e.g. to show a tooltip |
| `demo.zoomTo(locator)` | Zoom/pan so the target fills the frame (`{scale, padding}` override the theme). Calling it again pans |
| `demo.zoomOut()` | Back to the full frame |
| `demo.caption("…")` / `caption(null)` | Short caption at the bottom |
| `demo.pause(ms)` | Let the viewer read: ~1 s after each result, 1.5 s at the end |

Locators inside iframes (`page.frameLocator(...)`) work too. Wait for real states (`expect(...).toBeVisible()`), not fixed sleeps, before zooming onto something.

## Export
```bash
ffmpeg -y -ss $FROM -i raw.webm -c:v libx264 -crf 18 -pix_fmt yuv420p -movflags +faststart demo.mp4
ffmpeg -y -ss $FROM -i raw.webm -c:v libvpx-vp9 -crf 34 -b:v 0 -an demo.webm
ffmpeg -y -ss $FROM -i raw.webm -vf "fps=15,scale=960:-1:flags=lanczos,split[a][b];[a]palettegen[p];[b][p]paletteuse" demo.gif
```
`$FROM` cuts out the staging. Get the raw path from `await page.video()!.path()` **after** `context.close()`.

**Check it before you hand it over:** make a contact sheet and look at it:
`ffmpeg -i demo.mp4 -vf "fps=2,scale=640:-1,tile=4x5" -frames:v 1 sheet.png`.

## In this repo (orso)
Build on `e2e/landing/`: `openContext` gives you a staged demo daemon plus recording, and `clip()` in `capture.spec.ts` already does the trim and encode. Use `Demo` inside its `act` callback. Run with `just landing-shots` (add `ONLY=<id>`).

## Common mistakes
- **Zoom left on across a navigation.** The page reloads unzoomed, but `Demo` still holds the zoom. Call `zoomOut()` before anything that navigates.
- **Scrolling documents.** The zoom transforms `<html>`, which suits app shells with no page scroll. On long pages, scroll first, then zoom.
- **Too fast.** If a frame isn't readable at 1×, add `pause`. Too many zooms make people seasick: zoom once per beat.
- **Big viewport.** 1920×1080 shown in a 900 px slot makes the text unreadable. Record near the display size and let zoom handle the detail.
- **Mixing `page.click` with `demo.click`.** The drawn cursor stays where it was, so the click looks like it came from nowhere.
