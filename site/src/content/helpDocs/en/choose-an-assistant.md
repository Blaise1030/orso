---
title: Choose an assistant
description: Pick the coding agent that makes changes for you.
category: assistant
order: 1
---

The assistant is a coding agent that edits your project for you. You describe what you want, and it changes the files on your current draft. Once it's set up, see [Write good requests](/help/write-good-requests/).

## Providers

| Provider | Account needed | Notes |
| --- | --- | --- |
| **Claude Code** | Yes, Anthropic | Uses your existing Claude Code subscription |
| **Codex** | Yes, OpenAI | Uses your ChatGPT plan |
| **Cursor** | Yes, Cursor | Uses your Cursor plan |
| **OpenCode** | No | Runs free models without an account |

## Set it up

You install each assistant yourself with its own Terminal command. orso shows you the command and checks when it's done.

1. Open **Settings → Assistant**, or choose **Set up your assistant** in the chat.
2. Choose **Set up** next to the assistant you want.
3. Run the install command shown, in Terminal or in orso's built-in terminal.
4. Run the sign-in command shown (OpenCode's free models don't need this step), and finish signing in on the page that opens in your browser.
5. orso checks every few seconds. Choose **Check again** if you don't want to wait.

When the assistant is ready, it shows **Connected**. If it won't start, see [The assistant won't start](/help/assistant-wont-start/).

## Add another assistant

Besides the built-in providers, you can add any assistant that speaks the Agent Client Protocol (ACP).

1. Open **Settings → Assistant** and choose **Add assistant**.
2. Choose **ACP Registry**, search for the assistant, select it and choose **Add**. Registry assistants are third-party software, so some ask you to confirm you've reviewed their licence first.
3. Or, if the assistant is already installed on your Mac, use **Local command**: give it an id (lowercase letters, digits and hyphens) and the command that starts it in ACP mode, with each word on its own line.

Added assistants are labelled **Registry** or **Local** in the list. Choose **Remove** to take one away.

Drag any assistant in the list to change the order. New chats start with the first connected assistant.

## Open the assistant

The assistant floats over the workspace as a message box. Choose the arrow at its top left to open the whole chat. If it's in your way, drag it by the handle at the top.

To keep the chat open beside your work, choose **Move to sidebar**, the icon at its top right. Choose **Pop out** to float it again. You can also pick **Sidebar** or **Floating** under **Settings → Appearance → Agent panel**.

## Switch providers

Start a new chat, then pick another connected assistant from the assistant and model button in the message box. A chat keeps the assistant it started with. Your project and changes are not affected.
