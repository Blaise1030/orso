<!-- repo-conventions v2 -->
<!--
Title and body rules: docs/conventions/git.md. Creating a PR with an explicit body skips this template, so follow these headings by hand.
Open as a draft until verification passes; mark ready for review after.
-->

## Issue

<!-- The GitHub issue, e.g. "Fixes #123", or "none". -->

## What changed

<!-- What and why, in a few lines. -->

## How it was tested

<!-- The green ci.yml run on the latest commit (link), the local checks you ran (docs/conventions/verification.md) with their results, and tests added or changed. CI is the gate: run it with `gh workflow run ci.yml --ref <branch>` and fix it until green. -->

## Review

<!-- Review rounds before the PR and each finding fixed. Write "none" if review-loop wasn't run. -->

## Evidence

<!--
UI changes (web/, the Mac app's window in wails/, packages/bridge/ overlays): embed a demo recorded with the demo helper in `e2e/landing/demokit/`
(cursor, clicks, zooms, captions) inline here, plus screenshots of any states the video doesn't reach (empty, error, loading).
Agents: reference the file in this section, e.g. `![demo](./docs/demos/145-readonly.mp4)`, and pass it with
`gh pr create --attach` or `gh pr edit --attach` (gh 2.105+). gh uploads it and rewrites the reference to the hosted
asset, so the video plays inline. Don't commit the video. Paste a link only if the upload fails, and say why.
Daemon changes: logs or command output. Write "none" only if nothing user-visible changed.
-->

## Risk and rollback

<!-- What could break, and how to undo it (revert, a follow-up release). -->
