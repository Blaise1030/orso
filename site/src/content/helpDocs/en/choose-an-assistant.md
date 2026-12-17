---
title: Choose an assistant
description: Pick the coding agent that makes changes for you.
category: assistant
order: 1
---

The assistant is a coding agent that edits your project for you. You describe what you want, and it changes the files on your current task. Once it's set up, see [Write good requests](/help/write-good-requests/).

## Providers

| Provider | Account needed | Notes |
| --- | --- | --- |
| **Claude Code** | Yes, Anthropic | Uses your existing Claude Code subscription |
| **Codex** | Yes, OpenAI | Uses your ChatGPT plan |
| **Cursor** | Yes, Cursor | Uses your Cursor plan |
| **OpenCode** | No | Runs free models without an account |

## Set it up

You install each assistant yourself with its own Terminal command. orso shows you the command and checks when it's done.

1. Open **Settings → Assistant**, or the assistant's setup screen.
2. Choose **Set up** next to the assistant you want.
3. Run the install command shown, in Terminal or in orso's built-in terminal.
4. If it needs an account, run the sign-in command shown, and finish signing in on the page that opens in your browser.
5. orso checks every few seconds. Choose **Check again** if you don't want to wait.

When the assistant is ready, it shows **Connected**. If it won't start, see [The assistant won't start](/help/assistant-wont-start/).

## Add another assistant

Besides the built-in providers, you can add any assistant that speaks the Agent Client Protocol (ACP).

1. Open **Settings → Assistant** and choose **Add assistant**.
2. Search the ACP Registry and choose **Add**. Registry assistants are third-party software, so some ask you to confirm you've reviewed their licence first.
3. Or, if the assistant is already installed on your Mac, add it as a local command: give it a name and the command that starts it in ACP mode.

Added assistants are labelled **Registry** or **Local** in the list. Choose **Remove** to take one away.

Drag any assistant in the list to change the order. New chats start with the first connected assistant.

## Open the assistant

The assistant floats over the workspace. Choose its button to open it. If the button is in your way, drag it to any edge of the window.

To keep the chat open beside your work, choose **Move to sidebar** in the chat's header. Choose **Pop out** to float it again. You can also pick **Sidebar** or **Floating** in **App settings** → **Appearance**.

## Switch providers

You can change providers from the assistant's setup screen at any time. Your project and changes are not affected.
