---
name: qa-onboarding-sandbox
description: Use when changing or reviewing orso's first-run experience (the setup wizard, the Projects screen, GitHub sign-in, the starter template, the first task), when asked how a brand-new user experiences orso, to test onboarding on a Mac with no developer tools, or to record or screenshot that flow. Runs the real daemon in a macOS sandbox with no gh, Claude Code, OpenCode or Node.
---

# QA a new user's first run in a clean sandbox

## Overview

orso's first run depends on what the Mac already has. On a developer's machine every check passes and the real experience is hidden. This skill runs the **released or local daemon** in a macOS sandbox that cannot see Homebrew, `/usr/local` or the real home folder, drives the UI with Playwright, and reports what a new user sees.

Findings must come from what you ran. Quote the on-screen text and name the file that produces it.

## Safety rules (read first)

- **Never click "Run in Terminal" on the Projects screen in automation.** It opens the real macOS Terminal app and runs the command on the host, outside the sandbox (`wails/terminal/terminal.go`, `open` of a `.command` file). The setup wizard's own **Run** buttons use a built-in terminal and are safe. A dry run once ran `brew install gh` on the host this way.
- **Don't read the user's Terminal windows or other apps** to check a result. Check the sandbox folder instead.
- **Sign-ins need a human.** Never ask for or type a password, token or API key. Run the browser headed so the user types in the wizard's terminal themselves, and tell them when to act.
- The wizard's installers (`curl … | bash`) run in the sandbox, with the home folder inside the sandbox. They only run commands from the allowlist in `wails/terminal/terminal.go` (`Allowed`). Don't add others.
- The stand-in `brew` is test-only. Say so in any report or video that shows it.

## Why a plain `HOME=…` is not enough

The daemon finds tools through the login shell's `PATH` (`LoginPath` in `wails/platform/shell.go`) and hard-coded folders (`commonDirs` in `wails/assistant/resolve.go`: `/opt/homebrew/bin`, `/usr/local/bin`, `~/.local/bin`, `~/.opencode/bin`). Overriding `HOME` leaves the first two visible, so the wizard wrongly says "OpenCode is installed" and "The GitHub tools are installed". `scripts/sandbox.sh` uses `sandbox-exec` to deny reads of those folders and the real home.

## Steps

1. **Create the sandbox.** `scripts/sandbox.sh setup released` (a release tag as the third argument, or `local` to use `target/go/orso`, which `just build` writes). Default folder `/tmp/orso-clean`, port 7813.
2. **Start it.** `scripts/sandbox.sh start`. It prints the URL. The tools installed on your own machine must not show up in the wizard: if the first screen says an assistant is "installed", or the Projects screen says "The GitHub tools are installed", the sandbox leaks. Stop and fix that before reporting anything.
3. **Walk the screens.** `node scripts/first-run.cjs` saves a screenshot of each first-run screen and prints the page text. For anything else, drive the UI yourself with Playwright from `e2e/` (resolve it from `e2e/package.json`; the page is `http://orso.localhost:<port>/?t=<token>`).
4. **Go further when asked.**
   - Install an assistant through the wizard: click its **Run** button and wait for "… is installed".
   - Sign-in steps: run headed (`chromium.launch({ headless: false })`) and ask the user to complete them.
   - Node: the wizard's step 2 downloads it, or `POST /api/setup/runtimes/node/download` with `Authorization: Bearer <token>`. Use a script file for HTTP calls, not an inline `fetch` in Bash (the repo's context-mode hooks block those).
   - Starter: **Create from a template** → name → **Create project** → **Set up** → wait for a preview frame with an `h1`.
5. **Reset between runs.** `scripts/sandbox.sh reset` wipes the home, runtimes and projects. The wizard's "Skip setup" choice is saved in the daemon's state, so a second run without a reset skips the wizard.
6. **Clean up.** Copy the screenshots somewhere the user can open them, then `scripts/sandbox.sh clean`.

## What to check on every run

| Screen | Look for |
|---|---|
| First launch | Every assistant "Not installed"; an install step with a working **Run**; Continue disabled until sign-in (is Skip setup obvious?) |
| Projects | "Install the GitHub tools" with a no-Homebrew route; the template card |
| New project | Copy matches what happens next (it says it starts the dev server) |
| After create | The "Set up this project?" gate; no raw shell errors in the dialog |
| Preview | The starter site loads; the first-run tour appears; New task opens |

Compare against the last run's findings before reporting; say what changed.

## Known findings (v0.1.23, 2026-12-12; verify before repeating, they may be fixed)

- Continue is disabled until the assistant is signed in, so a user without an account must Skip setup. That skips step 2 (Node download).
- With no Node, creating the starter fails with `npm install … failed (exit status: 127): sh: npm: command not found`. The README says "Nothing else" is needed.
- After the Node download succeeds, `npm install` failed until the daemon restarted (the Rust daemon refreshed the site PATH only after a failed or cancelled download). The Go daemon's `refreshSitePaths` in `wails/settings/setup_assistant.go` also runs after a successful one; check it holds.
- The "New project" dialog says it "starts its dev server", but the project first shows the "Set up this project?" gate.

## Recording a video

Use the `showit` skill and `e2e/landing/demokit/`. Record in segments (the wizard's later steps depend on the earlier ones), keep the headed window for human sign-ins, and cut the waiting with ffmpeg `select` ranges. Add a caption wherever a stand-in or a restart happens off camera.

## Limits

This is the daemon's UI in a browser, not the Mac app's window. It does not test Gatekeeper from a browser download. For Gatekeeper evidence, mount the release DMG after setting the quarantine flag and run `spctl --assess --type execute -vv <app>` (v0.1.23 is "rejected": ad-hoc signed, not notarized). Git is still present through Apple's built-in shim; a truly new Mac may prompt to install the Command Line Tools first. A fresh macOS VM (`tart`) is the only full-fidelity check.

## Not yet pressure-tested

This skill was written from one session's work and has not been run against a fresh agent. Run `writing-skills` on it before relying on it.
